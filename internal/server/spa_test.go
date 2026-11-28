package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// A tiny built web app, like Vite's output.
var builtWeb = fstest.MapFS{
	"index.html":          {Data: []byte("<!doctype html><title>Framepage</title>")},
	"favicon.svg":         {Data: []byte("<svg/>")},
	"assets/app-1a2b.js":  {Data: []byte("console.log(1)")},
	"assets/app-1a2b.css": {Data: []byte("body{}")},
}

func newWebServer(t *testing.T, web *fstest.MapFS) *httptest.Server {
	t.Helper()
	d := Deps{Store: brokenStore{}}
	if web != nil {
		d.Web = *web
	}
	ts := httptest.NewServer(New(d))
	t.Cleanup(ts.Close)
	return ts
}

func body(t *testing.T, resp *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The start page and any page address get index.html, never cached,
// so the app's own routing works and new releases are picked up.
func TestWebAppPagesGetIndex(t *testing.T) {
	ts := newWebServer(t, &builtWeb)
	for _, path := range []string{"/", "/index.html", "/movies/157336", "/settings"} {
		resp := get(t, ts, path)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200", path, resp.StatusCode)
		}
		if ct := resp.Header.Get("Content-Type"); ct != "text/html; charset=utf-8" {
			t.Fatalf("%s: Content-Type = %q", path, ct)
		}
		if cc := resp.Header.Get("Cache-Control"); cc != "no-cache" {
			t.Fatalf("%s: Cache-Control = %q, want no-cache", path, cc)
		}
		if b := body(t, resp); !strings.Contains(b, "<title>Framepage</title>") {
			t.Fatalf("%s: body = %q", path, b)
		}
	}
}

// Real files are served as they are; content-hashed assets are cached forever.
func TestWebAppFiles(t *testing.T) {
	ts := newWebServer(t, &builtWeb)

	resp := get(t, ts, "/assets/app-1a2b.js")
	if resp.StatusCode != http.StatusOK || body(t, resp) != "console.log(1)" {
		t.Fatalf("asset: status = %d", resp.StatusCode)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Fatalf("asset Cache-Control = %q", cc)
	}

	resp = get(t, ts, "/favicon.svg")
	if resp.StatusCode != http.StatusOK || body(t, resp) != "<svg/>" {
		t.Fatalf("favicon: status = %d", resp.StatusCode)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "" {
		t.Fatalf("favicon is not content-hashed and must not be cached forever: %q", cc)
	}
}

// The API keeps its own JSON answers; the web app doesn't swallow /api paths.
func TestAPIIsNotTheWebApp(t *testing.T) {
	ts := newWebServer(t, &builtWeb)
	resp := get(t, ts, "/api/nope")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
	var b apiError
	decode(t, resp, &b)
	if b.Error.Code != "not_found" {
		t.Fatalf("body = %+v", b)
	}
}

func TestWebAppOnlyAnswersGetAndHead(t *testing.T) {
	ts := newWebServer(t, &builtWeb)
	resp, err := ts.Client().Post(ts.URL+"/", "text/plain", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") != "GET, HEAD" {
		t.Fatalf("status = %d, Allow = %q", resp.StatusCode, resp.Header.Get("Allow"))
	}
	var e apiError
	decode(t, resp, &e)
	if e.Error.Code != "method_not_allowed" {
		t.Fatalf("body = %+v", e)
	}

	head, err := ts.Client().Head(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer head.Body.Close()
	if head.StatusCode != http.StatusOK {
		t.Fatalf("HEAD status = %d", head.StatusCode)
	}
}

// Before the web app is built (only the placeholder in dist), pages explain what to do, in JSON.
func TestWebAppNotBuilt(t *testing.T) {
	placeholder := fstest.MapFS{".gitkeep": {}}
	for name, ts := range map[string]*httptest.Server{
		"placeholder only": newWebServer(t, &placeholder),
		"no web at all":    newWebServer(t, nil),
	} {
		resp := get(t, ts, "/")
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("%s: status = %d, want 404", name, resp.StatusCode)
		}
		var e apiError
		decode(t, resp, &e)
		if e.Error.Code != "web_not_built" || !strings.Contains(e.Error.Message, "npm run build") {
			t.Fatalf("%s: body = %+v", name, e)
		}
	}
}
