// Package testutil starts a complete Framepage server for API tests: real
// HTTP handler, real SQLite in a temp folder, fake TMDB. Each test gets its
// own isolated instance.
package testutil

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"framepage/internal/config"
	"framepage/internal/server"
	"framepage/internal/store"
	"framepage/internal/tmdb/tmdbfake"
)

// IndexHTML is the stand-in web UI served by test instances.
const IndexHTML = `<!doctype html><title>Framepage test</title><div id="root"></div>`

// Env is one running test instance.
type Env struct {
	URL    string // base URL of the Framepage server
	TMDB   string // base URL of the fake TMDB API (…/3)
	Store  *store.Store
	Client *http.Client
}

// New starts an instance and stops it when the test ends.
func New(t testing.TB) *Env {
	t.Helper()
	dir := t.TempDir()

	fake := httptest.NewServer(tmdbfake.Handler())
	t.Cleanup(fake.Close)

	st, err := store.Open(context.Background(), filepath.Join(dir, "framepage.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { st.Close() }) // runs before TempDir removal (cleanups are LIFO)

	cfg := config.Config{Addr: "127.0.0.1:0", DataDir: dir, TMDBAPIURL: fake.URL + "/3"}
	h := server.New(server.Deps{
		Config: cfg,
		Store:  st,
		Web:    fstest.MapFS{"index.html": {Data: []byte(IndexHTML)}},
	})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	return &Env{URL: srv.URL, TMDB: cfg.TMDBAPIURL, Store: st, Client: srv.Client()}
}

// Do sends a request with an optional JSON body and returns the response.
func (e *Env) Do(t testing.TB, method, path string, body any) *http.Response {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r = strings.NewReader(string(b))
	}
	req, err := http.NewRequest(method, e.URL+path, r)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := e.Client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// DecodeJSON reads a JSON response body into out, failing the test on error.
func DecodeJSON(t testing.TB, resp *http.Response, out any) {
	t.Helper()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		t.Fatalf("decode JSON: %v", err)
	}
}

// ExpectStatus fails the test when the response status differs.
func ExpectStatus(t testing.TB, resp *http.Response, want int) {
	t.Helper()
	if resp.StatusCode != want {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("%s %s: status = %d, want %d; body: %s", resp.Request.Method, resp.Request.URL.Path, resp.StatusCode, want, b)
	}
}
