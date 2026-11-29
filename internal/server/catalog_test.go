package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"framepage/internal/publicid"
	"framepage/internal/store"
	"framepage/internal/tmdb/tmdbfake"
)

// A movie as the API returns it (search rows, previews and list cards).
type movieBody struct {
	ID            string   `json:"id"`
	TitleID       int64    `json:"titleId"`
	TMDBID        int      `json:"tmdbId"`
	Title         string   `json:"title"`
	OriginalTitle string   `json:"originalTitle"`
	Year          *int     `json:"year"`
	Runtime       *int     `json:"runtime"`
	Directors     []string `json:"directors"`
	Genres        []string `json:"genres"`
	Countries     []string `json:"countries"`
	Overview      string   `json:"overview"`
	PosterPath    string   `json:"posterPath"`
	BackdropPath  string   `json:"backdropPath"`
	VoteAverage   *float64 `json:"voteAverage"`
	VoteCount     *int     `json:"voteCount"`
	Status        *string  `json:"status"`
	Rating        *float64 `json:"rating"`
	AddedAt       string   `json:"addedAt"`
}

func query(q, lang string) string {
	return "q=" + url.QueryEscape(q) + "&lang=" + lang
}

func searchLocal(t *testing.T, c *client, q, lang string) []movieBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/search?"+query(q, lang), nil)
	expectStatus(t, resp, http.StatusOK)
	var body struct {
		Results []movieBody `json:"results"`
	}
	decode(t, resp, &body)
	return body.Results
}

type tmdbSearchBody struct {
	Available bool        `json:"available"`
	Results   []movieBody `json:"results"`
}

func searchTMDB(t *testing.T, c *client, q, lang string) tmdbSearchBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/search/tmdb?"+query(q, lang), nil)
	expectStatus(t, resp, http.StatusOK)
	var body tmdbSearchBody
	decode(t, resp, &body)
	return body
}

func preview(t *testing.T, c *client, tmdbID, lang string) movieBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/movies/tmdb/"+tmdbID+"?lang="+lang, nil)
	expectStatus(t, resp, http.StatusOK)
	var m movieBody
	decode(t, resp, &m)
	return m
}

func addToList(t *testing.T, c *client, tmdbID int, status string, want int) movieBody {
	t.Helper()
	resp := c.do(t, http.MethodPost, "/api/list", map[string]any{"tmdbId": tmdbID, "status": status, "lang": "ru"})
	expectStatus(t, resp, want)
	var m movieBody
	decode(t, resp, &m)
	return m
}

func myList(t *testing.T, c *client, lang string) []movieBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/list?lang="+lang, nil)
	expectStatus(t, resp, http.StatusOK)
	var body struct {
		Items []movieBody `json:"items"`
	}
	decode(t, resp, &body)
	return body.Items
}

// withMovieKey stores a working fake TMDB key.
func withMovieKey(t *testing.T, admin *client) {
	t.Helper()
	expectStatus(t, putTMDBKey(admin, t, tmdbfake.ValidToken), http.StatusOK)
}

// movieEnv is a server with the administrator, a working TMDB key and one regular user.
func movieEnv(t *testing.T) (env *testEnv, admin, user *client) {
	t.Helper()
	env = newTestEnv(t)
	admin = env.setupAdmin(t)
	setRegistration(t, admin, true)
	withMovieKey(t, admin)
	return env, admin, env.registerUser(t, annaEmail, annaPassword)
}

// storeKey replaces the stored TMDB key with another one (as if the
// administrator's key had stopped working), without asking TMDB.
func storeKey(t *testing.T, env *testEnv, key string) {
	t.Helper()
	stored, ok, err := env.store.GetTMDBKey(context.Background())
	if err != nil || !ok {
		t.Fatalf("stored key: ok=%v err=%v", ok, err)
	}
	sealed, err := env.box.Seal(key)
	if err != nil {
		t.Fatal(err)
	}
	stored.Sealed, stored.Format = sealed, "api_key"
	if err := env.store.SetTMDBKey(context.Background(), stored); err != nil {
		t.Fatal(err)
	}
}

func toJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestMovieEndpointsNeedSignIn(t *testing.T) {
	env := newTestEnv(t)
	env.setupAdmin(t)
	guest := env.newClient()
	for _, p := range []string{
		"/api/search?q=x", "/api/search/tmdb?q=x", "/api/movies/tmdb/157336", "/api/movies/gr8ghvg26m", "/api/list", "/api/images/w92/a.jpg",
	} {
		expectError(t, guest.do(t, http.MethodGet, p, nil), http.StatusUnauthorized, "unauthenticated")
	}
	expectError(t, guest.do(t, http.MethodPost, "/api/list", map[string]any{"tmdbId": 157336, "status": "planning"}),
		http.StatusUnauthorized, "unauthenticated")
}

func TestWithoutTMDBKeyOnlyTheCatalogWorks(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	if s := searchTMDB(t, admin, "inter", "en"); s.Available || len(s.Results) != 0 {
		t.Fatalf("no key: %+v", s)
	}
	expectError(t, admin.do(t, http.MethodGet, "/api/movies/tmdb/157336", nil), http.StatusConflict, "tmdb_key_missing")
	expectError(t, admin.do(t, http.MethodPost, "/api/list", map[string]any{"tmdbId": 157336, "status": "planning"}),
		http.StatusConflict, "tmdb_key_missing")
	if r := searchLocal(t, admin, "inter", "en"); len(r) != 0 {
		t.Fatalf("empty catalog: %+v", r)
	}
	if l := myList(t, admin, "en"); len(l) != 0 {
		t.Fatalf("empty list: %+v", l)
	}
}

func TestTMDBSearch(t *testing.T) {
	_, _, user := movieEnv(t)
	s := searchTMDB(t, user, "интерст", "ru")
	if !s.Available || len(s.Results) != 1 {
		t.Fatalf("tmdb search: %+v", s)
	}
	r := s.Results[0]
	if r.TMDBID != 157336 || r.Title != "Интерстеллар" || r.OriginalTitle != "Interstellar" || *r.Year != 2014 ||
		r.PosterPath != "/interstellar-ru.jpg" || r.TitleID != 0 || r.Status != nil || *r.VoteAverage != 8.4 {
		t.Fatalf("result: %+v", r)
	}
	if e := searchTMDB(t, user, "interstellar", "en").Results[0]; e.Title != "Interstellar" || e.PosterPath != "/interstellar.jpg" {
		t.Fatalf("English result: %+v", e)
	}

	// An empty query and a query nothing matches are answers, not errors.
	for _, q := range []string{"", "   ", "nothing like this"} {
		if s := searchTMDB(t, user, q, "en"); !s.Available || len(s.Results) != 0 {
			t.Fatalf("%q: %+v", q, s)
		}
	}
	// An unknown language is English.
	if r := searchTMDB(t, user, "interstellar", "de").Results; len(r) != 1 || r[0].Title != "Interstellar" {
		t.Fatalf("unknown language: %+v", r)
	}
}

func TestPreviewImportsIntoTheCatalog(t *testing.T) {
	_, _, user := movieEnv(t)
	p := preview(t, user, "129", "en")
	if p.Title != "Spirited Away" || p.OriginalTitle != "千と千尋の神隠し" || *p.Runtime != 125 || p.Directors[0] != "Hayao Miyazaki" ||
		p.Genres[0] != "Animation" || p.Countries[0] != "JP" || p.Overview == "" || *p.VoteAverage != 8.5 || p.TitleID == 0 || p.Status != nil {
		t.Fatalf("preview: %+v", p)
	}
	// Looking at a movie puts it in the shared catalog (in both languages),
	// not in the user's list; opening it again doesn't call TMDB.
	if r := searchLocal(t, user, "унесенные", "ru"); len(r) != 1 || r[0].TitleID != p.TitleID || r[0].Status != nil {
		t.Fatalf("imported into the catalog: %+v", r)
	}
	if l := myList(t, user, "en"); len(l) != 0 {
		t.Fatalf("a preview must not touch the list: %+v", l)
	}
	before := tmdbfake.Requests.Load()
	if again := preview(t, user, "129", "ru"); again.TitleID != p.TitleID || again.Title != "Унесённые призраками" || tmdbfake.Requests.Load() != before {
		t.Fatalf("second open: %+v (TMDB calls: %d)", again, tmdbfake.Requests.Load()-before)
	}
	// Its public id is the same on every server (derived from the TMDB id).
	if p.ID != publicid.For("tmdb", "movie", 129, 0) {
		t.Fatalf("public id = %q", p.ID)
	}
	for _, id := range []string{"1", "0", "-5", "abc"} {
		expectError(t, user.do(t, http.MethodGet, "/api/movies/tmdb/"+id, nil), http.StatusNotFound, "movie_not_found")
	}
}

func TestAddSavesToCatalogInBothLanguages(t *testing.T) {
	_, _, user := movieEnv(t)
	m := addToList(t, user, 157336, "planning", http.StatusCreated)
	if m.TitleID == 0 || m.Title != "Интерстеллар" || m.Status == nil || *m.Status != "planning" || m.AddedAt == "" || m.Rating != nil {
		t.Fatalf("added: %+v", m)
	}
	// Adding again keeps the entry as it was.
	again := addToList(t, user, 157336, "completed", http.StatusOK)
	if *again.Status != "planning" || again.TitleID != m.TitleID {
		t.Fatalf("re-add: %+v", again)
	}

	// Found in the catalog by any of its titles, with the user's status.
	for q, lang := range map[string]string{"Интерстеллар": "ru", "interstellar": "en", "INTER": "en"} {
		r := searchLocal(t, user, q, lang)
		if len(r) != 1 || r[0].TitleID != m.TitleID || r[0].Status == nil || *r[0].Status != "planning" {
			t.Fatalf("%q: %+v", q, r)
		}
	}
	if r := searchLocal(t, user, "interstellar", "en"); r[0].Title != "Interstellar" {
		t.Fatalf("English title: %+v", r[0])
	}
	if r := searchLocal(t, user, "", "en"); len(r) != 0 {
		t.Fatalf("empty query: %+v", r)
	}
	// TMDB results show it is already in the list.
	s := searchTMDB(t, user, "inter", "en")
	if len(s.Results) != 1 || s.Results[0].TitleID != m.TitleID || *s.Results[0].Status != "planning" {
		t.Fatalf("tmdb marks: %+v", s)
	}

	// Searching the catalog and looking at a catalog movie do not call TMDB.
	before := tmdbfake.Requests.Load()
	searchLocal(t, user, "inter", "en")
	p := preview(t, user, "157336", "ru")
	if tmdbfake.Requests.Load() != before {
		t.Fatal("the catalog must not call TMDB")
	}
	if p.TitleID != m.TitleID || p.Title != "Интерстеллар" || p.Genres[0] != "приключения" || *p.Status != "planning" {
		t.Fatalf("catalog preview: %+v", p)
	}

	// My list, in the language asked for.
	list := myList(t, user, "en")
	if len(list) != 1 || list[0].Title != "Interstellar" || *list[0].Status != "planning" || list[0].Overview != "" {
		t.Fatalf("list: %+v", list)
	}
}

func TestListIsNewestFirst(t *testing.T) {
	env, _, user := movieEnv(t)
	addToList(t, user, 27205, "completed", http.StatusCreated)
	env.advance(time.Minute)
	addToList(t, user, 129, "dropped", http.StatusCreated)
	env.advance(time.Hour)
	addToList(t, user, 329865, "planning", http.StatusCreated)
	var ids []int
	for _, m := range myList(t, user, "en") {
		ids = append(ids, m.TMDBID)
	}
	if len(ids) != 3 || ids[0] != 329865 || ids[1] != 129 || ids[2] != 27205 {
		t.Fatalf("order = %v, want newest first", ids)
	}
}

// Regression: directors and posters used to be saved from the Russian answer
// only, so an English interface showed "Зак Креггер" and a Russian poster.
func TestLocalizedNamesAndPostersFollowTheLanguage(t *testing.T) {
	_, _, user := movieEnv(t)
	addToList(t, user, 129, "planning", http.StatusCreated) // added from a Russian interface (lang=ru)

	for _, tc := range []struct{ lang, title, director, poster, backdrop string }{
		{"en", "Spirited Away", "Hayao Miyazaki", "/spirited.jpg", "/spirited-bg.jpg"},
		{"ru", "Унесённые призраками", "Хаяо Миядзаки", "/spirited-ru.jpg", "/spirited-bg-ru.jpg"},
	} {
		p := preview(t, user, "129", tc.lang)
		if p.Title != tc.title || len(p.Directors) != 1 || p.Directors[0] != tc.director || p.PosterPath != tc.poster || p.BackdropPath != tc.backdrop {
			t.Fatalf("%s preview: %+v", tc.lang, p)
		}
		if r := searchLocal(t, user, "spirited", tc.lang); len(r) != 1 || r[0].PosterPath != tc.poster {
			t.Fatalf("%s search poster: %+v", tc.lang, r)
		}
		if l := myList(t, user, tc.lang); len(l) != 1 || l[0].PosterPath != tc.poster {
			t.Fatalf("%s list poster: %+v", tc.lang, l)
		}
	}
}

func TestCatalogIsSharedButListsArePrivate(t *testing.T) {
	env, admin, anna := movieEnv(t)
	addToList(t, anna, 27205, "completed", http.StatusCreated)

	boris := env.registerUser(t, "boris@example.com", newPassword())
	// Boris finds the movie in the shared catalog, without anyone's status.
	r := searchLocal(t, boris, "начало", "ru")
	if len(r) != 1 || r[0].Status != nil {
		t.Fatalf("boris sees %+v", r)
	}
	// Nothing in the answer says who added it.
	var raw map[string]any
	decode(t, boris.do(t, http.MethodGet, "/api/search?q=inception", nil), &raw)
	if s := strings.ToLower(toJSON(t, raw)); strings.Contains(s, "anna") || strings.Contains(s, "user") {
		t.Fatalf("search leaks who added the movie: %s", s)
	}
	// His list is empty; Anna's is not visible to him.
	if l := myList(t, boris, "en"); len(l) != 0 {
		t.Fatalf("boris list: %+v", l)
	}
	if p := preview(t, boris, "27205", "en"); p.Status != nil {
		t.Fatalf("boris preview shows Anna's status: %+v", p)
	}

	// Without a TMDB key, Boris can still add from the catalog...
	expectStatus(t, admin.do(t, http.MethodDelete, "/api/admin/tmdb", nil), http.StatusNoContent)
	before := tmdbfake.Requests.Load()
	m := addToList(t, boris, 27205, "planning", http.StatusCreated)
	if *m.Status != "planning" || tmdbfake.Requests.Load() != before {
		t.Fatalf("add from the catalog without a key: %+v", m)
	}
	if l := myList(t, anna, "en"); len(l) != 1 || *l[0].Status != "completed" {
		t.Fatalf("anna's list changed: %+v", l)
	}
	// ...but not a movie that is only on TMDB.
	expectError(t, boris.do(t, http.MethodPost, "/api/list", map[string]any{"tmdbId": 329865, "status": "planning"}),
		http.StatusConflict, "tmdb_key_missing")
}

func TestAddValidation(t *testing.T) {
	_, _, user := movieEnv(t)
	for _, body := range []map[string]any{
		{"tmdbId": 157336, "status": "watching"},
		{"tmdbId": 157336, "status": ""},
		{"tmdbId": 0, "status": "planning"},
		{"tmdbId": -1, "status": "planning"},
	} {
		expectError(t, user.do(t, http.MethodPost, "/api/list", body), http.StatusUnprocessableEntity, "validation_failed")
	}
	e := expectError(t, user.do(t, http.MethodPost, "/api/list", map[string]any{"tmdbId": 0, "status": "x"}),
		http.StatusUnprocessableEntity, "validation_failed")
	if e.Fields["tmdbId"] != "required" || e.Fields["status"] != "invalid" {
		t.Fatalf("fields = %v", e.Fields)
	}
	expectError(t, user.do(t, http.MethodPost, "/api/list", `{"tmdbId": 157336, "status": "planning", "rating": 5}`),
		http.StatusBadRequest, "bad_request")
	expectError(t, user.do(t, http.MethodPost, "/api/list", map[string]any{"tmdbId": 1, "status": "planning"}),
		http.StatusNotFound, "movie_not_found")
	if l := myList(t, user, "en"); len(l) != 0 {
		t.Fatalf("a refused add must not change the list: %+v", l)
	}
	// An unknown language in the body means English.
	resp := user.do(t, http.MethodPost, "/api/list", map[string]any{"tmdbId": 157336, "status": "planning", "lang": "de"})
	expectStatus(t, resp, http.StatusCreated)
	var m movieBody
	decode(t, resp, &m)
	if m.Title != "Interstellar" {
		t.Fatalf("title = %q, want the English one", m.Title)
	}
}

// What a person sees when TMDB, or the key, is in trouble: search, preview and
// adding all say so, in the same words.
func TestTMDBTroubleIsReported(t *testing.T) {
	for _, tc := range []struct {
		name, key, code string
		status          int
	}{
		{"key refused", tmdbfake.RejectedAPIKey, "tmdb_key_rejected", http.StatusBadGateway},
		{"TMDB down", tmdbfake.BrokenAPIKey, "tmdb_unavailable", http.StatusBadGateway},
		{"TMDB busy", tmdbfake.BusyAPIKey, "tmdb_rate_limited", http.StatusTooManyRequests},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env, _, user := movieEnv(t)
			storeKey(t, env, tc.key)
			expectError(t, user.do(t, http.MethodGet, "/api/search/tmdb?q=inter", nil), tc.status, tc.code)
			expectError(t, user.do(t, http.MethodGet, "/api/movies/tmdb/157336", nil), tc.status, tc.code)
			expectError(t, user.do(t, http.MethodPost, "/api/list", map[string]any{"tmdbId": 157336, "status": "planning"}), tc.status, tc.code)
			if l := myList(t, user, "en"); len(l) != 0 {
				t.Fatalf("a failed add must not change the list: %+v", l)
			}
		})
	}
}

func TestTMDBUnreachable(t *testing.T) {
	env, _, user := movieEnv(t)
	env.tmdb.Close()
	expectError(t, user.do(t, http.MethodGet, "/api/search/tmdb?q=inter", nil), http.StatusBadGateway, "tmdb_unavailable")
	expectError(t, user.do(t, http.MethodGet, "/api/movies/tmdb/157336", nil), http.StatusBadGateway, "tmdb_unavailable")
	// The catalog keeps working.
	if r := searchLocal(t, user, "inter", "en"); len(r) != 0 {
		t.Fatalf("catalog: %+v", r)
	}
}

// The stored key can't be read when secret.key was replaced: a server problem, not the user's.
func TestUnreadableStoredKeyIsAnInternalError(t *testing.T) {
	env, _, user := movieEnv(t)
	stored, _, _ := env.store.GetTMDBKey(context.Background())
	stored.Sealed = "not a sealed key"
	if err := env.store.SetTMDBKey(context.Background(), stored); err != nil {
		t.Fatal(err)
	}
	expectInternal(t, user.do(t, http.MethodGet, "/api/search/tmdb?q=inter", nil))
	expectInternal(t, user.do(t, http.MethodGet, "/api/movies/tmdb/157336", nil))
}

func TestImagesAreDownloadedOnceAndServedFromOurDisk(t *testing.T) {
	env, _, user := movieEnv(t)
	before := tmdbfake.Requests.Load()
	resp := user.do(t, http.MethodGet, "/api/images/w92/interstellar.jpg", nil)
	expectStatus(t, resp, http.StatusOK)
	body, _ := io.ReadAll(resp.Body)
	if resp.Header.Get("Content-Type") != "image/jpeg" || string(body) != string(tmdbfake.PNG) {
		t.Fatalf("image: %s, %d bytes", resp.Header.Get("Content-Type"), len(body))
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "private, max-age=31536000, immutable" {
		t.Fatalf("Cache-Control = %q", cc)
	}
	if tmdbfake.Requests.Load() != before {
		t.Fatal("images are not API calls")
	}
	saved := filepath.Join(env.dataDir, "images", "w92", "interstellar.jpg")
	if _, err := os.Stat(saved); err != nil {
		t.Fatalf("image not saved on disk: %v", err)
	}

	// The second time it comes from the disk: it still works with TMDB gone.
	env.tmdb.Close()
	expectStatus(t, user.do(t, http.MethodGet, "/api/images/w92/interstellar.jpg", nil), http.StatusOK)

	// The browser can ask whether its copy is still good.
	notModified := user.doWith(t, http.MethodGet, "/api/images/w92/interstellar.jpg", nil,
		map[string]string{"If-Modified-Since": time.Now().Add(time.Hour).UTC().Format(http.TimeFormat)})
	expectStatus(t, notModified, http.StatusNotModified)
}

func TestImageRequestsAreChecked(t *testing.T) {
	env, _, user := movieEnv(t)
	for _, p := range []string{
		"/api/images/w9999/interstellar.jpg", // a size we don't use
		"/api/images/w92/..%2Fsecret.key",    // leaves the folder
		"/api/images/w92/x.exe",              // not an image name
		"/api/images/%7Bsize%7D/%7Bfile%7D",  // what the spec check sends
	} {
		expectError(t, user.do(t, http.MethodGet, p, nil), http.StatusNotFound, "image_not_found")
	}
	if _, err := os.Stat(filepath.Join(env.dataDir, "images", "w9999")); err == nil {
		t.Fatal("a refused size must not create a folder")
	}
}

func TestImageThatTMDBDoesNotHaveOrCannotServe(t *testing.T) {
	env, _, user := movieEnv(t)
	for _, file := range []string{tmdbfake.ImageMissing, tmdbfake.ImageBroken} {
		expectError(t, user.do(t, http.MethodGet, "/api/images/w92/"+file, nil), http.StatusBadGateway, "image_unavailable")
		if _, err := os.Stat(filepath.Join(env.dataDir, "images", "w92", file)); err == nil {
			t.Fatalf("%s: a failed download must leave nothing behind", file)
		}
	}
	env.tmdb.Close()
	expectError(t, user.do(t, http.MethodGet, "/api/images/w92/never-seen.jpg", nil), http.StatusBadGateway, "image_unavailable")
}

// The catalog is in the database: the movie is there for whoever asks the store.
func TestAddedMovieIsInTheDatabase(t *testing.T) {
	env, _, user := movieEnv(t)
	m := addToList(t, user, 27205, "planning", http.StatusCreated)
	got, err := env.store.TitleByTMDB(context.Background(), store.TitleTypeMovie, 27205)
	if err != nil || got.ID != m.TitleID || got.Text("ru").Title != "Начало" || got.Text("en").Title != "Inception" {
		t.Fatalf("catalog row: %+v %v", got, err)
	}
}

func TestMovieByPublicID(t *testing.T) {
	_, _, user := movieEnv(t)
	imported := preview(t, user, "129", "en")
	added := addToList(t, user, 129, "completed", http.StatusCreated)
	if added.ID != imported.ID {
		t.Fatalf("list item id = %q, want %q", added.ID, imported.ID)
	}
	if l := myList(t, user, "en"); len(l) != 1 || l[0].ID != imported.ID {
		t.Fatalf("list: %+v", l)
	}
	if r := searchLocal(t, user, "spirited", "en"); len(r) != 1 || r[0].ID != imported.ID {
		t.Fatalf("catalog search: %+v", r)
	}
	if r := searchTMDB(t, user, "spirited", "en"); len(r.Results) == 0 || r.Results[0].ID != imported.ID {
		t.Fatalf("TMDB search of a catalog movie: %+v", r)
	}

	before := tmdbfake.Requests.Load()
	resp := user.do(t, http.MethodGet, "/api/movies/"+imported.ID+"?lang=ru", nil)
	expectStatus(t, resp, http.StatusOK)
	var m movieBody
	decode(t, resp, &m)
	if m.ID != imported.ID || m.TMDBID != 129 || m.Title != "Унесённые призраками" || m.Status == nil || *m.Status != "completed" || m.Overview == "" {
		t.Fatalf("by id: %+v", m)
	}
	if tmdbfake.Requests.Load() != before {
		t.Fatalf("opening by id called TMDB %d times", tmdbfake.Requests.Load()-before)
	}

	// A valid id that no movie has, and things that aren't ids.
	for _, id := range []string{publicid.For("tmdb", "movie", 157336, 0), "129", "GR8GHVG26M", "abc"} {
		expectError(t, user.do(t, http.MethodGet, "/api/movies/"+id, nil), http.StatusNotFound, "movie_not_found")
	}
}
