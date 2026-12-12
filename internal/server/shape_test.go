package server

import (
	"context"
	"net/http"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"framepage/internal/store"
	"framepage/internal/version"
)

// rawJSON decodes an answer into plain maps, so a test sees exactly which keys
// are there (a struct would hide a missing key as a zero value).
func rawJSON(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	var m map[string]any
	decode(t, resp, &m)
	return m
}

func keysOf(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func wantKeys(t *testing.T, what string, m map[string]any, want ...string) {
	t.Helper()
	sort.Strings(want)
	if got := keysOf(m); !slices.Equal(got, want) {
		t.Fatalf("%s: keys = %v, want %v", what, got, want)
	}
}

var (
	entryKeys   = []string{"status", "rating", "addedAt", "updatedAt"}
	summaryKeys = []string{"id", "title", "originalTitle", "year", "posterPath", "entry"}
	detailKeys  = append([]string{"tmdbId", "releaseDate", "runtime", "genres", "categories", "categoriesManual", "countries", "overview",
		"backdropPath", "voteAverage", "voteCount", "imdbId", "ratings", "posterCustom", "cast", "makers", "castCount", "crewCount", "franchise",
		"originalLanguage", "budget", "revenue", "companies", "release", "trailer", "videoCount", "onServers", "serverRating", "serverProgress", "watches", "suggestions"}, summaryKeys...)
)

// checkEntryField checks the "entry" of a movie object: null, or exactly the
// four entry fields.
func checkEntryField(t *testing.T, what string, movie map[string]any, inLibrary bool) {
	t.Helper()
	e, ok := movie["entry"]
	if !ok {
		t.Fatalf("%s: no entry key: %v", what, movie)
	}
	if !inLibrary {
		if e != nil {
			t.Fatalf("%s: entry = %v, want null", what, e)
		}
		return
	}
	em, ok := e.(map[string]any)
	if !ok {
		t.Fatalf("%s: entry = %v, want an object", what, e)
	}
	wantKeys(t, what+" entry", em, entryKeys...)
}

func TestGetMeIsTheRouteAndTheOldOneIsGone(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	u := getMe(t, admin)
	if u.Email != adminEmail || u.Role != "admin" {
		t.Fatalf("me = %+v", u)
	}
	expectError(t, env.newClient().do(t, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")
	expectError(t, admin.do(t, http.MethodGet, "/api/auth/me", nil), http.StatusNotFound, "not_found")
}

// ?lang is the one way to ask for a language; when it is missing or unknown the
// account's saved language is used, else English.
func TestLangDefaultsToTheAccountsLanguage(t *testing.T) {
	_, _, account := movieEnv(t)
	titles := func(q string) []string {
		out := []string{}
		for _, path := range []string{"/api/search?q=interstellar&", "/api/library?", "/api/movies/" + pidOf(157336) + "?"} {
			resp := account.do(t, http.MethodGet, path+q, nil)
			expectStatus(t, resp, http.StatusOK)
			var m map[string]any
			decode(t, resp, &m)
			switch {
			case m["results"] != nil:
				out = append(out, m["results"].([]any)[0].(map[string]any)["title"].(string))
			case m["items"] != nil:
				items := m["items"].([]any)
				if len(items) == 0 {
					out = append(out, "<empty>")
				} else {
					out = append(out, items[0].(map[string]any)["title"].(string))
				}
			default:
				out = append(out, m["title"].(string))
			}
		}
		return out
	}
	addToLibrary(t, account, 157336, "planning", http.StatusCreated)

	// No saved language: English.
	if got := titles(""); !slices.Equal(got, []string{"Interstellar", "Interstellar", "Interstellar"}) {
		t.Fatalf("no lang, no locale: %v", got)
	}
	expectStatus(t, patchMe(t, account, map[string]string{"locale": "ru"}), http.StatusOK)
	for _, q := range []string{"", "lang=", "lang=de", "lang=RU"} {
		if got := titles(q); !slices.Equal(got, []string{"Интерстеллар", "Интерстеллар", "Интерстеллар"}) {
			t.Fatalf("?%s with locale ru: %v", q, got)
		}
	}
	// An explicit ?lang wins over the account.
	if got := titles("lang=en"); !slices.Equal(got, []string{"Interstellar", "Interstellar", "Interstellar"}) {
		t.Fatalf("lang=en with locale ru: %v", got)
	}

	// Adding: the answer is in the account's language, ?lang overrides it.
	expectStatus(t, account.do(t, http.MethodDelete, "/api/library/"+pidOf(157336), nil), http.StatusOK)
	resp := account.do(t, http.MethodPost, "/api/library", map[string]any{"id": pidOf(157336), "status": "planning"})
	expectStatus(t, resp, http.StatusCreated)
	var m movieBody
	decode(t, resp, &m)
	if m.Title != "Интерстеллар" {
		t.Fatalf("add without lang: %q", m.Title)
	}
	// The poster choice is for the language the same rule picks.
	set := setPosterNoLang(t, account, pidOf(157336), "/interstellar-ru-2.jpg")
	if !set.PosterCustom {
		t.Fatalf("choice: %+v", set)
	}
	if d := details(t, account, 157336, "ru"); !d.PosterCustom || d.PosterPath != "/interstellar-ru-2.jpg" {
		t.Fatalf("ru details: %+v", d)
	}
	if d := details(t, account, 157336, "en"); d.PosterCustom {
		t.Fatalf("the english poster must not change: %+v", d)
	}
	if got := getPostersNoLang(t, account, pidOf(157336)); got.CurrentPath != "/interstellar-ru-2.jpg" {
		t.Fatalf("posters without lang: %+v", got)
	}
}

func setPosterNoLang(t *testing.T, c *client, id, path string) posterSet {
	t.Helper()
	resp := c.do(t, http.MethodPut, "/api/library/"+id+"/poster", map[string]any{"path": path})
	expectStatus(t, resp, http.StatusOK)
	var b posterSet
	decode(t, resp, &b)
	return b
}

func getPostersNoLang(t *testing.T, c *client, id string) postersBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/library/"+id+"/posters", nil)
	expectStatus(t, resp, http.StatusOK)
	var b postersBody
	decode(t, resp, &b)
	return b
}

// Every movie object has the same fields, with the user's library entry nested in
// "entry" (null when the movie is not in their library).
func TestEntryIsNestedInEveryMovieAnswer(t *testing.T) {
	_, _, account := movieEnv(t)
	id := pidOf(157336)

	check := func(inLibrary bool) {
		t.Helper()
		// Local search
		resp := account.do(t, http.MethodGet, "/api/search?q=interstellar&lang=en", nil)
		expectStatus(t, resp, http.StatusOK)
		rows := rawJSON(t, resp)["results"].([]any)
		if len(rows) != 1 {
			t.Fatalf("local search: %v", rows)
		}
		row := rows[0].(map[string]any)
		wantKeys(t, "local search row", row, append([]string{"type"}, summaryKeys...)...)
		checkEntryField(t, "local search row", row, inLibrary)

		// TMDB search
		resp = account.do(t, http.MethodGet, "/api/search/tmdb?q=interstellar&lang=en", nil)
		expectStatus(t, resp, http.StatusOK)
		rows = rawJSON(t, resp)["results"].([]any)
		if len(rows) != 1 {
			t.Fatalf("tmdb search: %v", rows)
		}
		row = rows[0].(map[string]any)
		wantKeys(t, "tmdb search row", row, append([]string{"voteAverage", "type"}, summaryKeys...)...)
		checkEntryField(t, "tmdb search row", row, inLibrary)

		// Detail
		resp = account.do(t, http.MethodGet, "/api/movies/"+id+"?lang=en", nil)
		expectStatus(t, resp, http.StatusOK)
		d := rawJSON(t, resp)
		wantKeys(t, "detail", d, detailKeys...)
		checkEntryField(t, "detail", d, inLibrary)

		// List
		resp = account.do(t, http.MethodGet, "/api/library?lang=en", nil)
		expectStatus(t, resp, http.StatusOK)
		items := rawJSON(t, resp)["items"].([]any)
		if inLibrary != (len(items) == 1) {
			t.Fatalf("list: %v", items)
		}
		for _, it := range items {
			wantKeys(t, "list item", it.(map[string]any), append(slices.Clone(summaryKeys), "categories", "onServer", "serverProgress")...)
			checkEntryField(t, "list item", it.(map[string]any), true)
		}
	}

	// Make the movie known to the catalog, and not in the library.
	expectStatus(t, account.do(t, http.MethodGet, "/api/movies/"+id, nil), http.StatusOK)
	check(false)

	resp := account.do(t, http.MethodPost, "/api/library?lang=en", map[string]any{"id": id, "status": "planning"})
	expectStatus(t, resp, http.StatusCreated)
	added := rawJSON(t, resp)
	wantKeys(t, "add answer", added, summaryKeys...)
	checkEntryField(t, "add answer", added, true)
	check(true)

	// Adding again answers 200 with the same shape.
	resp = account.do(t, http.MethodPost, "/api/library?lang=en", map[string]any{"id": id, "status": "dropped"})
	expectStatus(t, resp, http.StatusOK)
	again := rawJSON(t, resp)
	wantKeys(t, "re-add answer", again, summaryKeys...)
	if again["entry"].(map[string]any)["status"] != "planning" {
		t.Fatalf("re-add: %v", again)
	}

	// PATCH, DELETE and restore answer with the entry itself.
	path := "/api/library/" + id
	for _, step := range []struct {
		method, path string
		body         any
		status       int
	}{
		{http.MethodPatch, path, map[string]any{"status": "completed", "rating": 8}, http.StatusOK},
		{http.MethodDelete, path, nil, http.StatusOK},
	} {
		resp = account.do(t, step.method, step.path, step.body)
		expectStatus(t, resp, step.status)
		e := rawJSON(t, resp)
		wantKeys(t, step.method+" answer", e, entryKeys...)
		if step.method == http.MethodDelete {
			resp = account.do(t, http.MethodPost, path+"/restore", e)
			expectStatus(t, resp, http.StatusCreated)
			wantKeys(t, "restore answer", rawJSON(t, resp), entryKeys...)
		}
	}
	// The old way to restore is gone.
	expectError(t, account.do(t, http.MethodPut, path, map[string]any{"status": "planning"}), http.StatusNotFound, "not_found")
	// Restoring never replaces an entry.
	expectError(t, account.do(t, http.MethodPost, path+"/restore", map[string]any{"status": "dropped"}), http.StatusConflict, "already_in_library")
}

// A field of an answer is always there; what is not known is null.
func TestMovieDetailsHaveEveryFieldAndNullWhenUnknown(t *testing.T) {
	env, _, account := movieEnv(t)
	// A movie with almost nothing known, as an import may leave it.
	bare, err := env.store.UpsertTitle(context.Background(), store.Title{
		Type: store.TitleTypeMovie, TMDBID: 4242, OriginalTitle: "Bare",
		Texts: map[string]store.TitleText{"en": {Title: "Bare"}},
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	resp := account.do(t, http.MethodGet, "/api/movies/"+bare.PublicID+"?lang=ru", nil)
	expectStatus(t, resp, http.StatusOK)
	d := rawJSON(t, resp)
	wantKeys(t, "bare detail", d, detailKeys...)
	for _, k := range []string{"year", "releaseDate", "runtime", "overview", "backdropPath", "voteAverage", "voteCount", "imdbId", "entry", "serverRating", "serverProgress"} {
		if v, ok := d[k]; !ok || v != nil {
			t.Fatalf("%s = %v (present %v), want null", k, v, ok)
		}
	}
	for _, k := range []string{"genres", "countries", "cast", "makers"} {
		if l, ok := d[k].([]any); !ok || len(l) != 0 {
			t.Fatalf("%s = %#v, want []", k, d[k])
		}
	}
	if d["castCount"] != float64(0) || d["crewCount"] != float64(0) {
		t.Fatalf("counts of a movie without credits: %v / %v", d["castCount"], d["crewCount"])
	}
	if d["posterCustom"] != false || d["posterPath"] != "" || d["tmdbId"] != float64(4242) {
		t.Fatalf("bare detail: %v", d)
	}
	// A known movie has real values in the same keys.
	resp = account.do(t, http.MethodGet, "/api/movies/"+pidOf(157336)+"?lang=en", nil)
	expectStatus(t, resp, http.StatusOK)
	full := rawJSON(t, resp)
	wantKeys(t, "full detail", full, detailKeys...)
	if full["runtime"] == nil || full["overview"] == nil || full["releaseDate"] == nil {
		t.Fatalf("full detail: %v", full)
	}
	cast := full["cast"].([]any)[0].(map[string]any)
	wantKeys(t, "cast", cast, "person", "character")
	wantKeys(t, "cast person", cast["person"].(map[string]any), "id", "name", "profilePath")
	maker := full["makers"].([]any)[0].(map[string]any)
	wantKeys(t, "maker", maker, "person", "jobs")
	wantKeys(t, "maker person", maker["person"].(map[string]any), "id", "name", "profilePath")
}

func TestAdminTMDBKeyFieldsAreNullWithoutAKey(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	resp := admin.do(t, http.MethodGet, "/api/admin/tmdb", nil)
	expectStatus(t, resp, http.StatusOK)
	m := rawJSON(t, resp)
	wantKeys(t, "no key", m, "configured", "format", "last4", "checkedAt")
	if m["configured"] != false || m["format"] != nil || m["last4"] != nil || m["checkedAt"] != nil {
		t.Fatalf("no key: %v", m)
	}
	withMovieKey(t, admin)
	m = rawJSON(t, admin.do(t, http.MethodGet, "/api/admin/tmdb", nil))
	wantKeys(t, "key set", m, "configured", "format", "last4", "checkedAt")
	if m["configured"] != true || m["format"] == nil || m["last4"] == nil || m["checkedAt"] == nil {
		t.Fatalf("key set: %v", m)
	}
}

func TestPatchWithNullStatusIsRefused(t *testing.T) {
	_, _, account := movieEnv(t)
	m := addToLibrary(t, account, 157336, "planning", http.StatusCreated)
	for _, body := range []string{`{"status":null}`, `{"status":null,"rating":null}`} {
		e := expectError(t, account.do(t, http.MethodPatch, "/api/library/"+m.ID, body), http.StatusUnprocessableEntity, "validation_failed")
		if e.Fields["status"] != "invalid" {
			t.Fatalf("%s: fields = %v, want status: invalid", body, e.Fields)
		}
	}
	// A null rating alone still clears the rating.
	patchEntry(t, account, m.ID, map[string]any{"status": "completed", "rating": 8}, http.StatusOK)
	if e := patchEntry(t, account, m.ID, `{"rating":null}`, http.StatusOK); e.Rating != nil || e.Status != "completed" {
		t.Fatalf("clear rating: %+v", e)
	}
}

// A password longer than any that can be set is not hashed; it is refused like a
// wrong one and the attempt counts.
func TestLoginWithAnOverlongPassword(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setMaxAttempts(t, admin, 3)
	c := env.newClient()
	long := strings.Repeat("Aa1!", passwordMax/4+1) // 260 characters
	if len(long) <= passwordMax {
		t.Fatal("test password is not long enough")
	}

	wrong := expectError(t, c.login(t, adminEmail, wrongPassword), http.StatusUnauthorized, "invalid_credentials")
	for _, email := range []string{adminEmail, "nobody@example.com", adminEmail} {
		e := expectError(t, c.login(t, email, long), http.StatusUnauthorized, "invalid_credentials")
		if e.Message != wrong.Message {
			t.Fatalf("message = %q, want the one of a wrong password %q", e.Message, wrong.Message)
		}
	}
	if c.cookie(sessionCookie) != nil {
		t.Fatal("an overlong password must not sign in")
	}
	// Three attempts (one wrong, two overlong) have been counted for the administrator's e-mail: locked now.
	expectLocked(t, c.login(t, adminEmail, adminPassword), 15*60)
}

func sessionOf(t *testing.T, c *client) string {
	t.Helper()
	ck := c.cookie(sessionCookie)
	if ck == nil {
		t.Fatal("no session cookie")
	}
	return ck.Value
}

// withSession is a client that only carries the given session token.
func (e *testEnv) withSession(token string) *client {
	c := e.newClient()
	c.http.Jar.SetCookies(e.url, []*http.Cookie{{Name: sessionCookie, Value: token, Path: "/"}})
	return c
}

// Signing in on a browser that already has a session ends that old session.
func TestNewSignInReplacesTheBrowsersOldSession(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setRegistration(t, admin, true)

	// Login.
	c := env.newClient()
	expectStatus(t, c.login(t, adminEmail, adminPassword), http.StatusOK)
	old := sessionOf(t, c)
	expectStatus(t, env.withSession(old).do(t, http.MethodGet, "/api/me", nil), http.StatusOK)
	expectStatus(t, c.login(t, adminEmail, adminPassword), http.StatusOK)
	fresh := sessionOf(t, c)
	if fresh == old {
		t.Fatal("a new session must have a new token")
	}
	expectError(t, env.withSession(old).do(t, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")
	expectStatus(t, c.do(t, http.MethodGet, "/api/me", nil), http.StatusOK)
	// Other browsers' sessions stay.
	other := env.newClient()
	expectStatus(t, other.login(t, adminEmail, adminPassword), http.StatusOK)
	expectStatus(t, c.login(t, adminEmail, adminPassword), http.StatusOK)
	expectStatus(t, other.do(t, http.MethodGet, "/api/me", nil), http.StatusOK)

	// Register on a browser that is signed in.
	before := sessionOf(t, c)
	expectStatus(t, c.do(t, http.MethodPost, "/api/register", anna), http.StatusCreated)
	expectError(t, env.withSession(before).do(t, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")
	if getMe(t, c).Email != annaEmail {
		t.Fatal("the browser must now be signed in as the new user")
	}
}

func TestSetupReplacesAStaleSession(t *testing.T) {
	env := newTestEnv(t)
	c := env.newClient()
	// A cookie for a session that doesn't exist (or one deleted already) is harmless.
	c.http.Jar.SetCookies(env.url, []*http.Cookie{{Name: sessionCookie, Value: "stale", Path: "/"}})
	expectStatus(t, c.do(t, http.MethodPost, "/api/setup", map[string]string{"email": adminEmail, "password": adminPassword}), http.StatusCreated)
	if sessionOf(t, c) == "stale" || getMe(t, c).Role != "admin" {
		t.Fatal("setup must sign the browser in with a new session")
	}
}

func TestHealthTellsTheVersionOnlyToASignedInUser(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)

	anon := rawJSON(t, env.newClient().do(t, http.MethodGet, "/api/health", nil))
	wantKeys(t, "anonymous health", anon, "status", "version")
	if anon["status"] != "ok" || anon["version"] != nil {
		t.Fatalf("anonymous health = %v", anon)
	}
	in := rawJSON(t, admin.do(t, http.MethodGet, "/api/health", nil))
	if in["status"] != "ok" || in["version"] != version.Version {
		t.Fatalf("signed-in health = %v", in)
	}
}
