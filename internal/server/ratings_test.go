package server

import (
	"context"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"framepage/internal/mdblist/mdblistfake"
)

func detailJSON(t *testing.T, c *client, tmdbID int) map[string]any {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/movies/"+pidOf(tmdbID)+"?lang=en", nil)
	expectStatus(t, resp, http.StatusOK)
	return rawJSON(t, resp)
}

func obj(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("%#v is not an object", v)
	}
	return m
}

// Before the job has run, the answer has the field with nothing in it; opening
// a movie never calls MDBList.
func TestMovieRatingsEmptyUntilFetched(t *testing.T) {
	env, _, account := movieEnv(t)
	mdblistfake.Requests.Store(0)
	d := detailJSON(t, account, 157336)
	r := obj(t, d["ratings"])
	for _, k := range []string{"imdb", "rottenTomatoes", "metacritic"} {
		if v, ok := r[k]; !ok || v != nil {
			t.Fatalf("ratings.%s = %v (present %v), want null", k, v, ok)
		}
	}
	urls := obj(t, r["urls"])
	if v, ok := urls["rottenTomatoes"]; !ok || v != nil {
		t.Fatalf("urls = %v", urls)
	}
	// TMDB's own id for IMDb comes with the import.
	if d["imdbId"] != "tt0816692" {
		t.Fatalf("imdbId = %v, want TMDB's", d["imdbId"])
	}
	if mdblistfake.Requests.Load() != 0 {
		t.Fatal("opening a movie called MDBList")
	}
	_ = env
}

// A key saved by the administrator wakes the job; the ratings then show on the
// movie's page, in the documented shape (specChecked validates every answer).
func TestRatingsFetchedAfterTheKeyIsSaved(t *testing.T) {
	env, admin, account := movieEnv(t)
	for _, id := range []int{157336, 27205, 329865} {
		detailJSON(t, account, id)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		env.movies.RatingsLoop(ctx, nilLogger(), time.Hour)
	}()
	t.Cleanup(func() { cancel(); <-done })

	mdblistfake.Requests.Store(0)
	expectStatus(t, putMDBListKey(admin, t, mdblistfake.ValidKey), http.StatusOK)

	var inter map[string]any
	waitUntil(t, func() bool {
		inter = obj(t, detailJSON(t, account, 157336)["ratings"])
		// Each movie is saved on its own: wait for both before reading either.
		return inter["imdb"] != nil && obj(t, detailJSON(t, account, 27205)["ratings"])["imdb"] != nil
	})
	imdb := obj(t, inter["imdb"])
	if imdb["value"] != 8.7 || imdb["votes"] != float64(2200000) {
		t.Fatalf("imdb = %v", imdb)
	}
	rt := obj(t, inter["rottenTomatoes"])
	if obj(t, rt["critics"])["value"] != float64(73) || obj(t, rt["audience"])["value"] != float64(86) {
		t.Fatalf("rottenTomatoes = %v", rt)
	}
	mc := obj(t, inter["metacritic"])
	if obj(t, mc["critics"])["value"] != float64(74) || obj(t, mc["users"])["value"] != 8.6 {
		t.Fatalf("metacritic = %v", mc)
	}
	urls := obj(t, inter["urls"])
	if urls["rottenTomatoes"] != "https://www.rottentomatoes.com/m/interstellar_2014" || urls["metacritic"] != "https://www.metacritic.com/movie/interstellar" {
		t.Fatalf("urls = %v", urls)
	}

	// Inception: only IMDb, and the IMDb id comes from MDBList (TMDB had none).
	d := detailJSON(t, account, 27205)
	r := obj(t, d["ratings"])
	if r["imdb"] == nil || r["rottenTomatoes"] != nil || r["metacritic"] != nil || d["imdbId"] != "tt1375666" {
		t.Fatalf("inception: imdbId %v ratings %v", d["imdbId"], r)
	}
	// Arrival: MDBList knows nothing, nothing is shown.
	d = detailJSON(t, account, 329865)
	if r := obj(t, d["ratings"]); r["imdb"] != nil || d["imdbId"] != nil {
		t.Fatalf("arrival: %v", d)
	}
	// Reading the page after that never calls MDBList again.
	calls := mdblistfake.Requests.Load()
	detailJSON(t, account, 157336)
	if mdblistfake.Requests.Load() != calls {
		t.Fatal("opening a movie called MDBList")
	}
}

func TestSearchAndLibraryDoNotCarryRatings(t *testing.T) {
	_, _, account := movieEnv(t)
	detailJSON(t, account, 157336)
	resp := account.do(t, http.MethodGet, "/api/search?q=interstellar", nil)
	expectStatus(t, resp, http.StatusOK)
	row := rawJSON(t, resp)["results"].([]any)[0].(map[string]any)
	if _, has := row["ratings"]; has {
		t.Fatalf("search row has ratings: %v", row)
	}
}

func nilLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }

func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
