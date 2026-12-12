package catalog

import (
	"slices"
	"testing"
	"time"

	"framepage/internal/store"
)

func entryWith(status string) *store.LibraryEntry { return &store.LibraryEntry{Status: status} }

func TestProposeMovie(t *testing.T) {
	played := time.Date(2026, 3, 1, 20, 0, 0, 0, time.UTC)
	watched := store.PlexTitleFacts{Watched: true, EventAt: played}
	started := store.PlexTitleFacts{Started: true, EventAt: played}
	for _, tc := range []struct {
		name    string
		f       store.PlexTitleFacts
		entry   *store.LibraryEntry
		removed time.Time
		want    string // "" for none
	}{
		{"watched, not in the library", watched, nil, time.Time{}, store.StatusCompleted},
		{"started, not in the library", started, nil, time.Time{}, store.StatusWatching},
		{"nothing", store.PlexTitleFacts{EventAt: played}, nil, time.Time{}, ""},
		{"planning → watched", watched, entryWith(store.StatusPlanning), time.Time{}, store.StatusCompleted},
		{"watching → watched", watched, entryWith(store.StatusWatching), time.Time{}, store.StatusCompleted},
		{"dropped → watching", started, entryWith(store.StatusDropped), time.Time{}, store.StatusWatching},
		{"already watched", watched, entryWith(store.StatusCompleted), time.Time{}, ""},
		{"never backwards", started, entryWith(store.StatusCompleted), time.Time{}, ""},
		{"removed after the play", watched, nil, played.Add(time.Hour), ""},
		{"removed before the play", watched, nil, played.Add(-time.Hour), store.StatusCompleted},
	} {
		got := proposeMovie(tc.f, tc.entry, tc.removed)
		if (got == nil) != (tc.want == "") || (got != nil && (got.Status != tc.want || len(got.Episodes) != 0)) {
			t.Errorf("%s: got %+v, want %q", tc.name, got, tc.want)
		}
	}
}

func TestProposeSeries(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	played := now.Add(-time.Hour)
	// Specials, then two seasons of two episodes; ids 10 + season*10 + number.
	eps := []store.EpisodeRef{
		{ID: 1, SeasonNumber: 0, Number: 1, AirDate: "2020-01-01", TMDBID: 900},
		{ID: 11, SeasonNumber: 1, Number: 1, AirDate: "2020-01-01", TMDBID: 911},
		{ID: 12, SeasonNumber: 1, Number: 2, AirDate: "2020-01-08", TMDBID: 912},
		{ID: 21, SeasonNumber: 2, Number: 1, AirDate: "2021-01-01", TMDBID: 921},
		{ID: 22, SeasonNumber: 2, Number: 2, AirDate: "2021-01-08", TMDBID: 922},
	}
	plex := func(watched ...[2]int) store.PlexTitleFacts {
		f := store.PlexTitleFacts{EventAt: played}
		for _, w := range watched {
			f.Episodes = append(f.Episodes, store.PlexEpisode{Season: w[0], Number: w[1], Watched: true})
		}
		return f
	}
	ticked := func(ids ...int64) map[int64]time.Time {
		m := map[int64]time.Time{}
		for _, id := range ids {
			m[id] = played
		}
		return m
	}
	startedOnly := store.PlexTitleFacts{EventAt: played, Episodes: []store.PlexEpisode{{Season: 2, Number: 1, Started: true}}}
	byTMDB := store.PlexTitleFacts{EventAt: played, Episodes: []store.PlexEpisode{{TMDBID: 921, Season: 9, Number: 9, Watched: true}}}
	for _, tc := range []struct {
		name    string
		f       store.PlexTitleFacts
		entry   *store.LibraryEntry
		ticked  map[int64]time.Time
		ended   bool
		removed time.Time
		status  string // "" for none
		ids     []int64
	}{
		{"not in the library", plex([2]int{1, 1}, [2]int{1, 2}), nil, nil, false, time.Time{}, store.StatusWatching, []int64{11, 12}},
		{"dropped: one suggestion with the status", plex([2]int{2, 1}, [2]int{2, 2}), entryWith(store.StatusDropped), nil, false, time.Time{}, store.StatusWatching, []int64{21, 22}},
		{"paused", plex([2]int{1, 2}), entryWith(store.StatusPaused), ticked(11), false, time.Time{}, store.StatusWatching, []int64{12}},
		{"already ticked", plex([2]int{1, 1}), entryWith(store.StatusWatching), ticked(11), false, time.Time{}, "", nil},
		{"watching: ticks only", plex([2]int{1, 2}), entryWith(store.StatusWatching), ticked(11), false, time.Time{}, store.StatusWatching, []int64{12}},
		{"ended, every regular episode → watched", plex([2]int{2, 2}), entryWith(store.StatusWatching), ticked(11, 12, 21), true, time.Time{}, store.StatusCompleted, []int64{22}},
		{"not ended: stays watching", plex([2]int{2, 2}), entryWith(store.StatusWatching), ticked(11, 12, 21), false, time.Time{}, store.StatusWatching, []int64{22}},
		{"started: watching, nothing ticked", startedOnly, entryWith(store.StatusPlanning), nil, false, time.Time{}, store.StatusWatching, nil},
		{"started, already watching", startedOnly, entryWith(store.StatusWatching), nil, false, time.Time{}, "", nil},
		{"started, finished: never backwards", startedOnly, entryWith(store.StatusCompleted), nil, false, time.Time{}, "", nil},
		{"finished: ticks, stays watched", plex([2]int{2, 1}), entryWith(store.StatusCompleted), ticked(11, 12), false, time.Time{}, store.StatusCompleted, []int64{21}},
		{"by TMDB's episode id", byTMDB, nil, nil, false, time.Time{}, store.StatusWatching, []int64{21}},
		{"removed after the plays", plex([2]int{1, 1}), nil, nil, false, played.Add(time.Minute), "", nil},
		{"an episode the catalog lacks", plex([2]int{3, 1}), nil, nil, false, time.Time{}, "", nil},
	} {
		got, _ := proposeSeries(tc.f, tc.entry, tc.removed, eps, tc.ticked, tc.ended, now)
		if (got == nil) != (tc.status == "") || (got != nil && (got.Status != tc.status || !slices.Equal(got.Episodes, tc.ids))) {
			t.Errorf("%s: got %+v, want %q %v", tc.name, got, tc.status, tc.ids)
		}
	}

	// An episode the catalog doesn't know as aired is not ticked (ticking it
	// by hand is refused too); it moves the series to Watching all the same.
	unaired := append(slices.Clone(eps), store.EpisodeRef{ID: 23, SeasonNumber: 2, Number: 3})
	if got, waiting := proposeSeries(plex([2]int{2, 3}), entryWith(store.StatusPlanning), time.Time{}, unaired, nil, false, now); got == nil ||
		got.Status != store.StatusWatching || len(got.Episodes) != 0 || !waiting {
		t.Errorf("not aired: got %+v (waiting %v), want Watching with nothing ticked, waiting", got, waiting)
	}
	if got, waiting := proposeSeries(plex([2]int{1, 1}, [2]int{2, 3}), entryWith(store.StatusWatching), time.Time{}, unaired, nil, false, now); got == nil ||
		!slices.Equal(got.Episodes, []int64{11}) || !waiting {
		t.Errorf("aired and not aired: got %+v (waiting %v), want episode 11 only, waiting", got, waiting)
	}
	// An episode the catalog lacks (a season it hasn't got yet) waits too; a ticked one doesn't.
	if _, waiting := proposeSeries(plex([2]int{3, 1}), nil, time.Time{}, eps, nil, false, now); !waiting {
		t.Error("an episode the catalog lacks: not waiting")
	}
	if _, waiting := proposeSeries(plex([2]int{1, 1}), entryWith(store.StatusWatching), time.Time{}, eps, ticked(11), false, now); waiting {
		t.Error("an episode already ticked: waiting")
	}
}

func TestHalves(t *testing.T) {
	for in, want := range map[float64]int{7: 14, 7.5: 15, 10: 20, 0: 1, 0.5: 1, 2.3: 5} {
		if got := halves(in); got != want {
			t.Errorf("halves(%v) = %d, want %d", in, got, want)
		}
	}
}
