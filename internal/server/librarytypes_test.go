package server

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"framepage/internal/mcptools"
	"framepage/internal/store"
)

type libraryTypesBody struct {
	LibraryTypes       []string `json:"libraryTypes"`
	LibraryTypesChosen bool     `json:"libraryTypesChosen"`
}

func libraryTypesOf(t *testing.T, resp *http.Response) libraryTypesBody {
	t.Helper()
	expectStatus(t, resp, http.StatusOK)
	var b libraryTypesBody
	decode(t, resp, &b)
	return b
}

// setLibraryTypes sends the user's library types and checks they were saved.
func setLibraryTypes(t *testing.T, c *client, types ...string) {
	t.Helper()
	b := libraryTypesOf(t, patchMe(t, c, map[string]any{"libraryTypes": types}))
	if !b.LibraryTypesChosen || len(b.LibraryTypes) != len(types) {
		t.Fatalf("library types %v: %+v", types, b)
	}
}

// A new account (the first administrator, a sign-up) holds movies and
// series and is asked what it will hold; the answer replaces the set, keeps
// at least one type and changes no one else.
func TestLibraryTypesChoice(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setRegistration(t, admin, true)
	anna := env.registerAccount(t, annaEmail, annaPassword)
	for name, c := range map[string]*client{"admin": admin, "user": anna} {
		b := libraryTypesOf(t, c.do(t, http.MethodGet, "/api/me", nil))
		if !slices.Equal(b.LibraryTypes, []string{"movie", "series"}) || b.LibraryTypesChosen {
			t.Fatalf("%s: %+v, want movie and series, not chosen", name, b)
		}
	}

	// The answer, unchanged, marks the choice made ("Continue").
	b := libraryTypesOf(t, patchMe(t, anna, map[string]any{"libraryTypes": []string{"series", "movie", "movie"}}))
	if !slices.Equal(b.LibraryTypes, []string{"movie", "series"}) || !b.LibraryTypesChosen {
		t.Fatalf("both: %+v", b)
	}
	b = libraryTypesOf(t, patchMe(t, anna, map[string]any{"libraryTypes": []string{"series"}}))
	if !slices.Equal(b.LibraryTypes, []string{"series"}) {
		t.Fatalf("series only: %+v", b)
	}
	// Sign-in answers with it too.
	if b := libraryTypesOf(t, env.newClient().login(t, annaEmail, annaPassword)); !slices.Equal(b.LibraryTypes, []string{"series"}) || !b.LibraryTypesChosen {
		t.Fatalf("sign-in: %+v", b)
	}

	for _, c := range []struct {
		body any
		want string
	}{
		{map[string]any{"libraryTypes": []string{}}, "required"}, // the last type stays on
		{map[string]any{"libraryTypes": []string{"manga"}}, "not_allowed"},
		{map[string]any{"libraryTypes": []string{"movie", "manga"}}, "not_allowed"},
		{map[string]any{"libraryTypes": []string{"films"}}, "invalid"},
		{map[string]any{"libraryTypes": nil}, "invalid"},
		{map[string]any{"libraryTypes": "movie"}, ""},
	} {
		resp := patchMe(t, anna, c.body)
		if c.want == "" {
			expectError(t, resp, http.StatusBadRequest, "bad_request")
			continue
		}
		if e := expectValidation(t, resp); e["libraryTypes"] != c.want {
			t.Fatalf("%v: %+v, want %s", c.body, e, c.want)
		}
	}
	if b := libraryTypesOf(t, anna.do(t, http.MethodGet, "/api/me", nil)); !slices.Equal(b.LibraryTypes, []string{"series"}) {
		t.Fatalf("after the refusals: %+v", b)
	}
	// The administrator's own choice is untouched.
	if b := libraryTypesOf(t, admin.do(t, http.MethodGet, "/api/me", nil)); len(b.LibraryTypes) != 2 || b.LibraryTypesChosen {
		t.Fatalf("admin: %+v", b)
	}
}

// A type turned off leaves the user's libraries (and so Home, made of the
// libraries), but not the searches: they are of the catalog, every type. The
// administrator's catalog shows everything; turned on again, the library is
// there as it was.
func TestLibraryTypesFilterLibrariesNotSearch(t *testing.T) {
	_, admin, account := movieEnv(t)
	getSeries(t, account, seriesPid(95396), "en")
	addToLibrary(t, account, 157336, "watching", http.StatusCreated)
	expectStatus(t, account.do(t, http.MethodPost, "/api/library", map[string]any{"id": seriesPid(95396), "status": "watching"}), http.StatusCreated)

	type hit struct{ ID, Type string }
	search := func(path string) []hit {
		t.Helper()
		resp := account.do(t, http.MethodGet, path, nil)
		expectStatus(t, resp, http.StatusOK)
		var out struct{ Results []hit }
		decode(t, resp, &out)
		return out.Results
	}
	libraryLen := func(typ string) int {
		t.Helper()
		resp := account.do(t, http.MethodGet, "/api/library?type="+typ, nil)
		expectStatus(t, resp, http.StatusOK)
		var out struct{ Items []hit }
		decode(t, resp, &out)
		return len(out.Items)
	}

	setLibraryTypes(t, account, "movie")
	for _, path := range []string{"/api/search?q=severance", "/api/search?q=severance&type=series"} {
		if got := search(path); len(got) != 1 || got[0].Type != "series" {
			t.Fatalf("%s, series off: %+v", path, got)
		}
	}
	for _, path := range []string{"/api/search/tmdb?q=simpsons", "/api/search/tmdb?q=simpsons&type=series"} {
		if got := search(path); !slices.ContainsFunc(got, func(h hit) bool { return h.Type == "series" }) {
			t.Fatalf("%s, series off: %+v", path, got)
		}
	}
	for _, path := range []string{"/api/library?type=series", "/api/me/media/suggestions?type=series"} {
		if e := expectValidation(t, account.do(t, http.MethodGet, path, nil)); e["type"] != "not_allowed" {
			t.Fatalf("%s: %+v", path, e)
		}
	}
	if n := libraryLen("movie"); n != 1 {
		t.Fatalf("movies: %d", n)
	}

	setLibraryTypes(t, account, "series")
	if got := search("/api/search?q=interstellar&type=movie"); len(got) == 0 || got[0].Type != "movie" {
		t.Fatalf("catalog, movies off: %+v", got)
	}
	// Without type the library is of movies: turned off too.
	for _, path := range []string{"/api/library", "/api/library?type=movie"} {
		if e := expectValidation(t, account.do(t, http.MethodGet, path, nil)); e["type"] != "not_allowed" {
			t.Fatalf("%s: %+v", path, e)
		}
	}
	// The administrator's catalog doesn't depend on anyone's choice, the
	// administrator's own included.
	setLibraryTypes(t, admin, "series")
	if b := adminCatalog(t, admin, ""); b.Total == 0 {
		t.Fatalf("admin catalog of movies: %+v", b)
	}

	// On again: the library as it was.
	setLibraryTypes(t, account, "movie", "series")
	if n, m := libraryLen("movie"), libraryLen("series"); n != 1 || m != 1 {
		t.Fatalf("back on: movies %d, series %d", n, m)
	}
}

// A title of a type the user turned off still opens, with what the library has
// of it, but nothing of the library changes for it: adding, the status and the
// rating, removing and restoring, the poster, ticks. On again, it all works.
func TestLibraryTypesRefuseLibraryChanges(t *testing.T) {
	_, _, account := movieEnv(t)
	sev := seriesPid(95396)
	getSeries(t, account, sev, "en")
	getSeries(t, account, seriesPid(456), "en")
	expectStatus(t, account.do(t, http.MethodPost, "/api/library", map[string]any{"id": sev, "status": "watching"}), http.StatusCreated)
	addToLibrary(t, account, 157336, "watching", http.StatusCreated)

	setLibraryTypes(t, account, "movie")
	refused := []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, "/api/library", map[string]any{"id": seriesPid(456), "status": "planning"}},
		{http.MethodPatch, "/api/library/" + sev, map[string]any{"status": "completed"}},
		{http.MethodPatch, "/api/library/" + sev, map[string]any{"rating": 8}},
		{http.MethodDelete, "/api/library/" + sev, nil},
		{http.MethodPost, "/api/library/" + sev + "/restore", map[string]any{"status": "watching"}},
		{http.MethodPut, "/api/library/" + sev + "/poster", map[string]any{"path": nil}},
		{http.MethodPut, "/api/series/" + sev + "/seasons/1/episodes/1/watched", nil},
		{http.MethodPut, "/api/series/" + sev + "/seasons/1/watched", nil},
		{http.MethodDelete, "/api/series/" + sev + "/seasons/1/watched", nil},
		{http.MethodPost, "/api/series/" + sev + "/watched-up-to", map[string]any{"season": 1, "episode": 2}},
	}
	for _, c := range refused {
		if e := expectValidation(t, account.do(t, c.method, c.path, c.body)); e["type"] != "not_allowed" {
			t.Fatalf("%s %s: %+v", c.method, c.path, e)
		}
	}
	// The page still opens, with the entry as it was.
	resp := account.do(t, http.MethodGet, "/api/series/"+sev, nil)
	expectStatus(t, resp, http.StatusOK)
	var page struct {
		Entry *struct{ Status string } `json:"entry"`
	}
	decode(t, resp, &page)
	if page.Entry == nil || page.Entry.Status != "watching" {
		t.Fatalf("the series page: %+v", page.Entry)
	}
	// Movies are on: their library changes as before.
	expectStatus(t, account.do(t, http.MethodPatch, "/api/library/"+pidOf(157336), map[string]any{"rating": 9}), http.StatusOK)

	setLibraryTypes(t, account, "movie", "series")
	expectStatus(t, account.do(t, http.MethodPatch, "/api/library/"+sev, map[string]any{"rating": 8}), http.StatusOK)
	expectStatus(t, account.do(t, http.MethodPut, "/api/series/"+sev+"/seasons/1/episodes/1/watched", nil), http.StatusOK)
	expectStatus(t, account.do(t, http.MethodPost, "/api/library", map[string]any{"id": seriesPid(456), "status": "planning"}), http.StatusCreated)
}

// Plex's suggestions of a type the user turned off are not listed, counted
// or answered, and the bell doesn't count them; they wait for the type to
// come back.
func TestLibraryTypesFilterSuggestions(t *testing.T) {
	env, _, account := movieEnv(t)
	ctx := context.Background()
	getSeries(t, account, seriesPid(95396), "en")
	expectStatus(t, account.do(t, http.MethodGet, "/api/movies/"+pidOf(157336), nil), http.StatusOK)
	me := getMe(t, account)
	for _, pid := range []string{pidOf(157336), seriesPid(95396)} {
		title, err := env.store.TitleByPublicID(ctx, pid)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := env.store.SaveSuggestion(ctx, store.SuggestionWrite{AccountID: me.ID, TitleID: title.ID, Kind: store.SuggestLibrary,
			Proposal: &store.Suggestion{Status: "watching"}, EventAt: env.now().Add(-time.Hour), Create: true}, env.now()); err != nil {
			t.Fatal(err)
		}
	}
	type page struct {
		AsOf  time.Time `json:"asOf"`
		Total int       `json:"total"`
		Items []struct {
			ID      int64 `json:"id"`
			Version int   `json:"version"`
			Title   struct {
				Type string `json:"type"`
			} `json:"title"`
		} `json:"items"`
	}
	read := func() (page, int) {
		t.Helper()
		resp := account.do(t, http.MethodGet, "/api/me/media/suggestions", nil)
		expectStatus(t, resp, http.StatusOK)
		var p page
		decode(t, resp, &p)
		resp = account.do(t, http.MethodGet, "/api/me/notifications", nil)
		expectStatus(t, resp, http.StatusOK)
		var bell struct {
			Count int `json:"count"`
		}
		decode(t, resp, &bell)
		return p, bell.Count
	}
	all, count := read()
	if all.Total != 2 || len(all.Items) != 2 || count != 2 {
		t.Fatalf("both types: total %d, items %d, bell %d", all.Total, len(all.Items), count)
	}
	var seriesRef map[string]any
	for _, it := range all.Items {
		if it.Title.Type == "series" {
			seriesRef = map[string]any{"id": it.ID, "version": it.Version}
		}
	}

	setLibraryTypes(t, account, "movie")
	p, count := read()
	if p.Total != 1 || len(p.Items) != 1 || p.Items[0].Title.Type != "movie" || count != 1 {
		t.Fatalf("series off: %+v, bell %d", p, count)
	}
	// Accepting the hidden one does nothing; declining the rest leaves it.
	resp := account.do(t, http.MethodPost, "/api/me/media/suggestions/apply", map[string]any{
		"accept": []any{seriesRef}, "declineRest": true, "asOf": p.AsOf})
	expectStatus(t, resp, http.StatusOK)
	var res struct {
		Added    int `json:"added"`
		Declined int `json:"declined"`
		Skipped  []struct {
			Reason string `json:"reason"`
		} `json:"skipped"`
	}
	decode(t, resp, &res)
	if res.Added != 0 || res.Declined != 1 || len(res.Skipped) != 1 || res.Skipped[0].Reason != "changed" {
		t.Fatalf("apply: %+v", res)
	}

	setLibraryTypes(t, account, "movie", "series")
	p, count = read()
	if p.Total != 1 || len(p.Items) != 1 || p.Items[0].Title.Type != "series" || count != 1 {
		t.Fatalf("series back: %+v, bell %d", p, count)
	}
}

// The first connection's "ready" notice is in the bell only while suggestions
// of a library type wait; deciding the shown ones leaves it open for the
// hidden ones, which come back with it when their type is turned on again.
func TestLibraryTypesSyncReadyNotice(t *testing.T) {
	env, anna, _ := firstConnection(t)
	env.sync(t)
	setLibraryTypes(t, anna, "series")
	if n := bellNotifications(t, anna); len(n) != 1 || n[0] != "sync_ready" {
		t.Fatalf("series only: %v", n)
	}
	p := syncPage(t, anna, nil)
	var refs []ref
	for _, it := range p.Items {
		if it.Title.Type != "series" {
			t.Fatalf("a movie on the screen of series: %+v", it)
		}
		refs = append(refs, refOf(it.suggestionBody))
	}
	if len(refs) == 0 {
		t.Fatal("no series suggestion to decide")
	}
	apply(t, anna, nil, refs)
	if n := bellNotifications(t, anna); len(n) != 0 {
		t.Fatalf("only movies left, turned off: %v", n)
	}

	setLibraryTypes(t, anna, "movie", "series")
	if n := bellNotifications(t, anna); len(n) != 1 || n[0] != "sync_ready" {
		t.Fatalf("movies back: %v", n)
	}
	if p := syncPage(t, anna, nil); !p.First || p.Total == 0 {
		t.Fatalf("movies back, the screen: %+v", p)
	}
}

// The MCP tools are about movies only: while the user's library doesn't hold movies
// there are none, and the assistant is told why. The choice is read on
// every request, so turning movies on brings them back at once.
func TestMCPWithoutMovies(t *testing.T) {
	env, _, anna := movieEnv(t)
	s := connectMCP(t, env, newMCPToken(t, anna, "read", "write"))
	count := func() int {
		t.Helper()
		res, err := s.ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		return len(res.Tools)
	}
	if n := count(); n != 6 {
		t.Fatalf("movies on: %d tools", n)
	}
	setLibraryTypes(t, anna, "series")
	if n := count(); n != 0 {
		t.Fatalf("movies off: %d tools", n)
	}
	if _, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: "search_movies", Arguments: map[string]any{"query": "inter"}}); err == nil {
		t.Fatal("search_movies with movies off: want an error")
	}
	fresh := connectMCP(t, env, newMCPToken(t, anna, "read"))
	if got := fresh.InitializeResult().Instructions; got != mcptools.MoviesOff {
		t.Fatalf("instructions: %q", got)
	}
	setLibraryTypes(t, anna, "movie", "series")
	if n := count(); n != 6 {
		t.Fatalf("movies back: %d tools", n)
	}
}
