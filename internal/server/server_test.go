// API tests: a real server with a real database, driven over HTTP.
package server_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"framepage/internal/server"
	"framepage/internal/testutil"
)

func TestHealth(t *testing.T) {
	env := testutil.New(t)
	resp := env.Do(t, http.MethodGet, "/api/health", nil)
	testutil.ExpectStatus(t, resp, http.StatusOK)
	var body struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	testutil.DecodeJSON(t, resp, &body)
	if body.Status != "ok" || body.Version == "" {
		t.Fatalf("unexpected body: %+v", body)
	}
}

type brokenDB struct{}

func (brokenDB) Ping(context.Context) error { return errors.New("disk on fire") }

func TestHealthDatabaseDown(t *testing.T) {
	srv := httptest.NewServer(server.New(server.Deps{Store: brokenDB{}}))
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	testutil.ExpectStatus(t, resp, http.StatusServiceUnavailable)
	var body struct {
		Error struct{ Code string } `json:"error"`
	}
	testutil.DecodeJSON(t, resp, &body)
	if body.Error.Code != "db_unavailable" {
		t.Fatalf("error code = %q", body.Error.Code)
	}
}

func TestUnknownAPIEndpointIsJSON404(t *testing.T) {
	env := testutil.New(t)
	resp := env.Do(t, http.MethodGet, "/api/does-not-exist", nil)
	testutil.ExpectStatus(t, resp, http.StatusNotFound)
	var body struct {
		Error struct{ Code string } `json:"error"`
	}
	testutil.DecodeJSON(t, resp, &body)
	if body.Error.Code != "not_found" {
		t.Fatalf("error code = %q", body.Error.Code)
	}
}

func TestHealthRejectsWrongMethod(t *testing.T) {
	env := testutil.New(t)
	resp := env.Do(t, http.MethodPost, "/api/health", nil)
	if resp.StatusCode == http.StatusOK {
		t.Fatal("POST /api/health must not succeed")
	}
}

func TestSPAFallbackServesIndex(t *testing.T) {
	env := testutil.New(t)
	for _, path := range []string{"/", "/movies/123", "/settings"} {
		resp := env.Do(t, http.MethodGet, path, nil)
		testutil.ExpectStatus(t, resp, http.StatusOK)
		b, _ := io.ReadAll(resp.Body)
		if !strings.Contains(string(b), `<div id="root">`) {
			t.Fatalf("%s: index.html not served, got %q", path, b)
		}
		if cc := resp.Header.Get("Cache-Control"); cc != "no-cache" {
			t.Fatalf("%s: Cache-Control = %q, want no-cache", path, cc)
		}
	}
}
