package media

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"framepage/internal/mediaserver"
	"framepage/internal/mediaserver/plex"
	"framepage/internal/store"
)

// The poll (docs/media-servers.md, "Background jobs"): every five minutes,
// and with every sync ("Sync now" and the hourly one), each account's state
// on each server it can read is asked again from its cursors — what it
// started, finished or marked watched, and what it rated — and the server
// owner also reads the server's history of every account. That keeps the
// information up to date: Plex's rating and progress (media_server_item_states) and
// the watch history (watch_events). The hourly check reads again the items
// whose stored state still has a rating or a progress, since a removed
// rating or an unmarked play leaves no time the poll could ask by. Nothing
// here changes a user's library. Tokens are opened only to ask.

// DefaultPollEvery is how often the loop polls each account.
const DefaultPollEvery = 5 * time.Minute

// pollTimeout bounds one account's poll of one server. A poll that runs out
// keeps what it stored and where the history got to; the next one goes on.
const pollTimeout = 5 * time.Minute

// DailyCheckEvery is how often each account's poll of a server reads again
// everything the account watched, started and rated there (and the owner
// the whole history): the daily check catches what the five-minute poll
// missed — a server that was down, a cursor that went wrong. It counts from
// each account's own last check, so the checks spread over the day.
const DailyCheckEvery = 24 * time.Hour

// DefaultFullCheckTimeout bounds a poll that does the daily check: it reads
// as much as the hourly library scan.
const DefaultFullCheckTimeout = 30 * time.Minute

func (s *Service) fullCheckTimeout() time.Duration {
	if s.FullCheckTimeout > 0 {
		return s.FullCheckTimeout
	}
	return DefaultFullCheckTimeout
}

// fullCheckDue tells whether the daily check of an access is due.
func (s *Service) fullCheckDue(last time.Time) bool {
	return last.IsZero() || !s.now().Before(last.Add(DailyCheckEvery))
}

func (s *Service) pollEvery() time.Duration {
	if s.PollEvery > 0 {
		return s.PollEvery
	}
	return DefaultPollEvery
}

// PollDue polls the usable accounts whose servers were not polled for about
// a poll interval (half of it, so a tick a little early still polls). Tests
// call it directly.
func (s *Service) PollDue(ctx context.Context, log *slog.Logger) {
	accounts, err := s.Store.MediaServerAccountsToSync(ctx, 0, s.now().Add(time.Hour))
	if err != nil {
		if ctx.Err() == nil {
			log.Error("media poll: the accounts", "err", err)
		}
		return
	}
	before := s.now().Add(-s.pollEvery() / 2)
	for _, a := range accounts {
		if ctx.Err() != nil {
			return
		}
		s.pollAccount(ctx, log, a, before, false)
	}
}

// pollAccount polls the account's servers not polled since polledBefore;
// check also reads again what still has a rating or a progress.
func (s *Service) pollAccount(ctx context.Context, log *slog.Logger, a store.MediaSyncAccount, polledBefore time.Time, check bool) {
	switch ok, err := s.Store.MediaServerAccountSyncable(ctx, a.ID, a.TokenSealed); {
	case err != nil:
		log.Error("media poll", "err", err)
		return
	case !ok:
		return // blocked or disconnected since the round began
	}
	targets, err := s.Store.MediaPollTargets(ctx, a.ID, polledBefore)
	if err != nil {
		if ctx.Err() == nil {
			log.Error("media poll: the servers", "media_server_account_id", a.ID, "err", err)
		}
		return
	}
	if len(targets) == 0 {
		return
	}
	info, err := s.info(ctx)
	if err != nil {
		log.Error("media poll", "err", err)
		return
	}
	// Whatever was read, what is new becomes suggestions; also what waited
	// for its title to be matched or imported.
	defer func() {
		if s.Suggester != nil && ctx.Err() == nil {
			s.Suggester.SuggestPending(ctx, log, a.AccountID)
		}
	}()
	for _, t := range targets {
		if ctx.Err() != nil {
			return
		}
		code, err := s.pollServer(ctx, info, t, check)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			log.Error("media poll: storing what was read", "server_id", t.ServerID, "media_server_account_id", a.ID, "err", err)
			continue
		}
		if code == "token_refused" {
			// The account may not read the server any more: as for a scan.
			log.Info("media poll: a server refused the token", "server_id", t.ServerID, "media_server_account_id", a.ID)
			if err := s.Store.SetMediaAccessError(ctx, t.ServerID, a.ID, t.TokenSealed, code, s.now()); err != nil && ctx.Err() == nil {
				log.Error("media poll: marking a server", "server_id", t.ServerID, "err", err)
			}
			continue
		}
		if code != "" {
			// Not marked: a server that is down for a moment would lose its
			// labels until the hourly read; the next poll tries again.
			log.Info("media poll: a server can't be read", "server_id", t.ServerID, "media_server_account_id", a.ID, "problem", code)
		}
	}
}

// pollServer reads one account's state on one server (and, for the owner,
// the server's history) since the cursors and stores it. The history's
// cursor moves on with every page; the state's and the rating's once all of
// their reads are done. A problem of the server comes back as its code; err
// is for the database.
//
// When the daily check is due, every read starts from the beginning instead
// of its cursor: what is stored already is recognised (states, plays,
// suggestions: nothing comes twice, a declined suggestion only comes back
// with a newer event), what was missed comes in by the same rules. Then
// what still has a rating or a progress and what the server no longer lists
// as viewed (marked unwatched) are read again by their keys.
func (s *Service) pollServer(ctx context.Context, info plex.ClientInfo, t store.MediaPollTarget, check bool) (string, error) {
	full := s.fullCheckDue(t.FullCheckedAt)
	timeout := pollTimeout
	if full {
		timeout = s.fullCheckTimeout()
	}
	parent := ctx
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	started := s.now()
	// A check that runs out of time counts as done: otherwise every poll
	// would start it from the beginning again and never get to what is new.
	// The cursors kept what it stored; the next check is in a day.
	defer func() {
		if full && errors.Is(ctx.Err(), context.DeadlineExceeded) && parent.Err() == nil {
			_ = s.Store.MediaFullChecked(parent, t, started)
		}
	}()
	token, err := s.Secrets.Open(t.TokenSealed)
	if err != nil {
		return "", err
	}
	cl, err := plex.New(t.Connection, token, plex.Options{Info: info, MachineID: t.MachineID, AppURL: s.PlexAppURL})
	if err != nil {
		return "address_not_allowed", nil
	}
	// held: something read waits for its library to be stored. A cursor
	// never moves back, so what the daily check found older than it would
	// be missed: the check stays due until nothing waits.
	held := false
	// The history first: a play it brings is then known when the state
	// counts it.
	if t.Owner {
		// The owner's history refused (or none): the states still count.
		since := t.Cursors[store.CursorHistory]
		if full {
			since = time.Time{}
		}
		historyHeld, err := s.pollHistory(ctx, cl, t, since)
		if err != nil && !errors.Is(err, mediaserver.ErrForbidden) && !errors.Is(err, mediaserver.ErrNoHistory) {
			return pollProblem(err)
		}
		held = held || historyHeld
	}
	// Each read has a cursor of its own: one read's newest time says
	// nothing of what another missed while it ran.
	reads := []struct {
		change mediaserver.Change
		typ    mediaserver.ItemType
		cursor string
	}{
		{mediaserver.ChangeViewed, mediaserver.TypeMovie, store.CursorMovieViewed},
		{mediaserver.ChangeViewed, mediaserver.TypeEpisode, store.CursorEpisodeViewed},
		{mediaserver.ChangeRated, mediaserver.TypeMovie, store.CursorMovieRated},
		{mediaserver.ChangeRated, mediaserver.TypeShow, store.CursorShowRated},
	}
	var viewed map[string]bool // the full check: the keys the server lists as viewed
	if full {
		viewed = map[string]bool{}
	}
	for _, r := range reads {
		since := t.Cursors[r.cursor]
		var seen map[string]bool
		if full {
			since = time.Time{}
			if r.change == mediaserver.ChangeViewed {
				seen = viewed
			}
		}
		newest, hold, err := s.readChanged(ctx, cl, t, r.change, r.typ, since, seen)
		if err != nil {
			return pollProblem(err)
		}
		if !hold.IsZero() {
			held = true
			if hold.Before(newest) {
				newest = hold // read again from there next time
			}
		}
		if err := s.Store.MediaPolled(ctx, t.ServerID, t.MediaServerAccountID, t.TokenSealed, store.MediaPollCursors{r.cursor: newest}, time.Time{}); err != nil {
			return "", err
		}
	}
	if check || full {
		if err := s.checkGone(ctx, cl, t); err != nil {
			return pollProblem(err)
		}
	}
	if full {
		if err := s.checkUnwatched(ctx, cl, t, viewed); err != nil {
			return pollProblem(err)
		}
		if !held {
			if err := s.Store.MediaFullChecked(ctx, t, started); err != nil {
				return "", err
			}
		}
	}
	return "", s.Store.MediaPolled(ctx, t.ServerID, t.MediaServerAccountID, t.TokenSealed, nil, s.now())
}

// errStore marks a database error among the server's.
var errStore = errors.New("media poll: database")

type storeError struct{ err error }

func (e storeError) Error() string        { return e.err.Error() }
func (e storeError) Unwrap() error        { return e.err }
func (e storeError) Is(target error) bool { return target == errStore }

// pollProblem turns an error of a poll into the server's problem, or the
// database error.
func pollProblem(err error) (string, error) {
	if errors.Is(err, errStore) {
		return "", errors.Unwrap(err)
	}
	return serverProblem(err), nil
}

// keyset follows a read that is sorted by a time, oldest first, page by page
// from the newest time read, not by an offset: the items change while they
// are read (a rating removed moves the others up), and an offset would skip
// one. Each page starts at that time (inclusive) and leaves out the keys of
// that time already read; only when a whole page brought nothing new (more
// items of one second than a page holds) does it page past them.
type keyset struct {
	since time.Time
	seen  map[string]bool // the keys of exactly that time read already
	stuck bool
}

func newKeyset(since time.Time) *keyset { return &keyset{since: since, seen: map[string]bool{}} }

// start is the offset of the next page.
func (k *keyset) start() int {
	if k.stuck {
		return len(k.seen)
	}
	return 0
}

// next moves on past a page: its keys and times, in its order.
func (k *keyset) next(keys []string, times []time.Time) {
	newest := k.since
	for _, at := range times {
		if at.After(newest) {
			newest = at
		}
	}
	moved := !newest.Equal(k.since)
	if moved {
		k.since, k.seen = newest, map[string]bool{}
	}
	fresh := false
	for i, at := range times {
		if at.Equal(newest) && !k.seen[keys[i]] {
			k.seen[keys[i]], fresh = true, true
		}
	}
	k.stuck = !moved && !fresh
}

// earliest is the earlier of two times; zero is none.
func earliest(a, b time.Time) time.Time {
	if a.IsZero() || (!b.IsZero() && b.Before(a)) {
		return b
	}
	return a
}

// readChanged reads and stores the items of one type the account changed
// (viewed or rated) at or after since; it answers the newest time read and
// the earliest time of an item that could not be stored (its library isn't
// stored yet: the next poll reads it again from there), zero when none.
// The keys read are added to seen when it isn't nil.
func (s *Service) readChanged(ctx context.Context, cl *plex.Client, t store.MediaPollTarget, change mediaserver.Change, typ mediaserver.ItemType, since time.Time, seen map[string]bool) (time.Time, time.Time, error) {
	changedAt := func(it mediaserver.Item) time.Time {
		if change == mediaserver.ChangeRated {
			return it.State.LastRatedAt
		}
		return it.State.LastViewedAt
	}
	k := newKeyset(since)
	var hold time.Time
	for {
		start := k.start()
		items, total, err := cl.ChangedSince(ctx, change, typ, k.since, mediaserver.Page{Start: start, Size: scanPageSize})
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		missed, err := s.saveStates(ctx, cl, t, items)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
		for _, it := range missed {
			hold = earliest(hold, changedAt(it))
		}
		keys, times := make([]string, 0, len(items)), make([]time.Time, 0, len(items))
		for _, it := range items {
			keys, times = append(keys, it.Key), append(times, changedAt(it))
			if seen != nil {
				seen[it.Key] = true
			}
		}
		k.next(keys, times)
		if len(items) == 0 || start+len(items) >= total {
			return k.since, hold, nil
		}
	}
}

// pollHistory reads the server's history since since (every account: the
// token is the owner's), oldest first, and stores the plays of linked users
// page by page; the cursor moves on with every page (never back). It
// answers whether a play waits for its item's library to be stored.
func (s *Service) pollHistory(ctx context.Context, cl *plex.Client, t store.MediaPollTarget, since time.Time) (bool, error) {
	k := newKeyset(since)
	var hold time.Time // the earliest play whose item could not be stored
	for {
		start := k.start()
		plays, total, err := cl.PlaysSince(ctx, k.since, "", mediaserver.Page{Start: start, Size: scanPageSize})
		if err != nil {
			return false, err
		}
		seen := make([]store.MediaPlaySeen, 0, len(plays))
		keys, times := make([]string, 0, len(plays)), make([]time.Time, 0, len(plays))
		for _, p := range plays {
			keys, times = append(keys, p.ID), append(times, p.ViewedAt)
			if p.Type != mediaserver.TypeMovie && p.Type != mediaserver.TypeEpisode {
				continue
			}
			seen = append(seen, store.MediaPlaySeen{ID: p.ID, ItemKey: p.ItemKey, ViewedAt: p.ViewedAt, ServerAccountID: p.AccountID})
		}
		missed, err := s.savePlays(ctx, cl, t, seen)
		if err != nil {
			return false, err
		}
		for _, p := range missed {
			hold = earliest(hold, p.ViewedAt)
		}
		k.next(keys, times)
		cursor := k.since
		if !hold.IsZero() && hold.Before(cursor) {
			cursor = hold // read again from there next time
		}
		if err := s.Store.MediaPolled(ctx, t.ServerID, t.MediaServerAccountID, t.TokenSealed, store.MediaPollCursors{store.CursorHistory: cursor}, time.Time{}); err != nil {
			return false, storeError{err}
		}
		if len(plays) == 0 || start+len(plays) >= total {
			return !hold.IsZero(), nil
		}
	}
}

// savePlays stores a page of the history. Plays of items the library scan
// hasn't seen yet (added since) are stored once their items are; it answers
// the plays whose items could not be stored (a library that isn't stored
// yet).
func (s *Service) savePlays(ctx context.Context, cl *plex.Client, t store.MediaPollTarget, plays []store.MediaPlaySeen) ([]store.MediaPlaySeen, error) {
	return s.savePlaysWith(ctx, cl, t.ServerID, plays, func(p []store.MediaPlaySeen) ([]string, error) {
		return s.Store.SaveMediaPlays(ctx, t, p)
	})
}

// savePlaysWith stores plays with save (which answers the keys of the items
// that are not stored), storing first the items the server lists that the
// scan hasn't seen yet; it answers the plays still not stored.
func (s *Service) savePlaysWith(ctx context.Context, cl *plex.Client, serverID int64, plays []store.MediaPlaySeen, save func([]store.MediaPlaySeen) ([]string, error)) ([]store.MediaPlaySeen, error) {
	unknown, err := save(plays)
	if err != nil {
		return nil, storeError{err}
	}
	if len(unknown) == 0 {
		return nil, nil
	}
	items, err := cl.ItemsByKey(ctx, unknown)
	if err != nil {
		return nil, err
	}
	if err := s.storeItems(ctx, cl, serverID, items); err != nil {
		return nil, err
	}
	wanted := map[string]bool{}
	for _, k := range unknown {
		wanted[k] = true
	}
	var again []store.MediaPlaySeen
	for _, p := range plays {
		if wanted[p.ItemKey] {
			again = append(again, p)
		}
	}
	stillUnknown, err := save(again)
	if err != nil {
		return nil, storeError{err}
	}
	// An item that is gone (deleted since) is not waited for.
	there := map[string]bool{}
	for _, it := range items {
		there[it.Key] = true
	}
	missing := map[string]bool{}
	for _, k := range stillUnknown {
		missing[k] = there[k]
	}
	var missed []store.MediaPlaySeen
	for _, p := range again {
		if missing[p.ItemKey] {
			missed = append(missed, p)
		}
	}
	return missed, nil
}

// saveStates stores the states of a page of items. The states of items the
// library scan hasn't seen yet (added since) are stored once their items
// are; it answers the items that could not be stored (a library that isn't
// stored yet).
func (s *Service) saveStates(ctx context.Context, cl *plex.Client, t store.MediaPollTarget, items []mediaserver.Item) ([]mediaserver.Item, error) {
	if len(items) == 0 {
		return nil, nil
	}
	states := make([]store.MediaStateSeen, 0, len(items))
	byKey := map[string]mediaserver.Item{}
	for _, it := range items {
		byKey[it.Key] = it
		states = append(states, stateOf(it))
	}
	unknown, err := s.Store.SaveMediaStates(ctx, t, states, s.now())
	if err != nil {
		return nil, storeError{err}
	}
	if len(unknown) == 0 {
		return nil, nil
	}
	newItems := make([]mediaserver.Item, 0, len(unknown))
	again := make([]store.MediaStateSeen, 0, len(unknown))
	for _, k := range unknown {
		newItems = append(newItems, byKey[k])
		again = append(again, stateOf(byKey[k]))
	}
	if err := s.storeItems(ctx, cl, t.ServerID, newItems); err != nil {
		return nil, err
	}
	stillUnknown, err := s.Store.SaveMediaStates(ctx, t, again, s.now())
	if err != nil {
		return nil, storeError{err}
	}
	missed := make([]mediaserver.Item, 0, len(stillUnknown))
	for _, k := range stillUnknown {
		missed = append(missed, byKey[k])
	}
	return missed, nil
}

// storeItems stores items the library scan hasn't seen yet, with the series
// of their episodes first (read from the server). An item of a library
// Framepage doesn't read is left out.
func (s *Service) storeItems(ctx context.Context, cl *plex.Client, serverID int64, items []mediaserver.Item) error {
	var showKeys []string
	wanted := map[string]bool{}
	for _, it := range items {
		if it.Type == mediaserver.TypeEpisode && it.ShowKey != "" && !wanted[it.ShowKey] {
			wanted[it.ShowKey] = true
			showKeys = append(showKeys, it.ShowKey)
		}
	}
	var all []mediaserver.Item
	if len(showKeys) > 0 {
		shows, err := cl.ItemsByKey(ctx, showKeys)
		if err != nil {
			return err
		}
		all = append(all, shows...)
	}
	all = append(all, items...)
	byLibrary := map[string][]store.MediaServerItemSeen{}
	var libraries []string
	for _, it := range all {
		if it.LibraryKey == "" {
			continue
		}
		if _, ok := byLibrary[it.LibraryKey]; !ok {
			libraries = append(libraries, it.LibraryKey)
		}
		byLibrary[it.LibraryKey] = append(byLibrary[it.LibraryKey], store.MediaServerItemSeen{
			Key: it.Key, Type: string(it.Type), GUID: it.GUID, TMDB: it.IDs.TMDB, IMDb: it.IDs.IMDb, TVDB: it.IDs.TVDB,
			Title: it.Title, Year: it.Year, File: it.File, ShowKey: it.ShowKey, Season: it.Season, Number: it.Number,
			AddedAt: it.AddedAt,
		})
	}
	for _, lib := range libraries { // series first, in each library
		if err := s.Store.SaveMediaServerItems(ctx, serverID, lib, byLibrary[lib], s.now()); err != nil {
			return storeError{err}
		}
	}
	return nil
}

func stateOf(it mediaserver.Item) store.MediaStateSeen {
	return store.MediaStateSeen{
		Key: it.Key, ViewCount: it.State.ViewCount, LastViewedAt: it.State.LastViewedAt, ViewOffset: it.State.ViewOffset,
		Duration: it.Duration, Rating: it.State.Rating, RatedAt: it.State.LastRatedAt,
	}
}

// checkGone reads again the items whose stored state still has a rating or
// a progress: a rating or a progress that is gone on the server is cleared
// (an item the server no longer lists for the account too).
func (s *Service) checkGone(ctx context.Context, cl *plex.Client, t store.MediaPollTarget) error {
	keys, err := s.Store.MediaStateKeysToCheck(ctx, t.ServerID, t.MediaServerAccountID)
	if err != nil {
		return storeError{err}
	}
	if len(keys) == 0 {
		return nil
	}
	items, err := cl.ItemsByKey(ctx, keys)
	if err != nil {
		return err
	}
	if _, err := s.saveStates(ctx, cl, t, items); err != nil {
		return err
	}
	found := map[string]bool{}
	for _, it := range items {
		found[it.Key] = true
	}
	var gone []string
	for _, k := range keys {
		if !found[k] {
			gone = append(gone, k)
		}
	}
	if err := s.Store.ClearMediaStates(ctx, t, gone, s.now()); err != nil {
		return storeError{err}
	}
	return nil
}

// checkUnwatched reads again, for the daily check, the movies and episodes
// whose stored state counts a play or a last view but that the server no
// longer listed as viewed (viewed: the keys it listed): marked unwatched in
// Plex, which leaves no time the poll could ask by. Their state follows the
// server's (information only: never a suggestion, never a play removed).
func (s *Service) checkUnwatched(ctx context.Context, cl *plex.Client, t store.MediaPollTarget, viewed map[string]bool) error {
	keys, err := s.Store.MediaWatchedKeys(ctx, t.ServerID, t.MediaServerAccountID)
	if err != nil {
		return storeError{err}
	}
	var stale []string
	for _, k := range keys {
		if !viewed[k] {
			stale = append(stale, k)
		}
	}
	if len(stale) == 0 {
		return nil
	}
	items, err := cl.ItemsByKey(ctx, stale) // in requests of many keys each
	if err != nil {
		return err
	}
	_, err = s.saveStates(ctx, cl, t, items)
	return err
}
