package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"framepage/internal/mediaserver/plex/plexfake"
)

type mediaLibraryBody struct {
	Key       string `json:"key"`
	Title     string `json:"title"`
	Type      string `json:"type"`
	Read      bool   `json:"read"`
	Supported bool   `json:"supported"`
	TypeOff   bool   `json:"typeOff"`
	Size      int    `json:"size"`
	Episodes  *int   `json:"episodes"`
}

type mediaServerBody struct {
	ID         int64  `json:"id"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Owned      bool   `json:"owned"`
	Connection *struct {
		Secure bool   `json:"secure"`
		Type   string `json:"type"`
	} `json:"connection"`
	CheckedAt string             `json:"checkedAt"`
	Error     *string            `json:"error"`
	Libraries []mediaLibraryBody `json:"libraries"`
}

type mediaServerAccountBody struct {
	ID        int64   `json:"id"`
	Kind      string  `json:"kind"`
	Name      string  `json:"name"`
	LinkedAt  *string `json:"linkedAt"`
	CheckedAt *string `json:"checkedAt"`
	Error     *string `json:"error"`
	Phase     string  `json:"phase"`
	FirstRead *struct {
		Step string `json:"step"`
	} `json:"firstRead"`
	Servers []mediaServerBody `json:"servers"`
}

// plexSecrets are every token and id of the fake Plex that must never
// reach an answer or be stored in the clear.
func plexSecrets() []string {
	k := plexfake.KnownTokens()
	return []string{k.Owner, k.Friend, k.Kid, k.Teen, k.FriendHome, k.KidHome, k.TeenHome, k.OwnerOther}
}

// readMediaBody reads an answer and fails when it carries a Plex token.
func readMediaBody(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range plexSecrets() {
		if bytes.Contains(b, []byte(s)) {
			t.Fatalf("a Plex token is in the answer: %s", b)
		}
	}
	return b
}

type pinBody struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	LinkURL   string `json:"linkUrl"`
	ExpiresAt string `json:"expiresAt"`
	ExpiresIn int    `json:"expiresIn"`
}

func startPIN(t *testing.T, c *client) pinBody {
	t.Helper()
	resp := c.do(t, http.MethodPost, "/api/me/media/plex/pin", nil)
	expectStatus(t, resp, http.StatusCreated)
	var p pinBody
	if err := json.Unmarshal(readMediaBody(t, resp), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

type plexProfileBody struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Admin     bool   `json:"admin"`
	Managed   bool   `json:"managed"`
	Protected bool   `json:"protected"`
}

type pinStateBody struct {
	State                string            `json:"state"`
	MediaServerAccountID *int64            `json:"accountId"`
	Profiles             []plexProfileBody `json:"profiles"`
}

func checkPIN(t *testing.T, c *client, id string) pinStateBody {
	t.Helper()
	resp := c.do(t, http.MethodPost, "/api/me/media/plex/pin/"+id, nil)
	expectStatus(t, resp, http.StatusOK)
	var s pinStateBody
	if err := json.Unmarshal(readMediaBody(t, resp), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// chooseProfile picks a Plex Home profile of the sign-in.
func chooseProfile(t *testing.T, c *client, id string, profileID int, pin *string) *http.Response {
	t.Helper()
	return c.do(t, http.MethodPost, "/api/me/media/plex/pin/"+id+"/profile", map[string]any{"profileId": profileID, "pin": pin})
}

// connectPlex signs the client's user in to the fake Plex (it allows the PIN
// on the first check) and answers the connected account's id. When the
// account has a Plex Home, the user picks its owner's profile.
func connectPlex(t *testing.T, c *client) int64 {
	t.Helper()
	return connectPlexProfile(t, c, plexfake.OwnerID)
}

// connectPlexProfile is connectPlex picking that Plex Home profile (one
// without a PIN).
func connectPlexProfile(t *testing.T, c *client, profileID int) int64 {
	t.Helper()
	p := startPIN(t, c)
	s := checkPIN(t, c, p.ID)
	if s.State == "choose_profile" {
		resp := chooseProfile(t, c, p.ID, profileID, nil)
		expectStatus(t, resp, http.StatusOK)
		if err := json.Unmarshal(readMediaBody(t, resp), &s); err != nil {
			t.Fatal(err)
		}
	}
	if s.State != "linked" || s.MediaServerAccountID == nil {
		t.Fatalf("check: %+v", s)
	}
	readServers(t, c, *s.MediaServerAccountID)
	chooseAllLibraries(t, c, *s.MediaServerAccountID)
	return *s.MediaServerAccountID
}

// connectPlexUnchosen is connectPlex that leaves the libraries to choose.
func connectPlexUnchosen(t *testing.T, c *client) int64 {
	t.Helper()
	p := startPIN(t, c)
	s := checkPIN(t, c, p.ID)
	if s.State == "choose_profile" {
		resp := chooseProfile(t, c, p.ID, plexfake.OwnerID, nil)
		expectStatus(t, resp, http.StatusOK)
		if err := json.Unmarshal(readMediaBody(t, resp), &s); err != nil {
			t.Fatal(err)
		}
	}
	if s.State != "linked" || s.MediaServerAccountID == nil {
		t.Fatalf("check: %+v", s)
	}
	readServers(t, c, *s.MediaServerAccountID)
	return *s.MediaServerAccountID
}

// chooseLibraries makes the libraries ("server name/library title") the
// ones Framepage reads of the account and answers the response.
func chooseLibraries(t *testing.T, c *client, mediaServerAccountID int64, libs ...string) *http.Response {
	t.Helper()
	type ref struct {
		Server int64  `json:"server"`
		Key    string `json:"key"`
	}
	refs := []ref{}
	for _, a := range myMedia(t, c) {
		if a.ID != mediaServerAccountID {
			continue
		}
		for _, sv := range a.Servers {
			for _, l := range sv.Libraries {
				if slices.Contains(libs, sv.Name+"/"+l.Title) {
					refs = append(refs, ref{sv.ID, l.Key})
				}
			}
		}
	}
	return c.do(t, http.MethodPut, "/api/me/media/server-accounts/"+strconv.FormatInt(mediaServerAccountID, 10)+"/libraries",
		map[string]any{"libraries": refs})
}

// chooseAllLibraries turns on every library Framepage can read of the
// account, as the user does on the import page.
func chooseAllLibraries(t *testing.T, c *client, mediaServerAccountID int64) {
	t.Helper()
	var libs []string
	for _, a := range myMedia(t, c) {
		if a.ID != mediaServerAccountID {
			continue
		}
		for _, sv := range a.Servers {
			for _, l := range sv.Libraries {
				if l.Supported {
					libs = append(libs, sv.Name+"/"+l.Title)
				}
			}
		}
	}
	if len(libs) == 0 {
		return // no server answered yet: nothing to choose
	}
	expectStatus(t, chooseLibraries(t, c, mediaServerAccountID, libs...), http.StatusOK)
}

// readServers reads the account's servers and libraries at once, as its
// first sync would in the background (the rest of the sync is left to the
// test).
func readServers(t *testing.T, c *client, mediaServerAccountID int64) {
	t.Helper()
	var me accountBody
	decode(t, c.do(t, http.MethodGet, "/api/me", nil), &me)
	if err := c.env.media.Refresh(context.Background(), me.ID, mediaServerAccountID); err != nil {
		t.Fatalf("reading the servers: %v", err)
	}
}

// checkAgain presses "Check again": the answer comes at once, the sync reads
// the servers in the background (here: env.sync).
func checkAgain(t *testing.T, c *client, mediaServerAccountID int64) {
	t.Helper()
	resp := c.do(t, http.MethodPost, "/api/me/media/server-accounts/"+strconv.FormatInt(mediaServerAccountID, 10)+"/refresh", nil)
	expectStatus(t, resp, http.StatusAccepted)
	var b struct {
		Syncing bool `json:"syncing"`
	}
	if err := json.Unmarshal(readMediaBody(t, resp), &b); err != nil || !b.Syncing {
		t.Fatalf("check again: syncing %v %v", b.Syncing, err)
	}
	c.env.sync(t)
}

func myMedia(t *testing.T, c *client) []mediaServerAccountBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/me/media", nil)
	expectStatus(t, resp, http.StatusOK)
	var b struct {
		Accounts []mediaServerAccountBody `json:"accounts"`
	}
	if err := json.Unmarshal(readMediaBody(t, resp), &b); err != nil {
		t.Fatal(err)
	}
	return b.Accounts
}

func libraryTitles(s mediaServerBody) string {
	var out []string
	for _, l := range s.Libraries {
		out = append(out, l.Title+"/"+l.Type)
	}
	return strings.Join(out, ", ")
}

// setPlexHook lets a test answer requests to the fake Plex first.
func (e *testEnv) setPlexHook(h func(w http.ResponseWriter, r *http.Request) bool) {
	e.mu.Lock()
	e.plexHook = h
	e.mu.Unlock()
}

// rewriteResources changes plex.tv's list of servers before the server sees it.
func (e *testEnv) rewriteResources(t *testing.T, change func(servers []map[string]any) []map[string]any) {
	t.Helper()
	plex := e.plex.Handler()
	e.setPlexHook(func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/plextv/api/v2/resources" {
			return false
		}
		rec := httptest.NewRecorder()
		plex.ServeHTTP(rec, r)
		var list []map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
			w.WriteHeader(rec.Code)
			_, _ = w.Write(rec.Body.Bytes())
			return true
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(change(list))
		return true
	})
}

func TestPlexConnectReadsServersAndLibraries(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())

	if got := myMedia(t, anna); len(got) != 0 {
		t.Fatalf("before: %+v", got)
	}
	// A code for plex.tv/link: four characters, as a TV app gets.
	p := startPIN(t, anna)
	if p.ID == "" || len(p.Code) != 4 || p.LinkURL != "https://plex.tv/link" || p.ExpiresAt == "" || p.ExpiresIn < 895 || p.ExpiresIn > 900 {
		t.Fatalf("pin: %+v", p)
	}
	// The owner's Plex Home has other profiles: the user says who they are.
	s := checkPIN(t, anna, p.ID)
	if s.State != "choose_profile" || s.MediaServerAccountID != nil || len(s.Profiles) != 3 {
		t.Fatalf("check: %+v", s)
	}
	resp := chooseProfile(t, anna, p.ID, plexfake.OwnerID, nil)
	expectStatus(t, resp, http.StatusOK)
	if err := json.Unmarshal(readMediaBody(t, resp), &s); err != nil || s.State != "linked" || s.MediaServerAccountID == nil || s.Profiles != nil {
		t.Fatalf("chosen: %+v %v", s, err)
	}
	// The sign-in is finished.
	expectError(t, anna.do(t, http.MethodPost, "/api/me/media/plex/pin/"+p.ID, nil), http.StatusNotFound, "pin_not_found")

	// Connected at once: the servers are read by the first sync, in the background.
	accounts := myMedia(t, anna)
	if len(accounts) != 1 || accounts[0].CheckedAt != nil || len(accounts[0].Servers) != 0 ||
		accounts[0].FirstRead == nil || accounts[0].FirstRead.Step != "waiting" {
		t.Fatalf("before the first sync: %+v", accounts)
	}
	env.sync(t)
	accounts = myMedia(t, anna)
	if len(accounts) != 1 {
		t.Fatalf("accounts: %+v", accounts)
	}
	// Named after the Plex Home profile picked (not the plex.tv user name).
	a := accounts[0]
	if a.ID != *s.MediaServerAccountID || a.Kind != "plex" || a.Name != "Owner" ||
		a.LinkedAt == nil || a.CheckedAt == nil || a.Error != nil || len(a.Servers) != 2 {
		t.Fatalf("account: %+v", a)
	}
	// By name: the friend's server (shared with the owner: one library),
	// then the owner's own.
	friend, home := a.Servers[0], a.Servers[1]
	if friend.Name != "Example Friend" || friend.Owned || friend.Error != nil || friend.Connection == nil ||
		friend.Connection.Secure || friend.Connection.Type != "local" || libraryTitles(friend) != "Movies/movie" {
		t.Fatalf("friend's server: %+v", friend)
	}
	// Every library is listed, music and photos too, with its size; none is
	// read until the user chooses.
	if home.Name != "Example Home" || !home.Owned || home.Error != nil || home.Connection == nil ||
		libraryTitles(home) != "Family Movies/movie, Movies/movie, Music/artist, Photos/photo, TV Shows/show" {
		t.Fatalf("home server: %+v", home)
	}
	if a.Phase != "choose" || a.FirstRead != nil {
		t.Fatalf("before the choice: phase %q, first read %+v", a.Phase, a.FirstRead)
	}
	for _, l := range home.Libraries {
		supported := l.Type == "movie" || l.Type == "show"
		if l.Read || l.Supported != supported || l.Size == 0 || (l.Type == "show") != (l.Episodes != nil) {
			t.Errorf("library before the choice: %+v", l)
		}
	}
	var items int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM media_server_items`).Scan(&items); err != nil || items != 0 {
		t.Fatalf("items read before the choice: %d %v", items, err)
	}

	// The tokens are stored sealed only: the plain tokens are nowhere in the
	// database, and the sealed ones open to the right tokens.
	for _, table := range []string{"media_server_accounts", "media_servers", "media_server_access", "media_libraries", "media_library_access", "app_settings"} {
		rows, err := env.db.Query(`SELECT * FROM ` + table)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			for _, v := range vals {
				text, _ := v.(string)
				for _, secret := range plexSecrets() {
					if strings.Contains(text, secret) {
						t.Fatalf("%s holds a plain token", table)
					}
				}
			}
		}
		rows.Close()
	}
	var sealed string
	if err := env.db.QueryRow(`SELECT token_sealed FROM media_server_accounts WHERE id = ?`, a.ID).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if tok, err := env.box.Open(sealed); err != nil || tok != plexfake.OwnerToken {
		t.Fatalf("account token opens to the owner's: %v", err)
	}
	if err := env.db.QueryRow(`SELECT a.token_sealed FROM media_server_access a JOIN media_servers s ON s.id = a.server_id
		WHERE s.machine_id = ?`, plexfake.OtherMachineID).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if tok, err := env.box.Open(sealed); err != nil || tok != plexfake.OwnerOtherToken {
		t.Fatalf("the shared server's own token is kept: %v", err)
	}

	// Signing in again renews the same link.
	if id := connectPlex(t, anna); id != a.ID {
		t.Fatalf("again: %d, want %d", id, a.ID)
	}
	if got := myMedia(t, anna); len(got) != 1 || *got[0].LinkedAt != *a.LinkedAt {
		t.Fatalf("after signing in again: %+v", got)
	}
}

// The code's life comes as seconds by the server's clock (the browser's may
// be off), from plex.tv's expiry, never longer than 15 minutes.
func TestPlexSignInExpiresInByTheServersClock(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	expiringAt := func(exp time.Time) {
		env.setPlexHook(func(w http.ResponseWriter, r *http.Request) bool {
			if r.Method != http.MethodPost || r.URL.Path != "/plextv/api/v2/pins" {
				return false
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = fmt.Fprintf(w, `{"id": 7001, "code": "X7KQ", "expiresAt": %q, "authToken": null}`, exp.UTC().Format(time.RFC3339))
			return true
		})
	}
	for _, c := range []struct {
		name string
		exp  time.Time
		min  int
		max  int
	}{
		{"plex.tv's expiry", env.now().Add(10 * time.Minute), 595, 600},
		{"plex.tv's clock ahead", env.now().Add(2 * time.Hour), 900, 900},
		{"plex.tv's clock behind", env.now().Add(-time.Hour), 900, 900},
	} {
		expiringAt(c.exp)
		p := startPIN(t, anna)
		exp, err := time.Parse(time.RFC3339Nano, p.ExpiresAt)
		if err != nil || p.ExpiresIn < c.min || p.ExpiresIn > c.max || exp.After(env.now().Add(15*time.Minute)) {
			t.Fatalf("%s: %+v %v", c.name, p, err)
		}
	}
	env.setPlexHook(nil)
}

func TestPlexFriendSeesOnlySharedLibraries(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	boris, _ := accountWithClient(t, env, admin, "boris@example.com", newPassword())
	// The friend has no Plex Home: connected at once, no profiles to pick.
	env.plex.SignInAs("friend")
	p := startPIN(t, boris)
	s := checkPIN(t, boris, p.ID)
	if s.State != "linked" || s.MediaServerAccountID == nil || s.Profiles != nil {
		t.Fatalf("without a Home: %+v", s)
	}
	readServers(t, boris, *s.MediaServerAccountID)

	a := myMedia(t, boris)[0]
	if a.Name != "friend" || len(a.Servers) != 2 {
		t.Fatalf("account: %+v", a)
	}
	own, shared := a.Servers[0], a.Servers[1]
	if own.Name != "Example Friend" || !own.Owned || libraryTitles(own) != "Movies/movie" {
		t.Fatalf("own server: %+v", own)
	}
	// The owner's server is shared with the friend without Family Movies.
	if shared.Name != "Example Home" || shared.Owned || libraryTitles(shared) != "Movies/movie, TV Shows/show" {
		t.Fatalf("shared server: %+v", shared)
	}

	// The owner links too: the same servers, each with what that account sees.
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	env.plex.SignInAs("owner")
	connectPlex(t, anna)
	home := myMedia(t, anna)[0].Servers[1]
	if home.ID != shared.ID || libraryTitles(home) != "Family Movies/movie, Movies/movie, Music/artist, Photos/photo, TV Shows/show" {
		t.Fatalf("owner's view: %+v", home)
	}
	if again := myMedia(t, boris)[0].Servers[1]; libraryTitles(again) != "Movies/movie, TV Shows/show" {
		t.Fatalf("friend's view after the owner linked: %+v", again)
	}
}

func TestPlexAccountBelongsToOneAccount(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	boris, _ := accountWithClient(t, env, admin, "boris@example.com", newPassword())
	env.plex.SignInAs("friend")
	connectPlex(t, anna)

	p := startPIN(t, boris)
	expectError(t, boris.do(t, http.MethodPost, "/api/me/media/plex/pin/"+p.ID, nil), http.StatusConflict, "plex_account_taken")
	if got := myMedia(t, boris); len(got) != 0 {
		t.Fatalf("boris: %+v", got)
	}
	if got := myMedia(t, anna); len(got) != 1 {
		t.Fatalf("anna keeps it: %+v", got)
	}
}

func TestPlexSignInIsPrivateAndExpires(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	boris, _ := accountWithClient(t, env, admin, "boris@example.com", newPassword())

	p := startPIN(t, anna)
	expectError(t, boris.do(t, http.MethodPost, "/api/me/media/plex/pin/"+p.ID, nil), http.StatusNotFound, "pin_not_found")
	expectError(t, anna.do(t, http.MethodPost, "/api/me/media/plex/pin/nope", nil), http.StatusNotFound, "pin_not_found")

	// Not allowed on plex.tv yet: waiting.
	env.setPlexHook(func(w http.ResponseWriter, r *http.Request) bool {
		if !strings.HasPrefix(r.URL.Path, "/plextv/api/v2/pins/") {
			return false
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id": 7001, "code": "x", "authToken": null}`)
		return true
	})
	if s := checkPIN(t, anna, p.ID); s.State != "waiting" || s.MediaServerAccountID != nil {
		t.Fatalf("waiting: %+v", s)
	}
	env.setPlexHook(nil)

	env.advance(time.Hour)
	expectError(t, anna.do(t, http.MethodPost, "/api/me/media/plex/pin/"+p.ID, nil), http.StatusGone, "pin_expired")
	expectError(t, anna.do(t, http.MethodPost, "/api/me/media/plex/pin/"+p.ID, nil), http.StatusNotFound, "pin_not_found")
}

func TestPlexServerProblemsAreShown(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	closed := httptest.NewServer(http.NotFoundHandler())
	closedURL := closed.URL
	closed.Close()

	env.rewriteResources(t, func(list []map[string]any) []map[string]any {
		for _, sv := range list {
			conns, _ := sv["connections"].([]any)
			switch sv["clientIdentifier"] {
			case plexfake.HomeMachineID:
				// Only plain http over the internet.
				sv["connections"] = conns[:1]
			case plexfake.OtherMachineID:
				// The home server answers at the friend's server's address.
				c := conns[1].(map[string]any)
				c["uri"] = strings.Replace(c["uri"].(string), "/plex/other", "/plex/home", 1)
			}
		}
		return list
	})
	connectPlex(t, anna)
	a := myMedia(t, anna)[0]
	friend, home := a.Servers[0], a.Servers[1]
	if home.Error == nil || *home.Error != "address_not_allowed" || home.Connection != nil || len(home.Libraries) != 0 {
		t.Fatalf("home: %+v", home)
	}
	if friend.Error == nil || *friend.Error != "wrong_server" || friend.Connection != nil {
		t.Fatalf("friend: %+v", friend)
	}

	// Nothing answers at the address.
	env.rewriteResources(t, func(list []map[string]any) []map[string]any {
		for _, sv := range list {
			if conns, _ := sv["connections"].([]any); len(conns) > 1 {
				conns[1].(map[string]any)["uri"] = closedURL
			}
		}
		return list
	})
	checkAgain(t, anna, a.ID)
	for _, sv := range myMedia(t, anna)[0].Servers {
		if sv.Error == nil || *sv.Error != "unreachable" {
			t.Fatalf("unreachable: %+v", sv)
		}
	}

	// A check that works again brings the libraries back.
	env.setPlexHook(nil)
	checkAgain(t, anna, a.ID)
	for _, sv := range myMedia(t, anna)[0].Servers {
		if sv.Error != nil || len(sv.Libraries) == 0 {
			t.Fatalf("again: %+v", sv)
		}
	}
}

// A real Plex lists many addresses per server, and one that doesn't answer
// costs identityTimeout (5 s): they are asked at once, and the best one that
// answers is still the one kept.
func TestPlexAddressesOfAServerAreCheckedAtOnce(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	id := connectPlex(t, anna)

	// Three addresses that never answer come before the one that does.
	hang := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	t.Cleanup(hang.Close)
	env.rewriteResources(t, func(list []map[string]any) []map[string]any {
		for _, sv := range list {
			if sv["clientIdentifier"] != plexfake.HomeMachineID {
				continue
			}
			conns, _ := sv["connections"].([]any)
			good := conns[1].(map[string]any)
			out := []any{conns[0]}
			for i := range 3 {
				c := map[string]any{}
				for k, v := range good {
					c[k] = v
				}
				c["uri"] = hang.URL + "/plex/home/" + strconv.Itoa(i)
				out = append(out, c)
			}
			sv["connections"] = append(out, good)
		}
		return list
	})
	start := time.Now()
	readServers(t, anna, id)
	if took := time.Since(start); took >= 10*time.Second {
		t.Fatalf("reading the servers took %v: the addresses were asked one after another", took)
	}
	for _, sv := range myMedia(t, anna)[0].Servers {
		if sv.Error != nil || sv.Connection == nil || sv.Connection.Type != "local" || len(sv.Libraries) == 0 {
			t.Fatalf("server: %+v", sv)
		}
	}
	var conn string
	if err := env.db.QueryRow(`SELECT a.connection FROM media_server_access a JOIN media_servers s ON s.id = a.server_id
		WHERE s.machine_id = ?`, plexfake.HomeMachineID).Scan(&conn); err != nil || strings.HasPrefix(conn, hang.URL) {
		t.Fatalf("the address kept: %q %v", conn, err)
	}
}

func TestPlexRefreshDropsWhatIsGoneAndMarksARefusedSignIn(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	id := connectPlex(t, anna)
	path := "/api/me/media/server-accounts/" + strconv.FormatInt(id, 10) + "/refresh"

	// The friend stopped sharing their server.
	env.rewriteResources(t, func(list []map[string]any) []map[string]any {
		var out []map[string]any
		for _, sv := range list {
			if sv["clientIdentifier"] != plexfake.OtherMachineID {
				out = append(out, sv)
			}
		}
		return out
	})
	checkAgain(t, anna, id)
	a := myMedia(t, anna)[0]
	if len(a.Servers) != 1 || a.Servers[0].Name != "Example Home" {
		t.Fatalf("after unsharing: %+v", a.Servers)
	}
	var n int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM media_servers`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("servers no one sees are forgotten: %d %v", n, err)
	}

	// plex.tv refuses the sign-in: the account is marked, nothing else changes.
	env.setPlexHook(func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/plextv/api/v2/resources" {
			return false
		}
		w.WriteHeader(http.StatusUnauthorized)
		return true
	})
	checkAgain(t, anna, id)
	a = myMedia(t, anna)[0]
	if a.Error == nil || *a.Error != "token_invalid" || len(a.Servers) != 1 {
		t.Fatalf("refused: %+v", a)
	}
	// Signing in again clears it.
	env.setPlexHook(nil)
	connectPlex(t, anna)
	if a = myMedia(t, anna)[0]; a.Error != nil || len(a.Servers) != 2 {
		t.Fatalf("signed in again: %+v", a)
	}

	// plex.tv down.
	env.setPlexHook(func(w http.ResponseWriter, r *http.Request) bool {
		w.WriteHeader(http.StatusInternalServerError)
		return true
	})
	// "Check again" doesn't ask plex.tv itself: it answers at once, and the
	// sync keeps what was read.
	start := time.Now()
	resp := anna.do(t, http.MethodPost, path, nil)
	expectStatus(t, resp, http.StatusAccepted)
	readMediaBody(t, resp)
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("check again took %v", took)
	}
	env.sync(t)
	if a = myMedia(t, anna)[0]; a.Error != nil || len(a.Servers) != 2 {
		t.Fatalf("plex.tv down: %+v", a)
	}
	expectError(t, anna.do(t, http.MethodPost, "/api/me/media/plex/pin", nil), http.StatusBadGateway, "plex_unavailable")
}

func TestPlexDisconnect(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	boris, _ := accountWithClient(t, env, admin, "boris@example.com", newPassword())
	id := connectPlex(t, anna)
	path := "/api/me/media/server-accounts/" + strconv.FormatInt(id, 10)

	// Only the user's own link.
	expectError(t, boris.do(t, http.MethodDelete, path, nil), http.StatusNotFound, "media_server_account_not_found")
	expectError(t, boris.do(t, http.MethodPost, path+"/refresh", nil), http.StatusNotFound, "media_server_account_not_found")
	expectError(t, anna.do(t, http.MethodDelete, "/api/me/media/server-accounts/x", nil), http.StatusNotFound, "media_server_account_not_found")

	expectStatus(t, anna.do(t, http.MethodDelete, path, nil), http.StatusNoContent)
	if got := myMedia(t, anna); len(got) != 0 {
		t.Fatalf("after: %+v", got)
	}
	for _, table := range []string{"media_server_accounts", "media_servers", "media_server_access", "media_libraries", "media_library_access"} {
		var n int
		if err := env.db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s: %d %v", table, n, err)
		}
	}
	expectError(t, anna.do(t, http.MethodDelete, path, nil), http.StatusNotFound, "media_server_account_not_found")

	// Now another user may link it.
	connectPlex(t, boris)
}

func TestPlexLinkGoesWithTheAccount(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, annaID := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	connectPlex(t, anna)
	expectStatus(t, admin.do(t, http.MethodDelete, "/api/admin/accounts/"+strconv.FormatInt(annaID, 10), nil), http.StatusNoContent)
	for _, table := range []string{"media_server_accounts", "media_servers", "media_libraries"} {
		var n int
		if err := env.db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s left: %d %v", table, n, err)
		}
	}
}

func TestMediaNeedsSignIn(t *testing.T) {
	env := newTestEnv(t)
	env.setupAdmin(t)
	c := env.newClient()
	for _, r := range []struct{ method, path string }{
		{http.MethodGet, "/api/me/media"},
		{http.MethodPost, "/api/me/media/plex/pin"},
		{http.MethodPost, "/api/me/media/plex/pin/x"},
		{http.MethodPost, "/api/me/media/plex/pin/x/profile"},
		{http.MethodPost, "/api/me/media/server-accounts/1/refresh"},
		{http.MethodDelete, "/api/me/media/server-accounts/1"},
	} {
		expectError(t, c.do(t, r.method, r.path, nil), http.StatusUnauthorized, "unauthenticated")
	}
}

// plexStored fails when a table of the database holds one of the tokens in
// the clear.
func plexStored(t *testing.T, env *testEnv, tokens ...string) {
	t.Helper()
	for _, table := range []string{"media_server_accounts", "media_servers", "media_server_access", "media_libraries", "media_library_access",
		"app_settings", "notifications"} {
		rows, err := env.db.Query(`SELECT * FROM ` + table)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			for _, v := range vals {
				text, _ := v.(string)
				for _, tok := range tokens {
					if strings.Contains(text, tok) {
						t.Fatalf("%s holds a plain token", table)
					}
				}
			}
		}
		rows.Close()
	}
}

func TestPlexHomeProfileIsChosenAndTheOwnersTokenIsNotKept(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())

	// The owner of the Plex Home enters Anna's code: Anna sees the profiles.
	p := startPIN(t, anna)
	s := checkPIN(t, anna, p.ID)
	want := []plexProfileBody{
		{ID: plexfake.OwnerID, Name: "Owner", Admin: true},
		{ID: plexfake.KidID, Name: "Kid", Managed: true},
		{ID: plexfake.TeenID, Name: "Teen", Managed: true, Protected: true},
	}
	if s.State != "choose_profile" || len(s.Profiles) != len(want) {
		t.Fatalf("profiles: %+v", s)
	}
	for i := range want {
		if s.Profiles[i] != want[i] {
			t.Fatalf("profile %d: %+v, want %+v", i, s.Profiles[i], want[i])
		}
	}
	// Asked again, the same list comes from memory: plex.tv isn't asked.
	env.setPlexHook(func(w http.ResponseWriter, r *http.Request) bool {
		t.Errorf("plex.tv asked: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
		return true
	})
	if again := checkPIN(t, anna, p.ID); again.State != "choose_profile" || len(again.Profiles) != 3 {
		t.Fatalf("again: %+v", again)
	}
	env.setPlexHook(nil)
	// Nothing is stored before the choice: not the account, not its token.
	var n int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM media_server_accounts`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("accounts before the choice: %d %v", n, err)
	}

	// A profile that isn't in the library, and a body without one.
	expectError(t, chooseProfile(t, anna, p.ID, 42, nil), http.StatusNotFound, "plex_profile_not_found")
	e := expectValidation(t, anna.do(t, http.MethodPost, "/api/me/media/plex/pin/"+p.ID+"/profile", map[string]any{}))
	if e["profileId"] != "required" {
		t.Fatalf("no profile: %+v", e)
	}

	// Anna is the managed Kid: no PIN, the profile's own token is stored.
	resp := chooseProfile(t, anna, p.ID, plexfake.KidID, nil)
	expectStatus(t, resp, http.StatusOK)
	if err := json.Unmarshal(readMediaBody(t, resp), &s); err != nil || s.State != "linked" || s.MediaServerAccountID == nil {
		t.Fatalf("kid: %+v %v", s, err)
	}
	expectError(t, chooseProfile(t, anna, p.ID, plexfake.KidID, nil), http.StatusNotFound, "pin_not_found")
	readServers(t, anna, *s.MediaServerAccountID)
	a := myMedia(t, anna)
	if len(a) != 1 || a[0].Name != "Kid" || len(a[0].Servers) != 1 {
		t.Fatalf("kid's account: %+v", a)
	}
	// The owner's server, with what the Kid can open there.
	if sv := a[0].Servers[0]; sv.Name != "Example Home" || sv.Owned || sv.Error != nil || libraryTitles(sv) != "Family Movies/movie" {
		t.Fatalf("kid's server: %+v", sv)
	}
	var sealed string
	if err := env.db.QueryRow(`SELECT token_sealed FROM media_server_accounts WHERE id = ?`, *s.MediaServerAccountID).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if tok, err := env.box.Open(sealed); err != nil || tok != plexfake.KidToken {
		t.Fatalf("the profile's own token is kept: %v", err)
	}
	// The owner's token is nowhere: not in the database (not even sealed),
	// not in the server's log.
	var external string
	if err := env.db.QueryRow(`SELECT external_id FROM media_server_accounts`).Scan(&external); err != nil || external != strconv.Itoa(plexfake.KidID) {
		t.Fatalf("external id: %q %v", external, err)
	}
	plexStored(t, env, plexSecrets()...)
	rows, err := env.db.Query(`SELECT token_sealed FROM media_server_accounts UNION ALL SELECT COALESCE(token_sealed, '') FROM media_server_access`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		if v == "" {
			continue
		}
		if tok, err := env.box.Open(v); err != nil || tok == plexfake.OwnerToken {
			t.Fatalf("the owner's token is stored: %v", err)
		}
	}
	rows.Close()
	for _, tok := range plexSecrets() {
		if strings.Contains(env.logs.String(), tok) {
			t.Fatal("a Plex token is in the log")
		}
	}
	if !strings.Contains(env.logs.String(), "plex account connected") {
		t.Fatalf("log: %s", env.logs.String())
	}
}

func TestPlexHomeProfileWithAPIN(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	p := startPIN(t, anna)
	if s := checkPIN(t, anna, p.ID); s.State != "choose_profile" {
		t.Fatalf("check: %+v", s)
	}
	// Without the PIN, plex.tv isn't asked.
	e := expectValidation(t, chooseProfile(t, anna, p.ID, plexfake.TeenID, nil))
	if e["pin"] != "required" {
		t.Fatalf("no PIN: %+v", e)
	}
	empty := ""
	if e = expectValidation(t, chooseProfile(t, anna, p.ID, plexfake.TeenID, &empty)); e["pin"] != "required" {
		t.Fatalf("empty PIN: %+v", e)
	}
	// A wrong PIN: plex.tv refuses the switch; the user may try again.
	wrong := strings.Map(func(r rune) rune { return '0' + (r-'0'+1)%10 }, plexfake.TeenPIN)
	if e = expectValidation(t, chooseProfile(t, anna, p.ID, plexfake.TeenID, &wrong)); e["pin"] != "invalid" {
		t.Fatalf("wrong PIN: %+v", e)
	}
	if got := myMedia(t, anna); len(got) != 0 {
		t.Fatalf("after a wrong PIN: %+v", got)
	}
	right := plexfake.TeenPIN
	resp := chooseProfile(t, anna, p.ID, plexfake.TeenID, &right)
	expectStatus(t, resp, http.StatusOK)
	var s pinStateBody
	if err := json.Unmarshal(readMediaBody(t, resp), &s); err != nil || s.MediaServerAccountID == nil {
		t.Fatalf("teen: %+v %v", s, err)
	}
	readServers(t, anna, *s.MediaServerAccountID)
	a := myMedia(t, anna)
	if len(a) != 1 || a[0].Name != "Teen" || len(a[0].Servers) != 1 || libraryTitles(a[0].Servers[0]) != "Movies/movie, TV Shows/show" {
		t.Fatalf("teen's account: %+v", a)
	}
	plexStored(t, env, plexSecrets()...)
}

func TestPlexHomeProfileBelongsToOneAccount(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	boris, _ := accountWithClient(t, env, admin, "boris@example.com", newPassword())
	connectPlexProfile(t, anna, plexfake.KidID)

	// The owner enters Boris's code; Boris picks the Kid too.
	p := startPIN(t, boris)
	if s := checkPIN(t, boris, p.ID); s.State != "choose_profile" {
		t.Fatalf("check: %+v", s)
	}
	resp := chooseProfile(t, boris, p.ID, plexfake.KidID, nil)
	expectError(t, resp, http.StatusConflict, "plex_account_taken")
	if got := myMedia(t, boris); len(got) != 0 {
		t.Fatalf("boris: %+v", got)
	}
	// The sign-in is over (the owner's token forgotten): Boris starts again.
	expectError(t, chooseProfile(t, boris, p.ID, plexfake.OwnerID, nil), http.StatusNotFound, "pin_not_found")
	// Another profile of the same Home is his to take.
	if id := connectPlexProfile(t, boris, plexfake.OwnerID); id == 0 {
		t.Fatal("owner's profile")
	}
	if got := myMedia(t, anna); len(got) != 1 || got[0].Name != "Kid" {
		t.Fatalf("anna keeps the Kid: %+v", got)
	}
}

// Checking a server's addresses can take minutes on a real Plex (each one
// that doesn't answer costs seconds): connecting doesn't wait for it, the
// first sync reads the servers in the background.
func TestPlexConnectDoesNotWaitForTheServers(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	boris, _ := accountWithClient(t, env, admin, "boris@example.com", newPassword())
	const delay = 2 * time.Second
	if err := env.plex.Slow(plexfake.Control{Delay: int(delay / time.Millisecond)}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = env.plex.Slow(plexfake.Control{}) })
	quick := func(what string, start time.Time) {
		t.Helper()
		if took := time.Since(start); took >= delay {
			t.Fatalf("%s took %v: it waited for the servers", what, took)
		}
	}

	// A Plex Home profile.
	p := startPIN(t, anna)
	if s := checkPIN(t, anna, p.ID); s.State != "choose_profile" {
		t.Fatalf("check: %+v", s)
	}
	start := time.Now()
	resp := chooseProfile(t, anna, p.ID, plexfake.OwnerID, nil)
	expectStatus(t, resp, http.StatusOK)
	readMediaBody(t, resp)
	quick("the choice of a profile", start)

	// An account without a Plex Home, connected by the check of its code.
	env.plex.SignInAs("friend")
	p = startPIN(t, boris)
	start = time.Now()
	if s := checkPIN(t, boris, p.ID); s.State != "linked" {
		t.Fatalf("friend: %+v", s)
	}
	quick("the check of the code", start)

	for _, c := range []*client{anna, boris} {
		a := myMedia(t, c)
		if len(a) != 1 || a[0].CheckedAt != nil || a[0].FirstRead == nil || a[0].FirstRead.Step != "waiting" {
			t.Fatalf("before the first sync: %+v", a)
		}
	}
	if err := env.plex.Slow(plexfake.Control{}); err != nil {
		t.Fatal(err)
	}
	env.sync(t)
	for _, c := range []*client{anna, boris} {
		a := myMedia(t, c)
		if len(a) != 1 || a[0].CheckedAt == nil || a[0].FirstRead != nil || len(a[0].Servers) != 2 {
			t.Fatalf("after the first sync: %+v", a)
		}
	}
}

func TestPlexProfileNeedsAChoiceToMake(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	boris, _ := accountWithClient(t, env, admin, "boris@example.com", newPassword())
	p := startPIN(t, anna)
	// Before the code was entered there is nothing to choose.
	expectError(t, chooseProfile(t, anna, p.ID, plexfake.KidID, nil), http.StatusNotFound, "plex_profile_not_found")
	if s := checkPIN(t, anna, p.ID); s.State != "choose_profile" {
		t.Fatalf("check: %+v", s)
	}
	// Someone else's sign-in.
	expectError(t, chooseProfile(t, boris, p.ID, plexfake.KidID, nil), http.StatusNotFound, "pin_not_found")
	// The choice waits a few minutes at most: then the token is forgotten.
	env.advance(11 * time.Minute)
	expectError(t, chooseProfile(t, anna, p.ID, plexfake.KidID, nil), http.StatusGone, "pin_expired")
	// A new sign-in forgets the old one.
	p1 := startPIN(t, anna)
	p2 := startPIN(t, anna)
	expectError(t, anna.do(t, http.MethodPost, "/api/me/media/plex/pin/"+p1.ID, nil), http.StatusNotFound, "pin_not_found")
	if s := checkPIN(t, anna, p2.ID); s.State != "choose_profile" {
		t.Fatalf("new sign-in: %+v", s)
	}
	// Only the fields the request knows.
	expectError(t, anna.do(t, http.MethodPost, "/api/me/media/plex/pin/"+p2.ID+"/profile", map[string]any{"profileId": plexfake.KidID, "unexpected": true}), http.StatusBadRequest, "bad_request")
}

// A sign-in replaced while its check still asks plex.tv for the Plex Home
// can't be used when that check ends.
func TestPlexSignInReplacedWhileItIsChecked(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	p1 := startPIN(t, anna)
	plex := env.plex.Handler()
	asking, goOn := make(chan struct{}), make(chan struct{})
	var once sync.Once
	env.setPlexHook(func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/plextv/api/home/users" {
			once.Do(func() { close(asking); <-goOn })
		}
		plex.ServeHTTP(w, r)
		return true
	})
	defer env.setPlexHook(nil)
	checked := make(chan *http.Response)
	go func() { checked <- anna.do(t, http.MethodPost, "/api/me/media/plex/pin/"+p1.ID, nil) }()
	<-asking
	p2 := startPIN(t, anna)
	close(goOn)
	expectError(t, <-checked, http.StatusNotFound, "pin_not_found")
	expectError(t, chooseProfile(t, anna, p1.ID, plexfake.KidID, nil), http.StatusNotFound, "pin_not_found")
	if s := checkPIN(t, anna, p2.ID); s.State != "choose_profile" {
		t.Fatalf("new sign-in: %+v", s)
	}
}

func TestAdministratorsPlexLinksAreGone(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	for _, r := range []struct{ method, path string }{
		{http.MethodGet, "/api/admin/media/servers"},
		{http.MethodPost, "/api/admin/media/servers/1/sync"},
		{http.MethodPut, "/api/admin/media/servers/1/accounts/1"},
		{http.MethodDelete, "/api/admin/media/servers/1/accounts/1"},
		{http.MethodGet, "/api/admin/media/unmatched"},
		{http.MethodPost, "/api/me/media/server-accounts/1/accept"},
		{http.MethodPost, "/api/me/media/server-accounts/1/decline"},
	} {
		resp := admin.do(t, r.method, r.path, nil)
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s %s: %d", r.method, r.path, resp.StatusCode)
		}
		resp.Body.Close()
	}
}
