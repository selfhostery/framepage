package catalog

import (
	"context"
	"errors"
	"slices"
	"time"

	"framepage/internal/store"
)

// SeriesStatuses are the statuses a series can have in a list.
var SeriesStatuses = []string{store.StatusPlanning, store.StatusWatching, store.StatusPaused, store.StatusCompleted, store.StatusDropped}

// StatusesFor are the statuses a title of the type can have in a list.
func StatusesFor(typ string) []string {
	if typ == store.TitleTypeSeries {
		return SeriesStatuses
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

// WatchResult is the user's entry (nil when the series is not in their list)
// and progress after marking.
type WatchResult struct {
	Entry    *store.Entry
	Progress Progress
	Episodes []store.Episode // the progress' UpNext with its texts, when there is one
}

// SeriesProgress is the user's entry and progress for a series in the catalog.
func (s *Service) SeriesProgress(ctx context.Context, userID, titleID int64) (WatchResult, error) {
	refs, err := s.Store.EpisodeRefsOf(ctx, []int64{titleID})
	if err != nil {
		return WatchResult{}, err
	}
	w, err := s.Store.WatchedOf(ctx, userID, []int64{titleID})
	if err != nil {
		return WatchResult{}, err
	}
	res := WatchResult{Progress: ProgressOf(refs[titleID], w[titleID], s.Now())}
	if res.Progress.UpNext != nil {
		if res.Episodes, err = s.Store.EpisodesByID(ctx, []int64{res.Progress.UpNext.ID}); err != nil {
			return WatchResult{}, err
		}
	}
	e, err := s.Store.EntryFor(ctx, userID, titleID)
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
//   - marking puts a series that isn't in the list there as watching, and
//     moves one that is planning, paused or dropped to watching;
//   - when every known regular episode of an ended or canceled series has
//     aired and is watched, it moves to completed;
//   - unmarking never changes the status.
//
// An episode that hasn't aired can't be marked (ErrNotAired); marking a
// season marks its aired episodes. It never imports: ErrNotFound for a series
// the catalog lacks.
func (s *Service) SetWatched(ctx context.Context, userID int64, publicID string, tgt WatchTarget, watched bool) (WatchResult, error) {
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
	if err := s.Store.SetWatched(ctx, userID, ids, watched, now); err != nil {
		return WatchResult{}, err
	}
	if watched {
		if err := s.applyWatchStatus(ctx, userID, titleID, refs, now); err != nil {
			return WatchResult{}, err
		}
	}
	return s.SeriesProgress(ctx, userID, titleID)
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
		if tgt.UpTo {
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

// applyWatchStatus is the status part of SetWatched, after marking.
func (s *Service) applyWatchStatus(ctx context.Context, userID, titleID int64, refs []store.EpisodeRef, now time.Time) error {
	e, err := s.Store.EntryFor(ctx, userID, titleID)
	if errors.Is(err, store.ErrNotFound) {
		if e, _, err = s.Store.AddEntry(ctx, userID, titleID, store.StatusWatching, now); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	status := e.Status
	if slices.Contains([]string{store.StatusPlanning, store.StatusPaused, store.StatusDropped}, status) {
		status = store.StatusWatching
	}
	if status != store.StatusCompleted {
		info, err := s.Store.SeriesInfoOf(ctx, titleID)
		if err != nil {
			return err
		}
		w, err := s.Store.WatchedOf(ctx, userID, []int64{titleID})
		if err != nil {
			return err
		}
		p := ProgressOf(refs, w[titleID], now)
		if slices.Contains(endedStatuses, info.Status) && p.Total > 0 && p.Aired == p.Total && p.Watched == p.Total {
			status = store.StatusCompleted
		}
	}
	if status != e.Status {
		if _, err := s.Store.UpdateEntry(ctx, userID, titleID, store.EntryPatch{Status: &status}, now); err != nil {
			return err
		}
	}
	return nil
}
