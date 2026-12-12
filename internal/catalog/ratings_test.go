package catalog_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"framepage/internal/catalog"
	"framepage/internal/mdblist"
	"framepage/internal/store"
)

// fakeMDBList answers from a table and counts its calls.
type fakeMDBList struct {
	mu     sync.Mutex
	movies map[int]mdblist.Movie
	err    error
	calls  [][]int
	keys   []string
	onCall func() // runs during each call, before it answers
}

func (f *fakeMDBList) MovieRatings(_ context.Context, key string, ids []int) (map[int]mdblist.Movie, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, append([]int(nil), ids...))
	f.keys = append(f.keys, key)
	if f.onCall != nil {
		f.onCall()
	}
	if f.err != nil {
		return nil, f.err
	}
	out := map[int]mdblist.Movie{}
	for _, id := range ids {
		if m, ok := f.movies[id]; ok {
			out[id] = m
		}
	}
	return out, nil
}

func (f *fakeMDBList) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

func votes(n int) *int { return &n }

func (e *env) withMDBList(t *testing.T, f *fakeMDBList, key string) {
	t.Helper()
	e.svc.MDBList = f
	if key == "" {
		return
	}
	sealed, err := e.box.Seal(key)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.store.SetMDBListKey(context.Background(), store.MDBListKey{Sealed: sealed, Last4: "last", CheckedAt: e.now}); err != nil {
		t.Fatal(err)
	}
}

func logTo(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func importMovies(t *testing.T, e *env, tmdbIDs ...int) {
	t.Helper()
	for _, id := range tmdbIDs {
		if _, err := e.svc.Movie(context.Background(), e.account.ID, pid(id)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRefreshRatingsStoresWhatMDBListKnows(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	f := &fakeMDBList{movies: map[int]mdblist.Movie{
		27205: {IMDbID: "tt1375666", Ratings: []mdblist.Rating{{Source: "imdb", Value: 8.8, Votes: votes(2500000)}}},
		157336: {IMDbID: "tt-ignored", Ratings: []mdblist.Rating{
			{Source: "imdb", Value: 8.7}, {Source: "tomatoes", Value: 73, URL: "/m/interstellar_2014"},
			{Source: "popcorn", Value: 86, Votes: votes(250000)}, {Source: "metacriticuser", Value: 8.6, URL: "/interstellar"},
		}},
	}}
	e.withMDBList(t, f, "the-mdblist-key")
	importMovies(t, e, 157336, 27205, 329865)

	var buf bytes.Buffer
	e.svc.RefreshRatings(ctx, logTo(&buf))

	if f.callCount() != 1 || len(f.calls[0]) != 3 || f.keys[0] != "the-mdblist-key" {
		t.Fatalf("calls = %v keys = %v, want one batch of 3 with the opened key", f.calls, f.keys)
	}
	if strings.Contains(buf.String(), "the-mdblist-key") {
		t.Fatal("the key was logged")
	}
	inter, _ := e.svc.Movie(ctx, e.account.ID, pid(157336))
	r := inter.Ratings
	if r.IMDb == nil || r.IMDb.Value != 8.7 || r.IMDb.Votes != nil || r.RTCritics == nil || r.RTAudience == nil || *r.RTAudience.Votes != 250000 ||
		r.MCCritics != nil || r.MCUsers == nil || r.RottenTomatoesURL == nil || *r.RottenTomatoesURL != "https://www.rottentomatoes.com/m/interstellar_2014" ||
		r.MetacriticURL == nil || *r.MetacriticURL != "https://www.metacritic.com/movie/interstellar" {
		t.Fatalf("Interstellar ratings = %+v", r)
	}
	if inter.Title.IMDbID == nil || *inter.Title.IMDbID != "tt0816692" {
		t.Fatalf("Interstellar keeps TMDB's imdb id, got %v", inter.Title.IMDbID)
	}
	// TMDB had no IMDb id for Inception: MDBList's fills it.
	inc, _ := e.svc.Movie(ctx, e.account.ID, pid(27205))
	if inc.Title.IMDbID == nil || *inc.Title.IMDbID != "tt1375666" || inc.Ratings.IMDb == nil || inc.Ratings.RTCritics != nil {
		t.Fatalf("Inception = %v %+v", inc.Title.IMDbID, inc.Ratings)
	}
	// MDBList knows nothing about Arrival: fetched, empty.
	arr, _ := e.svc.Movie(ctx, e.account.ID, pid(329865))
	if arr.Ratings != (catalog.Ratings{}) {
		t.Fatalf("Arrival ratings = %+v, want none", arr.Ratings)
	}

	// Nothing is due now: another run asks nothing.
	e.svc.RefreshRatings(ctx, logTo(&buf))
	if f.callCount() != 1 {
		t.Fatalf("second run called MDBList again: %v", f.calls)
	}
	// A week later everything is stale and is asked again.
	e.now = e.now.Add(catalog.RatingsStaleAfter + time.Hour)
	e.svc.RefreshRatings(ctx, logTo(&buf))
	if f.callCount() != 2 {
		t.Fatalf("stale ratings were not refreshed: %d calls", f.callCount())
	}
}

func TestRefreshRatingsWithoutKeyOrClientDoesNothing(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	importMovies(t, e, 157336)
	f := &fakeMDBList{}
	e.withMDBList(t, f, "") // no key
	e.svc.RefreshRatings(ctx, logTo(&bytes.Buffer{}))
	e.svc.MDBList = nil
	e.svc.RefreshRatings(ctx, logTo(&bytes.Buffer{}))
	if f.callCount() != 0 {
		t.Fatalf("MDBList was called without a key: %v", f.calls)
	}
}

func TestRefreshRatingsErrorsEndTheRunAndKeepTheMoviesDue(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		err      error
		wantText string
	}{
		"rate limited": {&mdblist.RateLimitedError{RetryAfter: time.Minute}, "slow down"},
		"rejected":     {mdblist.ErrRejected, "failed"},
		"unavailable":  {mdblist.ErrUnavailable, "failed"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, true)
			f := &fakeMDBList{err: tc.err}
			e.withMDBList(t, f, "the-mdblist-key")
			importMovies(t, e, 157336)
			var buf bytes.Buffer
			e.svc.RefreshRatings(ctx, logTo(&buf))
			if f.callCount() != 1 || !strings.Contains(buf.String(), tc.wantText) || strings.Contains(buf.String(), "the-mdblist-key") {
				t.Fatalf("calls %d log %q", f.callCount(), buf.String())
			}
			due, _ := e.store.TitlesNeedingRatings(ctx, e.now, 10)
			if len(due) != 1 {
				t.Fatalf("the movie must stay due, got %v", due)
			}
			// It recovers on the next run.
			f.err = nil
			e.svc.RefreshRatings(ctx, logTo(&bytes.Buffer{}))
			if due, _ := e.store.TitlesNeedingRatings(ctx, e.now, 10); len(due) != 0 {
				t.Fatalf("after recovery still due: %v", due)
			}
		})
	}
}

func TestRefreshRatingsTakesBatchesOf200(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	f := &fakeMDBList{}
	e.withMDBList(t, f, "the-mdblist-key")
	for i := 1; i <= 450; i++ {
		if _, err := e.store.UpsertTitle(ctx, store.Title{Type: store.TitleTypeMovie, TMDBID: 1000 + i, OriginalTitle: "m",
			Texts: map[string]store.TitleText{"en": {Title: "m"}}}, e.now); err != nil {
			t.Fatal(err)
		}
	}
	e.svc.RefreshRatings(ctx, logTo(&bytes.Buffer{}))
	if len(f.calls) != 3 || len(f.calls[0]) != 200 || len(f.calls[1]) != 200 || len(f.calls[2]) != 50 {
		t.Fatalf("batches: %d calls", len(f.calls))
	}
}

func TestRatingsNudgeWakesTheLoop(t *testing.T) {
	e := newEnv(t, true)
	f := &fakeMDBList{}
	e.withMDBList(t, f, "the-mdblist-key")
	importMovies(t, e, 157336)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		e.svc.RatingsLoop(ctx, logTo(&bytes.Buffer{}), time.Hour)
	}()
	waitFor(t, func() bool { return f.callCount() == 1 }) // the first run, at start

	// A movie imported later nudges the job: no waiting for the hourly round.
	importMovies(t, e, 27205)
	waitFor(t, func() bool { return f.callCount() == 2 })

	// Nudges never block and collapse into one.
	for range 5 {
		e.svc.RatingsNudge()
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the loop did not stop")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestSummarizeRatings(t *testing.T) {
	u := func(s string) *string { return &s }
	got := catalog.SummarizeRatings([]store.TitleRating{
		{Source: "popcorn", Value: 90, URL: u("/m/audience_page")},
		{Source: "tomatoes", Value: 92, URL: u("/m/barbarian_2022")},
		{Source: "metacriticuser", Value: 8.6, URL: u("javascript:alert(1)")},
	})
	if *got.RottenTomatoesURL != "https://www.rottentomatoes.com/m/barbarian_2022" || got.MetacriticURL != nil || got.IMDb != nil || got.MCCritics != nil ||
		got.RTCritics.Value != 92 || got.RTAudience.Value != 90 || got.MCUsers.Value != 8.6 {
		t.Fatalf("got %+v", got)
	}
	// A full address is kept only on the source's own https site.
	for stored, want := range map[string]string{
		"/barbarian": "https://www.metacritic.com/movie/barbarian",
		"https://www.metacritic.com/movie/barbarian": "https://www.metacritic.com/movie/barbarian",
		"http://www.metacritic.com/movie/barbarian":  "",
		"https://evil.example.com/barbarian":         "",
		"//evil.example.com/x":                       "",
	} {
		got := catalog.SummarizeRatings([]store.TitleRating{{Source: "metacritic", Value: 78, URL: u(stored)}}).MetacriticURL
		if (want == "") != (got == nil) || (got != nil && *got != want) {
			t.Errorf("%q: got %v, want %q", stored, got, want)
		}
	}
	if catalog.SummarizeRatings(nil) != (catalog.Ratings{}) {
		t.Fatal("no rows, no ratings")
	}
}

// Deleting the key during a long run stops it at the next batch: no batch is
// sent with a key the administrator has removed.
func TestRefreshRatingsStopsWhenTheKeyIsDeleted(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	for i := range 201 {
		if _, err := e.store.UpsertTitle(ctx, store.Title{Type: store.TitleTypeMovie, TMDBID: 900000 + i, OriginalTitle: "Movie", Texts: map[string]store.TitleText{"en": {Title: "Movie"}}}, e.now); err != nil {
			t.Fatal(err)
		}
	}
	f := &fakeMDBList{}
	f.onCall = func() {
		if err := e.store.DeleteMDBListKey(ctx); err != nil {
			t.Error(err)
		}
	}
	e.withMDBList(t, f, "the-mdblist-key")
	var buf bytes.Buffer
	e.svc.RefreshRatings(ctx, logTo(&buf))
	if f.callCount() != 1 || len(f.calls[0]) != 200 {
		t.Fatalf("calls: %d, want only the first batch of 200", f.callCount())
	}
}
