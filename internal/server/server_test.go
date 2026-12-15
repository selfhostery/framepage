package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"framepage/internal/anilist"
	"framepage/internal/anilist/anilistfake"
	"framepage/internal/catalog"
	"framepage/internal/config"
	"framepage/internal/images"
	"framepage/internal/mdblist"
	"framepage/internal/mdblist/mdblistfake"
	"framepage/internal/media"
	"framepage/internal/mediaserver/plex/plexfake"
	"framepage/internal/openlibrary"
	"framepage/internal/openlibrary/openlibraryfake"
	"framepage/internal/secret"
	"framepage/internal/store"
	"framepage/internal/tmdb"
	"framepage/internal/tmdb/tmdbfake"

	_ "modernc.org/sqlite" // registers the "sqlite" driver for testEnv.db
)

// newTestServer starts the real handler on a local port with a real SQLite
// database in a temporary folder; both are closed when the test ends.
func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	return newTestEnv(t).srv
}

func newTestServerWith(t *testing.T, st DataStore) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(specChecked(t, New(Deps{Config: config.Config{}, Store: st})))
	t.Cleanup(ts.Close)
	return ts
}

// testEnv is a running test server with its database and a clock the test
// can move forward (the server reads time only through Deps.Now).
type testEnv struct {
	srv   *httptest.Server
	url   *url.URL
	store *store.Store
	// db is a second connection to the same database file, for tests that
	// change data directly (the store has no such methods on purpose).
	db *sql.DB
	// tmdb is the fake TMDB the server talks to; tests never reach the real one.
	tmdb *httptest.Server
	// box opens what the server sealed (the TMDB key at rest).
	box *secret.Box
	// movies is the movie service the server uses (shared with tests that run
	// the ratings job).
	movies *catalog.Service
	// mdblist is the fake MDBList the server's key check talks to.
	mdblist *httptest.Server
	// openLibrary is the fake Open Library (its API and covers); olHook,
	// when set, answers a request to the API first (true: answered).
	openLibrary *httptest.Server
	olCovers    *httptest.Server
	olHook      func(w http.ResponseWriter, r *http.Request) bool
	// aniList is the fake AniList (its GraphQL endpoint and pictures); alHook,
	// when set, answers a request to the endpoint first (true: answered).
	aniList  *httptest.Server
	alImages *httptest.Server
	alHook   func(w http.ResponseWriter, r *http.Request) bool
	// plex is the fake Plex (plex.tv and two servers) at plexSrv; plexHook,
	// when set, answers a request to it first (true: answered).
	plex     *plexfake.Fake
	plexSrv  *httptest.Server
	plexHook func(w http.ResponseWriter, r *http.Request) bool
	// media is the media service the server uses; tests run its sync
	// (SyncDue) themselves.
	media *media.Service
	// dataDir is the server's data folder in the test (key file, downloaded posters).
	dataDir string
	// logs is what the server logged.
	logs lockedBuffer

	mu     sync.Mutex
	offset time.Duration
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	return newTestEnvWith(t, func(s *store.Store) DataStore { return s })
}

// newTestEnvWith is newTestEnv with the store wrapped, e.g. to inject failures.
func newTestEnvWith(t *testing.T, wrap func(*store.Store) DataStore) *testEnv {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	st, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() }) // runs after the server below is closed (cleanups are LIFO)
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	dataDir := t.TempDir()
	box, err := secret.LoadOrCreate(filepath.Join(dataDir, "secret.key"))
	if err != nil {
		t.Fatal(err)
	}
	e := &testEnv{store: st, db: db, tmdb: httptest.NewServer(tmdbfake.Handler()), box: box, dataDir: dataDir}
	t.Cleanup(func() { e.tmdb.Close() })
	e.mdblist = httptest.NewServer(mdblistfake.Handler())
	t.Cleanup(func() { e.mdblist.Close() })
	mdbClient := mdblist.New(e.mdblist.URL)
	e.plex = plexfake.New()
	plexHandler := e.plex.Handler()
	e.plexSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		hook := e.plexHook
		e.mu.Unlock()
		if hook != nil && hook(w, r) {
			return
		}
		plexHandler.ServeHTTP(w, r)
	}))
	t.Cleanup(e.plexSrv.Close)
	olHandler := openlibraryfake.Handler()
	e.openLibrary = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		hook := e.olHook
		e.mu.Unlock()
		if hook != nil && hook(w, r) {
			return
		}
		olHandler.ServeHTTP(w, r)
	}))
	t.Cleanup(e.openLibrary.Close)
	e.olCovers = httptest.NewServer(openlibraryfake.Covers())
	t.Cleanup(e.olCovers.Close)
	alHandler := anilistfake.Handler()
	e.aniList = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		hook := e.alHook
		e.mu.Unlock()
		if hook != nil && hook(w, r) {
			return
		}
		alHandler.ServeHTTP(w, r)
	}))
	t.Cleanup(e.aniList.Close)
	e.alImages = httptest.NewServer(anilistfake.Images())
	t.Cleanup(e.alImages.Close)
	ds := wrap(st)
	e.movies = &catalog.Service{Store: ds, TMDB: tmdb.New(e.tmdb.URL + "/3"), Secrets: box, Now: e.now, MDBList: mdbClient,
		PlexAppURL: e.plexSrv.URL + "/plexapp", OpenLibrary: openlibrary.New(e.openLibrary.URL, "framepage-test").Unlimited(),
		AniList: anilist.New(e.aniList.URL, "framepage-test").Unlimited()}
	e.media = &media.Service{Store: ds, Secrets: box, PlexTVURL: e.plexSrv.URL + "/plextv", PlexAppURL: e.plexSrv.URL + "/plexapp",
		Now: e.now, Matcher: e.movies, Suggester: e.movies}
	e.srv = httptest.NewServer(specChecked(t, New(Deps{
		Config: config.Config{TMDBImageURL: e.tmdb.URL + "/t/p", PlexTVURL: e.plexSrv.URL + "/plextv", PlexAppURL: e.plexSrv.URL + "/plexapp"},
		Store:  ds, Now: e.now, Logger: slog.New(slog.NewTextHandler(&e.logs, nil)),
		TMDB: tmdb.New(e.tmdb.URL + "/3"), Secrets: box, MDBList: mdbClient, Movies: e.movies, Media: e.media,
		Images:      images.New(filepath.Join(dataDir, "images"), e.tmdb.URL+"/t/p").WithCovers(e.olCovers.URL).WithAniList(e.alImages.URL),
		VideoThumbs: images.NewThumbs(filepath.Join(dataDir, "video-thumbs"), e.tmdb.URL+"/yt/vi"),
	})))
	t.Cleanup(e.srv.Close)
	e.url, _ = url.Parse(e.srv.URL)
	return e
}

// lockedBuffer is a buffer the server's handlers may write to at once.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (e *testEnv) now() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return time.Now().Add(e.offset)
}

// advance moves the server's clock forward, e.g. to expire sessions.
func (e *testEnv) advance(d time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.offset += d
}

// brokenStore is a database that doesn't answer.
type brokenStore struct{ DataStore }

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
	if body.Status != "ok" || body.Version != nil {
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

// newPassword returns a random password that meets the rules. Tests never
// write passwords in the code (the repository's "no secrets" check).
func newPassword() string {
	b := make([]byte, 9)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return "Pw-" + base64.RawURLEncoding.EncodeToString(b) + "-7a"
}
