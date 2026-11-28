package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"framepage/internal/config"
	"framepage/internal/store"
	"framepage/internal/version"
)

// newTestServer starts the real handler on a local port with a real SQLite
// database in a temporary folder; both are closed when the test ends.
func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return newTestServerWith(t, st)
}

func newTestServerWith(t *testing.T, st Pinger) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(New(Deps{Config: config.Config{}, Store: st}))
	t.Cleanup(ts.Close)
	return ts
}

// brokenStore is a database that doesn't answer.
type brokenStore struct{}

func (brokenStore) Ping(context.Context) error { return errors.New("disk on fire") }

func get(t *testing.T, ts *httptest.Server, path string) *http.Response {
	t.Helper()
	resp, err := ts.Client().Get(ts.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func decode(t *testing.T, resp *http.Response, out any) {
	t.Helper()
	if ct := resp.Header.Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want JSON", ct)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		t.Fatalf("decode body: %v", err)
	}
}

func TestHealth(t *testing.T) {
	resp := get(t, newTestServer(t), "/api/health")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", cc)
	}
	var body healthResponse
	decode(t, resp, &body)
	if body.Status != "ok" || body.Version != version.Version {
		t.Fatalf("body = %+v", body)
	}
}

func TestHealthWhenDatabaseIsDown(t *testing.T) {
	resp := get(t, newTestServerWith(t, brokenStore{}), "/api/health")
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", resp.StatusCode)
	}
	var body apiError
	decode(t, resp, &body)
	if body.Error.Code != "db_unavailable" {
		t.Fatalf("body = %+v", body)
	}
}

func TestUnknownAPIPathIsJSONNotFound(t *testing.T) {
	ts := newTestServer(t)
	for _, path := range []string{"/api/nope", "/api/", "/api/health/extra"} {
		resp := get(t, ts, path)
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("%s: status = %d, want 404", path, resp.StatusCode)
		}
		var body apiError
		decode(t, resp, &body)
		if body.Error.Code != "not_found" || body.Error.Message == "" {
			t.Fatalf("%s: body = %+v", path, body)
		}
	}
}

// A panic in a handler becomes a JSON 500 instead of a dropped connection.
func TestPanicBecomesJSONError(t *testing.T) {
	s := &server{Deps: Deps{Logger: slog.New(slog.DiscardHandler)}}
	h := s.recoverPanics(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/anything", nil))

	resp := rec.Result()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", resp.StatusCode)
	}
	var body apiError
	decode(t, resp, &body)
	if body.Error.Code != "internal" {
		t.Fatalf("body = %+v", body)
	}
}
