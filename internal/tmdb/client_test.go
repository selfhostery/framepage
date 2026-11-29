package tmdb_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"framepage/internal/tmdb"
	"framepage/internal/tmdb/tmdbfake"
)

func TestDetectFormat(t *testing.T) {
	cases := map[string]tmdb.KeyFormat{
		tmdbfake.ValidToken:                   tmdb.FormatToken,
		"  " + tmdbfake.ValidAPIKey + "\n":    tmdb.FormatAPIKey,
		strings.ToUpper(tmdbfake.ValidAPIKey): tmdb.FormatAPIKey,
	}
	for k, want := range cases {
		if got, err := tmdb.DetectFormat(k); err != nil || got != want {
			t.Errorf("%q: got %q %v, want %q", k, got, err, want)
		}
	}
	notHex := strings.Repeat("a", 31) + "g"
	for _, bad := range []string{
		"", "hello", "eyJ.only-one-dot", notHex,
		tmdbfake.ValidAPIKey[:16],  // too short
		tmdbfake.ValidAPIKey + "0", // too long
		"Bearer " + tmdbfake.ValidToken,
	} {
		if _, err := tmdb.DetectFormat(bad); !errors.Is(err, tmdb.ErrBadFormat) {
			t.Errorf("%q: err = %v, want ErrBadFormat", bad, err)
		}
	}
}

func TestCheckKey(t *testing.T) {
	srv := httptest.NewServer(tmdbfake.Handler())
	defer srv.Close()
	c := tmdb.New(srv.URL + "/3/") // a trailing slash is tolerated
	ctx := context.Background()

	if f, err := c.CheckKey(ctx, tmdbfake.ValidToken); err != nil || f != tmdb.FormatToken {
		t.Fatalf("token: %q %v", f, err)
	}
	if f, err := c.CheckKey(ctx, " "+tmdbfake.ValidAPIKey+" "); err != nil || f != tmdb.FormatAPIKey {
		t.Fatalf("api key: %q %v", f, err)
	}
	cases := map[string]error{
		tmdbfake.RejectedAPIKey: tmdb.ErrRejected,
		tmdbfake.BrokenAPIKey:   tmdb.ErrUnavailable,
		tmdbfake.BusyAPIKey:     tmdb.ErrRateLimited,
		"not a key":             tmdb.ErrBadFormat,
	}
	for k, want := range cases {
		if _, err := c.CheckKey(ctx, k); !errors.Is(err, want) {
			t.Errorf("%q: err = %v, want %v", k, err, want)
		}
	}
}

func TestCheckKeyServerDown(t *testing.T) {
	srv := httptest.NewServer(tmdbfake.Handler())
	url := srv.URL
	srv.Close()
	_, err := tmdb.New(url+"/3").CheckKey(context.Background(), tmdbfake.ValidAPIKey)
	if !errors.Is(err, tmdb.ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
	if strings.Contains(err.Error(), tmdbfake.ValidAPIKey) {
		t.Fatal("error message must not contain the key")
	}
}

// Errors never repeat the key (an API key travels in the URL, which Go
// would print in a transport error).
func TestCheckKeyErrorsNeverContainTheKey(t *testing.T) {
	srv := httptest.NewServer(tmdbfake.Handler())
	defer srv.Close()
	c := tmdb.New(srv.URL + "/3")
	for _, k := range []string{tmdbfake.RejectedAPIKey, tmdbfake.BrokenAPIKey, tmdbfake.BusyAPIKey} {
		_, err := c.CheckKey(context.Background(), k)
		if err == nil || strings.Contains(err.Error(), k) {
			t.Errorf("err = %v must exist and not contain the key", err)
		}
	}
}

// The key travels with the request, so a redirect to another address is
// refused and the other address never sees the key.
func TestNoRedirectToAnotherAddress(t *testing.T) {
	var reached atomic.Int64
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached.Add(1)
	}))
	defer other.Close()
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	}))
	defer first.Close()
	if _, err := tmdb.New(first.URL+"/3").CheckKey(context.Background(), tmdbfake.ValidToken); err == nil {
		t.Fatal("a redirect to another address must fail the check")
	}
	if n := reached.Load(); n != 0 {
		t.Fatalf("the other address was reached %d times", n)
	}
}
