package server

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"framepage/internal/publicid"
	"framepage/internal/store"
)

// MCP tests use the SDK's own client against the real handler, with their own
// HTTP client: /mcp is not part of api/openapi.yaml.

const (
	interstellar = 157336
	inception    = 27205
	arrival      = 329865
)

type bearerTransport struct{ token string }

func (b bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	if b.token != "" {
		r.Header.Set("Authorization", "Bearer "+b.token)
	}
	return http.DefaultTransport.RoundTrip(r)
}

// newMCPToken makes a token through the real API for the signed-in client.
func newMCPToken(t *testing.T, c *client, scopes ...string) string {
	t.Helper()
	return createToken(t, c, map[string]any{"name": "assistant", "scopes": scopes}, http.StatusCreated).Token
}

func connectMCP(t *testing.T, env *testEnv, token string) *mcp.ClientSession {
	t.Helper()
	cl := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	s, err := cl.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: env.srv.URL + "/mcp", HTTPClient: &http.Client{Transport: bearerTransport{token}},
	}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// call runs a tool and decodes its structured result into out (nil to skip).
func call(t *testing.T, s *mcp.ClientSession, name string, args map[string]any, out any) *mcp.CallToolResult {
	t.Helper()
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if out != nil && !res.IsError {
		b, _ := json.Marshal(res.StructuredContent)
		if err := json.Unmarshal(b, out); err != nil {
			t.Fatalf("%s: decode %s: %v", name, b, err)
		}
	}
	return res
}

func resultText(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

func mustFail(t *testing.T, res *mcp.CallToolResult, contains string) {
	t.Helper()
	if !res.IsError || !strings.Contains(resultText(res), contains) {
		t.Fatalf("want a tool error containing %q, got isError=%v %q", contains, res.IsError, resultText(res))
	}
}

type mcpSearch struct {
	Results []struct {
		ID, Title     string
		OriginalTitle string  `json:"original_title"`
		Year          *int    `json:"year"`
		MyStatus      *string `json:"my_status"`
	}
}

type mcpEntry struct {
	Status  string
	Rating  *float64
	AddedAt string `json:"added_at"`
}

type mcpEntryResult struct{ Entry mcpEntry }

func mcpAdd(t *testing.T, s *mcp.ClientSession, id, status string) (mcpEntry, bool) {
	t.Helper()
	var out struct {
		Entry mcpEntry
		Added bool
	}
	args := map[string]any{"id": id}
	if status != "" {
		args["status"] = status
	}
	if res := call(t, s, "add_to_library", args, &out); res.IsError {
		t.Fatalf("add: %s", resultText(res))
	}
	return out.Entry, out.Added
}

func TestMCPToolsListFollowsScopes(t *testing.T) {
	env, _, anna := movieEnv(t)
	names := func(s *mcp.ClientSession) map[string]*mcp.Tool {
		res, err := s.ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]*mcp.Tool{}
		for _, tool := range res.Tools {
			m[tool.Name] = tool
		}
		return m
	}

	all := names(connectMCP(t, env, newMCPToken(t, anna, "read", "write")))
	if len(all) != 6 {
		t.Fatalf("read+write token sees %d tools", len(all))
	}
	for _, n := range []string{"search_movies", "list_my_movies"} {
		if a := all[n].Annotations; a == nil || !a.ReadOnlyHint {
			t.Errorf("%s must be read-only: %+v", n, a)
		}
	}
	if a := all["get_movie"].Annotations; a == nil || a.ReadOnlyHint || !a.IdempotentHint || *a.DestructiveHint {
		t.Errorf("get_movie imports, so it is idempotent but not read-only: %+v", a)
	}
	// Write tools are never idempotent (a client could repeat them on its own); remove and update are destructive.
	for _, n := range []string{"add_to_library", "update_my_movie", "remove_from_library"} {
		if a := all[n].Annotations; a == nil || a.IdempotentHint || a.ReadOnlyHint {
			t.Errorf("%s: %+v", n, a)
		}
	}
	for _, n := range []string{"update_my_movie", "remove_from_library"} {
		if a := all[n].Annotations; a.DestructiveHint != nil && !*a.DestructiveHint {
			t.Errorf("%s must be destructive: %+v", n, a)
		}
	}
	// Open world: only the tools that may ask TMDB.
	for n, want := range map[string]bool{"search_movies": true, "get_movie": true, "add_to_library": true,
		"list_my_movies": false, "update_my_movie": false, "remove_from_library": false} {
		if a := all[n].Annotations; a.OpenWorldHint == nil || *a.OpenWorldHint != want {
			t.Errorf("%s: openWorldHint %v, want %v", n, a.OpenWorldHint, want)
		}
	}
	for n, tool := range all {
		if tool.Description == "" || tool.OutputSchema == nil {
			t.Errorf("%s needs a description and an output schema", n)
		}
	}

	roSession := connectMCP(t, env, newMCPToken(t, anna, "read"))
	ro := names(roSession)
	if _, err := roSession.CallTool(context.Background(), &mcp.CallToolParams{Name: "remove_from_library", Arguments: map[string]any{"id": "x"}}); err == nil {
		t.Error("a read-only token must not be able to call a write tool")
	}
	got := []string{}
	for n := range ro {
		got = append(got, n)
	}
	slices.Sort(got)
	if strings.Join(got, ",") != "get_movie,list_my_movies,search_movies" {
		t.Fatalf("read-only token sees %v", got)
	}
}

func TestMCPAuthentication(t *testing.T) {
	env, _, anna := movieEnv(t)
	post := func(token string, headers map[string]string) *http.Response {
		req, _ := http.NewRequest(http.MethodPost, env.srv.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		for k, v := range headers {
			if k == "Host" {
				req.Host = v
			} else {
				req.Header.Set(k, v)
			}
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { resp.Body.Close() })
		return resp
	}

	valid := newMCPToken(t, anna, "read")
	deleted := createToken(t, anna, good("to delete"), http.StatusCreated)
	expectStatus(t, anna.do(t, http.MethodDelete, "/api/me/tokens/"+strconv.FormatInt(deleted.ID, 10), nil), http.StatusNoContent)
	short := createToken(t, anna, map[string]any{"name": "short", "scopes": []string{"read"}, "expiresInDays": 30}, http.StatusCreated)

	for name, tok := range map[string]string{"no header": "", "wrong token": "fpat_" + strings.Repeat("x", 43), "deleted": deleted.Token} {
		resp := post(tok, nil)
		if resp.StatusCode != http.StatusUnauthorized || resp.Header.Get("WWW-Authenticate") == "" {
			t.Errorf("%s: status %d, WWW-Authenticate %q", name, resp.StatusCode, resp.Header.Get("WWW-Authenticate"))
		}
		if code := errorCode(t, resp); code != "unauthenticated" {
			t.Errorf("%s: error code %q, want the server's JSON error", name, code)
		}
	}
	// A session cookie is no way in.
	req, _ := http.NewRequest(http.MethodPost, env.srv.URL+"/mcp", strings.NewReader(`{}`))
	for _, c := range anna.http.Jar.Cookies(env.url) {
		req.AddCookie(c)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("cookie only: status %d", resp.StatusCode)
	}

	if resp := post(valid, nil); resp.StatusCode != http.StatusOK {
		t.Errorf("valid token: status %d", resp.StatusCode)
	}
	if resp := post(valid, map[string]string{"Origin": "https://evil.example.com"}); resp.StatusCode != http.StatusForbidden || errorCode(t, resp) != "forbidden_origin" {
		t.Errorf("foreign origin: status %d", resp.StatusCode)
	}
	if resp := post(valid, map[string]string{"Origin": env.srv.URL}); resp.StatusCode != http.StatusOK {
		t.Errorf("same origin: status %d", resp.StatusCode)
	}
	// Behind a reverse proxy on the same machine: a loopback connection with the public Host.
	if resp := post(valid, map[string]string{"Host": "framepage.example.com"}); resp.StatusCode != http.StatusOK {
		t.Errorf("public Host through a local proxy: status %d", resp.StatusCode)
	}
	// The transport's own refusals are the server's JSON errors too.
	if resp := post(valid, map[string]string{"Content-Type": "text/plain"}); resp.StatusCode != http.StatusUnsupportedMediaType || errorCode(t, resp) != "unsupported_media_type" {
		t.Errorf("text/plain: status %d", resp.StatusCode)
	}

	env.advance(31 * 24 * time.Hour)
	if resp := post(short.Token, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("expired token: status %d", resp.StatusCode)
	}
}

func TestMCPSearchAndOpenFoundMovie(t *testing.T) {
	env, _, anna := movieEnv(t)
	addToLibrary(t, anna, inception, "completed", http.StatusCreated)
	s := connectMCP(t, env, newMCPToken(t, anna, "read", "write"))

	var found mcpSearch
	if res := call(t, s, "search_movies", map[string]any{"query": "inte"}, &found); res.IsError || resultText(res) == "" {
		t.Fatalf("search: %q", resultText(res))
	}
	if len(found.Results) == 0 || found.Results[0].Title != "Interstellar" {
		t.Fatalf("results: %+v", found.Results)
	}
	id := found.Results[0].ID
	if !publicid.Valid(id) || id != pidOf(interstellar) || found.Results[0].MyStatus != nil {
		t.Fatalf("id %q, status %v", id, found.Results[0].MyStatus)
	}
	if local, _ := env.store.TitleByPublicID(context.Background(), id); local.ID != 0 {
		t.Fatal("a TMDB-only result is not in the catalog yet")
	}

	// The catalog's own match comes first, then TMDB's, without repeats; the limit holds.
	var two mcpSearch
	call(t, s, "search_movies", map[string]any{"query": "in", "limit": 1}, &two)
	if len(two.Results) != 1 {
		t.Fatalf("limit 1: %+v", two.Results)
	}
	var inc mcpSearch
	call(t, s, "search_movies", map[string]any{"query": "inception"}, &inc)
	if len(inc.Results) != 1 || inc.Results[0].MyStatus == nil || *inc.Results[0].MyStatus != "completed" {
		t.Fatalf("catalog + TMDB without repeats, with my status: %+v", inc.Results)
	}
	mustFail(t, call(t, s, "search_movies", map[string]any{"query": "inte", "limit": 21}, nil), "limit")
	mustFail(t, call(t, s, "search_movies", map[string]any{"query": "  "}, nil), "empty")

	var m struct {
		ID             string
		Title          string
		OriginalTitle  string `json:"original_title"`
		Year           int
		ReleaseDate    string `json:"release_date"`
		RuntimeMinutes int    `json:"runtime_minutes"`
		Directors      []string
		Genres         []string
		Overview       string
		TMDBRating     float64   `json:"tmdb_rating"`
		TMDBVotes      int       `json:"tmdb_votes"`
		PageURL        string    `json:"page_url"`
		MyEntry        *mcpEntry `json:"my_entry"`
		IMDbID         *string   `json:"imdb_id"`
		Ratings        struct {
			IMDb    *struct{ Value float64 } `json:"imdb"`
			RTCrit  *struct{ Value float64 } `json:"rotten_tomatoes_critics"`
			MCUsers *struct{ Value float64 } `json:"metacritic_users"`
			MCCrit  *struct{ Value float64 } `json:"metacritic_critics"`
			RTURL   *string                  `json:"rotten_tomatoes_url"`
		} `json:"ratings"`
	}
	if res := call(t, s, "get_movie", map[string]any{"id": id}, &m); res.IsError {
		t.Fatalf("get_movie: %s", resultText(res))
	}
	// Ratings are null until the job has fetched them; the IMDb id is TMDB's.
	if m.IMDbID == nil || *m.IMDbID != "tt0816692" || m.Ratings.IMDb != nil || m.Ratings.RTCrit != nil || m.Ratings.RTURL != nil {
		t.Fatalf("before the ratings job: %v %+v", m.IMDbID, m.Ratings)
	}
	title, err := env.store.TitleByPublicID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	// Ratings show only while the server has an MDBList key (the job's work is
	// played here by saving rows directly, so the key is never opened).
	if err := env.store.SetMDBListKey(context.Background(), store.MDBListKey{Sealed: "sealed", Last4: "fake", CheckedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	rt := "/m/interstellar_2014"
	if err := env.store.SaveTitleRatings(context.Background(), title.ID, "", []store.TitleRating{
		{Source: store.RatingIMDb, Value: 8.7}, {Source: store.RatingTomatoes, Value: 73, URL: &rt}, {Source: store.RatingMetacriticUser, Value: 8.6},
	}, time.Now()); err != nil {
		t.Fatal(err)
	}
	m.Ratings.IMDb, m.Ratings.RTCrit, m.Ratings.MCUsers = nil, nil, nil
	call(t, s, "get_movie", map[string]any{"id": id}, &m)
	if m.Ratings.IMDb == nil || m.Ratings.IMDb.Value != 8.7 || m.Ratings.RTCrit == nil || m.Ratings.RTCrit.Value != 73 ||
		m.Ratings.MCUsers == nil || m.Ratings.MCUsers.Value != 8.6 || m.Ratings.MCCrit != nil || m.Ratings.RTURL == nil || *m.Ratings.RTURL != "https://www.rottentomatoes.com"+rt {
		t.Fatalf("ratings: %+v", m.Ratings)
	}
	if m.ID != id || m.Title != "Interstellar" || m.Year != 2014 || m.RuntimeMinutes != 169 || m.ReleaseDate != "2014-11-05" ||
		len(m.Directors) != 1 || m.Directors[0] != "Christopher Nolan" || len(m.Genres) != 3 || m.Overview == "" ||
		m.TMDBRating != 8.4 || m.TMDBVotes != 37200 || m.PageURL != env.srv.URL+"/movies/"+id || m.MyEntry != nil {
		t.Fatalf("movie: %+v", m)
	}
	// Opening it imported it into the catalog.
	if _, err := env.store.TitleByPublicID(context.Background(), id); err != nil {
		t.Fatalf("after get_movie: %v", err)
	}

	// An id found by search can also be added right away.
	var found2 mcpSearch
	call(t, s, "search_movies", map[string]any{"query": "arrival"}, &found2)
	e, added := mcpAdd(t, s, found2.Results[0].ID, "")
	if !added || e.Status != "planning" || e.Rating != nil || e.AddedAt == "" {
		t.Fatalf("add: %+v %v", e, added)
	}
	call(t, s, "get_movie", map[string]any{"id": found2.Results[0].ID}, &m)
	if m.MyEntry == nil || m.MyEntry.Status != "planning" {
		t.Fatalf("my_entry: %+v", m.MyEntry)
	}

	mustFail(t, call(t, s, "get_movie", map[string]any{"id": publicid.MustFor(publicid.TMDBMovie, 1)}, nil), "Unknown movie id")
	mustFail(t, call(t, s, "get_movie", map[string]any{"id": "nonsense"}, nil), "Unknown movie id")
}

// A search result's id needs no search to work: it encodes the TMDB id, so it
// stays valid after any time and restart.
func TestMCPAnyTMDBMovieIDWorksWithoutSearch(t *testing.T) {
	env, _, anna := movieEnv(t)
	s := connectMCP(t, env, newMCPToken(t, anna, "read", "write"))
	id := pidOf(interstellar)
	var m struct{ ID string }
	if res := call(t, s, "get_movie", map[string]any{"id": id}, &m); res.IsError || m.ID != id {
		t.Fatalf("get_movie: %q %+v", resultText(res), m)
	}
	// Changing or removing a movie the catalog lacks says it isn't in the library, and imports nothing.
	other := pidOf(arrival)
	mustFail(t, call(t, s, "update_my_movie", map[string]any{"id": other, "status": "completed"}, nil), "not in the user's library")
	mustFail(t, call(t, s, "remove_from_library", map[string]any{"id": other}, nil), "not in the user's library")
	if _, err := env.store.TitleByPublicID(context.Background(), other); err == nil {
		t.Fatal("imported by a change")
	}
}
func TestMCPWithoutTMDBKeyOrWhenItFails(t *testing.T) {
	env, admin, anna := movieEnv(t)
	addToLibrary(t, anna, inception, "planning", http.StatusCreated)
	s := connectMCP(t, env, newMCPToken(t, anna, "read", "write"))

	storeKey(t, env, "rejected-key-value") // TMDB refuses it
	var found mcpSearch
	res := call(t, s, "search_movies", map[string]any{"query": "inception"}, &found)
	if res.IsError || len(found.Results) != 1 || !strings.Contains(resultText(res), "TMDB") {
		t.Fatalf("TMDB failure: %v %q %+v", res.IsError, resultText(res), found)
	}

	expectStatus(t, admin.do(t, http.MethodDelete, "/api/admin/tmdb", nil), http.StatusNoContent)
	res = call(t, s, "search_movies", map[string]any{"query": "inception"}, &found)
	if res.IsError || len(found.Results) != 1 || strings.Contains(resultText(res), "TMDB") {
		t.Fatalf("no key: %v %q", res.IsError, resultText(res))
	}
	call(t, s, "search_movies", map[string]any{"query": "arrival"}, &found)
	if len(found.Results) != 0 {
		t.Fatalf("no key, no catalog match: %+v", found)
	}
}

func TestMCPListMyMovies(t *testing.T) {
	env, _, anna := movieEnv(t)
	addToLibrary(t, anna, interstellar, "completed", http.StatusCreated)
	addToLibrary(t, anna, inception, "completed", http.StatusCreated)
	addToLibrary(t, anna, arrival, "planning", http.StatusCreated)
	s := connectMCP(t, env, newMCPToken(t, anna, "read", "write"))

	type item struct {
		ID, Title, Status string
		Year              *int
		Rating            *float64
	}
	type listed struct {
		Items  []item
		Total  int
		Counts map[string]int
	}
	list := func(args map[string]any) listed {
		var l listed
		if res := call(t, s, "list_my_movies", args, &l); res.IsError {
			t.Fatalf("list %v: %s", args, resultText(res))
		}
		return l
	}
	var ids mcpSearch
	call(t, s, "search_movies", map[string]any{"query": "interstellar"}, &ids)
	if res := call(t, s, "update_my_movie", map[string]any{"id": ids.Results[0].ID, "rating": 9.5}, nil); res.IsError {
		t.Fatalf("rate Interstellar: %s", resultText(res))
	}
	call(t, s, "search_movies", map[string]any{"query": "inception"}, &ids)
	if res := call(t, s, "update_my_movie", map[string]any{"id": ids.Results[0].ID, "rating": 8}, nil); res.IsError {
		t.Fatalf("rate Inception: %s", resultText(res))
	}

	all := list(nil)
	if all.Total != 3 || len(all.Items) != 3 || all.Items[0].Title != "Arrival" || all.Counts["all"] != 3 ||
		all.Counts["completed"] != 2 || all.Counts["planning"] != 1 || all.Counts["dropped"] != 0 {
		t.Fatalf("default: %+v", all)
	}
	done := list(map[string]any{"status": "completed", "sort": "rating"})
	if done.Total != 2 || done.Items[0].Title != "Interstellar" || *done.Items[0].Rating != 9.5 ||
		done.Items[1].Title != "Inception" || done.Items[1].Rating == nil || *done.Items[1].Rating != 8 || done.Counts["all"] != 3 {
		t.Fatalf("completed by rating: %+v", done)
	}
	if byTitle := list(map[string]any{"sort": "title"}); byTitle.Items[0].Title != "Arrival" || byTitle.Items[2].Title != "Interstellar" {
		t.Fatalf("by title: %+v", byTitle.Items)
	}
	if byYear := list(map[string]any{"sort": "year"}); byYear.Items[0].Title != "Arrival" || byYear.Items[2].Title != "Inception" {
		t.Fatalf("by year: %+v", byYear.Items)
	}
	page := list(map[string]any{"sort": "title", "limit": 1, "offset": 1})
	if page.Total != 3 || len(page.Items) != 1 || page.Items[0].Title != "Inception" {
		t.Fatalf("page: %+v", page)
	}
	if past := list(map[string]any{"offset": 10}); past.Total != 3 || len(past.Items) != 0 {
		t.Fatalf("past the end: %+v", past)
	}
	mustFail(t, call(t, s, "list_my_movies", map[string]any{"status": "paused"}, nil), "status")
	mustFail(t, call(t, s, "list_my_movies", map[string]any{"sort": "mood"}, nil), "sort must be added, title, year, rating or activity.")
	mustFail(t, call(t, s, "list_my_movies", map[string]any{"limit": 101}, nil), "limit")
}

func TestMCPAddUpdateRemove(t *testing.T) {
	env, _, anna := movieEnv(t)
	addToLibrary(t, anna, inception, "planning", http.StatusCreated) // in the catalog
	rw := connectMCP(t, env, newMCPToken(t, anna, "read", "write"))
	var f mcpSearch
	call(t, rw, "search_movies", map[string]any{"query": "inception"}, &f)
	id := f.Results[0].ID

	if _, added := mcpAdd(t, rw, id, "completed"); added {
		t.Fatal("already in the library: added must be false")
	}
	var again struct{ Entry mcpEntry }
	call(t, rw, "add_to_library", map[string]any{"id": id}, &again)
	if again.Entry.Status != "planning" {
		t.Fatalf("an existing entry is left as it is: %+v", again.Entry)
	}
	// A movie can be watching (added so, changed to it, filtered by it) but is never paused.
	var set mcpEntryResult
	if res := call(t, rw, "update_my_movie", map[string]any{"id": id, "status": "watching"}, &set); res.IsError || set.Entry.Status != "watching" {
		t.Fatalf("watching: %s %+v", resultText(res), set)
	}
	var watching struct {
		Items  []struct{ Title, Status string }
		Counts map[string]int
	}
	if res := call(t, rw, "list_my_movies", map[string]any{"status": "watching"}, &watching); res.IsError || len(watching.Items) != 1 || watching.Counts["watching"] != 1 {
		t.Fatalf("list watching: %s %+v", resultText(res), watching)
	}
	if res := call(t, rw, "list_my_movies", nil, nil); !strings.Contains(resultText(res), " planning, 1 watching, ") {
		t.Fatalf("the summary names watching: %q", resultText(res))
	}
	call(t, rw, "update_my_movie", map[string]any{"id": id, "status": "planning"}, &set)
	mustFail(t, call(t, rw, "update_my_movie", map[string]any{"id": id, "status": "paused"}, nil), "status")
	mustFail(t, call(t, rw, "add_to_library", map[string]any{"id": id, "status": "paused"}, nil), "status")
	mustFail(t, call(t, rw, "update_my_movie", map[string]any{"id": id, "status": "in_progress"}, nil), "status")

	update := func(args map[string]any) mcpEntry {
		t.Helper()
		args["id"] = id
		var out mcpEntryResult
		if res := call(t, rw, "update_my_movie", args, &out); res.IsError {
			t.Fatalf("update %v: %s", args, resultText(res))
		}
		return out.Entry
	}
	mustFail(t, call(t, rw, "update_my_movie", map[string]any{"id": id, "rating": 8}, nil), "no rating")
	mustFail(t, call(t, rw, "update_my_movie", map[string]any{"id": id}, nil), "status, a rating")
	if e := update(map[string]any{"status": "completed", "rating": 7.5}); e.Status != "completed" || e.Rating == nil || *e.Rating != 7.5 {
		t.Fatalf("status and rating: %+v", e)
	}
	mustFail(t, call(t, rw, "update_my_movie", map[string]any{"id": id, "rating": 7.3}, nil), "0.5")
	mustFail(t, call(t, rw, "update_my_movie", map[string]any{"id": id, "rating": 11}, nil), "0.5")
	if e := update(map[string]any{"rating": 9}); *e.Rating != 9 || e.Status != "completed" {
		t.Fatalf("rating only: %+v", e)
	}
	if e := update(map[string]any{"rating": nil}); e.Rating != nil || e.Status != "completed" {
		t.Fatalf("rating null removes it: %+v", e)
	}
	update(map[string]any{"rating": 6})
	if e := update(map[string]any{"status": "planning"}); e.Status != "planning" || e.Rating != nil {
		t.Fatalf("moving to planning clears the rating: %+v", e)
	}

	var removed mcpEntryResult
	if res := call(t, rw, "remove_from_library", map[string]any{"id": id}, &removed); res.IsError || removed.Entry.Status != "planning" {
		t.Fatalf("remove: %q %+v", resultText(res), removed)
	}
	mustFail(t, call(t, rw, "remove_from_library", map[string]any{"id": id}, nil), "not in the user's library")
	mustFail(t, call(t, rw, "update_my_movie", map[string]any{"id": id, "status": "completed"}, nil), "add_to_library")
	if got := inLibrary(t, anna, "en"); len(got) != 0 {
		t.Fatalf("the web list: %+v", got)
	}
}

func TestMCPLanguageFollowsAccount(t *testing.T) {
	env, _, anna := movieEnv(t)
	addToLibrary(t, anna, interstellar, "completed", http.StatusCreated)
	s := connectMCP(t, env, newMCPToken(t, anna, "read"))
	title := func() string {
		var l struct{ Items []struct{ Title string } }
		call(t, s, "list_my_movies", nil, &l)
		return l.Items[0].Title
	}
	if got := title(); got != "Interstellar" {
		t.Fatalf("no locale chosen: %q", got)
	}
	expectStatus(t, patchMe(t, anna, map[string]string{"locale": "ru"}), http.StatusOK)
	// The account is read on every request, so the same connection follows the change.
	if got := title(); got != "Интерстеллар" {
		t.Fatalf("locale ru: %q", got)
	}
	var f mcpSearch
	call(t, s, "search_movies", map[string]any{"query": "интерстеллар"}, &f)
	if f.Results[0].Title != "Интерстеллар" {
		t.Fatalf("search: %+v", f.Results)
	}
	expectStatus(t, patchMe(t, anna, map[string]string{"locale": "de"}), http.StatusOK)
	call(t, s, "search_movies", map[string]any{"query": "chihiros reise"}, &f)
	if len(f.Results) == 0 || f.Results[0].Title != "Chihiros Reise ins Zauberland" {
		t.Fatalf("search in German: %+v", f.Results)
	}
}

func TestMCPLibrariesArePrivate(t *testing.T) {
	env, _, anna := movieEnv(t)
	bob := env.registerAccount(t, "bob@example.com", newPassword())
	addToLibrary(t, anna, interstellar, "completed", http.StatusCreated)
	addToLibrary(t, bob, inception, "dropped", http.StatusCreated)
	sa := connectMCP(t, env, newMCPToken(t, anna, "read", "write"))
	sb := connectMCP(t, env, newMCPToken(t, bob, "read", "write"))

	var l struct {
		Items  []struct{ Title string }
		Counts map[string]int
	}
	call(t, sa, "list_my_movies", nil, &l)
	if len(l.Items) != 1 || l.Items[0].Title != "Interstellar" || l.Counts["all"] != 1 {
		t.Fatalf("anna: %+v", l)
	}
	// The catalog is shared, so Anna can open Bob's movie, but it is not in her library.
	var f mcpSearch
	call(t, sa, "search_movies", map[string]any{"query": "inception"}, &f)
	if f.Results[0].MyStatus != nil {
		t.Fatalf("anna sees bob's status: %+v", f.Results)
	}
	mustFail(t, call(t, sa, "remove_from_library", map[string]any{"id": f.Results[0].ID}, nil), "not in the user's library")
	call(t, sb, "list_my_movies", nil, &l)
	if len(l.Items) != 1 || l.Items[0].Title != "Inception" || l.Items[0].Title == "Interstellar" {
		t.Fatalf("bob: %+v", l)
	}
}

// errorCode reads the server's JSON error ({"error": {"code", …}}) from a response.
func errorCode(t *testing.T, resp *http.Response) string {
	t.Helper()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q, want JSON", ct)
	}
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Errorf("decode error body: %v", err)
	}
	return body.Error.Code
}

// An unexpected failure reaches the model as a plain message, never the error
// itself (it may name tables or files).
func TestMCPHidesInternalErrors(t *testing.T) {
	env, _, anna := movieEnv(t)
	s := connectMCP(t, env, newMCPToken(t, anna, "read"))
	if _, err := env.db.Exec(`DROP TABLE library_entries`); err != nil {
		t.Fatal(err)
	}
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_my_movies", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	text := resultText(res)
	if !res.IsError || !strings.Contains(text, "something went wrong") || strings.Contains(text, "library_entries") {
		t.Fatalf("got %v %q", res.IsError, text)
	}
}

// What tools/list offers depends on the account (library types, token scope),
// so its cache hint must be private, never the SDK's default "public".
func TestMCPListResultsArePrivateToCache(t *testing.T) {
	env, _, anna := movieEnv(t)
	res, err := connectMCP(t, env, newMCPToken(t, anna, "read")).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tools) == 0 || res.CacheScope != "private" {
		t.Fatalf("tools/list: %d tools, cacheScope %q, want private", len(res.Tools), res.CacheScope)
	}

	// Movies off: no tools at all, still private.
	setLibraryTypes(t, anna, "series")
	res, err = connectMCP(t, env, newMCPToken(t, anna, "read")).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tools) != 0 || res.CacheScope != "private" {
		t.Fatalf("movies off: %d tools, cacheScope %q, want none and private", len(res.Tools), res.CacheScope)
	}
}
