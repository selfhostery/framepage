package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func seriesTitle(seasons ...SeasonInput) Title {
	return Title{Type: TitleTypeSeries, TMDBID: 7, OriginalTitle: "Show",
		Texts:  map[string]TitleText{"en": {Title: "Show"}},
		Series: &SeriesInput{Status: "Ended", Networks: []string{"HBO"}, SeasonCount: len(seasons), Seasons: seasons}}
}

func episode(tmdbID, number int, name string) EpisodeInput {
	return EpisodeInput{Number: number, TMDBID: tmdbID, Texts: map[string]EpisodeText{"en": {Name: name}}}
}

// A refresh keeps an episode's row (so what links to it survives) when TMDB
// renumbers or moves it, and drops the ones TMDB no longer has.
func TestSeriesRefreshKeepsEpisodeRows(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	first := seriesTitle(SeasonInput{Number: 1, Texts: map[string]SeasonText{"en": {Name: "Season 1"}},
		Episodes: []EpisodeInput{episode(11, 1, "A"), episode(12, 2, "B"), episode(13, 3, "C")}})
	saved, err := s.ImportTitle(ctx, first, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.EpisodesOf(ctx, saved.ID, 1)
	if err != nil || len(before) != 3 {
		t.Fatalf("episodes: %+v %v", before, err)
	}
	// B and C swap places, A is gone, D is new, and C moves to season 2.
	again := seriesTitle(
		SeasonInput{Number: 1, Episodes: []EpisodeInput{episode(12, 2, "B"), episode(14, 1, "D")}},
		SeasonInput{Number: 2, Texts: map[string]SeasonText{"ru": {Name: "Сезон 2"}}, Episodes: []EpisodeInput{episode(13, 1, "C")}},
	)
	if _, err := s.ImportTitle(ctx, again, nil, now); err != nil {
		t.Fatal(err)
	}
	s1, _ := s.EpisodesOf(ctx, saved.ID, 1)
	s2, _ := s.EpisodesOf(ctx, saved.ID, 2)
	if len(s1) != 2 || s1[0].Texts["en"].Name != "D" || s1[1].ID != before[1].ID {
		t.Fatalf("season 1: %+v", s1)
	}
	if len(s2) != 1 || s2[0].ID != before[2].ID || s2[0].Number != 1 {
		t.Fatalf("season 2: %+v", s2)
	}
	seasons, err := s.SeasonsOf(ctx, saved.ID)
	if err != nil || len(seasons) != 2 || seasons[1].Texts["ru"].Name != "Сезон 2" || len(seasons[0].Texts) != 0 {
		t.Fatalf("seasons: %+v %v", seasons, err)
	}
	info, err := s.SeriesInfoOf(ctx, saved.ID)
	if err != nil || info.Status != "Ended" || len(info.Networks) != 1 || info.SeasonCount != 2 {
		t.Fatalf("info: %+v %v", info, err)
	}
	if _, err := s.SeriesInfoOf(ctx, 9999); err != ErrNotFound {
		t.Fatalf("no series: %v", err)
	}
}

// The search finds one type or both; the administrator's catalog lists one type.
func TestSearchByTypeAndSeriesNotInMovieCatalog(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	if _, err := s.ImportTitle(ctx, seriesTitle(), nil, now); err != nil {
		t.Fatal(err)
	}
	importMovie(t, s, 8, "Show movie", nil)
	hits, err := s.SearchTitles(ctx, 1, "show", 10, TitleTypeMovie)
	if err != nil || len(hits) != 1 || hits[0].Type != TitleTypeMovie {
		t.Fatalf("movies: %+v %v", hits, err)
	}
	if hits, err = s.SearchTitles(ctx, 1, "show", 10, TitleTypeSeries); err != nil || len(hits) != 1 || hits[0].Type != TitleTypeSeries {
		t.Fatalf("series: %+v %v", hits, err)
	}
	if hits, err = s.SearchTitles(ctx, 1, "show", 10, ""); err != nil || len(hits) != 2 {
		t.Fatalf("both: %+v %v", hits, err)
	}
	page, total, err := s.CatalogPage(ctx, TitleTypeMovie, "", "", 0, 10)
	if err != nil || total != 1 || page[0].Type != TitleTypeMovie {
		t.Fatalf("catalog: %+v %d %v", page, total, err)
	}
	if page, total, err = s.CatalogPage(ctx, TitleTypeSeries, "", "show", 0, 10); err != nil || total != 1 || page[0].Type != TitleTypeSeries {
		t.Fatalf("series catalog: %+v %d %v", page, total, err)
	}
	infos, err := s.SeriesInfosOf(ctx, []int64{page[0].ID, 9999})
	if err != nil || len(infos) != 1 || infos[page[0].ID].Status != "Ended" {
		t.Fatalf("infos: %+v %v", infos, err)
	}
}

// Marking and the status it brings are one transaction against the entry as
// it is then: a status the user set meanwhile is read, never overwritten.
func TestMarkWatchedMovesTheEntry(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	u, err := s.CreateFirstAdmin(ctx, "admin@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	saved, err := s.ImportTitle(ctx, seriesTitle(SeasonInput{Number: 1, Episodes: []EpisodeInput{episode(11, 1, "A"), episode(12, 2, "B")}}), nil, now)
	if err != nil {
		t.Fatal(err)
	}
	eps, _ := s.EpisodesOf(ctx, saved.ID, 1)
	all := []int64{eps[0].ID, eps[1].ID}

	e, err := s.MarkWatched(ctx, u.ID, saved.ID, all[:1], now)
	if err != nil || e.Status != StatusWatching {
		t.Fatalf("first mark adds it as watching: %+v %v", e, err)
	}
	paused := StatusPaused
	if _, err := s.UpdateLibraryEntry(ctx, u.ID, saved.ID, LibraryEntryPatch{Status: &paused}, now); err != nil {
		t.Fatal(err)
	}
	if e, err = s.MarkWatched(ctx, u.ID, saved.ID, all[:1], now.Add(time.Hour)); err != nil || e.Status != StatusWatching {
		t.Fatalf("paused → watching: %+v %v", e, err)
	}
	if e, err = s.MarkWatched(ctx, u.ID, saved.ID, all[1:], now); err != nil || e.Status != StatusWatching {
		t.Fatalf("all watched stays watching (the user is offered the status): %+v %v", e, err)
	}
	w, _ := s.WatchedOf(ctx, u.ID, []int64{saved.ID})
	if len(w[saved.ID]) != 2 || !w[saved.ID][eps[0].ID].Equal(now) {
		t.Fatalf("marks keep their first time: %+v", w)
	}
}
