package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

type postersBody struct {
	Posters []struct {
		Path   string `json:"path"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	} `json:"posters"`
	DefaultPath  string `json:"defaultPath"`
	CurrentPath  string `json:"currentPath"`
	ImageBaseURL string `json:"imageBaseUrl"`
}

func (p postersBody) paths() []string {
	out := []string{}
	for _, x := range p.Posters {
		out = append(out, x.Path)
	}
	return out
}

func getPosters(t *testing.T, c *client, id string, lang string) postersBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, fmt.Sprintf("/api/library/%s/posters?lang=%s", id, lang), nil)
	expectStatus(t, resp, http.StatusOK)
	var b postersBody
	decode(t, resp, &b)
	return b
}

type posterSet struct {
	PosterPath   string  `json:"posterPath"`
	PosterCustom bool    `json:"posterCustom"`
	Previous     *string `json:"previous"`
}

func setPoster(t *testing.T, c *client, id string, lang string, path any) posterSet {
	t.Helper()
	resp := c.do(t, http.MethodPut, fmt.Sprintf("/api/library/%s/poster?lang=%s", id, lang), map[string]any{"path": path})
	expectStatus(t, resp, http.StatusOK)
	var b posterSet
	decode(t, resp, &b)
	return b
}

// details is the movie details response: poster and whether it is my own.
func details(t *testing.T, c *client, tmdbID int, lang string) posterSet {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/movies/"+pidOf(tmdbID)+"?lang="+lang, nil)
	expectStatus(t, resp, http.StatusOK)
	var b posterSet
	decode(t, resp, &b)
	return b
}

func libraryPoster(t *testing.T, c *client, lang string) string {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/library?lang="+lang, nil)
	expectStatus(t, resp, http.StatusOK)
	var b struct {
		Items []struct {
			PosterPath string `json:"posterPath"`
		} `json:"items"`
	}
	decode(t, resp, &b)
	if len(b.Items) != 1 {
		t.Fatalf("list: %+v", b)
	}
	return b.Items[0].PosterPath
}

// addEN adds a movie to the library and returns it as the add response shows it in English.
func addEN(t *testing.T, c *client, tmdbID int) movieBody {
	t.Helper()
	resp := c.do(t, http.MethodPost, "/api/library?lang=en", map[string]any{"id": pidOf(tmdbID), "status": "planning"})
	expectStatus(t, resp, http.StatusCreated)
	var m movieBody
	decode(t, resp, &m)
	return m
}

func TestPosterListIsInTheInterfaceLanguage(t *testing.T) {
	_, _, account := movieEnv(t)
	m := addEN(t, account, 157336)

	en := getPosters(t, account, m.ID, "en")
	want := []string{"/interstellar.jpg", "/interstellar-en-2.jpg", "/interstellar-en-3.jpg"}
	if fmt.Sprint(en.paths()) != fmt.Sprint(want) || en.DefaultPath != "/interstellar.jpg" || en.CurrentPath != "/interstellar.jpg" ||
		en.Posters[0].Width == 0 || en.Posters[0].Height == 0 {
		t.Fatalf("en: %+v", en)
	}
	// The picker loads posters straight from TMDB's image server (only the chosen one is saved by us).
	if !strings.HasPrefix(en.ImageBaseURL, "http") || !strings.HasSuffix(en.ImageBaseURL, "/t/p") {
		t.Fatalf("imageBaseUrl = %q", en.ImageBaseURL)
	}
	ru := getPosters(t, account, m.ID, "ru")
	if fmt.Sprint(ru.paths()) != fmt.Sprint([]string{"/interstellar-ru.jpg", "/interstellar-ru-2.jpg"}) || ru.DefaultPath != "/interstellar-ru.jpg" {
		t.Fatalf("ru: %+v", ru)
	}
	// Only the defaults: one poster.
	s := addEN(t, account, 129)
	if one := getPosters(t, account, s.ID, "en"); fmt.Sprint(one.paths()) != "[/spirited.jpg]" {
		t.Fatalf("spirited: %+v", one)
	}
}

func TestChoosingAPoster(t *testing.T) {
	env, _, account := movieEnv(t)
	m := addEN(t, account, 157336)

	if d := details(t, account, 157336, "en"); d.PosterPath != "/interstellar.jpg" || d.PosterCustom {
		t.Fatalf("before: %+v", d)
	}
	if got := setPoster(t, account, m.ID, "en", "/interstellar-en-2.jpg"); got.PosterPath != "/interstellar-en-2.jpg" || !got.PosterCustom {
		t.Fatalf("set: %+v", got)
	}
	// Shown everywhere: details, my library, local search; current is reported by the picker.
	if d := details(t, account, 157336, "en"); d.PosterPath != "/interstellar-en-2.jpg" || !d.PosterCustom {
		t.Fatalf("details: %+v", d)
	}
	if p := libraryPoster(t, account, "en"); p != "/interstellar-en-2.jpg" {
		t.Fatalf("list: %q", p)
	}
	if r := searchLocal(t, account, "interstellar", "en"); len(r) != 1 || r[0].PosterPath != "/interstellar-en-2.jpg" {
		t.Fatalf("search: %+v", r)
	}
	if p := getPosters(t, account, m.ID, "en"); p.CurrentPath != "/interstellar-en-2.jpg" || p.DefaultPath != "/interstellar.jpg" {
		t.Fatalf("picker: %+v", p)
	}
	// Russian is separate.
	if d := details(t, account, 157336, "ru"); d.PosterPath != "/interstellar-ru.jpg" || d.PosterCustom {
		t.Fatalf("ru: %+v", d)
	}
	if p := libraryPoster(t, account, "ru"); p != "/interstellar-ru.jpg" {
		t.Fatalf("ru list: %q", p)
	}
	// Another user sees the default, also for the same movie in their library.
	boris := env.registerAccount(t, "boris@example.com", newPassword())
	if d := details(t, boris, 157336, "en"); d.PosterPath != "/interstellar.jpg" || d.PosterCustom {
		t.Fatalf("boris details: %+v", d)
	}
	if r := searchLocal(t, boris, "interstellar", "en"); len(r) != 1 || r[0].PosterPath != "/interstellar.jpg" {
		t.Fatalf("boris search: %+v", r)
	}
	bm := addEN(t, boris, 157336)
	if bm.PosterPath != "/interstellar.jpg" {
		t.Fatalf("boris add: %+v", bm)
	}
	if p := libraryPoster(t, boris, "en"); p != "/interstellar.jpg" {
		t.Fatalf("boris list: %q", p)
	}
}

func TestPosterBackToDefault(t *testing.T) {
	_, _, account := movieEnv(t)
	m := addEN(t, account, 157336)

	setPoster(t, account, m.ID, "en", "/interstellar-en-3.jpg")
	// null clears the choice.
	if got := setPoster(t, account, m.ID, "en", nil); got.PosterPath != "/interstellar.jpg" || got.PosterCustom {
		t.Fatalf("null: %+v", got)
	}
	if d := details(t, account, 157336, "en"); d.PosterPath != "/interstellar.jpg" || d.PosterCustom {
		t.Fatalf("after null: %+v", d)
	}
	// Choosing the default poster itself is the same as clearing.
	setPoster(t, account, m.ID, "en", "/interstellar-en-3.jpg")
	if got := setPoster(t, account, m.ID, "en", "/interstellar.jpg"); got.PosterPath != "/interstellar.jpg" || got.PosterCustom {
		t.Fatalf("default: %+v", got)
	}
	if d := details(t, account, 157336, "en"); d.PosterCustom {
		t.Fatalf("default must not count as custom: %+v", d)
	}
}

func TestPosterChoiceOnlyWhileInTheLibrary(t *testing.T) {
	_, _, account := movieEnv(t)
	m := addEN(t, account, 157336)
	setPoster(t, account, m.ID, "en", "/interstellar-en-2.jpg")

	resp := account.do(t, http.MethodDelete, fmt.Sprintf("/api/library/%s", m.ID), nil)
	expectStatus(t, resp, http.StatusOK)
	var removed entryBody
	decode(t, resp, &removed)
	// Out of the library: default poster, no change or picker possible.
	if d := details(t, account, 157336, "en"); d.PosterPath != "/interstellar.jpg" || d.PosterCustom {
		t.Fatalf("removed: %+v", d)
	}
	if r := searchLocal(t, account, "interstellar", "en"); len(r) != 1 || r[0].PosterPath != "/interstellar.jpg" {
		t.Fatalf("search after remove: %+v", r)
	}
	expectError(t, account.do(t, http.MethodPut, fmt.Sprintf("/api/library/%s/poster?lang=en", m.ID), map[string]any{"path": nil}),
		http.StatusNotFound, "not_in_library")
	expectError(t, account.do(t, http.MethodGet, fmt.Sprintf("/api/library/%s/posters?lang=en", m.ID), nil),
		http.StatusNotFound, "not_in_library")

	// Undo of the removal brings the poster back.
	expectStatus(t, account.do(t, http.MethodPost, fmt.Sprintf("/api/library/%s/restore", m.ID), removed), http.StatusCreated)
	if d := details(t, account, 157336, "en"); d.PosterPath != "/interstellar-en-2.jpg" || !d.PosterCustom {
		t.Fatalf("restored: %+v", d)
	}
	// So does adding the movie again.
	expectStatus(t, account.do(t, http.MethodDelete, fmt.Sprintf("/api/library/%s", m.ID), nil), http.StatusOK)
	if again := addEN(t, account, 157336); again.PosterPath != "/interstellar-en-2.jpg" {
		t.Fatalf("add again: %+v", again)
	}
}

func TestPosterEndpointsErrors(t *testing.T) {
	env, admin, account := movieEnv(t)
	m := addEN(t, account, 157336)
	path := fmt.Sprintf("/api/library/%s/poster", m.ID)

	bad := []map[string]any{
		{"path": "a.jpg"},
		{"path": "/dir/a.jpg"},
		{"path": "/a.gif"},
		{"path": "/a b.jpg"},
		{"path": "http://x.example/a.jpg"},
		{"path": "/../a.jpg"},
		{"path": ""},
	}
	for _, body := range bad {
		e := expectError(t, account.do(t, http.MethodPut, path+"?lang=en", body), http.StatusUnprocessableEntity, "validation_failed")
		if _, ok := e.Fields["path"]; !ok {
			t.Fatalf("%v: fields = %v, want path", body, e.Fields)
		}
	}
	// Leaving "path" out must not clear the choice: it is `required`.
	setPoster(t, account, m.ID, "en", "/kept.jpg")
	e := expectError(t, account.do(t, http.MethodPut, path+"?lang=en", map[string]any{}), http.StatusUnprocessableEntity, "validation_failed")
	if e.Fields["path"] != "required" {
		t.Fatalf("fields = %v, want path: required", e.Fields)
	}
	if got := getPosters(t, account, m.ID, "en"); got.CurrentPath != "/kept.jpg" {
		t.Fatalf("the choice was changed by a request without path: %q", got.CurrentPath)
	}
	// TMDB does not list /kept.jpg, but it is the current poster: the picker still offers (and so can mark) it.
	if got := getPosters(t, account, m.ID, "en"); fmt.Sprint(got.paths()) != "[/interstellar.jpg /kept.jpg /interstellar-en-2.jpg /interstellar-en-3.jpg]" {
		t.Fatalf("a saved poster TMDB does not list is missing from the options: %v", got.paths())
	}
	for _, p := range []string{"/a.jpg", "/a_b-c.png", "/ABC123.jpeg"} {
		setPoster(t, account, m.ID, "en", p)
	}
	// Only names the image cache can serve: no dots but the extension's, at most 100 characters, no folders.
	for _, p := range []string{"/a_b-c.1.png", "/" + strings.Repeat("a", 101) + ".jpg", "/a/b.jpg", "a.jpg"} {
		resp := account.do(t, http.MethodPut, path+"?lang=en", map[string]any{"path": p})
		if e := expectError(t, resp, http.StatusUnprocessableEntity, "validation_failed"); e.Fields["path"] != "invalid" {
			t.Fatalf("%q: fields = %v, want path: invalid", p, e.Fields)
		}
	}
	setPoster(t, account, m.ID, "en", "/"+strings.Repeat("a", 100)+".jpg")
	// A missing or unknown ?lang is not an error: the account's language is used (here none is saved: English).
	for _, q := range []string{"", "?lang=de"} {
		resp := account.do(t, http.MethodGet, fmt.Sprintf("/api/library/%s/posters%s", m.ID, q), nil)
		expectStatus(t, resp, http.StatusOK)
	}

	// Someone else's movie, an unknown id and a guest.
	boris := env.registerAccount(t, "boris@example.com", newPassword())
	expectError(t, boris.do(t, http.MethodPut, path+"?lang=en", map[string]any{"path": "/a.jpg"}), http.StatusNotFound, "not_in_library")
	expectError(t, boris.do(t, http.MethodGet, fmt.Sprintf("/api/library/%s/posters?lang=en", m.ID), nil), http.StatusNotFound, "not_in_library")
	expectError(t, account.do(t, http.MethodPut, "/api/library/999999/poster?lang=en", map[string]any{"path": nil}), http.StatusNotFound, "not_in_library")
	guest := env.newClient()
	expectError(t, guest.do(t, http.MethodGet, fmt.Sprintf("/api/library/%s/posters?lang=en", m.ID), nil), http.StatusUnauthorized, "unauthenticated")
	expectError(t, guest.do(t, http.MethodPut, path+"?lang=en", map[string]any{"path": nil}), http.StatusUnauthorized, "unauthenticated")

	// Picking a poster needs no TMDB key; listing the posters does.
	expectStatus(t, admin.do(t, http.MethodDelete, "/api/admin/tmdb", nil), http.StatusNoContent)
	setPoster(t, account, m.ID, "en", "/interstellar-en-2.jpg")
	expectError(t, account.do(t, http.MethodGet, fmt.Sprintf("/api/library/%s/posters?lang=en", m.ID), nil), http.StatusConflict, "tmdb_key_missing")
}

// The answer carries the own poster this write replaced (null: the default).
func TestSetPosterReportsReplacedChoice(t *testing.T) {
	_, _, account := movieEnv(t)
	m := addEN(t, account, 157336)
	str := func(p *string) string {
		if p == nil {
			return "<null>"
		}
		return *p
	}
	for i, step := range []struct {
		path any
		want string
	}{
		{"/interstellar-en-2.jpg", "<null>"},
		{"/interstellar-en-3.jpg", "/interstellar-en-2.jpg"},
		{nil, "/interstellar-en-3.jpg"},
		{nil, "<null>"},
	} {
		if got := setPoster(t, account, m.ID, "en", step.path); str(got.Previous) != step.want {
			t.Fatalf("step %d: previous = %s, want %s", i, str(got.Previous), step.want)
		}
	}
}
