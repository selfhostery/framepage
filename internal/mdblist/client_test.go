package mdblist_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"framepage/internal/mdblist"
	"framepage/internal/mdblist/mdblistfake"
)

func fakeClient(t *testing.T) *mdblist.Client {
	t.Helper()
	srv := httptest.NewServer(mdblistfake.Handler())
	t.Cleanup(srv.Close)
	return mdblist.New(srv.URL + "/")
}

func TestCheckKey(t *testing.T) {
	c := fakeClient(t)
	ctx := context.Background()
	for _, tc := range []struct {
		key  string
		want error
	}{
		{mdblistfake.ValidKey, nil},
		{"  " + mdblistfake.ValidKey + " ", nil},
		{mdblistfake.RejectedKey, mdblist.ErrRejected},
		{mdblistfake.BusyKey, mdblist.ErrRateLimited},
		{mdblistfake.BrokenKey, mdblist.ErrUnavailable},
		{"", mdblist.ErrBadFormat},
		{"short", mdblist.ErrBadFormat},
		{"has spaces in the middle of it", mdblist.ErrBadFormat},
	} {
		if err := c.CheckKey(ctx, tc.key); !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
			t.Errorf("CheckKey(%q) = %v, want %v", tc.key, err, tc.want)
		}
	}
}

func TestRateLimitCarriesRetryAfter(t *testing.T) {
	c := fakeClient(t)
	_, err := c.MovieRatings(context.Background(), mdblistfake.BusyKey, []int{1})
	var rl *mdblist.RateLimitedError
	if !errors.As(err, &rl) || rl.RetryAfter != time.Minute || !errors.Is(err, mdblist.ErrRateLimited) {
		t.Fatalf("err = %v, want a rate limit asking for a minute", err)
	}
}

func TestMovieRatings(t *testing.T) {
	c := fakeClient(t)
	got, err := c.MovieRatings(context.Background(), mdblistfake.ValidKey, []int{157336, 27205, 329865})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d movies, want 2 (Arrival is unknown): %+v", len(got), got)
	}
	m := got[157336]
	if m.IMDbID != "tt0816692" {
		t.Errorf("imdb id = %q", m.IMDbID)
	}
	bySource := map[string]mdblist.Rating{}
	for _, r := range m.Ratings {
		bySource[r.Source] = r
	}
	if len(bySource) != 5 {
		t.Errorf("kept sources %v, want imdb, tomatoes, popcorn, metacritic, metacriticuser only", bySource)
	}
	if r := bySource["imdb"]; r.Value != 8.7 || r.Votes == nil || *r.Votes != 2200000 || !strings.Contains(r.URL, "imdb.com") {
		t.Errorf("imdb = %+v", r)
	}
	if r := bySource["popcorn"]; r.Value != 86 || r.URL != "" {
		t.Errorf("popcorn = %+v", r)
	}
	// Inception: only IMDb has a value; the empty ones are dropped.
	if in := got[27205]; len(in.Ratings) != 1 || in.Ratings[0].Source != "imdb" {
		t.Errorf("inception ratings = %+v", in.Ratings)
	}
}

func TestMovieRatingsErrors(t *testing.T) {
	c := fakeClient(t)
	ctx := context.Background()
	if _, err := c.MovieRatings(ctx, mdblistfake.RejectedKey, []int{1}); !errors.Is(err, mdblist.ErrRejected) {
		t.Errorf("rejected: %v", err)
	}
	if _, err := c.MovieRatings(ctx, mdblistfake.BrokenKey, []int{1}); !errors.Is(err, mdblist.ErrUnavailable) {
		t.Errorf("broken: %v", err)
	}
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	_, err := mdblist.New(dead.URL).MovieRatings(ctx, mdblistfake.ValidKey, []int{1})
	if !errors.Is(err, mdblist.ErrUnavailable) || strings.Contains(err.Error(), mdblistfake.ValidKey) || strings.Contains(err.Error(), "http") {
		t.Errorf("unreachable: %v (must be ErrUnavailable and show no URL or key)", err)
	}
}

// The answer's shape is not documented, so the parser is lenient.
func TestParsesDifferentShapes(t *testing.T) {
	for name, body := range map[string]string{
		"top-level ids": `[{"tmdbid": 5, "imdbid": "tt5", "ratings": [{"source":"imdb","value":"7.5","votes":"100"}]}]`,
		"wrapped":       `{"movies": [{"ids": {"tmdb": "5", "imdb": "tt5"}, "ratings": [{"source":"imdb","value":7.5,"votes":100,"url":null}]}]}`,
		"extras":        `[{"ids": {"tmdb": 5, "imdb": "tt5", "trakt": 9}, "title":"x", "ratings": [{"source":"imdb","value":7.5,"votes":100,"popular":1},{"source":"trakt","value":9},{"source":"metacritic","value":null},{"source":"popcorn","value":0}]}, {"ids":{"tmdb":6},"ratings":[]}]`,
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }))
			defer srv.Close()
			got, err := mdblist.New(srv.URL).MovieRatings(context.Background(), mdblistfake.ValidKey, []int{5})
			if err != nil {
				t.Fatal(err)
			}
			m, ok := got[5]
			if !ok || m.IMDbID != "tt5" || len(m.Ratings) != 1 || m.Ratings[0].Value != 7.5 || m.Ratings[0].Votes == nil || *m.Ratings[0].Votes != 100 {
				t.Fatalf("got %+v", got)
			}
			if _, other := got[6]; other {
				t.Error("an item nobody asked for was kept")
			}
		})
	}
	// An answer that is not JSON is the service being unavailable.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("<html>")) }))
	defer srv.Close()
	if _, err := mdblist.New(srv.URL).MovieRatings(context.Background(), mdblistfake.ValidKey, []int{5}); !errors.Is(err, mdblist.ErrUnavailable) {
		t.Errorf("bad body: %v", err)
	}
}

func TestBatchesOf200(t *testing.T) {
	var sizes []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			IDs []int `json:"ids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("request body: %v", err)
		}
		sizes = append(sizes, len(req.IDs))
		_, _ = w.Write([]byte("[]"))
	}))
	defer srv.Close()
	ids := make([]int, 450)
	for i := range ids {
		ids[i] = i + 1
	}
	if _, err := mdblist.New(srv.URL).MovieRatings(context.Background(), mdblistfake.ValidKey, ids); err != nil {
		t.Fatal(err)
	}
	if len(sizes) != 3 || sizes[0] != 200 || sizes[2] != 50 {
		t.Fatalf("request sizes %v, want 200, 200, 50", sizes)
	}
}

func TestRedirectToAnotherHostRefused(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("the redirect was followed")
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusFound)
	}))
	defer srv.Close()
	if err := mdblist.New(srv.URL).CheckKey(context.Background(), mdblistfake.ValidKey); !errors.Is(err, mdblist.ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
}
