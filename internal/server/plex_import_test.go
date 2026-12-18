package server

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"framepage/internal/mediaserver/plex/plexfake"
)

// Import from Plex (docs/media-servers.md, "Import from Plex").

type importRowBody struct {
	ID         int64    `json:"id"`
	Type       string   `json:"type"`
	Title      string   `json:"title"`
	Year       *int     `json:"year"`
	State      string   `json:"state"`
	TitleID    *string  `json:"titleId"`
	Categories []string `json:"categories"`
	Library    *struct {
		Server struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"server"`
		Title string `json:"title"`
	} `json:"library"`
	Plex *struct {
		Status          string   `json:"status"`
		WatchedAt       *string  `json:"watchedAt"`
		Progress        *int     `json:"progress"`
		EpisodesWatched *int     `json:"episodesWatched"`
		EpisodesAired   *int     `json:"episodesAired"`
		Rating          *float64 `json:"rating"`
		Plays           int      `json:"plays"`
	} `json:"plex"`
	Mine *struct {
		Status string   `json:"status"`
		Rating *float64 `json:"rating"`
	} `json:"mine"`
	DefaultStatus  *string               `json:"defaultStatus"`
	Conflict       bool                  `json:"conflict"`
	HeldBack       bool                  `json:"heldBack"`
	EpisodesToTick int                   `json:"episodesToTick"`
	Reason         *string               `json:"reason"`
	Candidates     []importCandidateBody `json:"candidates"`
	File           *string               `json:"file"`
	Ignored        bool                  `json:"ignored"`
}

type importCandidateBody struct {
	Title string `json:"title"`
	Year  *int   `json:"year"`
}

type importTypeBody struct {
	Type  string `json:"type"`
	Ready int    `json:"ready"`
}

type importPageBody struct {
	Types          []importTypeBody `json:"types"`
	Unmatched      int              `json:"unmatched"`
	Type           *string          `json:"type"`
	Filter         string           `json:"filter"`
	Categories     []string         `json:"categories"`
	Counts         map[string]int   `json:"counts"`
	CategoryCounts map[string]int   `json:"categoryCounts"`
	Matching       int              `json:"matching"`
	Ignored        int              `json:"ignored"`
	NoKey          int              `json:"noKey"`
	Waiting        int              `json:"waiting"`
	Items          []importRowBody  `json:"items"`
}

// tabs are the page's tabs with how many titles each can import:
// "movie 8, series 1".
func (p importPageBody) tabs() string {
	var out []string
	for _, t := range p.Types {
		out = append(out, t.Type+" "+strconv.Itoa(t.Ready))
	}
	return strings.Join(out, ", ")
}

// importPath is the import page of c's only Plex account.
func importPath(t *testing.T, c *client) string {
	t.Helper()
	a := myMedia(t, c)
	if len(a) != 1 {
		t.Fatalf("accounts: %+v", a)
	}
	return "/api/me/media/server-accounts/" + strconv.FormatInt(a[0].ID, 10) + "/import"
}

// openImport opens c's import page with the query.
func openImport(t *testing.T, c *client, q url.Values) importPageBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, importPath(t, c)+"?"+q.Encode(), nil)
	expectStatus(t, resp, http.StatusOK)
	var b importPageBody
	if err := json.Unmarshal(readMediaBody(t, resp), &b); err != nil {
		t.Fatal(err)
	}
	if b.Items == nil || b.Types == nil || b.Categories == nil || b.CategoryCounts == nil {
		t.Fatal("null lists, want []")
	}
	return b
}

// importRow finds a title's row on a page by the name Plex gives it.
func importRow(t *testing.T, p importPageBody, title string) importRowBody {
	t.Helper()
	for _, r := range p.Items {
		if r.Title == title {
			return r
		}
	}
	t.Fatalf("no row %q in %+v", title, p.Items)
	return importRowBody{}
}

type importResultBody struct {
	Titles  int `json:"titles"`
	Added   int `json:"added"`
	Updated int `json:"updated"`
	Ratings int `json:"ratings"`
	Plays   int `json:"plays"`
	Movies  int `json:"movies"`
	Series  int `json:"series"`
	// Different: imported, still not the same as Plex.
	Different int `json:"different"`
}

// expectDefaultTab checks that the page opened without a type is the first
// one with something to import (else the first).
func expectDefaultTab(t *testing.T, p importPageBody) {
	t.Helper()
	want := p.Types[0]
	for _, ty := range p.Types {
		if ty.Ready > 0 {
			want = ty
			break
		}
	}
	if p.Type == nil || *p.Type != want.Type {
		t.Fatalf("default tab %v, want %s (%s)", p.Type, want.Type, p.tabs())
	}
}

// applyImport imports as c, failing unless it is taken.
func applyImport(t *testing.T, c *client, body map[string]any) importResultBody {
	t.Helper()
	resp := c.do(t, http.MethodPost, importPath(t, c), body)
	expectStatus(t, resp, http.StatusOK)
	var b importResultBody
	if err := json.Unmarshal(readMediaBody(t, resp), &b); err != nil {
		t.Fatal(err)
	}
	return b
}

// tab is the query of a type's tab with a filter and the categories.
func tab(typ, filter string, categories ...string) url.Values {
	return url.Values{"type": {typ}, "filter": {filter}, "category": categories}
}

// unmatchedTab is the query of the tab Not matched.
var unmatchedTab = url.Values{"filter": {"unmatched"}}

// entryOf is the user's entry of a title in the database: its status, its
// rating (half points, 0: none) and its episodes ticked; "" when the title
// isn't in the library.
func (e *testEnv) entryOf(t *testing.T, email, typ string, tmdbID int) (status string, rating, ticked int) {
	t.Helper()
	err := e.db.QueryRow(`SELECT le.status, COALESCE(le.rating, 0),
			(SELECT COUNT(*) FROM episode_watches w JOIN episodes ep ON ep.id = w.episode_id WHERE w.account_id = u.id AND ep.title_id = ti.id)
		FROM library_entries le JOIN accounts u ON u.id = le.account_id JOIN titles ti ON ti.id = le.title_id
		WHERE u.email = ? AND ti.type = ? AND ti.tmdb_id = ?`, email, typ, tmdbID).Scan(&status, &rating, &ticked)
	if err == sql.ErrNoRows {
		return "", 0, 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return status, rating, ticked
}

// importReady is the bell's "ready to import" of c: the titles it counts,
// 0 when there is none.
func importReady(t *testing.T, c *client) int {
	t.Helper()
	for _, n := range bell(t, c).Notifications {
		m := n.(map[string]any)
		if m["kind"] == "import_ready" {
			if m["accountId"] == nil || m["account"] == nil {
				t.Fatalf("import_ready without its account: %v", m)
			}
			return int(m["titles"].(float64))
		}
	}
	return 0
}

func TestTheFirstConnectionIsReadWholeThenTheBellSaysSo(t *testing.T) {
	env, anna, boris := firstConnection(t)

	// Linked and chosen, not read yet: the settings follow the first read,
	// and the import page waits for it.
	fr, syncing := firstReadOf(t, anna)
	if fr == nil || fr.Step != "waiting" || !syncing || myMedia(t, anna)[0].Phase != "reading" {
		t.Fatalf("before the first read: %+v syncing %v", fr, syncing)
	}
	expectError(t, anna.do(t, http.MethodGet, importPath(t, anna), nil), http.StatusConflict, "import_not_ready")
	// A poll before the first read reads what she did, but suggests nothing.
	env.poll(t)
	if g := bell(t, anna); g.Count != 0 {
		t.Fatalf("the bell before the first read is done: %+v", g)
	}

	env.sync(t)
	if fr, _ = firstReadOf(t, anna); fr != nil || myMedia(t, anna)[0].Phase != "ready" {
		t.Fatalf("after the first read: %+v", fr)
	}
	// Nothing of the past goes to the sync screen: it waits on the import
	// page, and the bell says how many titles: once.
	if p := syncPage(t, anna, nil); p.Total != 0 || p.Reading {
		t.Fatalf("the sync screen after the first read: %+v", p)
	}
	if n := importReady(t, anna); n != 9 {
		t.Fatalf("ready to import: %d, want 9", n)
	}
	if g := bell(t, anna); g.Count != 1 || g.Suggestions.Titles != 0 {
		t.Fatalf("the bell: %+v", g)
	}
	env.syncNow(t, anna)
	if n := bellNotifications(t, anna); len(n) != 1 {
		t.Fatalf("notifications after another sync: %v", n)
	}

	// The page: a tab per type of titles, with what it can import, the
	// first one open: the movies of every library together.
	p := openImport(t, anna, nil)
	if got := p.tabs(); got != "movie 8, series 1" || p.Unmatched != 1 {
		t.Fatalf("tabs: %s, not matched %d", got, p.Unmatched)
	}
	if p.Type == nil || *p.Type != "movie" || p.Filter != "new" || p.Matching != 8 || p.Items[0].Title != "Arrival" || p.NoKey != 0 || p.Waiting != 0 ||
		p.Counts["new"] != 8 || p.Counts["different"] != 0 || p.Counts["same"] != 0 {
		t.Fatalf("the first tab: %+v", p)
	}
	// The categories of the movies, of the state shown: Spirited Away is anime.
	if c := p.CategoryCounts; len(c) != 4 || c["live_action"] != 7 || c["anime"] != 1 || c["animation"] != 0 || c["documentary"] != 0 {
		t.Fatalf("category counts: %v", c)
	}
	if r := importRow(t, p, "Spirited Away"); strings.Join(r.Categories, ",") != "anime" || r.Library != nil {
		t.Fatalf("Spirited Away: %+v", r)
	}
	// Opening it ends the notice.
	if n := bellNotifications(t, anna); len(n) != 0 {
		t.Fatalf("notifications after the page was opened: %v", n)
	}

	// Plex's values, as the rules say.
	movies := openImport(t, anna, tab("movie", "new"))
	arrival := importRow(t, movies, "Arrival")
	if arrival.Plex.Status != "completed" || arrival.Plex.Rating == nil || *arrival.Plex.Rating != 8 || arrival.Plex.Plays != 1 ||
		arrival.Plex.WatchedAt == nil || arrival.Mine != nil || *arrival.DefaultStatus != "completed" || arrival.TitleID == nil || *arrival.TitleID != pidOf(arrivalID) {
		t.Fatalf("Arrival: %+v", arrival)
	}
	if r := importRow(t, movies, "Inception"); r.Plex.Status != "watching" || r.Plex.Progress == nil || *r.Plex.Progress != 40 || *r.DefaultStatus != "watching" {
		t.Fatalf("Inception: %+v", r)
	}
	if r := importRow(t, movies, "Interstellar"); r.Plex.Status != "planning" || *r.DefaultStatus != "planning" || r.Plex.WatchedAt != nil {
		t.Fatalf("Interstellar: %+v", r)
	}
	sev := importRow(t, openImport(t, anna, tab("series", "new")), "Severance")
	if sev.Type != "series" || sev.Plex.Status != "watching" || sev.Plex.EpisodesWatched == nil || *sev.Plex.EpisodesWatched != 1 ||
		*sev.Plex.EpisodesAired != 5 || sev.EpisodesToTick != 1 {
		t.Fatalf("Severance: %+v", sev)
	}
	// Boris' page has none of her plays: the same movie, untouched.
	if n := importReady(t, boris); n == 0 {
		t.Fatal("Boris has no notice of his own")
	}
	openImport(t, boris, nil)
	if r := importRow(t, openImport(t, boris, tab("movie", "new")), "Arrival"); r.Plex.Status != "planning" || r.Plex.Rating != nil || r.Plex.Plays != 0 {
		t.Fatalf("Arrival on Boris' page: %+v", r)
	}

	// Later, a play is a suggestion, as before.
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInterstellar, 0, time.Date(2026, 3, 2, 20, 0, 0, 0, time.UTC))
	env.syncNow(t, anna)
	if later := syncPage(t, anna, nil); later.Total != 1 || later.Items[0].Title.ID != pidOf(interstellarID) {
		t.Fatalf("the screen later: %+v", later)
	}
}

func TestWithoutATMDBKeyTheImportPageSaysHowManyTitlesWaitForIt(t *testing.T) {
	env, admin, anna, _ := firstConnectionWith(t, false)
	env.sync(t)

	// Plex is read, the titles can't be got: the page counts them, the bell
	// doesn't say "ready to import".
	p := openImport(t, anna, nil)
	if p.NoKey == 0 || p.Waiting != 0 {
		t.Fatalf("no key: %+v", p)
	}
	if got := p.tabs(); got != "movie 0, series 0" || p.Counts["new"]+p.Counts["different"]+p.Counts["same"] != 0 {
		t.Errorf("without a key: %s, %v", got, p.Counts)
	}
	if n := importReady(t, anna); n != 0 {
		t.Fatalf("ready to import without a key: %d", n)
	}
	if n := bellNotifications(t, anna); len(n) != 0 {
		t.Fatalf("notifications without a key: %v", n)
	}

	// The key is set: the hourly sync leaves TMDB alone, Read again gets
	// them, and the bell says so.
	withMovieKey(t, admin)
	env.sync(t)
	// Until then the page says how many wait for it (TMDB lacks 3 of them,
	// which is known only once it is asked).
	if p := openImport(t, anna, nil); p.NoKey != 0 || p.Waiting != 12 || importReady(t, anna) != 0 {
		t.Fatalf("after the hourly sync: noKey %d, waiting %d", p.NoKey, p.Waiting)
	}
	env.syncNow(t, anna)
	if n := importReady(t, anna); n != 9 {
		t.Fatalf("ready to import after the key: %d, want 9", n)
	}
	p = openImport(t, anna, nil)
	if p.NoKey != 0 || p.Waiting != 0 {
		t.Fatalf("with the key: noKey %d, waiting %d", p.NoKey, p.Waiting)
	}
	if got := p.tabs(); got != "movie 8, series 1" {
		t.Fatalf("tabs after the key: %s", got)
	}
	// Another read finds nothing left: no new notice.
	env.syncNow(t, anna)
	if n := bellNotifications(t, anna); len(n) != 0 {
		t.Fatalf("notifications after another read: %v", n)
	}
}

func TestImportComparesPlexWithTheLibrary(t *testing.T) {
	env, anna, _ := firstConnection(t)
	// What she has already.
	addToLibrary(t, anna, inceptionID, "planning", http.StatusCreated)    // Plex: started → Watching
	addToLibrary(t, anna, arrivalID, "completed", http.StatusCreated)     // Plex: the same, rated 8
	addToLibrary(t, anna, spiritedID, "dropped", http.StatusCreated)      // Plex: watched → both shown
	addToLibrary(t, anna, interstellarID, "watching", http.StatusCreated) // Plex: untouched
	expectStatus(t, anna.do(t, http.MethodPatch, "/api/library/"+pidOf(arrivalID), map[string]any{"rating": 6}), http.StatusOK)
	resp := anna.do(t, http.MethodPost, "/api/library", map[string]any{"id": seriesPid(severanceID), "status": "completed"})
	expectStatus(t, resp, http.StatusCreated) // Plex: one episode → Watching, behind hers
	resp.Body.Close()
	env.sync(t)

	p := openImport(t, anna, nil)
	diff := openImport(t, anna, tab("movie", "different"))
	inc := importRow(t, diff, "Inception")
	if inc.Mine == nil || inc.Mine.Status != "planning" || *inc.DefaultStatus != "watching" || inc.Conflict || inc.HeldBack {
		t.Fatalf("Inception: %+v", inc)
	}
	arr := importRow(t, diff, "Arrival")
	if arr.Mine.Status != "completed" || *arr.Mine.Rating != 6 || *arr.Plex.Rating != 8 || *arr.DefaultStatus != "completed" {
		t.Fatalf("Arrival: a rating to change: %+v", arr)
	}
	if same := openImport(t, anna, tab("movie", "same")); len(same.Items) != 1 || same.Items[0].Title != "Interstellar" ||
		*same.Items[0].DefaultStatus != "watching" {
		t.Fatalf("same: %+v", same.Items)
	}
	spirited := importRow(t, openImport(t, anna, tab("movie", "different")), "Spirited Away")
	if !spirited.Conflict || spirited.Mine.Status != "dropped" || *spirited.DefaultStatus != "completed" {
		t.Fatalf("Spirited Away: both shown: %+v", spirited)
	}
	// Never backwards: Completed stays, the episode watched in Plex is ticked.
	sev := importRow(t, openImport(t, anna, tab("series", "different")), "Severance")
	if !sev.HeldBack || *sev.DefaultStatus != "completed" || sev.EpisodesToTick != 1 {
		t.Fatalf("Severance: %+v", sev)
	}
	if n := importReady(t, anna); n != 0 {
		t.Fatalf("the notice after the page was opened: %d", n)
	}

	// Importing them: the statuses move on, the rating comes, the episode is
	// ticked, the user's Completed stays; then they are all the same.
	r := applyImport(t, anna, map[string]any{"statuses": true, "ratings": true, "titles": []map[string]any{
		{"id": pidOf(inceptionID)}, {"id": pidOf(arrivalID)}, {"id": pidOf(spiritedID)}, {"id": seriesPid(severanceID)}}})
	if r != (importResultBody{Titles: 4, Updated: 3, Ratings: 1, Plays: 3, Movies: 3, Series: 1}) {
		t.Fatalf("import: %+v", r)
	}
	for _, tc := range []struct {
		typ          string
		id           int
		status       string
		rating, tick int
	}{
		{"movie", inceptionID, "watching", 0, 0},
		{"movie", arrivalID, "completed", 16, 0},
		{"movie", spiritedID, "completed", 0, 0},
		{"series", severanceID, "completed", 0, 1},
	} {
		if s, rating, tick := env.entryOf(t, "anna@example.com", tc.typ, tc.id); s != tc.status || rating != tc.rating || tick != tc.tick {
			t.Errorf("%s %d: %s %d %d, want %s %d %d", tc.typ, tc.id, s, rating, tick, tc.status, tc.rating, tc.tick)
		}
	}
	p = openImport(t, anna, nil)
	for _, ty := range []string{"movie", "series"} {
		if c := openImport(t, anna, tab(ty, "new")).Counts; c["different"] != 0 {
			t.Errorf("%s still different: %v", ty, c)
		}
	}
	expectDefaultTab(t, p)
	// Importing them again changes nothing.
	if r := applyImport(t, anna, map[string]any{"statuses": true, "ratings": true, "titles": []map[string]any{{"id": pidOf(arrivalID)}}}); r.Titles != 0 {
		t.Fatalf("again: %+v", r)
	}
}

func TestImportAddsTheTitlesPickedAsTheSwitchesSay(t *testing.T) {
	env, anna, _ := firstConnection(t)
	env.sync(t)
	p := openImport(t, anna, nil)
	expectDefaultTab(t, p)
	before := openImport(t, anna, tab("movie", "new")).Matching

	// The row's own status and rating tick; Plan to watch takes no rating.
	r := applyImport(t, anna, map[string]any{"statuses": true, "ratings": true, "titles": []map[string]any{
		{"id": pidOf(inceptionID), "status": "completed"},
		{"id": seriesPid(severanceID), "rating": false},
		{"id": pidOf(interstellarID)},
	}})
	if r != (importResultBody{Titles: 3, Added: 3, Plays: 1, Movies: 2, Series: 1}) {
		t.Fatalf("import: %+v", r)
	}
	if s, _, _ := env.entryOf(t, "anna@example.com", "movie", inceptionID); s != "completed" {
		t.Errorf("Inception: %s", s)
	}
	if s, _, tick := env.entryOf(t, "anna@example.com", "series", severanceID); s != "watching" || tick != 1 {
		t.Errorf("Severance: %s, %d ticked", s, tick)
	}
	if s, _, _ := env.entryOf(t, "anna@example.com", "movie", interstellarID); s != "planning" {
		t.Errorf("Interstellar: %s", s)
	}
	if after := openImport(t, anna, tab("movie", "new")).Matching; after != before-2 {
		t.Errorf("new after the import: %d, want %d", after, before-2)
	}

	// Without ratings: Arrival comes Completed without its 8, and still
	// differs from Plex.
	if r := applyImport(t, anna, map[string]any{"statuses": true, "ratings": false, "titles": []map[string]any{{"id": pidOf(arrivalID)}}}); r.Different != 1 {
		t.Errorf("Arrival without ratings, still different: %+v", r)
	}
	if s, rating, _ := env.entryOf(t, "anna@example.com", "movie", arrivalID); s != "completed" || rating != 0 {
		t.Errorf("Arrival without ratings: %s %d", s, rating)
	}
	// Without statuses: a new title comes as Plan to watch (no rating).
	applyImport(t, anna, map[string]any{"statuses": false, "ratings": true, "titles": []map[string]any{{"id": pidOf(spiritedID)}}})
	if s, rating, _ := env.entryOf(t, "anna@example.com", "movie", spiritedID); s != "planning" || rating != 0 {
		t.Errorf("Spirited Away without statuses: %s %d", s, rating)
	}
	// ... and the user's statuses stay: only the rating comes.
	expectStatus(t, anna.do(t, http.MethodPatch, "/api/library/"+pidOf(arrivalID), map[string]any{"status": "watching"}), http.StatusOK)
	applyImport(t, anna, map[string]any{"statuses": false, "ratings": true, "titles": []map[string]any{{"id": pidOf(arrivalID)}}})
	if s, rating, _ := env.entryOf(t, "anna@example.com", "movie", arrivalID); s != "watching" || rating != 16 {
		t.Errorf("Arrival without statuses: %s %d", s, rating)
	}
}

func TestImportRefusals(t *testing.T) {
	env, anna, boris := firstConnection(t)
	path := importPath(t, anna)
	// Not before the first read is done.
	expectError(t, anna.do(t, http.MethodPost, path, map[string]any{"statuses": true, "ratings": true,
		"titles": []map[string]any{{"id": pidOf(arrivalID)}}}), http.StatusConflict, "import_not_ready")
	env.sync(t)
	for _, tc := range []struct {
		body  map[string]any
		field string
		code  string
	}{
		{map[string]any{"ratings": true, "titles": []map[string]any{{"id": pidOf(arrivalID)}}}, "statuses", "required"},
		{map[string]any{"statuses": true, "titles": []map[string]any{{"id": pidOf(arrivalID)}}}, "ratings", "required"},
		{map[string]any{"statuses": true, "ratings": true, "titles": []map[string]any{}}, "titles", "required"},
		{map[string]any{"statuses": true, "ratings": true, "titles": []map[string]any{{"id": ""}}}, "titles", "invalid"},
		// Not a title of her libraries; twice; a status a movie can't have.
		{map[string]any{"statuses": true, "ratings": true, "titles": []map[string]any{{"id": pidOf(550)}}}, "titles", "not_allowed"},
		{map[string]any{"statuses": true, "ratings": true, "titles": []map[string]any{{"id": pidOf(arrivalID)}, {"id": pidOf(arrivalID)}}}, "titles", "not_allowed"},
		{map[string]any{"statuses": true, "ratings": true, "titles": []map[string]any{{"id": pidOf(arrivalID), "status": "reading"}}}, "titles", "invalid"},
	} {
		if f := expectValidation(t, anna.do(t, http.MethodPost, path, tc.body)); f[tc.field] != tc.code {
			t.Errorf("%v: fields %v, want %s: %s", tc.body, f, tc.field, tc.code)
		}
	}
	// Nothing was imported by the refused ones.
	if s, _, _ := env.entryOf(t, "anna@example.com", "movie", arrivalID); s != "" {
		t.Fatalf("Arrival after refusals: %s", s)
	}
	// Spirited Away is in a library Boris can't open.
	bpath := importPath(t, boris)
	if f := expectValidation(t, boris.do(t, http.MethodPost, bpath, map[string]any{"statuses": true, "ratings": true,
		"titles": []map[string]any{{"id": pidOf(spiritedID)}}})); f["titles"] != "not_allowed" {
		t.Fatalf("Boris importing Spirited Away: %v", f)
	}
	// Her account is not his.
	expectError(t, boris.do(t, http.MethodGet, path, nil), http.StatusNotFound, "media_server_account_not_found")
	expectError(t, boris.do(t, http.MethodPost, path, map[string]any{"statuses": true, "ratings": true,
		"titles": []map[string]any{{"id": pidOf(arrivalID)}}}), http.StatusNotFound, "media_server_account_not_found")
	for _, q := range []struct{ q, field, code string }{
		{"filter=other", "filter", "invalid"},
		{"type=book", "type", "invalid"},
		{"type=movie&category=anime&category=manga", "category", "invalid"},
		{"limit=0", "limit", "invalid"},
		{"limit=501", "limit", "invalid"},
		{"offset=-1", "offset", "invalid"},
		{"ignored=maybe", "ignored", "invalid"},
	} {
		if f := expectValidation(t, anna.do(t, http.MethodGet, path+"?"+q.q, nil)); f[q.field] != q.code {
			t.Errorf("%s: fields %v, want %s: %s", q.q, f, q.field, q.code)
		}
	}
	expectError(t, env.newClient().do(t, http.MethodGet, path, nil), http.StatusUnauthorized, "unauthenticated")
}

func TestLibrariesAreChosenBeforeAnythingIsRead(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	withMovieKey(t, admin)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyArrival, 0, time.Date(2026, 3, 1, 20, 0, 0, 0, time.UTC))
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeySpirited, 0, time.Date(2026, 3, 1, 21, 0, 0, 0, time.UTC))
	env.plex.SignInAs("owner")
	id := connectPlexUnchosen(t, anna)
	env.sync(t)
	env.sync(t)
	// Only the servers are read: the libraries wait for her choice.
	a := myMedia(t, anna)[0]
	if a.Phase != "choose" || a.FirstRead != nil || len(env.homeItems(t)) != 0 || importReady(t, anna) != 0 {
		t.Fatalf("before the choice: %+v, %d items", a, len(env.homeItems(t)))
	}
	expectError(t, anna.do(t, http.MethodGet, importPath(t, anna), nil), http.StatusConflict, "import_not_ready")
	env.poll(t)
	if n := len(env.eventsOf(t, "anna@example.com")); n != 0 {
		t.Fatalf("plays read before the choice: %d", n)
	}

	path := "/api/me/media/server-accounts/" + strconv.FormatInt(id, 10) + "/libraries"
	for _, tc := range []struct {
		body any
		code string
	}{
		{map[string]any{"libraries": []any{}}, "required"},
		{map[string]any{"libraries": []any{map[string]any{"server": 0, "key": "1"}}}, "invalid"},
		{map[string]any{"libraries": []any{map[string]any{"server": 999, "key": "1"}}}, "not_allowed"},
	} {
		if f := expectValidation(t, anna.do(t, http.MethodPut, path, tc.body)); f["libraries"] != tc.code {
			t.Errorf("%v: %v, want %s", tc.body, f, tc.code)
		}
	}
	// Music can't be read.
	if f := expectValidation(t, chooseLibraries(t, anna, id, "Example Home/Music")); f["libraries"] != "not_allowed" {
		t.Fatalf("music: %v", f)
	}
	boris, _ := accountWithClient(t, env, admin, "boris@example.com", newPassword())
	server := myMedia(t, anna)[0].Servers[1]
	expectError(t, boris.do(t, http.MethodPut, path, map[string]any{"libraries": []any{map[string]any{"server": server.ID, "key": plexfake.LibMovies}}}),
		http.StatusNotFound, "media_server_account_not_found")

	// Movies only: read as a first read; Family Movies stays off.
	expectStatus(t, chooseLibraries(t, anna, id, "Example Home/Movies"), http.StatusOK)
	if a := myMedia(t, anna)[0]; a.Phase != "reading" {
		t.Fatalf("after the choice: %+v", a)
	}
	env.sync(t)
	p := openImport(t, anna, nil)
	// Movies only: no tab of series, which no library read has.
	if got := p.tabs(); got != "movie 6" {
		t.Fatalf("tabs: %s", got)
	}
	if f := expectValidation(t, anna.do(t, http.MethodGet, importPath(t, anna)+"?type=series", nil)); f["type"] != "not_allowed" {
		t.Fatalf("the series of no library read: %v", f)
	}
	for _, l := range myMedia(t, anna)[0].Servers[1].Libraries {
		if l.Read != (l.Title == "Movies") {
			t.Errorf("%s: read %v", l.Title, l.Read)
		}
	}
	if got := movieServers(t, anna, spiritedID); len(got) != 0 {
		t.Fatalf("Spirited Away is on her server while its library is off: %+v", got)
	}
	if got := movieServers(t, anna, arrivalID); len(got) != 1 {
		t.Fatalf("Arrival: %+v", got)
	}

	// Family Movies turned on later is read whole, as a first read: its past
	// goes to the import page, not to the sync screen.
	expectStatus(t, chooseLibraries(t, anna, id, "Example Home/Movies", "Example Home/Family Movies"), http.StatusOK)
	if a := myMedia(t, anna)[0]; a.Phase != "reading" {
		t.Fatalf("a library turned on: %+v", a)
	}
	env.sync(t)
	if a := myMedia(t, anna)[0]; a.Phase != "ready" {
		t.Fatalf("after its read: %+v", a)
	}
	if n := importReady(t, anna); n != 7 { // what waits on the page now: Family Movies' one and Movies' six
		t.Fatalf("ready to import after Family Movies: %d", n)
	}
	if s := syncPage(t, anna, nil); s.Total != 0 {
		t.Fatalf("the sync screen: %+v", s)
	}
	if got := movieServers(t, anna, spiritedID); len(got) != 1 {
		t.Fatalf("Spirited Away after its library was turned on: %+v", got)
	}

	// Movies off: no longer read, nor on her server; with no one else
	// reading it, what was stored of it is forgotten.
	expectStatus(t, chooseLibraries(t, anna, id, "Example Home/Family Movies"), http.StatusOK)
	if got := movieServers(t, anna, arrivalID); len(got) != 0 {
		t.Fatalf("Arrival with Movies off: %+v", got)
	}
	var n int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM media_server_items WHERE library_key = ? AND server_id =
		(SELECT id FROM media_servers WHERE machine_id = ?)`, plexfake.LibMovies, plexfake.HomeMachineID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("Movies' items: %d %v", n, err)
	}
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInception, 0, time.Date(2026, 3, 2, 20, 0, 0, 0, time.UTC))
	env.syncNow(t, anna)
	if s := syncPage(t, anna, nil); s.Total != 0 {
		t.Fatalf("a play in a library that is off is suggested: %+v", s)
	}
}

func TestUnmatchedItemsCanBeIgnored(t *testing.T) {
	env, anna, boris := firstConnection(t)
	env.sync(t)
	// Not matched: a tab of its own, of every type, with where the item is
	// in Plex (its library and server).
	q := url.Values{"filter": {"unmatched"}, "type": {"series"}} // the type is no matter
	un := openImport(t, anna, q)
	video := importRow(t, un, "Framepage Home Video")
	if video.State != "unmatched" || video.Reason == nil || *video.Reason != "no_ids" || video.TitleID != nil || video.Plex != nil || un.Ignored != 0 ||
		video.Library == nil || video.Library.Title != "Movies" || video.Library.Server.Name != "Example Home" || un.Type != nil || un.Unmatched != 1 {
		t.Fatalf("not matched: %+v", un)
	}
	ignore := "/api/me/media/items/" + strconv.FormatInt(video.ID, 10) + "/ignore"
	expectStatus(t, anna.do(t, http.MethodPut, ignore, nil), http.StatusNoContent)
	q = url.Values{"filter": {"unmatched"}}
	after := openImport(t, anna, q)
	if len(after.Items) != 0 || after.Ignored != 1 || after.Unmatched != 0 {
		t.Fatalf("after Ignore: %+v", after)
	}
	q.Set("ignored", "true")
	if shown := openImport(t, anna, q); len(shown.Items) != 1 || !shown.Items[0].Ignored {
		t.Fatalf("Show ignored: %+v", shown.Items)
	}
	// Boris reads the same library: his page still lists it.
	if bp := openImport(t, boris, url.Values{"filter": {"unmatched"}}); len(bp.Items) != 1 || bp.Items[0].Ignored {
		t.Fatalf("Boris' page: %+v", bp.Items)
	}
	if u := unmatched(t, anna); len(u.Items) != 0 {
		t.Fatalf("the unmatched list leaves the ignored out: %+v", u)
	}
	expectStatus(t, anna.do(t, http.MethodDelete, ignore, nil), http.StatusNoContent)
	q.Del("ignored")
	if back := openImport(t, anna, q); len(back.Items) != 1 || back.Ignored != 0 {
		t.Fatalf("shown again: %+v", back)
	}
	// Only items not matched, of libraries she reads.
	arrival := importRow(t, openImport(t, anna, tab("movie", "new")), "Arrival")
	expectError(t, anna.do(t, http.MethodPut, "/api/me/media/items/"+strconv.FormatInt(arrival.ID, 10)+"/ignore", nil), http.StatusNotFound, "media_item_not_found")
	expectError(t, anna.do(t, http.MethodPut, "/api/me/media/items/999999/ignore", nil), http.StatusNotFound, "media_item_not_found")
	expectError(t, anna.do(t, http.MethodPut, "/api/me/media/items/x/ignore", nil), http.StatusNotFound, "media_item_not_found")
}

// The import page and its notice follow the user's library types: a type
// turned off is neither listed nor counted, nor imported.
func TestImportFollowsLibraryTypes(t *testing.T) {
	env, anna, _ := firstConnection(t)
	env.sync(t)
	setLibraryTypes(t, anna, "series")
	if n := importReady(t, anna); n != 1 {
		t.Fatalf("series only: %d ready", n)
	}
	p := openImport(t, anna, nil)
	if got := p.tabs(); got != "series 1" || *p.Type != "series" || p.Unmatched != 0 {
		t.Fatalf("tabs of series only: %s, not matched %d", got, p.Unmatched)
	}
	if f := expectValidation(t, anna.do(t, http.MethodGet, importPath(t, anna)+"?type=movie", nil)); f["type"] != "not_allowed" {
		t.Fatalf("the movies tab with movies off: %v", f)
	}
	if f := expectValidation(t, anna.do(t, http.MethodPost, importPath(t, anna), map[string]any{"statuses": true, "ratings": true,
		"titles": []map[string]any{{"id": pidOf(arrivalID)}}})); f["titles"] != "not_allowed" {
		t.Fatalf("a movie with movies off: %v", f)
	}
	setLibraryTypes(t, anna, "movie", "series")
	if p := openImport(t, anna, nil); p.tabs() != "movie 8, series 1" {
		t.Fatalf("tabs with movies back: %s", p.tabs())
	}
}

// A title in two libraries (here on two servers) is one row: what Plex
// says of it is put together, the newest rating and the status furthest
// on, and the import takes it once.
func TestATitleInTwoLibrariesIsOneRow(t *testing.T) {
	env, anna, _ := firstConnection(t)
	// The friend's server has Arrival too (instead of Parasite).
	if err := env.plex.Match(plexfake.Control{Server: plexfake.Other, Key: plexfake.KeyParasite, GUID: "plex://movie/5d776b83fb0d55001f56a04b",
		GUIDs: []string{"tmdb://" + strconv.Itoa(arrivalID)}}); err != nil {
		t.Fatal(err)
	}
	// Rated later on the friend's server: its rating is the newest one.
	env.plexRate(t, plexfake.Other, "owner", plexfake.KeyParasite, f64(6), time.Date(2026, 3, 5, 20, 0, 0, 0, time.UTC))
	env.sync(t)

	p := openImport(t, anna, tab("movie", "new"))
	var arrivals []importRowBody
	for _, r := range p.Items {
		if r.Title == "Arrival" {
			arrivals = append(arrivals, r)
		}
	}
	if len(arrivals) != 1 || p.Matching != 7 || p.Counts["new"] != 7 || p.tabs() != "movie 7, series 1" {
		t.Fatalf("Arrival in two libraries: %d rows, %d new, %s", len(arrivals), p.Matching, p.tabs())
	}
	if a := arrivals[0]; a.Plex.Status != "completed" || a.Plex.Rating == nil || *a.Plex.Rating != 6 || a.Plex.Plays != 1 {
		t.Fatalf("Arrival put together: %+v", a.Plex)
	}
	// The row is the title as Framepage has it: its name in the language (the rows sorted by it), whatever Plex calls it;
	// it is found by that name, the original one and every name Plex gives it.
	withLang := func(v url.Values, lang, q string) url.Values {
		v.Set("lang", lang)
		if q != "" {
			v.Set("q", q)
		}
		return v
	}
	ru := openImport(t, anna, withLang(tab("movie", "new"), "ru", ""))
	var names []string
	for _, r := range ru.Items {
		names = append(names, r.Title)
	}
	if !slices.Contains(names, "Прибытие") || !slices.IsSortedFunc(names, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) }) {
		t.Fatalf("in Russian: %v", names)
	}
	for _, q := range []string{"прибыт", "Parasite", "arrival"} {
		if p := openImport(t, anna, withLang(tab("movie", "new"), "ru", q)); len(p.Items) != 1 || p.Items[0].Title != "Прибытие" || p.Items[0].Year == nil || *p.Items[0].Year != 2016 {
			t.Fatalf("q=%s: %+v", q, p.Items)
		}
	}
	if r := applyImport(t, anna, map[string]any{"statuses": true, "ratings": true, "titles": []map[string]any{{"id": pidOf(arrivalID)}}}); r.Titles != 1 || r.Added != 1 || r.Ratings != 1 {
		t.Fatalf("import: %+v", r)
	}
	if s, rating, _ := env.entryOf(t, "anna@example.com", "movie", arrivalID); s != "completed" || rating != 12 {
		t.Fatalf("Arrival: %s %d", s, rating)
	}
	if same := openImport(t, anna, tab("movie", "same")); len(same.Items) != 1 || same.Items[0].Title != "Arrival" {
		t.Fatalf("same: %+v", same.Items)
	}
}

// The categories filter a type's rows: any of the categories asked; the
// counts of the states follow the categories, those of the categories the
// state.
func TestImportFiltersByCategory(t *testing.T) {
	env, anna, _ := firstConnection(t)
	env.sync(t)
	// Arrival is a documentary too (as an administrator could say).
	if _, err := env.db.Exec(`INSERT INTO title_categories (title_id, category) SELECT id, 'documentary' FROM titles WHERE type = 'movie' AND tmdb_id = ?`, arrivalID); err != nil {
		t.Fatal(err)
	}
	titles := func(p importPageBody) string {
		var out []string
		for _, r := range p.Items {
			out = append(out, r.Title)
		}
		return strings.Join(out, ", ")
	}
	anime := openImport(t, anna, tab("movie", "new", "anime"))
	if titles(anime) != "Spirited Away" || anime.Matching != 1 || strings.Join(anime.Categories, ",") != "anime" ||
		anime.Counts["new"] != 1 || anime.Counts["same"] != 0 || anime.CategoryCounts["live_action"] != 7 || anime.CategoryCounts["documentary"] != 1 {
		t.Fatalf("anime: %s, %+v", titles(anime), anime)
	}
	either := openImport(t, anna, tab("movie", "new", "anime", "documentary"))
	if titles(either) != "Arrival, Spirited Away" || either.Counts["new"] != 2 {
		t.Fatalf("anime or documentary: %s, %v", titles(either), either.Counts)
	}
	// A title of two categories is in both.
	if r := importRow(t, either, "Arrival"); strings.Join(r.Categories, ",") != "live_action,documentary" {
		t.Fatalf("Arrival: %v", r.Categories)
	}
	if live := openImport(t, anna, tab("movie", "new", "live_action")); live.Matching != 7 || importRow(t, live, "Arrival").Title != "Arrival" {
		t.Fatalf("live action: %s", titles(live))
	}
	// The tabs count every category.
	if got := either.tabs(); got != "movie 8, series 1" {
		t.Fatalf("tabs: %s", got)
	}
	// The counts of the categories follow the state shown.
	if same := openImport(t, anna, tab("movie", "same", "anime")); len(same.Items) != 0 || same.CategoryCounts["anime"] != 0 || same.CategoryCounts["live_action"] != 0 {
		t.Fatalf("same: %+v", same)
	}
}

// homeLibrary is a library of Example Home as c's only account sees it.
func homeLibrary(t *testing.T, c *client, title string) mediaLibraryBody {
	t.Helper()
	for _, sv := range myMedia(t, c)[0].Servers {
		for _, l := range sv.Libraries {
			if sv.Name == "Example Home" && l.Title == title {
				return l
			}
		}
	}
	t.Fatalf("no library %s", title)
	return mediaLibraryBody{}
}

// itemsOf counts what is stored of a library of Example Home.
func (e *testEnv) itemsOf(t *testing.T, key string) int {
	t.Helper()
	var n int
	if err := e.db.QueryRow(`SELECT COUNT(*) FROM media_server_items WHERE library_key = ? AND server_id =
		(SELECT id FROM media_servers WHERE machine_id = ?)`, key, plexfake.HomeMachineID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestLibrariesOfATypeTurnedOffCantBeTurnedOn(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	withMovieKey(t, admin)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	env.plex.SignInAs("owner")
	id := connectPlexUnchosen(t, anna)
	env.sync(t)
	setLibraryTypes(t, anna, "movie")

	// Series off: TV Shows says so and can't be turned on; music isn't a type of titles.
	for title, off := range map[string]bool{"Movies": false, "TV Shows": true, "Music": false} {
		if l := homeLibrary(t, anna, title); l.TypeOff != off {
			t.Errorf("%s with series off: %+v", title, l)
		}
	}
	if f := expectValidation(t, chooseLibraries(t, anna, id, "Example Home/Movies", "Example Home/TV Shows")); f["libraries"] != "type_off" {
		t.Fatalf("TV Shows with series off: %v", f)
	}
	expectStatus(t, chooseLibraries(t, anna, id, "Example Home/Movies"), http.StatusOK)
	env.sync(t)
	if n := env.itemsOf(t, plexfake.LibTV); n != 0 || env.itemsOf(t, plexfake.LibMovies) == 0 {
		t.Fatalf("TV Shows read with series off: %d", n)
	}

	// Series on: TV Shows can be turned on, but stays off until it is.
	setLibraryTypes(t, anna, "movie", "series")
	if l := homeLibrary(t, anna, "TV Shows"); l.TypeOff || l.Read {
		t.Fatalf("TV Shows with series on: %+v", l)
	}
	expectStatus(t, chooseLibraries(t, anna, id, "Example Home/Movies", "Example Home/TV Shows"), http.StatusOK)
	env.sync(t)

	// Series off again: TV Shows read already stays on, with what was read of it.
	setLibraryTypes(t, anna, "movie")
	if l := homeLibrary(t, anna, "TV Shows"); !l.TypeOff || !l.Read {
		t.Fatalf("TV Shows read, then series off: %+v", l)
	}
	if n := env.itemsOf(t, plexfake.LibTV); n == 0 {
		t.Fatal("TV Shows' items went with series off")
	}
	expectStatus(t, chooseLibraries(t, anna, id, "Example Home/Movies", "Example Home/TV Shows"), http.StatusOK)
	// Turned off by her, it can't come back while series are off.
	expectStatus(t, chooseLibraries(t, anna, id, "Example Home/Movies"), http.StatusOK)
	if f := expectValidation(t, chooseLibraries(t, anna, id, "Example Home/Movies", "Example Home/TV Shows")); f["libraries"] != "type_off" {
		t.Fatalf("TV Shows turned on again with series off: %v", f)
	}
}

func TestAChoiceSavedWhileAServerDoesntAnswerKeepsItsLibraries(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	id := myMedia(t, anna)[0].ID
	closed := httptest.NewServer(http.NotFoundHandler())
	closedURL := closed.URL
	closed.Close()
	env.rewriteResources(t, func(list []map[string]any) []map[string]any {
		for _, sv := range list {
			if sv["clientIdentifier"] != plexfake.HomeMachineID {
				continue
			}
			conns, _ := sv["connections"].([]any)
			for _, c := range conns {
				c.(map[string]any)["uri"] = closedURL
			}
		}
		return list
	})
	env.sync(t) // Example Home doesn't answer: none of its libraries is listed

	// Saved with only what is listed: Example Home's libraries aren't taken for turned off.
	expectStatus(t, chooseLibraries(t, anna, id, "Example Friend/Movies"), http.StatusOK)
	env.setPlexHook(nil)
	env.sync(t)
	for _, title := range []string{"Movies", "Family Movies", "TV Shows"} {
		if l := homeLibrary(t, anna, title); !l.Read {
			t.Errorf("%s once Example Home answers again: %+v", title, l)
		}
	}
}
