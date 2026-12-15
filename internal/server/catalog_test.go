package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"framepage/internal/publicid"
	"framepage/internal/store"
	"framepage/internal/tmdb/tmdbfake"
)

// A movie as the API returns it (search rows, previews and list cards).
type movieBody struct {
	ID               string      `json:"id"`
	TMDBID           int         `json:"tmdbId"`           // detail answers only
	Categories       []string    `json:"categories"`       // detail answers only
	CategoriesManual bool        `json:"categoriesManual"` // detail answers only
	Title            string      `json:"title"`
	OriginalTitle    string      `json:"originalTitle"`
	Year             *int        `json:"year"`
	Runtime          *int        `json:"runtime"`
	Cast             []castBody  `json:"cast"`
	Makers           []makerBody `json:"makers"`
	CastCount        int         `json:"castCount"`
	CrewCount        int         `json:"crewCount"`
	Genres           []string    `json:"genres"`
	Countries        []string    `json:"countries"`
	Overview         string      `json:"overview"`
	PosterPath       string      `json:"posterPath"`
	BackdropPath     string      `json:"backdropPath"`
	VoteAverage      *float64    `json:"voteAverage"`
	VoteCount        *int        `json:"voteCount"`
	Entry            *entryBody  `json:"entry"`
}

// st is the status in the user's library entry, "" when the movie is not in their library.
func (m movieBody) st() string {
	if m.Entry == nil {
		return ""
	}
	return m.Entry.Status
}

func query(q, lang string) string {
	return "q=" + url.QueryEscape(q) + "&lang=" + lang
}

// searchPath asks the search of sections (path starts with /api/search/sections?).
func searchPath(t *testing.T, c *client, path string) sectionsBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, path, nil)
	expectStatus(t, resp, http.StatusOK)
	var b sectionsBody
	decode(t, resp, &b)
	return b
}

// titleHits is the titles of an answer (the top one first, people left out).
func (b sectionsBody) titleHits() []hitBody {
	out := []hitBody{}
	add := func(h hitBody) {
		if h.Type != "person" {
			out = append(out, h)
		}
	}
	if b.Top != nil {
		add(*b.Top)
	}
	for _, s := range b.Sections {
		for _, h := range s.Items {
			add(h)
		}
	}
	return out
}

// searchLocal is the titles the search finds for q: the catalog's and, with a
// TMDB key, TMDB's (the search merges them).
func searchLocal(t *testing.T, c *client, q, lang string) []movieBody {
	t.Helper()
	out := []movieBody{}
	for _, h := range searchPath(t, c, "/api/search/sections?type=all&"+query(q, lang)).titleHits() {
		out = append(out, movieBody{ID: h.ID, Title: h.Title, OriginalTitle: h.OriginalTitle, Year: h.Year, PosterPath: h.PosterPath, Entry: h.Entry})
	}
	return out
}

type tmdbSearchBody struct {
	Available bool // TMDB was asked (there is a key)
	Results   []movieBody
}

func searchTMDB(t *testing.T, c *client, q, lang string) tmdbSearchBody {
	t.Helper()
	b := searchPath(t, c, "/api/search/sections?type=all&"+query(q, lang))
	res := []movieBody{}
	for _, h := range b.titleHits() {
		res = append(res, movieBody{ID: h.ID, Title: h.Title, OriginalTitle: h.OriginalTitle, Year: h.Year, PosterPath: h.PosterPath, Entry: h.Entry})
	}
	return tmdbSearchBody{Available: b.TMDB != nil && *b.TMDB != "no_key", Results: res}
}

// pidOf is the public id of a TMDB movie.
func pidOf(tmdbID int) string { return publicid.MustFor(publicid.TMDBMovie, tmdbID) }

func preview(t *testing.T, c *client, tmdbID, lang string) movieBody {
	t.Helper()
	n, err := strconv.Atoi(tmdbID)
	if err != nil {
		t.Fatal(err)
	}
	resp := c.do(t, http.MethodGet, "/api/movies/"+pidOf(n)+"?lang="+lang, nil)
	expectStatus(t, resp, http.StatusOK)
	var m movieBody
	decode(t, resp, &m)
	return m
}

func addToLibrary(t *testing.T, c *client, tmdbID int, status string, want int) movieBody {
	t.Helper()
	resp := c.do(t, http.MethodPost, "/api/library?lang=ru", map[string]any{"id": pidOf(tmdbID), "status": status})
	expectStatus(t, resp, want)
	var m movieBody
	decode(t, resp, &m)
	return m
}

func inLibrary(t *testing.T, c *client, lang string) []movieBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/library?lang="+lang, nil)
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
func movieEnv(t *testing.T) (env *testEnv, admin, account *client) {
	t.Helper()
	env = newTestEnv(t)
	admin = env.setupAdmin(t)
	setRegistration(t, admin, true)
	withMovieKey(t, admin)
	return env, admin, env.registerAccount(t, annaEmail, annaPassword)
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
		"/api/search/sections?q=x", "/api/search/books?q=x", "/api/movies/" + pidOf(157336), "/api/movies/" + pidOf(157336) + "/credits", "/api/movies/" + pidOf(157336) + "/videos", "/api/videos/enTrailer01/thumb", "/api/library", "/api/images/w92/a.jpg",
	} {
		expectError(t, guest.do(t, http.MethodGet, p, nil), http.StatusUnauthorized, "unauthenticated")
	}
	expectError(t, guest.do(t, http.MethodPost, "/api/library", map[string]any{"id": pidOf(157336), "status": "planning"}),
		http.StatusUnauthorized, "unauthenticated")
}

func TestWithoutTMDBKeyOnlyTheCatalogWorks(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	if s := searchTMDB(t, admin, "inter", "en"); s.Available || len(s.Results) != 0 {
		t.Fatalf("no key: %+v", s)
	}
	expectError(t, admin.do(t, http.MethodGet, "/api/movies/"+pidOf(157336), nil), http.StatusConflict, "tmdb_key_missing")
	expectError(t, admin.do(t, http.MethodPost, "/api/library", map[string]any{"id": pidOf(157336), "status": "planning"}),
		http.StatusConflict, "tmdb_key_missing")
	if r := searchLocal(t, admin, "inter", "en"); len(r) != 0 {
		t.Fatalf("empty catalog: %+v", r)
	}
	if l := inLibrary(t, admin, "en"); len(l) != 0 {
		t.Fatalf("empty list: %+v", l)
	}
}

func TestTMDBSearch(t *testing.T) {
	_, _, account := movieEnv(t)
	s := searchTMDB(t, account, "интерст", "ru")
	if !s.Available || len(s.Results) != 1 {
		t.Fatalf("tmdb search: %+v", s)
	}
	r := s.Results[0]
	if r.TMDBID != 0 || r.ID != pidOf(157336) || r.Title != "Интерстеллар" || r.OriginalTitle != "Interstellar" || *r.Year != 2014 ||
		r.PosterPath != "/interstellar-ru.jpg" || r.Entry != nil {
		t.Fatalf("result: %+v", r)
	}
	if e := searchTMDB(t, account, "interstellar", "en").Results[0]; e.Title != "Interstellar" || e.PosterPath != "/interstellar.jpg" {
		t.Fatalf("English result: %+v", e)
	}

	// An empty query and a query nothing matches are answers, not errors.
	for _, q := range []string{"", "   "} {
		if s := searchTMDB(t, account, q, "en"); len(s.Results) != 0 {
			t.Fatalf("%q: %+v", q, s)
		}
	}
	if s := searchTMDB(t, account, "nothing like this", "en"); !s.Available || len(s.Results) != 0 {
		t.Fatalf("no match: %+v", s)
	}
	// An unknown language is English.
	if r := searchTMDB(t, account, "interstellar", "de").Results; len(r) != 1 || r[0].Title != "Interstellar" {
		t.Fatalf("unknown language: %+v", r)
	}
}

func TestPreviewImportsIntoTheCatalog(t *testing.T) {
	_, _, account := movieEnv(t)
	p := preview(t, account, "129", "en")
	if p.Title != "Spirited Away" || p.OriginalTitle != "千と千尋の神隠し" || *p.Runtime != 125 || directorsOf(p)[0] != "Hayao Miyazaki" ||
		p.Genres[0] != "Animation" || p.Countries[0] != "JP" || p.Overview == "" || *p.VoteAverage != 8.5 || p.ID == "" || p.Entry != nil {
		t.Fatalf("preview: %+v", p)
	}
	// Looking at a movie puts it in the shared catalog (in both languages),
	// not in the user's library; opening it again doesn't call TMDB.
	if r := searchLocal(t, account, "унесенные", "ru"); len(r) != 1 || r[0].ID != p.ID || r[0].Entry != nil {
		t.Fatalf("imported into the catalog: %+v", r)
	}
	if l := inLibrary(t, account, "en"); len(l) != 0 {
		t.Fatalf("a preview must not touch the library: %+v", l)
	}
	before := tmdbfake.Requests.Load()
	if again := preview(t, account, "129", "ru"); again.ID != p.ID || again.Title != "Унесённые призраками" || tmdbfake.Requests.Load() != before {
		t.Fatalf("second open: %+v (TMDB calls: %d)", again, tmdbfake.Requests.Load()-before)
	}
	// Its public id is the same on every server (derived from the TMDB id).
	if p.ID != publicid.MustFor(publicid.TMDBMovie, 129) {
		t.Fatalf("public id = %q", p.ID)
	}
}

// Adding a movie that is already rated answers with the entry as it is, rating included.
func TestAddingARatedMovieAgainShowsItsRating(t *testing.T) {
	_, _, account := movieEnv(t)
	m := addToLibrary(t, account, 157336, "completed", http.StatusCreated)
	patchEntry(t, account, m.ID, map[string]any{"rating": 8.5}, http.StatusOK)
	again := addToLibrary(t, account, 157336, "planning", http.StatusOK)
	if again.Entry == nil || again.st() != "completed" || again.Entry.Rating == nil || *again.Entry.Rating != 8.5 {
		t.Fatalf("re-add: %+v", again)
	}
}

func TestAddSavesToCatalogInBothLanguages(t *testing.T) {
	_, _, account := movieEnv(t)
	m := addToLibrary(t, account, 157336, "planning", http.StatusCreated)
	if m.ID == "" || m.Title != "Интерстеллар" || m.Entry == nil || m.st() != "planning" || m.Entry.AddedAt.IsZero() || m.Entry.Rating != nil {
		t.Fatalf("added: %+v", m)
	}
	// Adding again keeps the entry as it was.
	again := addToLibrary(t, account, 157336, "completed", http.StatusOK)
	if again.st() != "planning" || again.ID != m.ID {
		t.Fatalf("re-add: %+v", again)
	}

	// Found in the catalog by any of its titles, with the user's status.
	for q, lang := range map[string]string{"Интерстеллар": "ru", "interstellar": "en", "INTER": "en"} {
		r := searchLocal(t, account, q, lang)
		if len(r) != 1 || r[0].ID != m.ID || r[0].Entry == nil || r[0].st() != "planning" {
			t.Fatalf("%q: %+v", q, r)
		}
	}
	if r := searchLocal(t, account, "interstellar", "en"); r[0].Title != "Interstellar" {
		t.Fatalf("English title: %+v", r[0])
	}
	if r := searchLocal(t, account, "", "en"); len(r) != 0 {
		t.Fatalf("empty query: %+v", r)
	}
	// TMDB results show it is already in the library.
	s := searchTMDB(t, account, "inter", "en")
	if len(s.Results) != 1 || s.Results[0].ID != m.ID || s.Results[0].st() != "planning" {
		t.Fatalf("tmdb marks: %+v", s)
	}

	// Looking at a catalog movie does not call TMDB.
	before := tmdbfake.Requests.Load()
	p := preview(t, account, "157336", "ru")
	if tmdbfake.Requests.Load() != before {
		t.Fatal("the catalog must not call TMDB")
	}
	if p.ID != m.ID || p.Title != "Интерстеллар" || p.Genres[0] != "приключения" || p.st() != "planning" {
		t.Fatalf("catalog preview: %+v", p)
	}

	// My library, in the language asked for.
	list := inLibrary(t, account, "en")
	if len(list) != 1 || list[0].Title != "Interstellar" || list[0].st() != "planning" || list[0].Overview != "" {
		t.Fatalf("library: %+v", list)
	}
}

func TestLibraryIsNewestFirst(t *testing.T) {
	env, _, account := movieEnv(t)
	addToLibrary(t, account, 27205, "completed", http.StatusCreated)
	env.advance(time.Minute)
	addToLibrary(t, account, 129, "dropped", http.StatusCreated)
	env.advance(time.Hour)
	addToLibrary(t, account, 329865, "planning", http.StatusCreated)
	var ids []string
	for _, m := range inLibrary(t, account, "en") {
		ids = append(ids, m.ID)
	}
	if len(ids) != 3 || ids[0] != pidOf(329865) || ids[1] != pidOf(129) || ids[2] != pidOf(27205) {
		t.Fatalf("order = %v, want newest first", ids)
	}
}

// Regression: directors and posters used to be saved from the Russian answer
// only, so an English interface showed "Зак Креггер" and a Russian poster.
func TestLocalizedNamesAndPostersFollowTheLanguage(t *testing.T) {
	_, _, account := movieEnv(t)
	addToLibrary(t, account, 129, "planning", http.StatusCreated) // added from a Russian interface (lang=ru)

	for _, tc := range []struct{ lang, title, director, poster, backdrop string }{
		{"en", "Spirited Away", "Hayao Miyazaki", "/spirited.jpg", "/spirited-bg.jpg"},
		{"ru", "Унесённые призраками", "Хаяо Миядзаки", "/spirited-ru.jpg", "/spirited-bg-ru.jpg"},
	} {
		p := preview(t, account, "129", tc.lang)
		if p.Title != tc.title || len(directorsOf(p)) != 1 || directorsOf(p)[0] != tc.director || p.PosterPath != tc.poster || p.BackdropPath != tc.backdrop {
			t.Fatalf("%s preview: %+v", tc.lang, p)
		}
		if r := searchLocal(t, account, "spirited", tc.lang); len(r) != 1 || r[0].PosterPath != tc.poster {
			t.Fatalf("%s search poster: %+v", tc.lang, r)
		}
		if l := inLibrary(t, account, tc.lang); len(l) != 1 || l[0].PosterPath != tc.poster {
			t.Fatalf("%s list poster: %+v", tc.lang, l)
		}
	}
}

func TestCatalogIsSharedButLibrariesArePrivate(t *testing.T) {
	env, admin, anna := movieEnv(t)
	addToLibrary(t, anna, 27205, "completed", http.StatusCreated)

	boris := env.registerAccount(t, "boris@example.com", newPassword())
	// Boris finds the movie in the shared catalog, without anyone's status.
	r := searchLocal(t, boris, "начало", "ru")
	if len(r) != 1 || r[0].Entry != nil {
		t.Fatalf("boris sees %+v", r)
	}
	// Nothing in the answer says who added it.
	var raw map[string]any
	decode(t, boris.do(t, http.MethodGet, "/api/search/sections?q=inception", nil), &raw)
	if s := strings.ToLower(toJSON(t, raw)); strings.Contains(s, "anna") || strings.Contains(s, "user") {
		t.Fatalf("search leaks who added the movie: %s", s)
	}
	// His library is empty; Anna's is not visible to him.
	if l := inLibrary(t, boris, "en"); len(l) != 0 {
		t.Fatalf("boris library: %+v", l)
	}
	if p := preview(t, boris, "27205", "en"); p.Entry != nil {
		t.Fatalf("boris preview shows Anna's status: %+v", p)
	}

	// Without a TMDB key, Boris can still add from the catalog...
	expectStatus(t, admin.do(t, http.MethodDelete, "/api/admin/tmdb", nil), http.StatusNoContent)
	before := tmdbfake.Requests.Load()
	m := addToLibrary(t, boris, 27205, "planning", http.StatusCreated)
	if m.st() != "planning" || tmdbfake.Requests.Load() != before {
		t.Fatalf("add from the catalog without a key: %+v", m)
	}
	if l := inLibrary(t, anna, "en"); len(l) != 1 || l[0].st() != "completed" {
		t.Fatalf("anna's library changed: %+v", l)
	}
	// ...but not a movie that is only on TMDB.
	expectError(t, boris.do(t, http.MethodPost, "/api/library", map[string]any{"id": pidOf(329865), "status": "planning"}),
		http.StatusConflict, "tmdb_key_missing")
}

func TestAddValidation(t *testing.T) {
	_, _, account := movieEnv(t)
	for _, body := range []map[string]any{
		{"id": pidOf(157336), "status": "in_progress"},
		{"id": pidOf(157336), "status": ""},
		{"id": pidOf(157336)},
		{"id": "", "status": "planning"},
		{"status": "planning"},
		{"id": "129", "status": "planning"},
		{"id": strings.ToUpper(pidOf(157336)), "status": "planning"},
	} {
		expectError(t, account.do(t, http.MethodPost, "/api/library", body), http.StatusUnprocessableEntity, "validation_failed")
	}
	e := expectError(t, account.do(t, http.MethodPost, "/api/library", map[string]any{"id": "", "status": "x"}),
		http.StatusUnprocessableEntity, "validation_failed")
	if e.Fields["id"] != "required" || e.Fields["status"] != "invalid" {
		t.Fatalf("fields = %v", e.Fields)
	}
	// No status is `required`, an unknown one stays `invalid`.
	e = expectError(t, account.do(t, http.MethodPost, "/api/library", map[string]any{"id": pidOf(157336)}),
		http.StatusUnprocessableEntity, "validation_failed")
	if e.Fields["status"] != "required" || len(e.Fields) != 1 {
		t.Fatalf("fields = %v, want only status: required", e.Fields)
	}
	if e := expectError(t, account.do(t, http.MethodPost, "/api/library", map[string]any{"id": "abc", "status": "planning"}),
		http.StatusUnprocessableEntity, "validation_failed"); e.Fields["id"] != "invalid" {
		t.Fatalf("fields = %v", e.Fields)
	}
	expectError(t, account.do(t, http.MethodPost, "/api/library", `{"id": "`+pidOf(157336)+`", "status": "planning", "lang": "en"}`),
		http.StatusBadRequest, "bad_request")
	expectError(t, account.do(t, http.MethodPost, "/api/library", map[string]any{"id": pidOf(1), "status": "planning"}),
		http.StatusNotFound, "movie_not_found")
	if l := inLibrary(t, account, "en"); len(l) != 0 {
		t.Fatalf("a refused add must not change the library: %+v", l)
	}
	// An unknown ?lang means the account's language, else English.
	resp := account.do(t, http.MethodPost, "/api/library?lang=de", map[string]any{"id": pidOf(157336), "status": "planning"})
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
			env, _, account := movieEnv(t)
			storeKey(t, env, tc.key)
			// The search never fails because of TMDB: it answers with the catalog and says so.
			if b := searchSections(t, account, "inter", "all"); b.TMDB == nil || *b.TMDB != "failed" {
				t.Fatalf("search: %+v", b)
			}
			expectError(t, account.do(t, http.MethodGet, "/api/movies/"+pidOf(157336), nil), tc.status, tc.code)
			expectError(t, account.do(t, http.MethodPost, "/api/library", map[string]any{"id": pidOf(157336), "status": "planning"}), tc.status, tc.code)
			if l := inLibrary(t, account, "en"); len(l) != 0 {
				t.Fatalf("a failed add must not change the library: %+v", l)
			}
		})
	}
}

func TestTMDBUnreachable(t *testing.T) {
	env, _, account := movieEnv(t)
	imported := preview(t, account, "129", "en")
	env.tmdb.Close()
	expectError(t, account.do(t, http.MethodGet, "/api/movies/"+pidOf(157336), nil), http.StatusBadGateway, "tmdb_unavailable")
	// The search keeps working: the catalog's results, and TMDB "failed".
	b := searchSections(t, account, "spirited", "all")
	if b.TMDB == nil || *b.TMDB != "failed" {
		t.Fatalf("tmdb: %+v", b)
	}
	if r := b.titleHits(); len(r) != 1 || r[0].ID != imported.ID {
		t.Fatalf("catalog: %+v", r)
	}
}

// The stored key can't be read when secret.key was replaced: a server problem, not the user's.
func TestUnreadableStoredKeyIsAnInternalError(t *testing.T) {
	env, _, account := movieEnv(t)
	stored, _, _ := env.store.GetTMDBKey(context.Background())
	stored.Sealed = "not a sealed key"
	if err := env.store.SetTMDBKey(context.Background(), stored); err != nil {
		t.Fatal(err)
	}
	expectInternal(t, account.do(t, http.MethodGet, "/api/movies/"+pidOf(157336), nil))
}

func TestImagesAreDownloadedOnceAndServedFromOurDisk(t *testing.T) {
	env, _, account := movieEnv(t)
	before := tmdbfake.Requests.Load()
	resp := account.do(t, http.MethodGet, "/api/images/w92/interstellar.jpg", nil)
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
	expectStatus(t, account.do(t, http.MethodGet, "/api/images/w92/interstellar.jpg", nil), http.StatusOK)

	// The browser can ask whether its copy is still good.
	notModified := account.doWith(t, http.MethodGet, "/api/images/w92/interstellar.jpg", nil,
		map[string]string{"If-Modified-Since": time.Now().Add(time.Hour).UTC().Format(http.TimeFormat)})
	expectStatus(t, notModified, http.StatusNotModified)
}

func TestImageRequestsAreChecked(t *testing.T) {
	env, _, account := movieEnv(t)
	for _, p := range []string{
		"/api/images/w9999/interstellar.jpg", // a size we don't use
		"/api/images/w92/..%2Fsecret.key",    // leaves the folder
		"/api/images/w92/x.exe",              // not an image name
		"/api/images/%7Bsize%7D/%7Bfile%7D",  // what the spec check sends
	} {
		expectError(t, account.do(t, http.MethodGet, p, nil), http.StatusNotFound, "image_not_found")
	}
	if _, err := os.Stat(filepath.Join(env.dataDir, "images", "w9999")); err == nil {
		t.Fatal("a refused size must not create a folder")
	}
}

func TestImageThatTMDBDoesNotHaveOrCannotServe(t *testing.T) {
	env, _, account := movieEnv(t)
	for _, file := range []string{tmdbfake.ImageMissing, tmdbfake.ImageBroken} {
		expectError(t, account.do(t, http.MethodGet, "/api/images/w92/"+file, nil), http.StatusBadGateway, "image_unavailable")
		if _, err := os.Stat(filepath.Join(env.dataDir, "images", "w92", file)); err == nil {
			t.Fatalf("%s: a failed download must leave nothing behind", file)
		}
	}
	env.tmdb.Close()
	expectError(t, account.do(t, http.MethodGet, "/api/images/w92/never-seen.jpg", nil), http.StatusBadGateway, "image_unavailable")
}

// The catalog is in the database: the movie is there for whoever asks the store.
func TestAddedMovieIsInTheDatabase(t *testing.T) {
	env, _, account := movieEnv(t)
	m := addToLibrary(t, account, 27205, "planning", http.StatusCreated)
	got, err := env.store.TitleByTMDB(context.Background(), store.TitleTypeMovie, 27205)
	if err != nil || got.PublicID != m.ID || got.Text("ru").Title != "Начало" || got.Text("en").Title != "Inception" {
		t.Fatalf("catalog row: %+v %v", got, err)
	}
}

func TestMovieByPublicID(t *testing.T) {
	_, _, account := movieEnv(t)
	imported := preview(t, account, "129", "en")
	added := addToLibrary(t, account, 129, "completed", http.StatusCreated)
	if added.ID != imported.ID {
		t.Fatalf("library item id = %q, want %q", added.ID, imported.ID)
	}
	if l := inLibrary(t, account, "en"); len(l) != 1 || l[0].ID != imported.ID {
		t.Fatalf("library: %+v", l)
	}
	if r := searchLocal(t, account, "spirited", "en"); len(r) != 1 || r[0].ID != imported.ID {
		t.Fatalf("catalog search: %+v", r)
	}
	if r := searchTMDB(t, account, "spirited", "en"); len(r.Results) == 0 || r.Results[0].ID != imported.ID {
		t.Fatalf("TMDB search of a catalog movie: %+v", r)
	}

	before := tmdbfake.Requests.Load()
	resp := account.do(t, http.MethodGet, "/api/movies/"+imported.ID+"?lang=ru", nil)
	expectStatus(t, resp, http.StatusOK)
	var m movieBody
	decode(t, resp, &m)
	if m.ID != imported.ID || m.TMDBID != 129 || m.Title != "Унесённые призраками" || m.Entry == nil || m.st() != "completed" || m.Overview == "" {
		t.Fatalf("by id: %+v", m)
	}
	if tmdbfake.Requests.Load() != before {
		t.Fatalf("opening by id called TMDB %d times", tmdbfake.Requests.Load()-before)
	}

	// Things that aren't ids.
	for _, id := range []string{"129", "GR8GHVG26M", "abc", "0000000000"} {
		expectError(t, account.do(t, http.MethodGet, "/api/movies/"+id, nil), http.StatusNotFound, "movie_not_found")
	}
}

// A movie the catalog lacks is imported when its id is opened: the id alone
// says which TMDB movie it is.
func TestMovieImportsByIDOnOpen(t *testing.T) {
	env, _, account := movieEnv(t)
	id := pidOf(157336)
	if _, err := env.store.TitleByPublicID(context.Background(), id); err == nil {
		t.Fatal("the catalog should be empty")
	}
	// The id of a TMDB search result is the id the movie has once opened or added.
	s := searchTMDB(t, account, "interstellar", "en")
	if len(s.Results) != 1 || s.Results[0].ID != id {
		t.Fatalf("search id: %+v", s.Results)
	}
	resp := account.do(t, http.MethodGet, "/api/movies/"+id+"?lang=ru", nil)
	expectStatus(t, resp, http.StatusOK)
	var m movieBody
	decode(t, resp, &m)
	if m.ID != id || m.TMDBID != 157336 || m.Title != "Интерстеллар" || m.Entry != nil {
		t.Fatalf("imported: %+v", m)
	}
	got, err := env.store.TitleByPublicID(context.Background(), id)
	if err != nil || got.TMDBID != 157336 {
		t.Fatalf("catalog row: %+v %v", got, err)
	}
	if l := inLibrary(t, account, "en"); len(l) != 0 {
		t.Fatalf("opening must not touch the library: %+v", l)
	}
	if again := searchTMDB(t, account, "interstellar", "en").Results[0]; again.ID != id {
		t.Fatalf("search id after import: %+v", again)
	}
	// Adding by the id works for a movie not yet in the catalog, too.
	added := addToLibrary(t, account, 27205, "planning", http.StatusCreated)
	if added.ID != pidOf(27205) {
		t.Fatalf("added id = %q", added.ID)
	}
}

func TestMovieByIDUnknownToTMDB(t *testing.T) {
	env, _, account := movieEnv(t)
	// Well-formed, but TMDB has no such movie.
	expectError(t, account.do(t, http.MethodGet, "/api/movies/"+pidOf(1), nil), http.StatusNotFound, "movie_not_found")
	if _, err := env.store.TitleByTMDB(context.Background(), store.TitleTypeMovie, 1); err == nil {
		t.Fatal("nothing should be imported")
	}
}

func TestMovieByIDWithoutKey(t *testing.T) {
	_, admin, account := movieEnv(t)
	imported := preview(t, account, "129", "en")
	expectStatus(t, admin.do(t, http.MethodDelete, "/api/admin/tmdb", nil), http.StatusNoContent)
	// What the catalog has still opens; what it lacks needs the key.
	expectStatus(t, account.do(t, http.MethodGet, "/api/movies/"+imported.ID, nil), http.StatusOK)
	expectError(t, account.do(t, http.MethodGet, "/api/movies/"+pidOf(157336), nil), http.StatusConflict, "tmdb_key_missing")
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAnswersHaveNoInternalIDs(t *testing.T) {
	_, admin, account := movieEnv(t)
	addToLibrary(t, account, 129, "planning", http.StatusCreated)
	id := pidOf(129)
	for _, tc := range []struct {
		c    *client
		path string
		want bool // tmdbId expected
	}{
		{account, "/api/search/sections?q=spirited", false},
		{account, "/api/library", false},
		{account, "/api/movies/" + id, true},
		{admin, "/api/admin/catalog", true},
	} {
		resp := tc.c.do(t, http.MethodGet, tc.path, nil)
		expectStatus(t, resp, http.StatusOK)
		body := readBody(t, resp)
		if strings.Contains(body, "titleId") || strings.Contains(body, `"tmdbId"`) != tc.want {
			t.Errorf("%s: unexpected ids in %s", tc.path, body)
		}
	}
	resp := account.do(t, http.MethodPost, "/api/library", map[string]any{"id": pidOf(27205), "status": "planning"})
	expectStatus(t, resp, http.StatusCreated)
	add := readBody(t, resp)
	resp = account.do(t, http.MethodDelete, "/api/library/"+id, nil)
	expectStatus(t, resp, http.StatusOK)
	del := readBody(t, resp)
	if strings.Contains(add+del, "titleId") || strings.Contains(add, "tmdbId") {
		t.Errorf("ids in add/remove answers: %s %s", add, del)
	}
}
