package catalog

import (
	"context"
	"errors"
	"slices"
	"time"

	"framepage/internal/store"
)

// SeriesStatuses are the statuses a series can have in a library.
var SeriesStatuses = []string{store.StatusPlanning, store.StatusWatching, store.StatusPaused, store.StatusCompleted, store.StatusDropped}

// StatusesFor are the statuses a title of the type can have in a library.
func StatusesFor(typ string) []string {
	switch typ {
	case store.TitleTypeSeries:
		return SeriesStatuses
	case store.TitleTypeBook:
		return BookStatuses
	case store.TitleTypeManga:
		return MangaStatuses
	}
	return MovieStatuses
}

// KnownStatus reports whether status is a status of any type.
func KnownStatus(status string) bool { return slices.Contains(SeriesStatuses, status) }

// Errors of marking episodes.
var (
	ErrNoSeason  = errors.New("catalog: no such season")
	ErrNoEpisode = errors.New("catalog: no such episode")
	ErrNotAired  = errors.New("catalog: the episode has not aired yet")
)

// endedStatuses are TMDB's statuses of a series that gets no new episodes.
var endedStatuses = []string{"Ended", "Canceled"}

// Progress is how far a user is in a series. Only regular episodes count
// (Specials, season 0, don't).
type Progress struct {
	Watched int               // regular episodes watched
	Aired   int               // regular episodes aired so far
	Total   int               // regular episodes TMDB knows, aired or not
	UpNext  *store.EpisodeRef // the first unwatched aired regular episode; nil when none
}

// aired reports whether an episode has aired by the day of now (UTC).
func aired(e store.EpisodeRef, now time.Time) bool {
	return e.AirDate != "" && e.AirDate <= now.UTC().Format("2006-01-02")
}

// ProgressOf computes a user's progress from a series' episodes (in season
// and number order) and the ones they watched.
func ProgressOf(eps []store.EpisodeRef, watched map[int64]time.Time, now time.Time) Progress {
	var p Progress
	for i, e := range eps {
		if e.SeasonNumber == 0 {
			continue
		}
		p.Total++
		if !aired(e, now) {
			continue
		}
		p.Aired++
		if _, ok := watched[e.ID]; ok {
			p.Watched++
		} else if p.UpNext == nil {
			p.UpNext = &eps[i]
		}
	}
	return p
}

// WatchTarget says which episodes to mark: one (Episode > 0), a whole season
// (Episode 0), or, with UpTo, the episode and every regular one before it.
type WatchTarget struct {
	Season, Episode int
	UpTo            bool
}

// WatchResult is the user's library entry (nil when the series is not in their library)
// and progress after marking.
type WatchResult struct {
	Entry    *store.LibraryEntry
	Progress Progress
	Episodes []store.Episode // the progress' UpNext with its texts, when there is one
	// AllWatched: the series is over and the user has watched every regular
	// episode, but it isn't completed (only after marking).
	AllWatched bool
	// NotAllWatched: the series is Watched, but after unmarking some aired
	// episode is not (only after unmarking).
	NotAllWatched bool
}

// SeriesProgress is the user's library entry and progress for a series in the catalog.
func (s *Service) SeriesProgress(ctx context.Context, accountID, titleID int64) (WatchResult, error) {
	refs, err := s.Store.EpisodeRefsOf(ctx, []int64{titleID})
	if err != nil {
		return WatchResult{}, err
	}
	w, err := s.Store.WatchedOf(ctx, accountID, []int64{titleID})
	if err != nil {
		return WatchResult{}, err
	}
	res := WatchResult{Progress: ProgressOf(refs[titleID], w[titleID], s.Now())}
	if res.Progress.UpNext != nil {
		if res.Episodes, err = s.Store.EpisodesByID(ctx, []int64{res.Progress.UpNext.ID}); err != nil {
			return WatchResult{}, err
		}
	}
	e, err := s.Store.LibraryEntryFor(ctx, accountID, titleID)
	switch {
	case err == nil:
		res.Entry = &e
	case !errors.Is(err, store.ErrNotFound):
		return WatchResult{}, err
	}
	return res, nil
}

// SetWatched marks episodes of a series in the catalog as watched (or not) by
// the user and applies the status rules (docs/tv-series.md):
//   - marking puts a series that isn't in the library there as watching, and
//     moves one that is planning, paused or dropped to watching;
//   - the status never becomes completed by itself: when every known regular
//     episode of an ended or canceled series has aired and is watched,
//     AllWatched is set and the client offers it to the user;
//   - unmarking never changes the status either: when it leaves a Watched
//     series with an aired episode unwatched, NotAllWatched is set and the
//     client offers Watching.
//
// An episode that hasn't aired can't be marked (ErrNotAired); marking a
// season marks its aired episodes. It never imports: ErrNotFound for a series
// the catalog lacks.
func (s *Service) SetWatched(ctx context.Context, accountID int64, publicID string, tgt WatchTarget, watched bool) (WatchResult, error) {
	titleID, err := s.titleIDOf(ctx, publicID, store.TitleTypeSeries)
	if err != nil {
		return WatchResult{}, err
	}
	refsBy, err := s.Store.EpisodeRefsOf(ctx, []int64{titleID})
	if err != nil {
		return WatchResult{}, err
	}
	refs := refsBy[titleID]
	now := s.Now()
	ids, err := pickEpisodes(ctx, s.Store, titleID, refs, tgt, watched, now)
	if err != nil {
		return WatchResult{}, err
	}
	if !watched {
		if err := s.Store.SetWatched(ctx, accountID, ids, false, now); err != nil {
			return WatchResult{}, err
		}
		s.resuggest(ctx, accountID, titleID)
		res, err := s.SeriesProgress(ctx, accountID, titleID)
		if err != nil {
			return WatchResult{}, err
		}
		// A Watched series that has aired episodes unwatched again stays
		// Watched; the client offers Watching.
		res.NotAllWatched = res.Entry != nil && res.Entry.Status == store.StatusCompleted && res.Progress.Watched < res.Progress.Aired
		return res, nil
	}
	if _, err := s.Store.MarkWatched(ctx, accountID, titleID, ids, now); err != nil {
		return WatchResult{}, err
	}
	s.resuggest(ctx, accountID, titleID)
	res, err := s.SeriesProgress(ctx, accountID, titleID)
	if err != nil {
		return WatchResult{}, err
	}
	// A series that is over, with every regular episode aired and watched, is
	// offered as watched; the status is the user's to change.
	info, err := s.Store.SeriesInfoOf(ctx, titleID)
	if err != nil {
		return WatchResult{}, err
	}
	p := res.Progress
	res.AllWatched = slices.Contains(endedStatuses, info.Status) && p.Total > 0 && p.Watched == p.Total &&
		res.Entry != nil && res.Entry.Status != store.StatusCompleted
	return res, nil
}

// pickEpisodes resolves a target to episode ids.
func pickEpisodes(ctx context.Context, st Store, titleID int64, refs []store.EpisodeRef, tgt WatchTarget, watched bool, now time.Time) ([]int64, error) {
	var ids []int64
	switch {
	case tgt.Episode > 0:
		i := slices.IndexFunc(refs, func(e store.EpisodeRef) bool { return e.SeasonNumber == tgt.Season && e.Number == tgt.Episode })
		if i < 0 {
			return nil, ErrNoEpisode
		}
		target := refs[i]
		if watched && !aired(target, now) {
			return nil, ErrNotAired
		}
		ids = append(ids, target.ID)
		if tgt.UpTo && target.SeasonNumber > 0 {
			for _, e := range refs {
				before := e.SeasonNumber < target.SeasonNumber || (e.SeasonNumber == target.SeasonNumber && e.Number < target.Number)
				if e.SeasonNumber > 0 && before && aired(e, now) {
					ids = append(ids, e.ID)
				}
			}
		}
	default:
		seasons, err := st.SeasonsOf(ctx, titleID)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(seasons, func(se store.Season) bool { return se.Number == tgt.Season }) {
			return nil, ErrNoSeason
		}
		for _, e := range refs {
			if e.SeasonNumber == tgt.Season && (!watched || aired(e, now)) {
				ids = append(ids, e.ID)
			}
		}
		if watched && len(ids) == 0 {
			return nil, ErrNotAired
		}
	}
	return ids, nil
}
