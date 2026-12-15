package catalog

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"slices"
	"time"

	"framepage/internal/store"
)

// Suggestions from the media servers (docs/media-servers.md, "Sync rules").
// Plex never changes a user's library by itself: what it would change — add a
// title, its status, the episodes to tick, the rating — becomes a
// suggestion the user accepts or declines. The poll marks what is new
// (store.PlexTitleFacts); SuggestPending turns it into suggestions by the
// rules below, importing the titles the catalog lacks; ApplySuggestions
// applies the user's answers. Pages read only the local database.

// bellTitles is how many titles with suggestions the bell names.
const bellTitles = 5

// SuggestionView is an open suggestion for a title's page: for a series,
// the episodes it ticks by season and number.
type SuggestionView struct {
	store.Suggestion
	EpisodeNumbers []EpisodeNumber
}

// EpisodeNumber is an episode by its season and number.
type EpisodeNumber struct {
	Season, Number int
}

// halves turns a media server's rating (0 to 10, halves kept) into the
// library's half points (1 to 20).
func halves(v float64) int {
	return min(max(int(math.Round(v*2)), 1), 20)
}

// proposeMovie is the library suggestion for a movie: started in Plex →
// Watching, finished → Watched; nil when there is nothing to suggest (the
// user has that already, or it would go backwards, or the user removed the
// movie after the newest play).
func proposeMovie(f store.PlexTitleFacts, entry *store.LibraryEntry, removedAt time.Time) *store.Suggestion {
	var want string
	switch {
	case f.Watched:
		want = store.StatusCompleted
	case f.Started:
		want = store.StatusWatching
	default:
		return nil
	}
	if entry == nil {
		if !removedAt.IsZero() && !f.EventAt.After(removedAt) {
			return nil
		}
		return &store.Suggestion{Status: want}
	}
	if entry.Status == want || entry.Status == store.StatusCompleted {
		return nil // the same, or backwards
	}
	return &store.Suggestion{Status: want}
}

// proposeSeries is the library suggestion for a series: the episodes watched
// in Plex that the user hasn't ticked, with the status the series' rules
// give when they are ticked (tv-series.md: ticking moves Plan to watch,
// Paused and Dropped to Watching; an ended series with every aired regular
// episode ticked becomes Watched); an episode started and not finished
// moves the series to Watching with nothing ticked. eps are the series'
// episodes in the catalog, ticked the user's ticks, ended whether the
// series gets no new episodes. Nothing is ever unticked. waiting says that
// an episode watched in Plex can't be ticked yet (the catalog lacks it or
// doesn't know it as aired): what Plex said is kept for a later try.
func proposeSeries(f store.PlexTitleFacts, entry *store.LibraryEntry, removedAt time.Time, eps []store.EpisodeRef, ticked map[int64]time.Time, ended bool, now time.Time) (sg *store.Suggestion, waiting bool) {
	if entry == nil && !removedAt.IsZero() && !f.EventAt.After(removedAt) {
		return nil, false
	}
	byTMDB := map[int64]int64{}
	byNumber := map[EpisodeNumber]int64{}
	airedIDs := map[int64]bool{}
	for _, e := range eps {
		airedIDs[e.ID] = aired(e, now)
		if e.TMDBID != 0 {
			byTMDB[e.TMDBID] = e.ID
		}
		byNumber[EpisodeNumber{e.SeasonNumber, e.Number}] = e.ID
	}
	find := func(p store.PlexEpisode) int64 {
		if id, ok := byTMDB[p.TMDBID]; ok && p.TMDBID != 0 {
			return id
		}
		return byNumber[EpisodeNumber{p.Season, p.Number}]
	}
	tick := map[int64]bool{}
	started := false
	for _, p := range f.Episodes {
		id := find(p)
		_, done := ticked[id]
		if p.Watched && !done && (id == 0 || !airedIDs[id]) {
			waiting = true
		}
		// An episode the catalog doesn't know as aired can't be ticked (as by
		// hand); watched in Plex, it still moves the series to Watching.
		switch {
		case p.Watched && id != 0 && !done && airedIDs[id]:
			tick[id] = true
		case (p.Started || (p.Watched && id != 0)) && !done:
			started = true
		}
	}
	if len(tick) == 0 && !started {
		return nil, waiting
	}
	cur := ""
	if entry != nil {
		cur = entry.Status
	}
	next := cur
	switch cur {
	case "", store.StatusPlanning, store.StatusPaused, store.StatusDropped:
		next = store.StatusWatching
	}
	var ids []int64
	for _, e := range eps { // in season and number order
		if tick[e.ID] {
			ids = append(ids, e.ID)
		}
	}
	if len(ids) > 0 && ended && next != store.StatusCompleted {
		all, some := true, false
		for _, e := range eps {
			if e.SeasonNumber == 0 {
				continue
			}
			if !aired(e, now) {
				all = false
				break
			}
			some = true
			if _, ok := ticked[e.ID]; !ok && !tick[e.ID] {
				all = false
				break
			}
		}
		if all && some {
			next = store.StatusCompleted
		}
	}
	if len(ids) == 0 && next == cur {
		return nil, waiting // only started, and already Watching or finished
	}
	return &store.Suggestion{Status: next, Episodes: ids}, waiting
}

// SuggestPending makes the suggestions of the titles the user's media
// servers have something new for, from the catalog only: it is called by
// the poll, which must not wait for TMDB. A title the catalog lacks is left
// to the import job (SuggestImportLoop), which imports it and then makes
// its suggestions.
func (s *Service) SuggestPending(ctx context.Context, log *slog.Logger, accountID int64) {
	if s.firstReading(ctx, log, accountID) {
		return // the first read makes them all at its end (SuggestFirst)
	}
	if missing, _ := s.suggestTitles(ctx, log, accountID, false, nil); missing {
		s.suggestMu.Lock()
		if s.suggestAccounts == nil {
			s.suggestAccounts = map[int64]bool{}
		}
		s.suggestAccounts[accountID] = true
		s.suggestMu.Unlock()
		select {
		case s.suggestNudgeChan() <- struct{}{}:
		default: // a nudge is waiting already
		}
	}
}

func (s *Service) suggestNudgeChan() chan struct{} {
	s.suggestOnce.Do(func() { s.suggestNudge = make(chan struct{}, 1) })
	return s.suggestNudge
}

// SuggestImportLoop is the import job of the suggestions: it imports the
// titles the users' media servers have something new for and the catalog
// lacks, then makes their suggestions. It runs until ctx is done.
func (s *Service) SuggestImportLoop(ctx context.Context, log *slog.Logger) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.suggestNudgeChan():
			s.ImportForSuggestions(ctx, log)
		}
	}
}

// ImportForSuggestions is one round of the import job (SuggestImportLoop),
// for the users SuggestPending left titles to.
func (s *Service) ImportForSuggestions(ctx context.Context, log *slog.Logger) {
	s.suggestMu.Lock()
	accounts := s.suggestAccounts
	s.suggestAccounts = nil
	s.suggestMu.Unlock()
	for accountID := range accounts {
		if ctx.Err() != nil {
			return
		}
		if s.firstReading(ctx, log, accountID) {
			continue
		}
		s.suggestTitles(ctx, log, accountID, true, nil)
	}
}

// firstReading tells whether one of the user's accounts is being read for
// the first time: until it is done, no suggestion is made for the user, so
// the sync screen opens complete (docs/media-servers.md, "the first
// connection"). When it can't be told, suggestions are made.
func (s *Service) firstReading(ctx context.Context, log *slog.Logger, accountID int64) bool {
	reading, err := s.Store.MediaFirstReading(ctx, accountID)
	if err != nil && ctx.Err() == nil {
		log.Error("suggestions: the first read", "account_id", accountID, "err", err)
	}
	return reading
}

// SuggestFirst is the end of an account's first read: it imports the titles
// the user's media servers have something new for and makes all their
// suggestions at once, telling progress how many titles are done of how
// many. The media sync calls it before it ends the first read, and only
// when it answers true: a title that failed for a while (TMDB down, the
// database) keeps the first read open until the next sync, so the first
// connection's suggestions come all together. Without a TMDB key the titles
// the catalog lacks wait for it, as in every later sync.
func (s *Service) SuggestFirst(ctx context.Context, log *slog.Logger, accountID int64, progress func(done, total int)) bool {
	_, complete := s.suggestTitles(ctx, log, accountID, true, progress)
	return complete && ctx.Err() == nil
}

// suggestTitles makes the suggestions of the user's titles with something
// new from the media servers. With imports, a title the catalog lacks is
// imported first; a title that can't be imported now is tried again next
// time, and after an import that fails for every title (no TMDB key, TMDB
// down) the round imports nothing more. Without, such titles are skipped
// and the answer says whether there were any. progress, when not nil, is
// told how many titles are done of how many. complete says that no title
// failed for a reason that may pass (a missing TMDB key doesn't).
func (s *Service) suggestTitles(ctx context.Context, log *slog.Logger, accountID int64, imports bool, progress func(done, total int)) (missing, complete bool) {
	keys, err := s.Store.PendingSuggestTitles(ctx, accountID)
	if err != nil {
		if ctx.Err() == nil {
			log.Error("suggestions: the titles", "account_id", accountID, "err", err)
		}
		return false, false
	}
	complete = true
	importing := imports
	noKey := false // the imports stopped for the missing key, not for trouble
	for i, k := range keys {
		if ctx.Err() != nil {
			return missing, false
		}
		if progress != nil {
			progress(i, len(keys))
		}
		t, err := s.Store.TitleByTMDB(ctx, k.Type, k.TMDBID)
		if errors.Is(err, store.ErrNotFound) {
			if !importing {
				missing = true
				complete = complete && noKey
				continue
			}
			if k.Type == store.TitleTypeSeries {
				t, err = s.fetchAndSaveSeries(ctx, k.TMDBID)
			} else {
				t, err = s.fetchAndSave(ctx, k.TMDBID)
			}
			if err != nil {
				importing = titleOnly(err) // another title may import; the key or TMDB in trouble: not now
			}
			if errors.Is(err, ErrNoKey) {
				noKey = true
				continue
			}
		}
		if err != nil {
			// TMDB lacking the title is no reason to wait: it would every time.
			complete = complete && titleOnly(err)
			if ctx.Err() == nil {
				log.Warn("suggestions: a title can't be read or imported; tried again next time", "type", k.Type, "tmdb_id", k.TMDBID, "err", err)
			}
			continue
		}
		if err := s.suggest(ctx, accountID, t); err != nil {
			complete = false
			if ctx.Err() == nil {
				log.Error("suggestions", "account_id", accountID, "title_id", t.ID, "err", err)
			}
		}
	}
	if progress != nil {
		progress(len(keys), len(keys))
	}
	return missing, complete
}

// resuggest brings the user's suggestions for a title in line with a change
// of their library: one that is done or would go backwards now goes away, one
// that changed gets a new version, a rating that waited for a status that
// allows it comes. Nothing is opened without something new from Plex. A
// failure is logged: the library's change is saved already. It runs to the end
// even when the request that made the change is gone.
func (s *Service) resuggest(ctx context.Context, accountID, titleID int64) {
	ctx = context.WithoutCancel(ctx)
	t, err := s.Store.TitleByID(ctx, titleID)
	if err == nil {
		err = s.suggest(ctx, accountID, t)
	}
	if err != nil && ctx.Err() == nil {
		slog.Warn("suggestions not updated after a change of the library", "title_id", titleID, "err", err)
	}
}

// suggest applies the rules to one title in the catalog (docs/media-servers.md,
// "Sync rules"): at most one library and one rating suggestion, opened only for
// something new from Plex that is newer than the last decided one.
func (s *Service) suggest(ctx context.Context, accountID int64, t store.Title) error {
	typ := typeOf(t)
	if typ != store.TitleTypeMovie && typ != store.TitleTypeSeries {
		return nil // media servers have movies and series only
	}
	f, err := s.Store.PlexTitleFacts(ctx, accountID, typ, t.TMDBID)
	if err != nil {
		return err
	}
	open, err := s.Store.OpenSuggestions(ctx, accountID, t.ID)
	if err != nil {
		return err
	}
	if len(open) == 0 && !f.LibraryPending && f.RatingPending.IsZero() {
		return nil
	}
	var entry *store.LibraryEntry
	switch e, err := s.Store.LibraryEntryFor(ctx, accountID, t.ID); {
	case err == nil:
		entry = &e
	case !errors.Is(err, store.ErrNotFound):
		return err
	}
	removedAt, err := s.Store.LibraryRemovedAt(ctx, accountID, t.ID)
	if err != nil {
		return err
	}
	now := s.Now()

	// The library.
	var library *store.Suggestion
	waiting := false
	if typ == store.TitleTypeSeries {
		refs, err := s.Store.EpisodeRefsOf(ctx, []int64{t.ID})
		if err != nil {
			return err
		}
		ticked, err := s.Store.WatchedOf(ctx, accountID, []int64{t.ID})
		if err != nil {
			return err
		}
		info, err := s.Store.SeriesInfoOf(ctx, t.ID)
		if err != nil {
			return err
		}
		library, waiting = proposeSeries(f, entry, removedAt, refs[t.ID], ticked[t.ID], slices.Contains(endedStatuses, info.Status), now)
	} else {
		library = proposeMovie(f, entry, removedAt)
	}
	eventAt := f.EventAt
	if eventAt.IsZero() {
		eventAt = now
	}
	if _, err := s.Store.SaveSuggestion(ctx, store.SuggestionWrite{
		AccountID: accountID, TitleID: t.ID, Kind: store.SuggestLibrary, Proposal: library,
		EventAt: eventAt, ServerID: f.ServerID, Create: f.LibraryPending,
		Allow: func(last *store.Suggestion) bool { return last == nil || eventAt.After(last.EventAt) },
	}, now); err != nil {
		return err
	}

	// The rating follows the one shown (the newest over all servers).
	var target *int
	ratingAt := f.RatingPending
	if f.Rating != nil {
		v := halves(f.Rating.Value)
		target = &v
		if f.Rating.RatedAt.After(ratingAt) {
			ratingAt = f.Rating.RatedAt
		}
	}
	if ratingAt.IsZero() {
		ratingAt = now
	}
	var mine *int
	if entry != nil {
		mine = entry.Rating
	}
	same := (target == nil) == (mine == nil) && (target == nil || *target == *mine)
	// A rating needs a status that allows one: the user's, or the one the
	// open library suggestion brings. Until then it waits; it waits on while
	// only the library suggestion allows it (declined, that one goes).
	own := entry != nil && store.RatingAllowed(entry.Status)
	allowed := own
	if !allowed {
		now, err := s.Store.OpenSuggestions(ctx, accountID, t.ID)
		if err != nil {
			return err
		}
		for _, sg := range now {
			if sg.Kind == store.SuggestLibrary && store.RatingAllowed(sg.Status) {
				allowed = true
			}
		}
	}
	var rating *store.Suggestion
	if !same && allowed {
		rating = &store.Suggestion{Rating: target}
	}
	if _, err := s.Store.SaveSuggestion(ctx, store.SuggestionWrite{
		AccountID: accountID, TitleID: t.ID, Kind: store.SuggestRating, Proposal: rating,
		EventAt: ratingAt, ServerID: f.RatingServerID, Create: !f.RatingPending.IsZero(),
		Allow: func(last *store.Suggestion) bool {
			if last == nil {
				return true
			}
			// The same rating was decided already: a removal on another
			// server that leaves it shown is nothing new.
			if f.Rating != nil && last.Rating != nil && *last.Rating == *target && !f.Rating.RatedAt.After(last.EventAt) {
				return false
			}
			return ratingAt.After(last.EventAt)
		},
	}, now); err != nil {
		return err
	}
	// What was new is done, except episodes the catalog can't tick yet (a
	// season it hasn't got) and a rating that waits for a status.
	return s.Store.ClearSuggestEvents(ctx, f, !waiting, same || own)
}

// TitleSuggestions are the user's open suggestions for a title in the
// catalog, with a series' episodes by season and number.
func (s *Service) TitleSuggestions(ctx context.Context, accountID, titleID int64) ([]SuggestionView, error) {
	open, err := s.Store.OpenSuggestions(ctx, accountID, titleID)
	if err != nil {
		return nil, err
	}
	out := make([]SuggestionView, 0, len(open))
	for _, sg := range open {
		v := SuggestionView{Suggestion: sg}
		if len(sg.Episodes) > 0 {
			eps, err := s.Store.EpisodesByID(ctx, sg.Episodes)
			if err != nil {
				return nil, err
			}
			for _, e := range eps {
				v.EpisodeNumbers = append(v.EpisodeNumbers, EpisodeNumber{e.SeasonNumber, e.Number})
			}
			slices.SortFunc(v.EpisodeNumbers, func(a, b EpisodeNumber) int {
				if a.Season != b.Season {
					return a.Season - b.Season
				}
				return a.Number - b.Number
			})
		}
		out = append(out, v)
	}
	return out, nil
}

// ApplySuggestions applies the user's answers (store.ApplySuggestions), then
// brings the other suggestions of the titles in line with the library.
func (s *Service) ApplySuggestions(ctx context.Context, accountID int64, a store.SuggestionAnswers) (store.ApplyResult, error) {
	res, err := s.Store.ApplySuggestions(ctx, accountID, a, s.Now())
	if err != nil {
		return res, err
	}
	for _, id := range res.Titles {
		s.resuggest(ctx, accountID, id)
	}
	return res, nil
}

// Bell is what waits for the user: the titles with suggestions (the newest
// few named) of the user's library types, and the notifications.
func (s *Service) Bell(ctx context.Context, accountID int64, types []string) (store.Bell, error) {
	b, err := s.Store.BellOf(ctx, accountID, types, bellTitles)
	if err != nil {
		return b, err
	}
	if err := s.Store.ApplyPosterChoices(ctx, accountID, b.Titles); err != nil {
		return b, err
	}
	return b, nil
}

// SuggestionsPage is one page of the sync screen (store.SuggestionsPage),
// with the user's own poster choices.
func (s *Service) SuggestionsPage(ctx context.Context, accountID int64, f store.SuggestionFilter) (store.SuggestionPage, error) {
	p, err := s.Store.SuggestionsPage(ctx, accountID, f)
	if err != nil || len(p.Rows) == 0 {
		return p, err
	}
	// Each title once (a title may have a row for its status and one for its rating).
	at := map[int64]int{}
	var titles []store.Title
	for _, r := range p.Rows {
		if _, ok := at[r.TitleID]; !ok {
			at[r.TitleID] = len(titles)
			titles = append(titles, r.Title)
		}
	}
	if err := s.Store.ApplyPosterChoices(ctx, accountID, titles); err != nil {
		return p, err
	}
	for i := range p.Rows {
		p.Rows[i].Title = titles[at[p.Rows[i].TitleID]]
	}
	return p, nil
}
