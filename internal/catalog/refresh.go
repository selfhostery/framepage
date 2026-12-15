package catalog

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"framepage/internal/anilist"
	"framepage/internal/openlibrary"
	"framepage/internal/store"
	"framepage/internal/tmdb"
)

// The catalog refresh (docs/catalog-refresh.md): every title is fetched from
// its source again (movies and series from TMDB, books from Open Library,
// manga from AniList),
// like at its import, when its time comes. The time is set from the title's
// own data whenever it is saved (RefreshInterval, BookRefreshInterval,
// MangaRefreshInterval).

// How often a title is refreshed.
const (
	RefreshDaily   = 24 * time.Hour
	RefreshWeekly  = 7 * 24 * time.Hour
	RefreshMonthly = 30 * 24 * time.Hour
)

// recentMovie is how close to its release a movie is refreshed daily;
// airingWindow is how close to its last or next episode a series is.
const (
	recentMovie  = 90 * 24 * time.Hour
	recentYear   = 365 * 24 * time.Hour
	airingWindow = 30 * 24 * time.Hour
)

// RefreshInterval is how long a title keeps its data before the next refresh:
// a movie by its release date (series nil), a series by its status and its
// last and next episodes. Dates are YYYY-MM-DD; a missing or broken one counts
// as unknown.
func RefreshInterval(typ, releaseDate string, series *store.SeriesInfo, now time.Time) time.Duration {
	if typ == store.TitleTypeSeries && series != nil {
		switch series.Status {
		case "Ended", "Canceled":
			return RefreshMonthly
		}
		if last, ok := parseDate(series.LastAirDate); ok && now.Sub(last) <= airingWindow {
			return RefreshDaily
		}
		// A next date already past means an episode has just aired.
		if next, ok := parseDate(series.NextAirDate); ok && next.Sub(now) <= airingWindow {
			return RefreshDaily
		}
		return RefreshWeekly
	}
	released, ok := parseDate(releaseDate)
	if !ok {
		return RefreshWeekly
	}
	switch age := now.Sub(released); {
	case age >= -recentMovie && age <= recentMovie:
		return RefreshDaily
	case age < 0, age <= recentYear:
		return RefreshWeekly
	default:
		return RefreshMonthly
	}
}

func parseDate(s string) (time.Time, bool) {
	d, err := time.Parse(time.DateOnly, s)
	return d, err == nil
}

// RefreshRound is what one round of the refresh did. Only rounds that
// refreshed something, failed or were stopped are kept (see RefreshStatus).
type RefreshRound struct {
	StartedAt  time.Time
	FinishedAt *time.Time // nil while the round runs
	Refreshed  int
	Failed     int
	// StoppedBy is why the round stopped before the queue was empty:
	// RefreshStopKeyRejected, RefreshStopRateLimited, RefreshStopUnavailable,
	// RefreshStopOpenLibraryRateLimited, RefreshStopOpenLibraryUnavailable or
	// RefreshStopInternal; "" when it went through. Trouble of one source
	// stops its titles only: the round goes on with the other's, and says the
	// last trouble it met.
	StoppedBy string
}

// Why a round stopped: the codes the API answers with for the same trouble.
const (
	RefreshStopKeyRejected            = "tmdb_key_rejected"
	RefreshStopRateLimited            = "tmdb_rate_limited"
	RefreshStopUnavailable            = "tmdb_unavailable"
	RefreshStopOpenLibraryRateLimited = "openlibrary_rate_limited"
	RefreshStopOpenLibraryUnavailable = "openlibrary_unavailable"
	RefreshStopAniListRateLimited     = "anilist_rate_limited"
	RefreshStopAniListUnavailable     = "anilist_unavailable"
	RefreshStopInternal               = "internal"
)

// refreshTypes are the title types each source of the refresh brings.
var refreshTypes = map[string][]string{
	sourceTMDB:        {store.TitleTypeMovie, store.TitleTypeSeries},
	sourceOpenLibrary: {store.TitleTypeBook},
	sourceAniList:     {store.TitleTypeManga},
}

const (
	sourceTMDB        = "tmdb"
	sourceOpenLibrary = "openlibrary"
	sourceAniList     = "anilist"
)

// sourceOf is where a title type's data comes from.
func sourceOf(typ string) string {
	switch typ {
	case store.TitleTypeBook:
		return sourceOpenLibrary
	case store.TitleTypeManga:
		return sourceAniList
	}
	return sourceTMDB
}

// RefreshStatus is what the administrator sees of the refresh.
type RefreshStatus struct {
	store.RefreshCounts
	KeySet    bool          // without a TMDB key no movie or series is refreshed (books are)
	Running   bool          // a round is running
	LastRound *RefreshRound // the last round that did something, nil before one
}

// refreshState is the job's state in memory (the queue itself is the
// database's refresh_due_at).
type refreshState struct {
	running bool
	current *RefreshRound // the round running now
	last    *RefreshRound
	first   []int64 // titles opened while overdue: refreshed before the others
	nudge   chan struct{}
}

// RefreshStatus counts what is due and tells how the job is doing.
func (s *Service) RefreshStatus(ctx context.Context) (RefreshStatus, error) {
	counts, err := s.Store.RefreshCountsAt(ctx, s.Now())
	if err != nil {
		return RefreshStatus{}, err
	}
	keySet, err := s.HasKey(ctx)
	if err != nil {
		return RefreshStatus{}, err
	}
	st := RefreshStatus{RefreshCounts: counts, KeySet: keySet}
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	st.Running = s.refresh.running
	// A running round shows once it did something; until then the last one.
	shown := s.refresh.last
	if c := s.refresh.current; c != nil && (c.Refreshed > 0 || c.Failed > 0) {
		shown = c
	}
	if shown != nil {
		round := *shown
		st.LastRound = &round
	}
	return st, nil
}

// RunRefresh asks the refresh job for a round now. It never blocks and never
// queues more than one round; a round already running goes on.
func (s *Service) RunRefresh() {
	select {
	case s.refreshNudged() <- struct{}{}:
	default:
	}
}

func (s *Service) refreshNudged() chan struct{} {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	if s.refresh.nudge == nil {
		s.refresh.nudge = make(chan struct{}, 1)
	}
	return s.refresh.nudge
}

// refreshSoon puts a title opened while its refresh is overdue first in the
// queue and wakes the job. The page that opened it does not wait.
func (s *Service) refreshSoon(t store.Title) {
	if t.RefreshDueAt.After(s.Now()) {
		return
	}
	s.refreshMu.Lock()
	for _, id := range s.refresh.first {
		if id == t.ID { // already first in line (a stopped round left it): wake the job all the same
			s.refreshMu.Unlock()
			s.RunRefresh()
			return
		}
	}
	s.refresh.first = append(s.refresh.first, t.ID)
	s.refreshMu.Unlock()
	s.RunRefresh()
}

// RefreshLoop runs RefreshRound at start, then every interval and whenever
// RunRefresh is called, until ctx ends.
func (s *Service) RefreshLoop(ctx context.Context, log *slog.Logger, interval, pause time.Duration) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		s.RefreshRound(ctx, pause, log)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-s.refreshNudged():
		}
	}
}

// RefreshRound refreshes every title that is due, one at a time with pause
// between them: first the ones opened while overdue, then the earliest due.
// A problem of one title is recorded on it, which also sets its next try;
// trouble of a source (TMDB's key, a rate limit, a source down) stops that
// source's titles for the round, and the next round goes on where it
// stopped; the database in trouble stops the round. Without a TMDB key only
// books are refreshed; without Open Library, only movies and series.
func (s *Service) RefreshRound(ctx context.Context, pause time.Duration, log *slog.Logger) {
	// The refresh asks Open Library in the turns people's requests leave.
	ctx = anilist.Background(openlibrary.Background(ctx))
	sources := map[string]bool{sourceOpenLibrary: s.OpenLibrary != nil, sourceAniList: s.AniList != nil}
	ok, err := s.HasKey(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Error("catalog refresh", "err", err)
		}
		return
	}
	sources[sourceTMDB] = ok
	if !sources[sourceTMDB] && !sources[sourceOpenLibrary] && !sources[sourceAniList] {
		return
	}
	types := func() []string {
		var out []string
		for _, src := range []string{sourceTMDB, sourceOpenLibrary, sourceAniList} {
			if sources[src] {
				out = append(out, refreshTypes[src]...)
			}
		}
		return out
	}
	s.refreshMu.Lock()
	if s.refresh.running {
		s.refreshMu.Unlock()
		return
	}
	s.refresh.running = true
	round := &RefreshRound{StartedAt: s.Now()}
	s.refresh.current = round
	s.refreshMu.Unlock()

	// The round's counts change under refreshMu, so RefreshStatus can show
	// them while it runs.
	count := func(f func()) {
		s.refreshMu.Lock()
		defer s.refreshMu.Unlock()
		f()
	}
	defer func() {
		s.refreshMu.Lock()
		defer s.refreshMu.Unlock()
		s.refresh.running, s.refresh.current = false, nil
		if round.Refreshed > 0 || round.Failed > 0 || round.StoppedBy != "" {
			end := s.Now()
			round.FinishedAt = &end
			s.refresh.last = round
			log.Info("catalog refresh", "refreshed", round.Refreshed, "failed", round.Failed, "stoppedBy", round.StoppedBy)
		}
	}()
	stop := func(ref store.TitleRef, err error) {
		count(func() { round.StoppedBy = stopCode(err) })
		log.Warn("catalog refresh stopped", "titleId", ref.ID, "err", err)
	}
	for first := true; ; first = false {
		// The pause comes before the choice, so a title opened meanwhile is
		// the very next one.
		if !first {
			select {
			case <-ctx.Done():
				return
			case <-time.After(pause):
			}
		}
		allowed := types()
		if len(allowed) == 0 {
			return
		}
		ref, ok, err := s.nextToRefresh(ctx, allowed)
		if err != nil {
			if ctx.Err() == nil {
				stop(ref, err)
			}
			return
		}
		if !ok {
			return
		}
		err = s.refreshTitle(ctx, ref)
		switch {
		case err == nil:
			count(func() { round.Refreshed++ })
		case ctx.Err() != nil:
			return
		case titleOnly(err):
			// Recorded on the title by refreshTitle.
			count(func() { round.Failed++ })
			log.Warn("catalog refresh: title skipped", "titleId", ref.ID, "err", err)
		case sourceTrouble(err):
			// Trouble of the whole source: the title didn't fail on its own,
			// so it is not counted, and it keeps its place (first in line, if
			// it was); the other source's titles go on.
			stop(ref, err)
			sources[sourceOf(ref.Type)] = false
			continue
		default:
			stop(ref, err)
			return
		}
		s.doneFirst(ref.ID)
	}
}

// doneFirst takes a title out of the titles moved first once it was
// refreshed (or failed on its own).
func (s *Service) doneFirst(id int64) {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	if i := slices.Index(s.refresh.first, id); i >= 0 {
		s.refresh.first = slices.Delete(slices.Clone(s.refresh.first), i, i+1)
	}
}

// nextToRefresh is the next title of the round: the first one opened while
// overdue that still is and whose source is not stopped for the round, else
// the one due earliest. A title moved first stays in that list until the
// round is done with it (doneFirst), so a round stopped by a source's trouble
// starts the next one with it; titles of a stopped source are passed over,
// not dropped.
func (s *Service) nextToRefresh(ctx context.Context, types []string) (store.TitleRef, bool, error) {
	now := s.Now()
	s.refreshMu.Lock()
	first := slices.Clone(s.refresh.first)
	s.refreshMu.Unlock()
	for _, id := range first {
		t, err := s.Store.TitleByID(ctx, id)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return store.TitleRef{}, false, err
		}
		if err != nil || t.RefreshDueAt.After(now) {
			s.doneFirst(id) // gone from the catalog, or refreshed meanwhile
			continue
		}
		if slices.Contains(types, t.Type) {
			return refOf(t), true, nil
		}
		// Its source is stopped for this round: it stays in line for the next.
	}
	return s.Store.NextDueTitle(ctx, now, types)
}

func refOf(t store.Title) store.TitleRef {
	return store.TitleRef{ID: t.ID, TMDBID: t.TMDBID, OpenLibraryID: t.OpenLibraryID, AniListID: t.AniListID, Type: t.Type}
}

// refreshTitle fetches a title again in every language and saves it, through
// the same import as on first open (and shared with one running for it). A
// problem of that title is recorded on it within the same shared call, so a
// refresh that works right after can't be overwritten by an older failure.
// An incompleteError (the title was saved, a part of it wasn't fetched) is
// returned as it is: the title stays due, and the round stops on it.
func (s *Service) refreshTitle(ctx context.Context, ref store.TitleRef) error {
	key, importIt, id := strconv.Itoa(ref.TMDBID), s.importMovie, ref.TMDBID
	switch ref.Type {
	case store.TitleTypeSeries:
		key, importIt = "tv/"+key, s.importSeries
	case store.TitleTypeBook:
		key, importIt, id = "ol/"+strconv.Itoa(ref.OpenLibraryID), s.refreshBook, ref.OpenLibraryID
	case store.TitleTypeManga:
		key, importIt, id = "al/"+strconv.Itoa(ref.AniListID), s.importManga, ref.AniListID
	}
	_, err, _ := s.imports.Do(key, func() (any, error) {
		t, err := importIt(ctx, id)
		if titleOnly(err) {
			if rerr := s.recordRefreshFailure(ctx, ref.ID, err); rerr != nil {
				return t, rerr
			}
		}
		return t, err
	})
	return err
}

// incompleteError: the title was saved, but a part of it that takes a
// request of its own (videos in its original language, its franchise) could
// not be fetched. The title stays due, so the refresh asks again. The first
// import of a title takes it as done (firstImportError).
type incompleteError struct{ err error }

func (e incompleteError) Error() string { return "saved without all its parts: " + e.err.Error() }
func (e incompleteError) Unwrap() error { return e.err }

// incomplete reports whether a failed extra request leaves the title
// incomplete: TMDB trouble, not a problem of that one part (TMDB not having
// the collection), which would only fail again.
func incomplete(err error) bool { return err != nil && !titleOnly(err) }

// firstImportError is err without an incompleteError: a first import that
// saved the title succeeded, and the refresh brings the rest.
func firstImportError(err error) error {
	var inc incompleteError
	if errors.As(err, &inc) {
		return nil
	}
	return err
}

// titleOnly reports whether an import failed because of that one title (TMDB
// doesn't have it, or answered about another one). Anything else — the key,
// the rate limit, TMDB or the database in trouble — may hit every title.
func titleOnly(err error) bool {
	return refreshErrorCode(err) != ""
}

// refreshErrorCode is the store's code for a problem of one title, "" for
// any other error.
func refreshErrorCode(err error) string {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, tmdb.ErrNotFound), errors.Is(err, openlibrary.ErrNotFound), errors.Is(err, anilist.ErrNotFound):
		return store.RefreshNotFound
	case errors.Is(err, errWrongAnswer):
		return store.RefreshWrongAnswer
	}
	return ""
}

// stopCode is why a round stopped, as RefreshRound.StoppedBy says it.
func stopCode(err error) string {
	switch {
	case errors.Is(err, tmdb.ErrRejected), errors.Is(err, ErrNoKey):
		return RefreshStopKeyRejected
	case errors.Is(err, tmdb.ErrRateLimited):
		return RefreshStopRateLimited
	case errors.Is(err, tmdb.ErrUnavailable):
		return RefreshStopUnavailable
	case errors.Is(err, openlibrary.ErrRateLimited):
		return RefreshStopOpenLibraryRateLimited
	case errors.Is(err, openlibrary.ErrUnavailable):
		return RefreshStopOpenLibraryUnavailable
	case errors.Is(err, anilist.ErrRateLimited):
		return RefreshStopAniListRateLimited
	case errors.Is(err, anilist.ErrUnavailable):
		return RefreshStopAniListUnavailable
	}
	return RefreshStopInternal
}

// sourceTrouble reports whether err is trouble of a whole source (its key,
// its rate limit, it being down), which stops that source's titles only.
func sourceTrouble(err error) bool { return stopCode(err) != RefreshStopInternal }

// recordRefreshFailure keeps a title's problem and sets its next try at its
// usual interval, by the data it has.
func (s *Service) recordRefreshFailure(ctx context.Context, titleID int64, cause error) error {
	t, err := s.Store.TitleByID(ctx, titleID)
	if err != nil {
		return err
	}
	var info *store.SeriesInfo
	if t.Type == store.TitleTypeSeries {
		in, err := s.Store.SeriesInfoOf(ctx, t.ID)
		if err != nil {
			return err
		}
		info = &in
	}
	now := s.Now()
	interval := RefreshInterval(t.Type, t.ReleaseDate, info, now)
	if t.Type == store.TitleTypeBook {
		interval = BookRefreshInterval(t.Year, now)
	}
	if t.Type == store.TitleTypeManga {
		m, err := s.Store.MangaInfoOf(ctx, t.ID)
		if err != nil {
			return err
		}
		interval = MangaRefreshInterval(m.Publication)
	}
	return s.Store.RecordRefreshFailure(ctx, t.ID, refreshErrorCode(cause), now, now.Add(interval))
}

// RefreshNow refreshes one title at once, for the administrator: it waits for
// its source (TMDB, or Open Library for a book) and answers with the title as
// the catalog now lists it. A problem of that title is recorded on it like in
// a round (the answer carries it); other trouble is returned (ErrNoKey,
// tmdb.ErrRateLimited, openlibrary.ErrUnavailable, …). ErrNotFound: the
// catalog has no such title.
func (s *Service) RefreshNow(ctx context.Context, publicID string) (CatalogTitle, error) {
	t, err := s.Store.TitleByPublicID(ctx, publicID)
	if errors.Is(err, store.ErrNotFound) {
		return CatalogTitle{}, ErrNotFound
	}
	if err != nil {
		return CatalogTitle{}, err
	}
	switch t.Type {
	case store.TitleTypeBook:
		if s.OpenLibrary == nil {
			return CatalogTitle{}, openlibrary.ErrUnavailable
		}
	case store.TitleTypeManga:
		if s.AniList == nil {
			return CatalogTitle{}, anilist.ErrUnavailable
		}
	default:
		if _, err := s.key(ctx); err != nil {
			return CatalogTitle{}, err
		}
	}
	// Detached: the refresh and its record must not stop when the
	// administrator's request goes away.
	err = s.refreshTitle(context.WithoutCancel(ctx), refOf(t))
	if err != nil && !titleOnly(err) {
		return CatalogTitle{}, err
	}
	return s.catalogTitle(ctx, t.ID)
}

// catalogTitle is one title as CatalogPage lists it.
func (s *Service) catalogTitle(ctx context.Context, id int64) (CatalogTitle, error) {
	t, err := s.Store.TitleByID(ctx, id)
	if err != nil {
		return CatalogTitle{}, err
	}
	out := CatalogTitle{Title: t}
	if t.Type == store.TitleTypeSeries {
		info, err := s.Store.SeriesInfoOf(ctx, id)
		if err != nil {
			return CatalogTitle{}, err
		}
		out.Info = &info
	}
	return out, nil
}
