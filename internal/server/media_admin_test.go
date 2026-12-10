package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"framepage/internal/mediaserver/plex/plexfake"
)

// The administrator's offers (docs/media-servers.md, "Links"): an
// administrator who owns a Plex server offers to link a Plex account on it
// to a user, who accepts or declines; an accepted link reads only the
// account's finished plays from the owner's history.

type adminMediaBody struct {
	Servers []struct {
		ID        int64   `json:"id"`
		Name      string  `json:"name"`
		Error     *string `json:"error"`
		Unmatched int     `json:"unmatched"`
		Libraries []struct {
			Key       string `json:"key"`
			Title     string `json:"title"`
			Items     int    `json:"items"`
			Unmatched int    `json:"unmatched"`
		} `json:"libraries"`
		Accounts []adminAccountBody `json:"accounts"`
	} `json:"servers"`
	Users []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"users"`
	Syncing bool `json:"syncing"`
}

type adminAccountBody struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	Link string `json:"link"`
	User *struct {
		ID      int64  `json:"id"`
		Name    string `json:"name"`
		Blocked bool   `json:"blocked"`
	} `json:"user"`
	ChangedAt *string `json:"changedAt"`
}

// totalRecallID is Total Recall (1990) on the home server's Movies.
const totalRecallID = 861

func adminMedia(t *testing.T, c *client) adminMediaBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/admin/media/servers", nil)
	expectStatus(t, resp, http.StatusOK)
	var b adminMediaBody
	if err := json.Unmarshal(readMediaBody(t, resp), &b); err != nil {
		t.Fatal(err)
	}
	return b
}

// links is the server's accounts as "id kind link user".
func (b adminMediaBody) links() []string {
	var out []string
	for _, a := range b.Servers[0].Accounts {
		user := "-"
		if a.User != nil {
			user = a.User.Name
		}
		out = append(out, fmt.Sprintf("%s %s %s %s", a.ID, a.Kind, a.Link, user))
	}
	return out
}

func offerPath(serverID int64, account int) string {
	return "/api/admin/media/servers/" + strconv.FormatInt(serverID, 10) + "/accounts/" + strconv.Itoa(account)
}

func offer(t *testing.T, admin *client, serverID int64, account int, userID int64) *http.Response {
	t.Helper()
	return admin.do(t, http.MethodPut, offerPath(serverID, account), map[string]any{"userId": userID})
}

type offerBell struct {
	Count         int `json:"count"`
	Notifications []struct {
		Kind  string `json:"kind"`
		Offer *struct {
			AccountID int64   `json:"accountId"`
			Account   string  `json:"account"`
			Server    string  `json:"server"`
			By        *string `json:"by"`
		} `json:"offer"`
	} `json:"notifications"`
}

func offerBellOf(t *testing.T, c *client) offerBell {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/me/notifications", nil)
	expectStatus(t, resp, http.StatusOK)
	var b offerBell
	if err := json.Unmarshal(readMediaBody(t, resp), &b); err != nil {
		t.Fatal(err)
	}
	return b
}

type adminLinkBody struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Link      string `json:"link"`
	State     string `json:"state"`
	FirstRead *struct {
		Step string `json:"step"`
	} `json:"firstRead"`
	Offer *struct {
		By     *string `json:"by"`
		At     *string `json:"at"`
		Server string  `json:"server"`
	} `json:"offer"`
	Servers []struct {
		Name      string `json:"name"`
		Libraries []struct {
			Title string `json:"title"`
		} `json:"libraries"`
	} `json:"servers"`
}

func adminLinks(t *testing.T, c *client) []adminLinkBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/me/media", nil)
	expectStatus(t, resp, http.StatusOK)
	var b struct {
		Accounts []adminLinkBody `json:"accounts"`
	}
	if err := json.Unmarshal(readMediaBody(t, resp), &b); err != nil {
		t.Fatal(err)
	}
	var out []adminLinkBody
	for _, a := range b.Accounts {
		if a.Link == "admin" {
			out = append(out, a)
		}
	}
	return out
}

func answerOffer(t *testing.T, c *client, accountID int64, verb string) {
	t.Helper()
	resp := c.do(t, http.MethodPost, "/api/me/media/accounts/"+strconv.FormatInt(accountID, 10)+"/"+verb, nil)
	expectStatus(t, resp, http.StatusOK)
	readMediaBody(t, resp)
}

// adminEnv: the administrator linked the owner's Plex (Example Home, shared
// with the friend; the owner's Plex Home has a kid); Anna and Boris are
// users without Plex.
func adminEnv(t *testing.T) (env *testEnv, admin, anna, boris *client, annaID, borisID, serverID int64) {
	t.Helper()
	env = newTestEnv(t)
	admin = env.setupAdmin(t)
	withMovieKey(t, admin)
	anna, annaID = userWithClient(t, env, admin, "anna@example.com", newPassword())
	boris, borisID = userWithClient(t, env, admin, "boris@example.com", newPassword())
	env.plex.SignInAs("owner")
	connectPlex(t, admin)
	env.sync(t)
	b := adminMedia(t, admin)
	if len(b.Servers) != 1 {
		t.Fatalf("the administrator's servers: %+v", b.Servers)
	}
	return env, admin, anna, boris, annaID, borisID, b.Servers[0].ID
}

func TestAdminOffersAPlexLinkAndTheUserAcceptsIt(t *testing.T) {
	env, admin, anna, _, annaID, _, serverID := adminEnv(t)

	b := adminMedia(t, admin)
	sv := b.Servers[0]
	if sv.Name != "Example Home" || sv.Error != nil || len(sv.Libraries) != 3 || sv.Unmatched != 1 {
		t.Fatalf("the server: %+v", sv)
	}
	want := []string{
		fmt.Sprintf("%d owner self %s", plexfake.OwnerID, adminEmail),
		fmt.Sprintf("%d friend none -", plexfake.FriendID),
		fmt.Sprintf("%d home none -", plexfake.KidID),
	}
	if got := b.links(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("accounts = %v, want %v", got, want)
	}
	// Anna and Boris: the administrator has their own link.
	if len(b.Users) != 2 || b.Syncing {
		t.Fatalf("users and syncing: %+v %v", b.Users, b.Syncing)
	}

	// The friend watched Arrival before any offer: nothing is read for it.
	env.plexPlay(t, plexfake.Home, "friend", plexfake.KeyArrival, 0, time.Date(2026, 3, 1, 20, 0, 0, 0, time.UTC))
	resp := offer(t, admin, serverID, plexfake.FriendID, annaID)
	expectStatus(t, resp, http.StatusCreated)
	readMediaBody(t, resp)
	if got := adminMedia(t, admin).links()[1]; got != fmt.Sprintf("%d friend offered anna@example.com", plexfake.FriendID) {
		t.Fatalf("after the offer: %s", got)
	}

	// It waits in Anna's bell and her settings.
	g := offerBellOf(t, anna)
	if g.Count != 1 || len(g.Notifications) != 1 || g.Notifications[0].Kind != "link_offer" || g.Notifications[0].Offer == nil ||
		g.Notifications[0].Offer.Server != "Example Home" || g.Notifications[0].Offer.Account == "" {
		t.Fatalf("Anna's bell: %+v", g)
	}
	links := adminLinks(t, anna)
	if len(links) != 1 || links[0].State != "offered" || links[0].Offer == nil || links[0].Offer.Server != "Example Home" ||
		links[0].ID != g.Notifications[0].Offer.AccountID || links[0].FirstRead != nil {
		t.Fatalf("Anna's links: %+v", links)
	}
	env.poll(t)
	env.sync(t)
	if ev := env.eventsOf(t, "anna@example.com"); len(ev) != 0 {
		t.Fatalf("plays read before the offer was accepted: %v", ev)
	}

	// Accepted: the first read takes the account's whole history, its
	// suggestions come all at once.
	answerOffer(t, anna, links[0].ID, "accept")
	if l := adminLinks(t, anna); l[0].State != "accepted" || l[0].FirstRead == nil {
		t.Fatalf("accepted: %+v", l)
	}
	if g := offerBellOf(t, anna); len(g.Notifications) != 0 {
		t.Fatalf("the offer stays in the bell: %+v", g)
	}
	// The friend also started Inception and rated Total Recall: an
	// administrator's link reads finished plays only.
	env.plexPlay(t, plexfake.Home, "friend", plexfake.KeyInception, 0.4, time.Date(2026, 3, 2, 20, 0, 0, 0, time.UTC))
	env.plexRate(t, plexfake.Home, "friend", plexfake.KeyTotalRecall, f64(8), time.Date(2026, 3, 2, 21, 0, 0, 0, time.UTC))
	env.syncNow(t, anna)
	if ev := env.eventsOf(t, "anna@example.com"); fmt.Sprint(ev) != "[h@2026-03-01 20:00:00]" {
		t.Fatalf("Anna's plays: %v", ev)
	}
	if l := adminLinks(t, anna); l[0].FirstRead != nil || len(l[0].Servers) != 1 || len(l[0].Servers[0].Libraries) != 2 {
		t.Fatalf("after the first read (the libraries the friend is shared): %+v", l)
	}
	p := syncPage(t, anna, url.Values{})
	if !p.First || p.Total != 1 || p.Items[0].Title.Title == "" {
		t.Fatalf("the sync screen: %+v", p)
	}
	if n := offerBellOf(t, anna).Notifications; len(n) != 1 || n[0].Kind != "sync_ready" {
		t.Fatalf("the bell after the first read: %+v", n)
	}
	noSuggestions(t, movieSuggestions(t, anna, inceptionID), "Inception (started)")
	noSuggestions(t, movieSuggestions(t, anna, totalRecallID), "Total Recall (rated)")
	if info := movieInfo(t, anna, totalRecallID); info.ServerRating != nil {
		t.Fatalf("a rating read for an administrator's link: %+v", info.ServerRating)
	}
	if got := adminMedia(t, admin).links()[1]; got != fmt.Sprintf("%d friend accepted anna@example.com", plexfake.FriendID) {
		t.Fatalf("the administrator sees: %s", got)
	}

	// Later plays come as suggestions within a poll.
	env.plexPlay(t, plexfake.Home, "friend", plexfake.KeyInterstellar, 0, env.now())
	env.poll(t)
	if s := only(t, movieSuggestions(t, anna, interstellarID), "list"); s.Status != "completed" {
		t.Fatalf("Interstellar: %+v", s)
	}
}

func TestADeclinedLinkCantBeOfferedAgainButTheUserMayAcceptIt(t *testing.T) {
	env, admin, anna, _, annaID, _, serverID := adminEnv(t)
	expectStatus(t, offer(t, admin, serverID, plexfake.FriendID, annaID), http.StatusCreated)
	id := adminLinks(t, anna)[0].ID

	answerOffer(t, anna, id, "decline")
	if l := adminLinks(t, anna); l[0].State != "declined" {
		t.Fatalf("declined: %+v", l)
	}
	if g := offerBellOf(t, anna); g.Count != 0 {
		t.Fatalf("the bell after declining: %+v", g)
	}
	if got := adminMedia(t, admin).links()[1]; got != fmt.Sprintf("%d friend declined anna@example.com", plexfake.FriendID) {
		t.Fatalf("the administrator sees: %s", got)
	}
	expectError(t, offer(t, admin, serverID, plexfake.FriendID, annaID), http.StatusConflict, "offer_declined")
	expectError(t, admin.do(t, http.MethodDelete, offerPath(serverID, plexfake.FriendID), nil), http.StatusConflict, "offer_decided")

	// Nothing is read for a declined link.
	env.plexPlay(t, plexfake.Home, "friend", plexfake.KeyArrival, 0, time.Date(2026, 4, 1, 20, 0, 0, 0, time.UTC))
	env.poll(t)
	if ev := env.eventsOf(t, "anna@example.com"); len(ev) != 0 {
		t.Fatalf("plays read for a declined link: %v", ev)
	}

	// Anna changes her mind: accepting reads the history.
	answerOffer(t, anna, id, "accept")
	env.syncNow(t, anna)
	if ev := env.eventsOf(t, "anna@example.com"); len(ev) != 1 {
		t.Fatalf("after accepting: %v", ev)
	}

	// Turned off: nothing more is read, and it is declined again.
	answerOffer(t, anna, id, "decline")
	env.plexPlay(t, plexfake.Home, "friend", plexfake.KeyDune, 0, time.Date(2026, 4, 2, 20, 0, 0, 0, time.UTC))
	env.poll(t)
	env.syncNow(t, anna)
	if ev := env.eventsOf(t, "anna@example.com"); len(ev) != 1 {
		t.Fatalf("plays read after turning the link off: %v", ev)
	}
	if l := adminLinks(t, anna); l[0].State != "declined" || len(l[0].Servers[0].Libraries) != 0 {
		t.Fatalf("turned off: %+v", l)
	}
	// Answering again with the same state changes nothing.
	answerOffer(t, anna, id, "decline")
}

func TestOffersFollowTheRules(t *testing.T) {
	env, admin, anna, boris, annaID, borisID, serverID := adminEnv(t)

	// Only administrators.
	for _, r := range []struct{ method, path string }{
		{http.MethodGet, "/api/admin/media/servers"},
		{http.MethodGet, "/api/admin/media/unmatched"},
		{http.MethodPut, offerPath(serverID, plexfake.FriendID)},
		{http.MethodDelete, offerPath(serverID, plexfake.FriendID)},
		{http.MethodPost, "/api/admin/media/servers/" + strconv.FormatInt(serverID, 10) + "/sync"},
	} {
		var body any
		if r.method == http.MethodPut {
			body = map[string]any{"userId": borisID}
		}
		expectError(t, anna.do(t, r.method, r.path, body), http.StatusForbidden, "forbidden")
	}

	// Bad requests.
	expectError(t, admin.do(t, http.MethodPut, offerPath(serverID, plexfake.FriendID), map[string]any{}), http.StatusUnprocessableEntity, "validation_failed")
	expectError(t, offer(t, admin, serverID, plexfake.FriendID, 9999), http.StatusUnprocessableEntity, "validation_failed")
	expectError(t, offer(t, admin, serverID, 4242, annaID), http.StatusNotFound, "media_account_not_found")
	expectError(t, offer(t, admin, serverID+100, plexfake.FriendID, annaID), http.StatusNotFound, "media_account_not_found")
	expectError(t, offer(t, admin, serverID, plexfake.OwnerID, annaID), http.StatusConflict, "offer_owner")
	// The administrator isn't offered a link (they have their own).
	var me struct {
		ID int64 `json:"id"`
	}
	resp := admin.do(t, http.MethodGet, "/api/me", nil)
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &me)
	e := expectError(t, offer(t, admin, serverID, plexfake.FriendID, me.ID), http.StatusUnprocessableEntity, "validation_failed")
	if e.Fields["userId"] != "invalid" {
		t.Fatalf("the administrator: %+v", e)
	}
	for _, u := range adminMedia(t, admin).Users {
		if u.ID == me.ID {
			t.Fatal("the administrator is offered as a choice")
		}
	}
	expectError(t, admin.do(t, http.MethodDelete, offerPath(serverID, plexfake.FriendID), nil), http.StatusNotFound, "media_account_not_found")
	expectError(t, admin.do(t, http.MethodPost, "/api/admin/media/servers/9999/sync", nil), http.StatusNotFound, "media_server_not_found")

	// A blocked user is not offered.
	_, caraID := userWithClient(t, env, admin, "cara@example.com", newPassword())
	expectStatus(t, admin.do(t, http.MethodPost, "/api/admin/users/"+strconv.FormatInt(caraID, 10)+"/block", nil), http.StatusNoContent)
	e = expectError(t, offer(t, admin, serverID, plexfake.FriendID, caraID), http.StatusUnprocessableEntity, "validation_failed")
	if e.Fields["userId"] != "not_allowed" {
		t.Fatalf("blocked: %+v", e)
	}
	for _, u := range adminMedia(t, admin).Users {
		if u.ID == caraID {
			t.Fatal("a blocked user is offered as a choice")
		}
	}

	// One link per Plex account: offered once.
	expectStatus(t, offer(t, admin, serverID, plexfake.FriendID, annaID), http.StatusCreated)
	expectError(t, offer(t, admin, serverID, plexfake.FriendID, borisID), http.StatusConflict, "plex_account_taken")
	// Someone else's offer can't be answered.
	id := adminLinks(t, anna)[0].ID
	resp = boris.do(t, http.MethodPost, "/api/me/media/accounts/"+strconv.FormatInt(id, 10)+"/accept", nil)
	expectError(t, resp, http.StatusNotFound, "media_account_not_found")
	if l := adminLinks(t, anna); l[0].State != "offered" {
		t.Fatalf("after Boris' try: %+v", l)
	}
	// An own link is not answered this way.
	ownID := myMedia(t, admin)[0].ID
	expectError(t, admin.do(t, http.MethodPost, "/api/me/media/accounts/"+strconv.FormatInt(ownID, 10)+"/decline", nil), http.StatusNotFound, "media_account_not_found")

	// Withdrawn: gone from Anna's bell and settings.
	expectStatus(t, admin.do(t, http.MethodDelete, offerPath(serverID, plexfake.FriendID), nil), http.StatusNoContent)
	if g := offerBellOf(t, anna); g.Count != 0 || len(g.Notifications) != 0 {
		t.Fatalf("Anna's bell after the withdrawal: %+v", g)
	}
	if l := adminLinks(t, anna); len(l) != 0 {
		t.Fatalf("Anna's links after the withdrawal: %+v", l)
	}
	expectError(t, anna.do(t, http.MethodPost, "/api/me/media/accounts/"+strconv.FormatInt(id, 10)+"/accept", nil), http.StatusNotFound, "media_account_not_found")

	// The friend links their own account: it can't be offered.
	env.plex.SignInAs("friend")
	connectPlex(t, boris)
	if got := adminMedia(t, admin).links()[1]; got != fmt.Sprintf("%d friend self boris@example.com", plexfake.FriendID) {
		t.Fatalf("a self link: %s", got)
	}
	expectError(t, offer(t, admin, serverID, plexfake.FriendID, annaID), http.StatusConflict, "plex_account_taken")
}

func TestAnAdministratorWithoutPlexHasNoServers(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	if b := adminMedia(t, admin); len(b.Servers) != 0 || b.Servers == nil {
		t.Fatalf("servers: %+v", b.Servers)
	}
	resp := admin.do(t, http.MethodGet, "/api/admin/media/unmatched", nil)
	expectStatus(t, resp, http.StatusOK)
	var u struct {
		Items []any `json:"items"`
	}
	decode(t, resp, &u)
	if len(u.Items) != 0 || u.Items == nil {
		t.Fatalf("unmatched: %+v", u)
	}
}

func TestBlockedUsersLinksAreNotRead(t *testing.T) {
	env, admin, anna, _, annaID, _, serverID := adminEnv(t)
	expectStatus(t, offer(t, admin, serverID, plexfake.FriendID, annaID), http.StatusCreated)
	answerOffer(t, anna, adminLinks(t, anna)[0].ID, "accept")
	env.syncNow(t, anna)

	expectStatus(t, admin.do(t, http.MethodPost, "/api/admin/users/"+strconv.FormatInt(annaID, 10)+"/block", nil), http.StatusNoContent)
	env.plexPlay(t, plexfake.Home, "friend", plexfake.KeyArrival, 0, env.now())
	env.poll(t)
	if ev := env.eventsOf(t, "anna@example.com"); len(ev) != 0 {
		t.Fatalf("plays read for a blocked user: %v", ev)
	}
	// The administrator sees the link's user as blocked.
	if u := adminMedia(t, admin).Servers[0].Accounts[1].User; u == nil || !u.Blocked {
		t.Fatalf("the blocked user on the administrator's page: %+v", u)
	}
	expectStatus(t, admin.do(t, http.MethodPost, "/api/admin/users/"+strconv.FormatInt(annaID, 10)+"/unblock", nil), http.StatusNoContent)
	env.poll(t)
	if ev := env.eventsOf(t, "anna@example.com"); len(ev) != 1 {
		t.Fatalf("after unblocking: %v", ev)
	}
}

func TestAdminSyncNowAndTheNotMatchedOfEveryLibrary(t *testing.T) {
	env, admin, _, _, _, _, serverID := adminEnv(t)
	resp := admin.do(t, http.MethodPost, "/api/admin/media/servers/"+strconv.FormatInt(serverID, 10)+"/sync", nil)
	expectStatus(t, resp, http.StatusAccepted)
	var b adminMediaBody
	if err := json.Unmarshal(readMediaBody(t, resp), &b); err != nil {
		t.Fatal(err)
	}
	if !b.Syncing {
		t.Fatalf("not syncing: %+v", b)
	}
	env.sync(t)
	if adminMedia(t, admin).Syncing {
		t.Fatal("still syncing after the round")
	}

	resp = admin.do(t, http.MethodGet, "/api/admin/media/unmatched", nil)
	expectStatus(t, resp, http.StatusOK)
	var u struct {
		Items []struct {
			Title   string `json:"title"`
			Reason  string `json:"reason"`
			Library struct {
				Title string `json:"title"`
			} `json:"library"`
		} `json:"items"`
	}
	if err := json.Unmarshal(readMediaBody(t, resp), &u); err != nil {
		t.Fatal(err)
	}
	if len(u.Items) != 1 || u.Items[0].Title != "Framepage Home Video" || u.Items[0].Library.Title != "Movies" {
		t.Fatalf("unmatched: %+v", u.Items)
	}
}

func TestAFriendNoLongerSharedWithLosesTheLibraries(t *testing.T) {
	env, admin, anna, _, annaID, _, serverID := adminEnv(t)
	expectStatus(t, offer(t, admin, serverID, plexfake.FriendID, annaID), http.StatusCreated)
	answerOffer(t, anna, adminLinks(t, anna)[0].ID, "accept")
	env.syncNow(t, anna)
	if got := names(movieServers(t, anna, arrivalID)); got != "Example Home" {
		t.Fatalf("Arrival on Anna's servers: %q", got)
	}

	// The owner stops sharing the server with the friend: the link stays,
	// but it opens no library any more.
	if err := env.plex.Unshare(plexfake.Home, "friend"); err != nil {
		t.Fatal(err)
	}
	env.syncNow(t, admin)
	if got := names(movieServers(t, anna, arrivalID)); got != "" {
		t.Fatalf("Arrival on Anna's servers after the sharing ended: %q", got)
	}
	if got := adminMedia(t, admin).links()[1]; got != fmt.Sprintf("%d friend accepted anna@example.com", plexfake.FriendID) {
		t.Fatalf("the administrator sees: %s", got)
	}
}
