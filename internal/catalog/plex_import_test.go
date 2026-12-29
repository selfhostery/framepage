package catalog

import (
	"testing"
	"time"

	"framepage/internal/store"
)

// Plex's status of a series follows the series rules: Watched only for an
// ended series with every aired regular episode watched; Specials and
// episodes not aired yet don't count.
func TestPlexSeriesStatus(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	eps := []store.EpisodeRef{
		{ID: 1, SeasonNumber: 0, Number: 1, AirDate: "2020-01-01", TMDBID: 100},
		{ID: 2, SeasonNumber: 1, Number: 1, AirDate: "2020-01-02", TMDBID: 101},
		{ID: 3, SeasonNumber: 1, Number: 2, AirDate: "2020-01-09", TMDBID: 102},
		{ID: 4, SeasonNumber: 1, Number: 3, AirDate: "2027-01-01", TMDBID: 103}, // not aired
	}
	watched := func(numbers ...int) *store.PlexImportFacts {
		f := &store.PlexImportFacts{}
		for _, n := range numbers {
			// By TMDB id for the first, by season and number for the rest.
			e := store.PlexEpisode{Season: 1, Number: n, Watched: true}
			if n == 1 {
				e = store.PlexEpisode{TMDBID: 101, Season: 9, Number: 9, Watched: true}
			}
			f.Episodes = append(f.Episodes, e)
		}
		return f
	}
	for _, tc := range []struct {
		name   string
		f      *store.PlexImportFacts
		ticked map[int64]time.Time
		ended  bool
		status string
		tick   []int64
		of     [2]int
	}{
		{"nothing", &store.PlexImportFacts{}, nil, true, store.StatusPlanning, nil, [2]int{0, 2}},
		{"some", watched(1), nil, true, store.StatusWatching, []int64{2}, [2]int{1, 2}},
		{"all aired, ended", watched(1, 2), nil, true, store.StatusCompleted, []int64{2, 3}, [2]int{2, 2}},
		{"all aired, running", watched(1, 2), nil, false, store.StatusWatching, []int64{2, 3}, [2]int{2, 2}},
		{"ticked already", watched(1, 2), map[int64]time.Time{2: now}, true, store.StatusCompleted, []int64{3}, [2]int{2, 2}},
		{"only started", &store.PlexImportFacts{Episodes: []store.PlexEpisode{{Season: 1, Number: 1, Started: true}}}, nil, true, store.StatusWatching, nil, [2]int{0, 2}},
		// An episode the catalog doesn't know as aired is not ticked, but
		// the series was watched.
		{"not aired", watched(3), nil, true, store.StatusWatching, nil, [2]int{0, 2}},
	} {
		p, tick := plexSeries(tc.f, eps, tc.ticked, tc.ended, now)
		if p.Status != tc.status || len(tick) != len(tc.tick) || [2]int{p.EpisodesWatched, p.EpisodesAired} != tc.of {
			t.Errorf("%s: %s, tick %v, %d of %d; want %s, %v, %v", tc.name, p.Status, tick, p.EpisodesWatched, p.EpisodesAired, tc.status, tc.tick, tc.of)
			continue
		}
		for i := range tick {
			if tick[i] != tc.tick[i] {
				t.Errorf("%s: tick %v, want %v", tc.name, tick, tc.tick)
			}
		}
	}
}

// The default status never goes backwards; the user's Paused or Dropped
// meets Plex's: both shown.
func TestImportCompare(t *testing.T) {
	row := ImportRow{Plex: ImportPlex{Status: store.StatusCompleted}}
	compare(&row)
	if row.State != ImportNew || row.DefaultStatus != store.StatusPlanning {
		t.Fatal(row)
	}
	row.Mine = &store.LibraryEntry{Status: store.StatusPaused}
	compare(&row)
	if row.State != ImportSame || row.DefaultStatus != store.StatusPaused {
		t.Fatal(row)
	}
}
