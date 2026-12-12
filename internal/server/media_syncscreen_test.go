package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"framepage/internal/mediaserver/plex/plexfake"
)

// The sync screen and the first connection (docs/media-servers.md,
// "Screens" and "the first connection").

type syncRowBody struct {
	suggestionBody
	Group string `json:"group"`
	Title struct {
		ID    string `json:"id"`
		Type  string `json:"type"`
		Title string `json:"title"`
	} `json:"title"`
	Current struct {
		Status *string  `json:"status"`
		Rating *float64 `json:"rating"`
	} `json:"current"`
	Library   *string `json:"library"`
	RemovedAt *string `json:"removedAt"`
	Progress  *int    `json:"progress"`
}

type syncPageBody struct {
	AsOf     string         `json:"asOf"`
	First    bool           `json:"first"`
	Reading  bool           `json:"reading"`
	Total    int            `json:"total"`
	Titles   int            `json:"titles"`
	Matching int            `json:"matching"`
	Groups   map[string]int `json:"groups"`
	Items    []syncRowBody  `json:"items"`
	Next     *int           `json:"next"`
}

// syncPage reads one page of c's sync screen with the query.
func syncPage(t *testing.T, c *client, q url.Values) syncPageBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/me/media/suggestions?"+q.Encode(), nil)
	expectStatus(t, resp, http.StatusOK)
	var b syncPageBody
	if err := json.Unmarshal(readMediaBody(t, resp), &b); err != nil {
		t.Fatal(err)
	}
	if b.Items == nil {
		t.Fatal("items is null, want []")
	}
	return b
}

func rowRef(r syncRowBody) ref { return ref{r.ID, r.Version} }

// rowOf finds the row of a title and kind.
func rowOf(t *testing.T, p syncPageBody, titleID, kind string) syncRowBody {
	t.Helper()
	for _, r := range p.Items {
		if r.Title.ID == titleID && r.Kind == kind {
			return r
		}
	}
	t.Fatalf("no %s row of %s in %+v", kind, titleID, p.Items)
	return syncRowBody{}
}

// applyBody posts answers as c, failing unless they are taken.
func applyAnswers(t *testing.T, c *client, body map[string]any) applyBody {
	t.Helper()
	resp := c.do(t, http.MethodPost, "/api/me/media/suggestions/apply", body)
	expectStatus(t, resp, http.StatusOK)
	var b applyBody
	if err := json.Unmarshal(readMediaBody(t, resp), &b); err != nil {
		t.Fatal(err)
	}
	return b
}

type firstReadBody struct {
	Step  string `json:"step"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

func firstReadOf(t *testing.T, c *client) (*firstReadBody, bool) {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/me/media", nil)
	expectStatus(t, resp, http.StatusOK)
	var b struct {
		Accounts []struct {
			FirstRead *firstReadBody `json:"firstRead"`
		} `json:"accounts"`
		Syncing bool `json:"syncing"`
	}
	if err := json.Unmarshal(readMediaBody(t, resp), &b); err != nil {
		t.Fatal(err)
	}
	if len(b.Accounts) != 1 {
		t.Fatalf("accounts: %+v", b.Accounts)
	}
	return b.Accounts[0].FirstRead, b.Syncing
}

func bellNotifications(t *testing.T, c *client) []string {
	t.Helper()
	b := bell(t, c)
	var out []string
	for _, n := range b.Notifications {
		out = append(out, n.(map[string]any)["kind"].(string))
	}
	return out
}

// firstConnection gives Anna's Plex account a past (watched, started,
// rated), then connects it: the first read is still to come.
func firstConnection(t *testing.T) (env *testEnv, anna, boris *client) {
	t.Helper()
	env = newTestEnv(t)
	admin := env.setupAdmin(t)
	withMovieKey(t, admin)
	anna, _ = accountWithClient(t, env, admin, "anna@example.com", newPassword())
	boris, _ = accountWithClient(t, env, admin, "boris@example.com", newPassword())
	at := time.Date(2026, 3, 1, 20, 0, 0, 0, time.UTC)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyArrival, 0, at)                       // watched
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInception, 0.4, at.Add(time.Hour))    // started
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyArrival, f64(8), at.Add(2*time.Hour)) // rated
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeySpirited, 0, at.Add(3*time.Hour))     // Family Movies
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeySev101, 0, at.Add(4*time.Hour))       // an episode
	env.plex.SignInAs("owner")
	connectPlex(t, anna)
	env.plex.SignInAs("friend")
	connectPlex(t, boris)
	return env, anna, boris
}

func TestTheFirstConnectionIsReadWholeThenTheBellSaysSo(t *testing.T) {
	env, anna, boris := firstConnection(t)

	// Linked, not read yet: the settings follow the first read.
	fr, syncing := firstReadOf(t, anna)
	if fr == nil || fr.Step != "waiting" || !syncing {
		t.Fatalf("before the first read: %+v syncing %v", fr, syncing)
	}
	// A poll before the first read reads what she did, but suggests nothing yet.
	env.poll(t)
	if g := bell(t, anna); g.Count != 0 {
		t.Fatalf("suggestions before the first read is done: %+v", g)
	}
	if p := syncPage(t, anna, nil); p.Total != 0 || p.First {
		t.Fatalf("the screen before the first read is done: %+v", p)
	}

	env.sync(t)
	fr, _ = firstReadOf(t, anna)
	if fr != nil {
		t.Fatalf("after the first read: %+v", fr)
	}
	// Everything at once, and the bell says it is ready: once.
	if n := bellNotifications(t, anna); len(n) != 1 || n[0] != "sync_ready" {
		t.Fatalf("notifications: %v", n)
	}
	p := syncPage(t, anna, nil)
	if !p.First || p.Total != 5 || p.Titles != 4 || p.Matching != 5 ||
		p.Groups["add"] != 4 || p.Groups["rating"] != 1 || p.Groups["status"] != 0 || p.Groups["episodes"] != 0 {
		t.Fatalf("the first screen: %+v", p)
	}
	if g := bell(t, anna); g.Count != 5 || g.Suggestions.Titles != 4 {
		t.Fatalf("the bell: %+v", g)
	}
	// The rows: groups in order, each with what she has now.
	if p.Items[0].Group != "add" || p.Items[len(p.Items)-1].Group != "rating" {
		t.Fatalf("the order: %+v", p.Items)
	}
	arrival := rowOf(t, p, pidOf(arrivalID), "library")
	if arrival.Status != "completed" || arrival.Current.Status != nil || arrival.Library == nil || *arrival.Library != "Movies" ||
		arrival.Server == nil || *arrival.Server != "Example Home" || arrival.Title.Title == "" || arrival.RemovedAt != nil || arrival.Progress != nil {
		t.Fatalf("Arrival: %+v", arrival)
	}
	if r := rowOf(t, p, pidOf(inceptionID), "library"); r.Status != "watching" || r.Progress == nil || *r.Progress != 40 {
		t.Fatalf("Inception: %+v", r)
	}
	if r := rowOf(t, p, pidOf(arrivalID), "rating"); string(r.Rating) != "8" || r.Current.Rating != nil {
		t.Fatalf("Arrival's rating: %+v", r)
	}
	sev := rowOf(t, p, seriesPid(severanceID), "library")
	if sev.Title.Type != "series" || len(sev.Episodes) != 1 || sev.Episodes[0]["season"] != 1 || sev.Episodes[0]["number"] != 1 {
		t.Fatalf("Severance: %+v", sev)
	}
	// Boris' screen has none of hers.
	if b := syncPage(t, boris, nil); b.Total != 0 {
		t.Fatalf("Boris' screen: %+v", b)
	}

	// Another sync doesn't say it again.
	env.syncNow(t, anna)
	if n := bellNotifications(t, anna); len(n) != 1 {
		t.Fatalf("notifications after another sync: %v", n)
	}

	// A play while she looks: not on the screen she opened.
	env.advance(time.Minute)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInterstellar, 0, time.Date(2026, 3, 2, 20, 0, 0, 0, time.UTC))
	env.syncNow(t, anna)
	asOf := url.Values{"asOf": {p.AsOf}}
	if again := syncPage(t, anna, asOf); again.Total != 5 {
		t.Fatalf("the screen as she opened it: %+v", again)
	}

	// Sync with Arrival and its rating ticked: they are applied, the rest of
	// what she saw is declined, the newer one stays.
	r := applyAnswers(t, anna, map[string]any{
		"accept":      []ref{rowRef(arrival), rowRef(rowOf(t, p, pidOf(arrivalID), "rating"))},
		"declineRest": true, "asOf": p.AsOf,
	})
	if r.Added != 1 || r.Rated != 1 || r.Declined != 3 || len(r.Skipped) != 0 {
		t.Fatalf("Sync: %+v", r)
	}
	b := movieSuggestions(t, anna, arrivalID)
	if b.Entry == nil || b.Entry.Status != "completed" || b.Entry.Rating == nil || *b.Entry.Rating != 8 {
		t.Fatalf("Arrival after Sync: %+v", b.Entry)
	}
	if e := movieSuggestions(t, anna, inceptionID); e.Entry != nil || len(e.Suggestions) != 0 {
		t.Fatalf("Inception, left unticked: %+v", e)
	}
	if n := bellNotifications(t, anna); len(n) != 0 {
		t.Fatalf("notifications after Sync: %v", n)
	}
	later := syncPage(t, anna, nil)
	if later.First || later.Total != 1 || later.Items[0].Title.ID != pidOf(interstellarID) {
		t.Fatalf("the screen after Sync: %+v", later)
	}

	// Later, what she leaves unticked stays open.
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyTotalRecall, 0, time.Date(2026, 3, 3, 20, 0, 0, 0, time.UTC))
	env.syncNow(t, anna)
	later = syncPage(t, anna, nil)
	if later.Total != 2 {
		t.Fatalf("later: %+v", later)
	}
	inter := rowOf(t, later, pidOf(interstellarID), "library")
	if r := applyAnswers(t, anna, map[string]any{"accept": []ref{rowRef(inter)}}); r.Added != 1 || r.Declined != 0 {
		t.Fatalf("a later Sync: %+v", r)
	}
	if left := syncPage(t, anna, nil); left.Total != 1 || left.First {
		t.Fatalf("after a later Sync: %+v", left)
	}

	// The declined ones come back only with something new.
	env.syncNow(t, anna)
	if e := movieSuggestions(t, anna, inceptionID); len(e.Suggestions) != 0 {
		t.Fatalf("Inception came back by itself: %+v", e.Suggestions)
	}
}

func TestDeclineAllClearsTheScreenButNotWhatCameAfter(t *testing.T) {
	env, anna, _ := firstConnection(t)
	env.sync(t)
	p := syncPage(t, anna, nil)
	if p.Total != 5 || !p.First {
		t.Fatalf("the screen: %+v", p)
	}
	// A new event changes one row after she opened the screen: a second
	// episode joins Severance's suggestion (a new version).
	env.advance(time.Minute)
	env.plexPlay(t, plexfake.Home, "owner", "19", 0, time.Date(2026, 4, 1, 20, 0, 0, 0, time.UTC))
	env.syncNow(t, anna)

	// declineRest needs the list's moment.
	resp := anna.do(t, http.MethodPost, "/api/me/media/suggestions/apply", map[string]any{"declineRest": true})
	if f := expectValidation(t, resp); f["asOf"] != "required" {
		t.Fatalf("fields: %v", f)
	}
	r := applyAnswers(t, anna, map[string]any{"declineRest": true, "asOf": p.AsOf})
	if r.Declined != 4 || r.Added != 0 {
		t.Fatalf("Decline all: %+v", r)
	}
	left := syncPage(t, anna, nil)
	if left.Total != 1 || left.First {
		t.Fatalf("after Decline all: %+v", left)
	}
	sev := rowOf(t, left, seriesPid(severanceID), "library")
	if sev.Version != 2 || len(sev.Episodes) != 2 {
		t.Fatalf("the changed one stays open: %+v", sev)
	}
	if n := bellNotifications(t, anna); len(n) != 0 {
		t.Fatalf("notifications after Decline all: %v", n)
	}
}

func TestDecliningTheTickedRowsAndAnOldVersion(t *testing.T) {
	env, anna, boris := firstConnection(t)
	env.sync(t)
	p := syncPage(t, anna, nil)
	inc := rowOf(t, p, pidOf(inceptionID), "library")
	// Boris can't answer hers, not even through "the rest".
	if r := applyAnswers(t, boris, map[string]any{"decline": []ref{rowRef(inc)}, "declineRest": true, "asOf": p.AsOf}); r.Declined != 0 ||
		len(r.Skipped) != 1 || r.Skipped[0].Reason != "changed" {
		t.Fatalf("Boris: %+v", r)
	}
	if again := syncPage(t, anna, nil); again.Total != 5 {
		t.Fatalf("after Boris: %+v", again)
	}

	// Decline: only the ticked row; the first connection still waits.
	if r := applyAnswers(t, anna, map[string]any{"decline": []ref{rowRef(inc)}}); r.Declined != 1 {
		t.Fatalf("Decline: %+v", r)
	}
	again := syncPage(t, anna, nil)
	if again.Total != 4 || !again.First {
		t.Fatalf("after Decline: %+v", again)
	}

	// An old version is not applied silently.
	sev := rowOf(t, again, seriesPid(severanceID), "library")
	env.plexPlay(t, plexfake.Home, "owner", "19", 0, time.Date(2026, 4, 1, 20, 0, 0, 0, time.UTC))
	env.syncNow(t, anna)
	if r := applyAnswers(t, anna, map[string]any{"accept": []ref{rowRef(sev)}}); r.Changed != 0 || r.Added != 0 ||
		len(r.Skipped) != 1 || r.Skipped[0].ID != sev.ID || r.Skipped[0].Reason != "changed" {
		t.Fatalf("an old version: %+v", r)
	}

	// Declining what is left one by one ends the first connection too.
	var rest []ref
	for _, r := range syncPage(t, anna, nil).Items {
		rest = append(rest, rowRef(r))
	}
	applyAnswers(t, anna, map[string]any{"decline": rest})
	if n := bellNotifications(t, anna); len(n) != 0 {
		t.Fatalf("notifications with nothing left: %v", n)
	}
}

func TestTheSyncScreensFiltersGroupsAndPages(t *testing.T) {
	env, anna, _ := firstConnection(t)
	// Inception is in her library already, as Plan to watch: a status row.
	addToLibrary(t, anna, inceptionID, "planning", http.StatusCreated)
	env.sync(t)
	all := syncPage(t, anna, nil)
	if all.Total != 5 || all.Groups["add"] != 3 || all.Groups["status"] != 1 || all.Groups["rating"] != 1 {
		t.Fatalf("all: %+v", all)
	}
	if r := rowOf(t, all, pidOf(inceptionID), "library"); r.Group != "status" || r.Current.Status == nil || *r.Current.Status != "planning" {
		t.Fatalf("Inception: %+v", r)
	}
	servers := myMedia(t, anna)[0].Servers
	var home int64
	for _, sv := range servers {
		if sv.Name == "Example Home" {
			home = sv.ID
		}
	}
	srv := strconv.FormatInt(home, 10)
	for _, tc := range []struct {
		q     url.Values
		count int
	}{
		{url.Values{"type": {"series"}}, 1},
		{url.Values{"type": {"movie"}}, 4},
		{url.Values{"group": {"rating"}}, 1},
		{url.Values{"group": {"add"}, "type": {"movie"}}, 2},
		{url.Values{"server": {srv}}, 5},
		{url.Values{"server": {srv}, "library": {plexfake.LibFamily}}, 1},
		{url.Values{"server": {srv}, "library": {plexfake.LibMovies}}, 3},
		{url.Values{"server": {"999999"}}, 0},
		{url.Values{"q": {"ARRIV"}}, 2},
		{url.Values{"q": {"nothing like it"}}, 0},
	} {
		p := syncPage(t, anna, tc.q)
		if p.Matching != tc.count || len(p.Items) != tc.count || p.Total != 5 {
			t.Fatalf("%v: matching %d, %d rows (total %d), want %d", tc.q, p.Matching, len(p.Items), p.Total, tc.count)
		}
	}
	// The groups count without the group filter.
	if p := syncPage(t, anna, url.Values{"group": {"rating"}}); p.Groups["add"] != 3 {
		t.Fatalf("groups with a group filter: %+v", p.Groups)
	}

	// Pages, as of the first one.
	first := syncPage(t, anna, url.Values{"limit": {"2"}})
	if len(first.Items) != 2 || first.Next == nil || *first.Next != 2 {
		t.Fatalf("page 1: %+v", first)
	}
	seen := map[int64]bool{}
	for q := (url.Values{"limit": {"2"}, "asOf": {first.AsOf}}); ; {
		p := syncPage(t, anna, q)
		if p.AsOf != first.AsOf {
			t.Fatalf("asOf %s, want %s", p.AsOf, first.AsOf)
		}
		for _, r := range p.Items {
			seen[r.ID] = true
		}
		if p.Next == nil {
			break
		}
		q.Set("offset", strconv.Itoa(*p.Next))
	}
	if len(seen) != 5 {
		t.Fatalf("read %d rows over the pages, want 5", len(seen))
	}

	for _, tc := range []struct {
		q     string
		field string
		code  string
	}{
		{"type=book", "type", "invalid"},
		{"group=other", "group", "invalid"},
		{"limit=0", "limit", "invalid"},
		{"limit=501", "limit", "invalid"},
		{"offset=-1", "offset", "invalid"},
		{"server=x", "server", "invalid"},
		{"library=1", "server", "required"},
		{"asOf=yesterday", "asOf", "invalid"},
	} {
		resp := anna.do(t, http.MethodGet, "/api/me/media/suggestions?"+tc.q, nil)
		if f := expectValidation(t, resp); f[tc.field] != tc.code {
			t.Fatalf("%s: fields %v, want %s: %s", tc.q, f, tc.field, tc.code)
		}
	}
	expectError(t, env.newClient().do(t, http.MethodGet, "/api/me/media/suggestions", nil), http.StatusUnauthorized, "unauthenticated")
}

func TestAFirstReadThatBringsNothingNewSaysNothing(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyArrival, 0, time.Date(2026, 5, 1, 20, 0, 0, 0, time.UTC))
	env.syncNow(t, anna)
	if p := syncPage(t, anna, nil); p.Total != 1 || p.First {
		t.Fatalf("a later suggestion: %+v", p)
	}
	// She disconnects (the open suggestion goes with her last account) and
	// connects again; nobody used Plex since.
	resp := anna.do(t, http.MethodDelete, "/api/me/media/server-accounts/"+strconv.FormatInt(myMedia(t, anna)[0].ID, 10), nil)
	expectStatus(t, resp, http.StatusNoContent)
	resp.Body.Close()
	if err := env.plex.Forget(plexfake.Control{}); err != nil {
		t.Fatal(err)
	}
	env.advance(time.Minute)
	env.plex.SignInAs("owner")
	connectPlex(t, anna)
	env.sync(t)
	if fr, _ := firstReadOf(t, anna); fr != nil {
		t.Fatalf("the first read: %+v", fr)
	}
	if n := bellNotifications(t, anna); len(n) != 0 {
		t.Fatalf("notifications: %v", n)
	}
	if p := syncPage(t, anna, nil); p.Total != 0 || p.First {
		t.Fatalf("no suggestion, not a first connection: %+v", p)
	}
}

func TestAFirstReadWaitsWhilePlexTVFailsAndHoldsItsSuggestions(t *testing.T) {
	env, anna, _ := firstConnection(t)
	env.setPlexHook(func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/plextv/api/v2/resources" {
			return false
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		return true
	})
	env.sync(t)
	// Nothing was read: the first read waits for the next sync, and holds what there is.
	if fr, _ := firstReadOf(t, anna); fr == nil {
		t.Fatal("the first read ended without reading the servers")
	}
	if p := syncPage(t, anna, nil); !p.Reading || p.Total != 0 || len(p.Items) != 0 {
		t.Fatalf("while reading: %+v", p)
	}
	if b := bell(t, anna); b.Count != 0 || b.Suggestions.Titles != 0 {
		t.Fatalf("the bell while reading: %+v", b)
	}
	env.setPlexHook(nil)
	env.sync(t)
	if fr, _ := firstReadOf(t, anna); fr != nil {
		t.Fatalf("the first read: %+v", fr)
	}
	if n := bellNotifications(t, anna); len(n) != 1 || n[0] != "sync_ready" {
		t.Fatalf("notifications: %v", n)
	}
	if p := syncPage(t, anna, nil); p.Reading || !p.First || p.Total == 0 {
		t.Fatalf("after the first read: %+v", p)
	}
}

func TestATitleTMDBLacksDoesNotHoldTheFirstRead(t *testing.T) {
	env, anna, _ := firstConnection(t)
	// Dune is not in the fake TMDB: its import fails every time.
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyDune, 0, time.Date(2026, 3, 2, 20, 0, 0, 0, time.UTC))
	env.sync(t)
	if fr, _ := firstReadOf(t, anna); fr != nil {
		t.Fatalf("the first read waits for a title TMDB lacks: %+v", fr)
	}
	if n := bellNotifications(t, anna); len(n) != 1 || n[0] != "sync_ready" {
		t.Fatalf("notifications: %v", n)
	}
}

func TestAnOlderScreenDoesNotAnswerANewerFirstRead(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyArrival, 0, time.Date(2026, 5, 1, 20, 0, 0, 0, time.UTC))
	env.syncNow(t, anna)
	old := syncPage(t, anna, nil)
	if old.Total != 1 || old.First {
		t.Fatalf("a later suggestion: %+v", old)
	}
	// Connected again, with something new in Plex: a first read with its notice.
	resp := anna.do(t, http.MethodDelete, "/api/me/media/server-accounts/"+strconv.FormatInt(myMedia(t, anna)[0].ID, 10), nil)
	expectStatus(t, resp, http.StatusNoContent)
	resp.Body.Close()
	env.advance(time.Minute)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInception, 0, time.Date(2026, 5, 2, 20, 0, 0, 0, time.UTC))
	env.plex.SignInAs("owner")
	connectPlex(t, anna)
	env.sync(t)
	if n := bellNotifications(t, anna); len(n) != 1 {
		t.Fatalf("notifications: %v", n)
	}
	// Decline all from the screen opened before: what it showed went with the
	// disconnection, so nothing is declined; the new notice stays.
	if got := applyAnswers(t, anna, map[string]any{"declineRest": true, "asOf": old.AsOf}); got.Declined != 0 {
		t.Fatalf("declined %d, want 0", got.Declined)
	}
	if n := bellNotifications(t, anna); len(n) != 1 || n[0] != "sync_ready" {
		t.Fatalf("notifications after an older screen's Decline all: %v", n)
	}
	if p := syncPage(t, anna, nil); !p.First || p.Total != 2 {
		t.Fatalf("the first read's screen: %+v", p)
	}
}
