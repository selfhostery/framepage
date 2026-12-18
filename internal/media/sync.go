package media

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode"

	"framepage/internal/catalog"
	"framepage/internal/mediaserver"
	"framepage/internal/mediaserver/plex"
	"framepage/internal/store"
	"framepage/internal/tmdb"
)

// The sync (docs/media-servers.md, "Background jobs"): every hour, and when
// a user presses "Sync now", each account's servers and libraries are read
// again (plex.tv and the servers, as Refresh does), then every library it
// can open is read in pages, and the new movies and series are matched to
// TMDB. One loop does it all, one account and one server at a time, so the
// same server is never read twice at once. Tokens stay in the database: the
// loop takes account ids and opens the tokens only to ask.

// Matcher asks TMDB what an item is (*catalog.Service).
type Matcher interface {
	FindForMatch(ctx context.Context, series bool, source, id string) ([]catalog.MatchCandidate, error)
	SearchForMatch(ctx context.Context, series bool, title string) ([]catalog.MatchCandidate, error)
}

// Suggester turns what the poll found new into suggestions for a user
// (*catalog.Service; docs/media-servers.md, "Sync rules").
type Suggester interface {
	SuggestPending(ctx context.Context, log *slog.Logger, accountID int64)
	// ImportFirst imports into the catalog the titles of the libraries the
	// account reads that the catalog lacks (the end of its first read, and
	// what was left at a read the user asks for), telling progress how many are done
	// of how many; it answers how many it imported and whether none failed
	// for a reason that may pass.
	ImportFirst(ctx context.Context, log *slog.Logger, accountID, mediaServerAccountID int64, progress func(done, total int)) (int, bool)
	// ImportReady counts the titles of the account's libraries that wait on
	// the import page (new or different, of the user's library types).
	ImportReady(ctx context.Context, accountID, mediaServerAccountID int64) (int, error)
}

// The steps of an account's first read, as the settings show them.
const (
	FirstReadWaiting   = "waiting"   // its turn hasn't come yet
	FirstReadServers   = "servers"   // reading its servers from plex.tv and checking their addresses
	FirstReadLibraries = "libraries" // reading the libraries: items done of total
	FirstReadMatching  = "matching"  // matching the new items to TMDB
	FirstReadWatched   = "watched"   // reading what the account watched and rated
	FirstReadDetails   = "details"   // getting the titles' posters and details into the catalog: titles done of total
)

// FirstReadProgress is how far an account's first read got.
type FirstReadProgress struct {
	Step        string
	Done, Total int
}

// FirstRead tells how far the account's first read got; false when it is
// not being read now (it waits for its turn, or it is not a first read).
func (s *Service) FirstRead(mediaServerAccountID int64) (FirstReadProgress, bool) {
	s.syncInit()
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.firstRead[mediaServerAccountID]
	return p, ok
}

func (s *Service) setFirstRead(mediaServerAccountID int64, p *FirstReadProgress) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p == nil {
		delete(s.firstRead, mediaServerAccountID)
		return
	}
	s.firstRead[mediaServerAccountID] = *p
}

const (
	// scanPageSize is how many items one request reads (Plex's pages).
	scanPageSize = 500
	// matchBatch is how many answers of matching are stored in one transaction.
	matchBatch = 50
	// maxCandidates is how many of TMDB's titles an unmatched item keeps.
	maxCandidates = 5
)

func (s *Service) syncInit() {
	s.syncOnce.Do(func() {
		s.wake = make(chan struct{}, 1)
		s.asked = map[int64]bool{}
		s.running = map[int64]bool{}
		s.firstRead = map[int64]FirstReadProgress{}
	})
}

// SyncNow asks the loop to sync the user's accounts as soon as it can. A
// user whose sync is waiting or running already is not queued again.
func (s *Service) SyncNow(accountID int64) {
	s.queueSync(accountID, false)
}

// syncAgain is SyncNow that queues the user also while their sync runs:
// an account connected since it began is read in a sync of its own right
// after it.
func (s *Service) syncAgain(accountID int64) {
	s.queueSync(accountID, true)
}

func (s *Service) queueSync(accountID int64, again bool) {
	s.syncInit()
	s.mu.Lock()
	if s.running[accountID] && !again {
		s.mu.Unlock()
		return
	}
	s.asked[accountID] = true
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Syncing tells whether the user's sync is waiting or running.
func (s *Service) Syncing(accountID int64) bool {
	s.syncInit()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.asked[accountID] || s.running[accountID]
}

// SyncLoop syncs, until ctx ends, the accounts whose last sync is older than
// interval (checked at start and every check) and the users who asked, and
// polls every account (PollEvery should be check).
func (s *Service) SyncLoop(ctx context.Context, log *slog.Logger, check, interval time.Duration) {
	s.syncInit()
	tick := time.NewTicker(check)
	defer tick.Stop()
	for {
		s.SyncDue(ctx, log, interval)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-s.wake:
		}
	}
}

// SyncDue runs one round: first the users who asked, then every account
// whose last sync is older than interval, then the poll of the accounts not
// polled for a while (PollDue). Tests call it directly.
func (s *Service) SyncDue(ctx context.Context, log *slog.Logger, interval time.Duration) {
	s.syncInit()
	r := &round{scanned: map[libraryRef]bool{}}
	s.syncAsked(ctx, log, r)
	due, err := s.Store.MediaServerAccountsToSync(ctx, 0, s.now().Add(-interval))
	if err != nil {
		if ctx.Err() == nil {
			log.Error("media sync: the accounts due", "err", err)
		}
		return
	}
	for _, a := range due {
		if ctx.Err() != nil {
			return
		}
		s.syncAccount(ctx, log, r, a)
		s.syncAsked(ctx, log, r)
	}
	// Then the poll of everyone not read just now.
	s.PollDue(ctx, log)
	if ctx.Err() == nil {
		s.syncProblems(ctx)
	}
}

// syncAsked syncs the users who pressed "Sync now", one after another.
func (s *Service) syncAsked(ctx context.Context, log *slog.Logger, r *round) {
	for ctx.Err() == nil {
		s.mu.Lock()
		var accountID int64
		for id := range s.asked {
			accountID = id
			break
		}
		if accountID != 0 {
			delete(s.asked, accountID)
			s.running[accountID] = true
		}
		s.mu.Unlock()
		if accountID == 0 {
			return
		}
		// The user asked for fresh data: even a library read earlier in this
		// round is read again for them.
		r.scanned = map[libraryRef]bool{}
		accounts, err := s.Store.MediaServerAccountsToSync(ctx, accountID, s.now().Add(time.Hour))
		if err != nil && ctx.Err() == nil {
			log.Error("media sync: the media server accounts", "account_id", accountID, "err", err)
		}
		r.asked = true
		for _, a := range accounts {
			s.syncAccount(ctx, log, r, a)
		}
		r.asked = false
		s.mu.Lock()
		delete(s.running, accountID)
		s.mu.Unlock()
	}
}

type libraryRef struct {
	server int64
	key    string
}

// round is one pass of the loop: a library several accounts can open is
// read once in it.
type round struct {
	scanned map[libraryRef]bool
	// asked: the accounts read now are read because the user asked ("Sync
	// now", "Read again").
	asked bool
}

// syncAccount reads the account's servers and libraries again, then the
// items of every library it can open, then matches what is new. The
// account's first read then makes all its suggestions at once and tells the
// user in the bell (docs/media-servers.md, "the first connection").
func (s *Service) syncAccount(ctx context.Context, log *slog.Logger, r *round, a store.MediaSyncAccount) {
	if a.FirstRead {
		defer s.setFirstRead(a.ID, nil)
	}
	switch ok, err := s.Store.MediaServerAccountSyncable(ctx, a.ID, a.TokenSealed); {
	case err != nil:
		log.Error("media sync", "err", err)
		return
	case !ok:
		return // blocked or disconnected since the round began
	}
	token, err := s.Secrets.Open(a.TokenSealed)
	if err != nil {
		log.Warn("media sync: a stored Plex token can't be read (was data/secret.key replaced?)", "media_server_account_id", a.ID)
		return
	}
	tv, info, err := s.plexTV(ctx)
	if err != nil {
		log.Error("media sync", "err", err)
		return
	}
	if a.FirstRead {
		s.setFirstRead(a.ID, &FirstReadProgress{Step: FirstReadServers})
	}
	switch err := s.readServers(ctx, tv, info, a.ID, token, a.TokenSealed); {
	case errors.Is(err, ErrTokenInvalid):
		log.Info("media sync: plex.tv refused an account's sign-in", "media_server_account_id", a.ID)
		return
	case err != nil && ctx.Err() != nil:
		return
	case err != nil && a.FirstRead:
		// Nothing is stored yet to read instead: the first read waits for the next sync.
		log.Warn("media sync: reading a new account's servers failed; tried again next sync", "media_server_account_id", a.ID, "err", err)
		return
	case err != nil:
		// The servers are read as they were last stored.
		log.Warn("media sync: reading the account's servers failed", "media_server_account_id", a.ID, "err", err)
	}
	if !a.LibrariesChosen {
		// Nothing more before the user chose the libraries to read: they
		// choose from the servers' libraries just read.
		if err := s.Store.MediaSyncedAccount(ctx, a.ID, a.TokenSealed, s.now()); err != nil && ctx.Err() == nil {
			log.Error("media sync: marking the account synced", "media_server_account_id", a.ID, "err", err)
		}
		return
	}
	targets, err := s.Store.MediaScanTargets(ctx, a.ID)
	if err != nil {
		log.Error("media sync: the libraries to read", "media_server_account_id", a.ID, "err", err)
		return
	}
	var progress *FirstReadProgress
	var read func(n int)
	if a.FirstRead {
		progress = &FirstReadProgress{Step: FirstReadLibraries}
		for _, t := range targets {
			if !r.scanned[libraryRef{t.ServerID, t.LibraryKey}] {
				progress.Total += s.countLibrary(ctx, info, t)
			}
		}
		s.setFirstRead(a.ID, progress)
		read = func(n int) {
			progress.Done = min(progress.Done+n, progress.Total)
			s.setFirstRead(a.ID, progress)
		}
	}
	failed := map[int64]bool{}
	for _, t := range targets {
		ref := libraryRef{t.ServerID, t.LibraryKey}
		if ctx.Err() != nil {
			return
		}
		if failed[t.ServerID] || r.scanned[ref] {
			continue
		}
		code, err := s.scanLibrary(ctx, log, info, t, read)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			log.Error("media sync: storing a library", "server_id", t.ServerID, "library", t.LibraryKey, "err", err)
			continue
		}
		if code != "" {
			failed[t.ServerID] = true
			log.Info("media sync: a server can't be read", "server_id", t.ServerID, "media_server_account_id", a.ID, "problem", code)
			if err := s.Store.SetMediaAccessError(ctx, t.ServerID, a.ID, t.TokenSealed, code, s.now()); err != nil && ctx.Err() == nil {
				log.Error("media sync: marking a server", "server_id", t.ServerID, "err", err)
			}
			continue
		}
		r.scanned[ref] = true
	}
	if progress != nil {
		s.setFirstRead(a.ID, &FirstReadProgress{Step: FirstReadMatching})
	}
	s.matchPending(ctx, log)
	if ctx.Err() != nil {
		return
	}
	if progress != nil {
		s.setFirstRead(a.ID, &FirstReadProgress{Step: FirstReadWatched})
	}
	// What the account did, with the items just read; and the hourly check
	// of what still has a rating or a progress.
	s.pollAccount(ctx, log, a, s.now().Add(time.Hour), true)
	if ctx.Err() != nil {
		return
	}
	if a.FirstRead {
		s.finishFirstRead(ctx, log, a)
	} else if r.asked {
		s.importLeft(ctx, log, a)
	}
	if ctx.Err() != nil {
		return
	}
	if err := s.Store.MediaSyncedAccount(ctx, a.ID, a.TokenSealed, s.now()); err != nil && ctx.Err() == nil {
		log.Error("media sync: marking the account synced", "media_server_account_id", a.ID, "err", err)
	}
}

// scanLibrary reads every item of a library in pages and stores each page
// in one transaction; when the whole library was read, what it didn't see
// is deleted. A problem of the server comes back as its code
// (token_refused, unreachable, …); err is for the database.
func (s *Service) scanLibrary(ctx context.Context, log *slog.Logger, info plex.ClientInfo, t store.MediaScanTarget, read func(n int)) (string, error) {
	token, err := s.Secrets.Open(t.TokenSealed)
	if err != nil {
		return "", err
	}
	cl, err := plex.New(t.Connection, token, plex.Options{Info: info, MachineID: t.MachineID, AppURL: s.PlexAppURL})
	if err != nil {
		return "address_not_allowed", nil
	}
	start := s.now()
	// A library that changes while it is read shifts its pages, so an item
	// may be missed: then nothing is deleted, and the next scan sees it.
	stable := true
	for _, typ := range libraryTypes(t) {
		first := -1
		for offset := 0; ; {
			items, total, err := cl.LibraryItems(ctx, t.LibraryKey, typ, mediaserver.Page{Start: offset, Size: scanPageSize})
			if err != nil {
				return serverProblem(err), nil
			}
			if first < 0 {
				first = total
			} else if total != first {
				stable = false
			}
			seen := make([]store.MediaServerItemSeen, 0, len(items))
			for _, it := range items {
				if it.Type != typ {
					continue
				}
				seen = append(seen, store.MediaServerItemSeen{
					Key: it.Key, Type: string(it.Type), GUID: it.GUID, TMDB: it.IDs.TMDB, IMDb: it.IDs.IMDb, TVDB: it.IDs.TVDB,
					Title: it.Title, Year: it.Year, File: it.File, ShowKey: it.ShowKey, Season: it.Season, Number: it.Number,
					AddedAt: it.AddedAt,
				})
			}
			if err := s.Store.SaveMediaServerItems(ctx, t.ServerID, t.LibraryKey, seen, start); err != nil {
				return "", err
			}
			if read != nil {
				read(len(items))
			}
			offset += len(items)
			if offset >= total {
				break
			}
			if len(items) == 0 {
				stable = false // the pages ended before the total: not all was read
				break
			}
		}
	}
	if !stable {
		log.Info("media sync: a library changed while it was read; nothing deleted this time", "server_id", t.ServerID, "library", t.LibraryKey)
		return "", nil
	}
	deleted, err := s.Store.FinishMediaLibraryScan(ctx, t.ServerID, t.LibraryKey, start, s.now())
	if err != nil {
		return "", err
	}
	if deleted > 0 {
		log.Info("media sync: items gone from a library", "server_id", t.ServerID, "library", t.LibraryKey, "deleted", deleted)
	}
	return "", nil
}

// libraryTypes are the types of items a library is read in, in order.
func libraryTypes(t store.MediaScanTarget) []mediaserver.ItemType {
	if t.LibraryType == string(mediaserver.TypeShow) {
		// Series first: an episode is stored with its series.
		return []mediaserver.ItemType{mediaserver.TypeShow, mediaserver.TypeEpisode}
	}
	return []mediaserver.ItemType{mediaserver.TypeMovie}
}

// countLibrary asks how many items a library has (one item read per type),
// for the progress of a first read; 0 when the server doesn't answer.
func (s *Service) countLibrary(ctx context.Context, info plex.ClientInfo, t store.MediaScanTarget) int {
	token, err := s.Secrets.Open(t.TokenSealed)
	if err != nil {
		return 0
	}
	cl, err := plex.New(t.Connection, token, plex.Options{Info: info, MachineID: t.MachineID, AppURL: s.PlexAppURL})
	if err != nil {
		return 0
	}
	n := 0
	for _, typ := range libraryTypes(t) {
		_, total, err := cl.LibraryItems(ctx, t.LibraryKey, typ, mediaserver.Page{Start: 0, Size: 1})
		if err != nil {
			return n
		}
		n += total
	}
	return n
}

// finishFirstRead ends an account's first read (or the read of a library
// turned on): the titles of its libraries are imported into the catalog,
// what Plex had until now goes to the import page instead of suggestions,
// and the bell says when titles are ready to import there.
func (s *Service) finishFirstRead(ctx context.Context, log *slog.Logger, a store.MediaSyncAccount) {
	ready := 0
	if s.Suggester != nil {
		p := &FirstReadProgress{Step: FirstReadDetails}
		s.setFirstRead(a.ID, p)
		_, complete := s.Suggester.ImportFirst(ctx, log, a.AccountID, a.ID, func(done, total int) {
			p.Done, p.Total = done, total
			s.setFirstRead(a.ID, p)
		})
		if ctx.Err() != nil {
			return
		}
		if !complete {
			log.Warn("media sync: some titles failed; the first read goes on at the next sync", "media_server_account_id", a.ID)
			return
		}
		n, err := s.Suggester.ImportReady(ctx, a.AccountID, a.ID)
		if err != nil {
			if ctx.Err() == nil {
				log.Error("media sync: the titles ready to import", "media_server_account_id", a.ID, "err", err)
			}
			return
		}
		ready = n
	}
	switch done, err := s.Store.FinishFirstRead(ctx, a.ID, ready > 0, s.now()); {
	case err != nil:
		if ctx.Err() == nil {
			log.Error("media sync: ending the first read", "media_server_account_id", a.ID, "err", err)
		}
	case done:
		log.Info("media sync: the first read is done", "media_server_account_id", a.ID, "ready_to_import", ready)
	}
}

// importLeft imports, at a read the user asked for, the titles of the
// account's libraries its first read couldn't (no TMDB key then, TMDB in
// trouble); when some came, the bell says titles are ready to import. The
// hourly sync leaves TMDB alone.
func (s *Service) importLeft(ctx context.Context, log *slog.Logger, a store.MediaSyncAccount) {
	if s.Suggester == nil {
		return
	}
	imported, _ := s.Suggester.ImportFirst(ctx, log, a.AccountID, a.ID, nil)
	if imported == 0 || ctx.Err() != nil {
		return
	}
	n, err := s.Suggester.ImportReady(ctx, a.AccountID, a.ID)
	if err == nil && n > 0 {
		err = s.Store.NotifyImportReady(ctx, a.ID, s.now())
	}
	if err != nil && ctx.Err() == nil {
		log.Error("media sync: the titles ready to import", "media_server_account_id", a.ID, "err", err)
	}
}

// serverProblem names what went wrong with a server, as stored on the
// account's access to it.
func serverProblem(err error) string {
	switch {
	case errors.Is(err, mediaserver.ErrUnauthorized), errors.Is(err, mediaserver.ErrForbidden):
		return "token_refused"
	case errors.Is(err, mediaserver.ErrWrongServer):
		return "wrong_server"
	case errors.Is(err, mediaserver.ErrAddressNotAllowed):
		return "address_not_allowed"
	}
	return "unreachable"
}

// matchPending matches the movies and series that wait, in batches, until
// none is left or TMDB can't be asked (no key, down, rate limited: the next
// sync goes on).
func (s *Service) matchPending(ctx context.Context, log *slog.Logger) {
	if s.Matcher == nil {
		return
	}
	for ctx.Err() == nil {
		items, err := s.Store.MediaServerItemsToMatch(ctx, matchBatch)
		if err != nil {
			if ctx.Err() == nil {
				log.Error("media sync: the items to match", "err", err)
			}
			return
		}
		if len(items) == 0 {
			return
		}
		done := make([]store.MediaMatch, 0, len(items))
		var stop error
		for _, it := range items {
			m, err := s.matchItem(ctx, it)
			if err != nil {
				stop = err
				break
			}
			done = append(done, m)
		}
		if err := s.Store.SaveMediaMatches(ctx, done, s.now()); err != nil {
			if ctx.Err() == nil {
				log.Error("media sync: storing matches", "err", err)
			}
			return
		}
		if stop != nil {
			if !errors.Is(stop, catalog.ErrNoKey) && ctx.Err() == nil {
				log.Warn("media sync: matching stopped; it goes on with the next sync", "err", stop)
			}
			return
		}
	}
}

// matchItem matches one movie or series (docs/media-servers.md, "Sync
// rules"): its IMDb or TVDB id through TMDB, else a search by its title that
// links it only when exactly one title of its type fits its year (±1); else
// it is not matched, with the reason and TMDB's candidates. (An item with
// TMDB's own id was matched when it was stored.)
func (s *Service) matchItem(ctx context.Context, it store.MediaServerItemToMatch) (store.MediaMatch, error) {
	series := it.Type == string(mediaserver.TypeShow)
	m := store.MediaMatch{ItemID: it.ID}
	ids := [][2]string{}
	if it.IMDb != "" {
		ids = append(ids, [2]string{tmdb.SourceIMDb, it.IMDb})
	}
	if it.TVDB != 0 {
		ids = append(ids, [2]string{tmdb.SourceTVDB, strconv.Itoa(it.TVDB)})
	}
	for _, id := range ids {
		found, err := s.Matcher.FindForMatch(ctx, series, id[0], id[1])
		if err != nil && !errors.Is(err, tmdb.ErrNotFound) {
			return m, err
		}
		if len(found) == 1 {
			m.TMDB, m.Match = found[0].TMDBID, "found"
			return m, nil
		}
	}
	var results []catalog.MatchCandidate
	if strings.TrimSpace(it.Title) != "" {
		var err error
		results, err = s.Matcher.SearchForMatch(ctx, series, it.Title)
		if err != nil && !errors.Is(err, tmdb.ErrNotFound) {
			return m, err
		}
	}
	m.Match = "none"
	noneFound := "no_ids"
	if len(ids) > 0 {
		noneFound = "unknown_id"
	}
	if it.Year == 0 {
		// Without a year nothing is linked; the titles named like it help
		// the user fix it in Plex.
		cands := sameTitle(results, it.Title)
		if len(cands) == 0 {
			cands = results
		}
		if len(cands) == 0 {
			m.Reason = noneFound
			return m, nil
		}
		m.Reason, m.Candidates = "no_year", candidates(cands)
		return m, nil
	}
	var fit []catalog.MatchCandidate
	for _, c := range results {
		if c.Year != 0 && c.Year >= it.Year-1 && c.Year <= it.Year+1 {
			fit = append(fit, c)
		}
	}
	if len(fit) > 1 {
		// Several of about that year: one with exactly that title is still
		// the one.
		if same := sameTitle(fit, it.Title); len(same) == 1 {
			fit = same
		}
	}
	switch len(fit) {
	case 0:
		m.Reason = noneFound
	case 1:
		m.TMDB, m.Match = fit[0].TMDBID, "search"
	default:
		m.Reason, m.Candidates = "several", candidates(fit)
	}
	return m, nil
}

// sameTitle keeps the candidates whose title or original title is the
// item's, ignoring case, accents of ё and punctuation.
func sameTitle(list []catalog.MatchCandidate, title string) []catalog.MatchCandidate {
	want := foldTitle(title)
	var out []catalog.MatchCandidate
	for _, c := range list {
		if foldTitle(c.Title) == want || foldTitle(c.OriginalTitle) == want {
			out = append(out, c)
		}
	}
	return out
}

func foldTitle(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ReplaceAll(strings.ToLower(s), "ё", "е") {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteRune(r)
			space = false
		} else {
			space = true
		}
	}
	return b.String()
}

func candidates(list []catalog.MatchCandidate) []store.MediaCandidate {
	out := make([]store.MediaCandidate, 0, min(len(list), maxCandidates))
	for _, c := range list[:min(len(list), maxCandidates)] {
		out = append(out, store.MediaCandidate{Title: c.Title, Year: c.Year})
	}
	return out
}
