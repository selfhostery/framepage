package catalog_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"framepage/internal/store"
	"framepage/internal/tmdb/tmdbfake"
)

func TestImportStoresTheFacts(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	in, err := e.svc.Movie(ctx, e.user.ID, pid(157336))
	if err != nil {
		t.Fatal(err)
	}
	m := in.Title
	if !m.FactsChecked || m.Budget == nil || *m.Budget != 165000000 || m.Revenue == nil || *m.Revenue != 701729206 ||
		strings.Join(m.Companies, "|") != "Legendary Pictures|Syncopy|Lynda Obst Productions" ||
		m.Releases["RU"] != (store.Release{Date: "2014-11-06", Certification: "12+"}) ||
		m.Releases["US"] != (store.Release{Date: "2014-11-05", Certification: "PG-13"}) {
		t.Fatalf("facts: %+v", m)
	}
	// A movie with nothing known is still marked as fetched.
	none, err := e.svc.Movie(ctx, e.user.ID, pid(496243))
	if err != nil || !none.Title.FactsChecked || none.Title.Budget != nil || none.Title.Revenue != nil ||
		len(none.Title.Companies) != 0 || len(none.Title.Releases) != 0 {
		t.Fatalf("none: %+v %v", none.Title, err)
	}
}

func TestBackfillFetchesTheFactsOfOlderMovies(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	ids := map[int]int64{}
	for _, tmdbID := range []int{157336, 1, 27205} {
		title, err := e.store.UpsertTitle(ctx, store.Title{Type: store.TitleTypeMovie, TMDBID: tmdbID, OriginalTitle: "Old",
			Texts: map[string]store.TitleText{"en": {Title: "Old"}}}, e.now)
		if err != nil {
			t.Fatal(err)
		}
		ids[tmdbID] = title.ID
	}
	before := tmdbfake.Requests.Load()
	var logs bytes.Buffer
	e.svc.BackfillFacts(ctx, 0, logTo(&logs))
	// One request per movie, the one TMDB doesn't know included.
	if n := tmdbfake.Requests.Load() - before; n != 3 {
		t.Errorf("TMDB requests = %d, want 3", n)
	}
	got, err := e.store.TitleByID(ctx, ids[27205])
	if err != nil || !got.FactsChecked || got.Budget == nil || *got.Budget != 160000000 || got.Releases["RU"].Certification != "16+" {
		t.Fatalf("Inception: %+v %v", got, err)
	}
	if ref, ok, _ := e.store.NextWithoutFactsCheck(ctx, 0); !ok || ref.TMDBID != 1 {
		t.Fatalf("only the movie TMDB doesn't know is left: %+v %v", ref, ok)
	}
	if !strings.Contains(logs.String(), "facts backfill") {
		t.Fatalf("log: %q", logs.String())
	}
	before = tmdbfake.Requests.Load()
	e.svc.BackfillFacts(ctx, 0, quietLog())
	if n := tmdbfake.Requests.Load() - before; n != 0 {
		t.Errorf("second run: %d requests, want 0", n)
	}
}

func TestFactsBackfillWithoutAKeyDoesNothingAndStopsWhenTMDBIsInTrouble(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, false)
	for _, tmdbID := range []int{157336, 129} {
		if _, err := e.store.UpsertTitle(ctx, store.Title{Type: store.TitleTypeMovie, TMDBID: tmdbID, OriginalTitle: "Old"}, e.now); err != nil {
			t.Fatal(err)
		}
	}
	before := tmdbfake.Requests.Load()
	e.svc.BackfillFacts(ctx, 0, quietLog())
	if tmdbfake.Requests.Load() != before {
		t.Fatal("no key: TMDB was called")
	}
	e.setKey(t, tmdbfake.BusyAPIKey, "api_key")
	var logs bytes.Buffer
	e.svc.BackfillFacts(ctx, 0, logTo(&logs))
	if n := tmdbfake.Requests.Load() - before; n != 1 || !strings.Contains(logs.String(), "stopped") {
		t.Fatalf("%d requests, log %q", n, logs.String())
	}
	e.setKey(t, tmdbfake.ValidToken, "token")
	e.svc.BackfillFacts(ctx, 0, quietLog())
	if _, ok, _ := e.store.NextWithoutFactsCheck(ctx, 0); ok {
		t.Fatal("movies still have no facts")
	}
}
