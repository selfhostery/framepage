package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"framepage/internal/store"
	"framepage/internal/tmdb"
)

// releaseTypePreference is the order in which a country's release types give
// its date: theatrical, limited theatrical, premiere, then digital.
var releaseTypePreference = []int{3, 2, 1, 4}

// factsFromTMDB takes what the movie page shows beside a movie out of TMDB's
// details: money (0 means unknown), the studios and, per country, the release
// date and the age rating.
func factsFromTMDB(m tmdb.Movie) store.Facts {
	f := store.Facts{Companies: m.CompanyNames(), Releases: map[string]store.Release{}}
	if m.Budget > 0 {
		b := m.Budget
		f.Budget = &b
	}
	if m.Revenue > 0 {
		r := m.Revenue
		f.Revenue = &r
	}
	for _, c := range m.ReleaseDates.Results {
		if c.Country == "" {
			continue
		}
		rel := store.Release{Date: releaseDateOf(c.Releases), Certification: certificationOf(c.Releases)}
		if rel != (store.Release{}) {
			f.Releases[c.Country] = rel
		}
	}
	return f
}

// releaseDateOf is the earliest date of the most theatrical kind there is.
func releaseDateOf(list []tmdb.ReleaseDate) string {
	for _, typ := range releaseTypePreference {
		best := ""
		for _, r := range list {
			if r.Type != typ || len(r.Date) < 10 {
				continue
			}
			if d := r.Date[:10]; best == "" || d < best {
				best = d
			}
		}
		if best != "" {
			return best
		}
	}
	return ""
}

// certificationOf is the first age rating of a theatrical release, else the
// first one at all.
func certificationOf(list []tmdb.ReleaseDate) string {
	for _, r := range list {
		if r.Type == 3 && r.Certification != "" {
			return r.Certification
		}
	}
	for _, r := range list {
		if r.Certification != "" {
			return r.Certification
		}
	}
	return ""
}

// BackfillFacts fetches the facts (budget, box office, studios, releases) of
// catalog movies imported before they were kept (facts_checked_at is empty):
// like BackfillFranchises, one movie at a time with a pause, one TMDB request
// each, until none is left. A movie that was tried is not tried again until
// the server restarts.
func (s *Service) BackfillFacts(ctx context.Context, pause time.Duration, log *slog.Logger) {
	if ok, err := s.HasKey(ctx); err != nil {
		if ctx.Err() == nil {
			log.Error("facts backfill", "err", err)
		}
		return
	} else if !ok {
		return
	}
	s.factsMu.Lock()
	defer s.factsMu.Unlock()
	if s.factsTried == nil {
		s.factsTried = map[int64]bool{}
	}
	next := func(ctx context.Context, after int64) (store.TitleRef, bool, error) {
		for {
			ref, ok, err := s.Store.NextWithoutFactsCheck(ctx, after)
			if err != nil || !ok || !s.factsTried[ref.ID] {
				return ref, ok, err
			}
			after = ref.ID
		}
	}
	backfillLoop(ctx, "facts backfill", pause, log, next, func(ctx context.Context, ref store.TitleRef) error {
		err := s.lookUpFacts(ctx, ref)
		if err == nil || movieOnly(err) {
			s.factsTried[ref.ID] = true
		}
		return err
	})
}

// lookUpFacts reads the movie's facts from TMDB (one request, in English) and
// stores them.
func (s *Service) lookUpFacts(ctx context.Context, ref store.TitleRef) error {
	key, err := s.key(ctx)
	if err != nil {
		return err
	}
	m, err := s.TMDB.Movie(ctx, key, ref.TMDBID, "en")
	if err != nil {
		return err
	}
	if m.ID != ref.TMDBID {
		return fmt.Errorf("tmdb answered for movie %d with id %d: %w %w", ref.TMDBID, m.ID, errWrongAnswer, tmdb.ErrUnavailable)
	}
	return s.Store.SaveFacts(ctx, ref.ID, factsFromTMDB(m), s.Now())
}
