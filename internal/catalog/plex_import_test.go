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
	r := func(plex, mine string, tick int, plexRating, myRating *int) ImportRow {
		row := ImportRow{Plex: ImportPlex{Status: plex, Rating: plexRating}}
		if mine != "" {
			row.Mine = &store.LibraryEntry{Status: mine, Rating: myRating}
		}
		for i := 0; i < tick; i++ {
			row.Tick = append(row.Tick, int64(i+1))
		}
		compare(&row)
		return row
	}
	v := func(n int) *int { return &n }
	for _, tc := range []struct {
		name               string
		row                ImportRow
		category, def      string
		conflict, heldBack bool
	}{
		{"new", r("completed", "", 0, nil, nil), ImportNew, "completed", false, false},
		{"forward", r("completed", "watching", 0, nil, nil), ImportDifferent, "completed", false, false},
		{"backwards", r("watching", "completed", 0, nil, nil), ImportSame, "completed", false, true},
		{"backwards, episodes", r("watching", "completed", 2, nil, nil), ImportDifferent, "completed", false, true},
		{"untouched in Plex", r("planning", "watching", 0, nil, nil), ImportSame, "watching", false, false},
		{"paused", r("completed", "paused", 0, nil, nil), ImportDifferent, "completed", true, false},
		{"dropped, untouched", r("planning", "dropped", 0, nil, nil), ImportSame, "dropped", false, false},
		{"the same, episodes", r("watching", "watching", 1, nil, nil), ImportDifferent, "watching", false, false},
		{"a rating", r("completed", "completed", 0, v(16), v(12)), ImportDifferent, "completed", false, false},
		{"the same rating", r("completed", "completed", 0, v(16), v(16)), ImportSame, "completed", false, false},
		{"a rating while planning", r("planning", "planning", 0, v(16), nil), ImportSame, "planning", false, false},
	} {
		got := tc.row
		if got.Category != tc.category || got.DefaultStatus != tc.def || got.Conflict != tc.conflict || got.HeldBack != tc.heldBack {
			t.Errorf("%s: %s %s conflict %v held back %v", tc.name, got.Category, got.DefaultStatus, got.Conflict, got.HeldBack)
		}
	}
}
