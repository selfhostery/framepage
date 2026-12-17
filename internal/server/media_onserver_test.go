package server

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"framepage/internal/mediaserver/plex"
	"framepage/internal/mediaserver/plex/plexfake"
	"framepage/internal/tmdb/tmdbfake"
)

// "On your server" (docs/media-servers.md): the movie and series answers
// say where the title is, only on servers and libraries the user can open,
// and My library filters by it. All of it from the database.

const (
	arrivalID   = 329865 // the home server's Movies; the friend can open it
	spiritedID  = 129    // the home server's Family Movies; not shared with the friend
	parasiteID  = 496243 // the friend's own server
	severanceID = 95396  // the home server's TV Shows
	inceptionID = 27205
	aladdinID   = 812    // on no server
	freeSoloID  = 515042 // on no server
)

type onServerBody struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	URL  string `json:"url"`
}

// onServers reads where a movie or series (an API path) is, as seen by c.
func onServers(t *testing.T, c *client, path string) []onServerBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, path, nil)
	expectStatus(t, resp, http.StatusOK)
	var body struct {
		OnServers []onServerBody `json:"onServers"`
	}
	decode(t, resp, &body)
	if body.OnServers == nil {
		t.Fatalf("%s: onServers is null, want a list", path)
	}
	return body.OnServers
}

func movieServers(t *testing.T, c *client, tmdbID int) []onServerBody {
	t.Helper()
	return onServers(t, c, "/api/movies/"+pidOf(tmdbID))
}

func names(list []onServerBody) string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = s.Name
	}
	return strings.Join(out, ", ")
}

// serverEnv is a server with the administrator, a TMDB key, the owner of the
// home server (anna) and the friend (boris), both linked and read.
func serverEnv(t *testing.T) (env *testEnv, admin, anna, boris *client) {
	t.Helper()
	env = newTestEnv(t)
	admin = env.setupAdmin(t)
	withMovieKey(t, admin)
	anna, _ = accountWithClient(t, env, admin, "anna@example.com", newPassword())
	boris, _ = accountWithClient(t, env, admin, "boris@example.com", newPassword())
	env.plex.SignInAs("owner")
	connectPlex(t, anna)
	env.plex.SignInAs("friend")
	connectPlex(t, boris)
	env.sync(t)
	// The import pages are seen: the bell starts empty.
	openImport(t, anna, nil)
	openImport(t, boris, nil)
	return env, admin, anna, boris
}

func TestOnServersOnTheMovieAndSeriesPages(t *testing.T) {
	env, _, anna, _ := serverEnv(t)

	got := movieServers(t, anna, arrivalID)
	want := plex.WebURL(env.plexSrv.URL+"/plexapp", plexfake.HomeMachineID, plexfake.KeyArrival)
	if len(got) != 1 || got[0].Name != "Example Home" || got[0].Kind != "plex" || got[0].URL != want {
		t.Fatalf("Arrival: %+v, want Example Home at %s", got, want)
	}
	// The owner opens every library of the server, Family Movies too.
	if got := movieServers(t, anna, spiritedID); names(got) != "Example Home" {
		t.Fatalf("Spirited Away: %+v", got)
	}
	// A series is on a server as a whole.
	got = onServers(t, anna, "/api/series/"+seriesPid(severanceID))
	want = plex.WebURL(env.plexSrv.URL+"/plexapp", plexfake.HomeMachineID, plexfake.KeySeverance)
	if len(got) != 1 || got[0].Name != "Example Home" || got[0].URL != want {
		t.Fatalf("Severance: %+v, want %s", got, want)
	}
	// Not on any server she can open: an empty list, not null.
	if got := movieServers(t, anna, aladdinID); len(got) != 0 {
		t.Fatalf("Aladdin: %+v", got)
	}

	// The pages read only the database: no TMDB request, and the fake
	// Plex hears nothing more either.
	env.setPlexHook(func(w http.ResponseWriter, r *http.Request) bool {
		t.Errorf("a page read asked Plex: %s %s", r.Method, r.URL.Path)
		return false
	})
	defer env.setPlexHook(nil)
	before := tmdbfake.Requests.Load()
	movieServers(t, anna, arrivalID)
	onServers(t, anna, "/api/series/"+seriesPid(severanceID))
	if n := tmdbfake.Requests.Load() - before; n != 0 {
		t.Errorf("the pages asked TMDB %d times", n)
	}
}

func TestOnServersOnlyWhatTheUserCanOpen(t *testing.T) {
	_, _, anna, boris := serverEnv(t)

	// The friend opens Movies and TV Shows of the home server, not Family
	// Movies, and his own server.
	if got := movieServers(t, boris, arrivalID); names(got) != "Example Home" {
		t.Fatalf("Arrival: %+v", got)
	}
	if got := onServers(t, boris, "/api/series/"+seriesPid(severanceID)); names(got) != "Example Home" {
		t.Fatalf("Severance: %+v", got)
	}
	if got := movieServers(t, boris, spiritedID); len(got) != 0 {
		t.Fatalf("a movie of a library that isn't shared with him: %+v", got)
	}
	if got := movieServers(t, boris, parasiteID); names(got) != "Example Friend" {
		t.Fatalf("Parasite: %+v", got)
	}
	// The friend's server is shared with the owner (the fake plex.tv says so).
	if got := movieServers(t, anna, parasiteID); names(got) != "Example Friend" {
		t.Fatalf("Parasite for the owner: %+v", got)
	}
}

func TestOnServersListsEveryServerByName(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	withMovieKey(t, admin)
	boris, _ := accountWithClient(t, env, admin, "boris@example.com", newPassword())
	// The friend's own server has Arrival too.
	if err := env.plex.Match(plexfake.Control{Server: plexfake.Other, Key: plexfake.KeyParasite, GUID: "plex://movie/5d776b83fb0d55001f56a04b",
		GUIDs: []string{"tmdb://" + strconv.Itoa(arrivalID)}}); err != nil {
		t.Fatal(err)
	}
	env.plex.SignInAs("friend")
	connectPlex(t, boris)
	env.sync(t)

	got := movieServers(t, boris, arrivalID)
	if names(got) != "Example Friend, Example Home" {
		t.Fatalf("Arrival: %+v", got)
	}
	if got[0].URL == got[1].URL || !strings.Contains(got[0].URL, plexfake.OtherMachineID) || !strings.Contains(got[1].URL, plexfake.HomeMachineID) {
		t.Fatalf("each link opens its own server: %+v", got)
	}
}

func TestOnServersIsHiddenWhenAccessIsNotKnownForSure(t *testing.T) {
	env, _, _, boris := serverEnv(t)
	if got := movieServers(t, boris, arrivalID); len(got) != 1 {
		t.Fatalf("before: %+v", got)
	}
	state := func(query string, args ...any) {
		t.Helper()
		if _, err := env.db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	home := `(SELECT id FROM media_servers WHERE machine_id = ?)`

	// The server didn't answer, or refused the token: whatever was read
	// before, nothing is promised.
	for _, code := range []string{"unreachable", "token_refused", "wrong_server", "address_not_allowed"} {
		state(`UPDATE media_server_access SET error = ? WHERE server_id = `+home, code, plexfake.HomeMachineID)
		if got := movieServers(t, boris, arrivalID); len(got) != 0 {
			t.Fatalf("%s: %+v", code, got)
		}
		if got := onServers(t, boris, "/api/series/"+seriesPid(severanceID)); len(got) != 0 {
			t.Fatalf("%s, series: %+v", code, got)
		}
		// The friend's own server still answers.
		if got := movieServers(t, boris, parasiteID); names(got) != "Example Friend" {
			t.Fatalf("%s, the other server: %+v", code, got)
		}
	}
	state(`UPDATE media_server_access SET error = NULL`)
	if got := movieServers(t, boris, arrivalID); len(got) != 1 {
		t.Fatalf("answering again: %+v", got)
	}

	// The account itself can't be used: the plex.tv token was refused.
	state(`UPDATE media_server_accounts SET error = 'token_invalid'`)
	if got := movieServers(t, boris, arrivalID); len(got) != 0 {
		t.Fatalf("token_invalid: %+v", got)
	}
	state(`UPDATE media_server_accounts SET error = NULL`)

	// No access row for the library (not known to be open): no label.
	state(`DELETE FROM media_library_access`)
	if got := movieServers(t, boris, arrivalID); len(got) != 0 {
		t.Fatalf("no library access: %+v", got)
	}
}

func TestOnServersNeedsAMatchAndALinkedAccount(t *testing.T) {
	env, admin, anna, _ := serverEnv(t)
	// An item that isn't matched to a title gives nothing, even with ids left over.
	if _, err := env.db.Exec(`UPDATE media_server_items SET match = 'none' WHERE tmdb_id = ?`, arrivalID); err != nil {
		t.Fatal(err)
	}
	if got := movieServers(t, anna, arrivalID); len(got) != 0 {
		t.Fatalf("not matched: %+v", got)
	}
	// A user with no Plex has nothing.
	if got := movieServers(t, admin, inceptionID); len(got) != 0 {
		t.Fatalf("a user without a server: %+v", got)
	}
	// Unlinked: the answer is gone with the account.
	if got := movieServers(t, anna, inceptionID); len(got) != 1 {
		t.Fatalf("before: %+v", got)
	}
	resp := anna.do(t, http.MethodDelete, "/api/me/media/server-accounts/"+strconv.FormatInt(accountOf(t, anna), 10), nil)
	expectStatus(t, resp, http.StatusNoContent)
	if got := movieServers(t, anna, inceptionID); len(got) != 0 {
		t.Fatalf("after disconnecting: %+v", got)
	}
}

func accountOf(t *testing.T, c *client) int64 {
	t.Helper()
	return myMedia(t, c)[0].ID
}

type libraryAnswer struct {
	Items []struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		OnServer bool   `json:"onServer"`
	} `json:"items"`
	Counts         map[string]int `json:"counts"`
	CategoryCounts map[string]int `json:"categoryCounts"`
	HasServers     bool           `json:"hasServers"`
	Total          int            `json:"total"`
}

func (a libraryAnswer) ids() string {
	out := make([]string, len(a.Items))
	for i, it := range a.Items {
		out[i] = it.ID
	}
	return strings.Join(out, ",")
}

func libraryOf(t *testing.T, c *client, query string) libraryAnswer {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/library?"+query, nil)
	expectStatus(t, resp, http.StatusOK)
	var a libraryAnswer
	decode(t, resp, &a)
	return a
}

func TestLibraryFiltersByOnServer(t *testing.T) {
	env, admin, anna, boris := serverEnv(t)
	// Anna's library: two titles on her server (one planned, one watched) and
	// two that are not.
	addToLibrary(t, anna, arrivalID, "planning", http.StatusCreated)
	addToLibrary(t, anna, inceptionID, "completed", http.StatusCreated)
	addToLibrary(t, anna, aladdinID, "planning", http.StatusCreated)
	addToLibrary(t, anna, freeSoloID, "dropped", http.StatusCreated)

	all := libraryOf(t, anna, "sort=title")
	if !all.HasServers || len(all.Items) != 4 || all.Counts["all"] != 4 {
		t.Fatalf("no filter: %+v", all)
	}
	on := map[string]bool{}
	for _, it := range all.Items {
		on[it.Title] = it.OnServer
	}
	if len(on) != 4 || !on["Arrival"] || !on["Inception"] || on["Aladdin"] || on["Free Solo"] {
		t.Fatalf("onServer flags: %v", on)
	}

	yes := libraryOf(t, anna, "onServer=yes")
	if len(yes.Items) != 2 || yes.Counts["all"] != 2 || yes.Counts["planning"] != 1 || yes.Counts["completed"] != 1 || yes.Counts["dropped"] != 0 {
		t.Fatalf("on my server: %+v", yes)
	}
	no := libraryOf(t, anna, "onServer=no")
	if len(no.Items) != 2 || no.Counts["all"] != 2 || no.Counts["planning"] != 1 || no.Counts["completed"] != 0 || no.Counts["dropped"] != 1 {
		t.Fatalf("not on my server: %+v", no)
	}
	for _, it := range yes.Items {
		if !it.OnServer {
			t.Errorf("%s is in the on-server list without the flag", it.Title)
		}
	}
	// With a status too: both filters, and the counts keep ignoring the status.
	both := libraryOf(t, anna, "onServer=yes&status=planning")
	if len(both.Items) != 1 || both.Items[0].Title != "Arrival" || both.Counts["all"] != 2 || both.Counts["completed"] != 1 {
		t.Fatalf("on my server and planned: %+v", both)
	}
	none := libraryOf(t, anna, "onServer=no&status=completed")
	if len(none.Items) != 0 || none.Counts["all"] != 2 {
		t.Fatalf("not on my server and completed: %+v", none)
	}
	// "any" and no value are the same: everything.
	if a := libraryOf(t, anna, "onServer=any"); a.ids() != libraryOf(t, anna, "").ids() || len(a.Items) != 4 {
		t.Fatalf("any: %+v", a)
	}
	// The category counts follow the server filter (what the chips say is what the list shows);
	// the total is still the whole library. Aladdin is animation, Free Solo a documentary.
	if yes.CategoryCounts["all"] != 2 || yes.CategoryCounts["animation"] != 0 || yes.CategoryCounts["documentary"] != 0 || yes.Total != 4 {
		t.Errorf("on my server: categoryCounts %+v, total %d", yes.CategoryCounts, yes.Total)
	}
	if no.CategoryCounts["all"] != 2 || no.CategoryCounts["animation"] != 1 || no.CategoryCounts["documentary"] != 1 || no.Total != 4 {
		t.Errorf("not on my server: categoryCounts %+v, total %d", no.CategoryCounts, no.Total)
	}
	if all.CategoryCounts["all"] != 4 || all.Total != 4 {
		t.Errorf("any server: categoryCounts %+v, total %d", all.CategoryCounts, all.Total)
	}

	// Another user's servers are not mine: Anna's Inception is on the home
	// server, Boris has it there too (Movies is shared), his Spirited Away isn't.
	addToLibrary(t, boris, inceptionID, "planning", http.StatusCreated)
	addToLibrary(t, boris, spiritedID, "planning", http.StatusCreated)
	if got := libraryOf(t, boris, "onServer=yes"); len(got.Items) != 1 || got.Items[0].Title != "Inception" {
		t.Fatalf("the friend's library: %+v", got)
	}
	if got := libraryOf(t, boris, "onServer=no"); len(got.Items) != 1 || got.Items[0].Title != "Spirited Away" {
		t.Fatalf("the friend's library, not on: %+v", got)
	}

	// A user with no servers: no filter to show, and every title is "not on".
	addToLibrary(t, admin, inceptionID, "planning", http.StatusCreated)
	if got := libraryOf(t, admin, ""); got.HasServers || got.Items[0].OnServer {
		t.Fatalf("without a server: %+v", got)
	}
	if got := libraryOf(t, admin, "onServer=yes"); len(got.Items) != 0 || got.Counts["all"] != 0 {
		t.Fatalf("without a server, on: %+v", got)
	}
	if got := libraryOf(t, admin, "onServer=no"); len(got.Items) != 1 {
		t.Fatalf("without a server, not on: %+v", got)
	}

	// A server that stops answering takes the label away from the library too.
	if _, err := env.db.Exec(`UPDATE media_server_access SET error = 'unreachable'`); err != nil {
		t.Fatal(err)
	}
	if got := libraryOf(t, anna, "onServer=yes"); len(got.Items) != 0 || got.HasServers {
		t.Fatalf("an unreachable server: %+v", got)
	}

	// A made-up value is refused.
	for _, q := range []string{"onServer=maybe", "onServer=YES"} {
		resp := anna.do(t, http.MethodGet, "/api/library?"+q, nil)
		expectError(t, resp, http.StatusUnprocessableEntity, "validation_failed")
	}
}

func TestLibraryFiltersSeriesByOnServer(t *testing.T) {
	_, _, anna, _ := serverEnv(t)
	resp := anna.do(t, http.MethodPost, "/api/library?lang=en", map[string]any{"id": seriesPid(severanceID), "status": "watching"})
	expectStatus(t, resp, http.StatusCreated)
	if got := libraryOf(t, anna, "type=series&onServer=yes"); len(got.Items) != 1 || !got.Items[0].OnServer || got.Counts["watching"] != 1 {
		t.Fatalf("series on my server: %+v", got)
	}
	if got := libraryOf(t, anna, "type=series&onServer=no"); len(got.Items) != 0 || got.Counts["all"] != 0 {
		t.Fatalf("series not on my server: %+v", got)
	}
	// A movie with the same TMDB id isn't a series on the server.
	if got := libraryOf(t, anna, "type=movie&onServer=yes"); len(got.Items) != 0 {
		t.Fatalf("movies: %+v", got)
	}
}
