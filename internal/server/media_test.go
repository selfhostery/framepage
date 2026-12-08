package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"framepage/internal/mediaserver/plex/plexfake"
)

type mediaLibraryBody struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Type  string `json:"type"`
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

type mediaAccountBody struct {
	ID        int64             `json:"id"`
	Kind      string            `json:"kind"`
	Name      string            `json:"name"`
	Link      string            `json:"link"`
	State     string            `json:"state"`
	LinkedAt  *string           `json:"linkedAt"`
	CheckedAt *string           `json:"checkedAt"`
	Error     *string           `json:"error"`
	Servers   []mediaServerBody `json:"servers"`
}

// plexSecrets are every token and id of the fake Plex that must never
// reach an answer or be stored in the clear.
func plexSecrets() []string {
	k := plexfake.KnownTokens()
	return []string{k.Owner, k.Friend, k.Kid, k.FriendHome, k.OwnerOther}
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
	AuthURL   string `json:"authUrl"`
	ExpiresAt string `json:"expiresAt"`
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

type pinStateBody struct {
	State     string `json:"state"`
	AccountID *int64 `json:"accountId"`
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

// connectPlex signs the client's user in to the fake Plex (it allows the PIN
// on the first check) and answers the linked account's id.
func connectPlex(t *testing.T, c *client) int64 {
	t.Helper()
	p := startPIN(t, c)
	s := checkPIN(t, c, p.ID)
	if s.State != "linked" || s.AccountID == nil {
		t.Fatalf("check: %+v", s)
	}
	return *s.AccountID
}

func myMedia(t *testing.T, c *client) []mediaAccountBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/me/media", nil)
	expectStatus(t, resp, http.StatusOK)
	var b struct {
		Accounts []mediaAccountBody `json:"accounts"`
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
	anna, _ := userWithClient(t, env, admin, "anna@example.com", newPassword())

	if got := myMedia(t, anna); len(got) != 0 {
		t.Fatalf("before: %+v", got)
	}
	p := startPIN(t, anna)
	if p.ID == "" || !strings.HasPrefix(p.AuthURL, env.plexSrv.URL+"/plexapp/auth#?clientID=framepage-") ||
		!strings.Contains(p.AuthURL, "&code=") || p.ExpiresAt == "" {
		t.Fatalf("pin: %+v", p)
	}
	s := checkPIN(t, anna, p.ID)
	if s.State != "linked" || s.AccountID == nil {
		t.Fatalf("check: %+v", s)
	}
	// The sign-in is finished.
	expectError(t, anna.do(t, http.MethodPost, "/api/me/media/plex/pin/"+p.ID, nil), http.StatusNotFound, "pin_not_found")

	accounts := myMedia(t, anna)
	if len(accounts) != 1 {
		t.Fatalf("accounts: %+v", accounts)
	}
	a := accounts[0]
	if a.ID != *s.AccountID || a.Kind != "plex" || a.Name != "owner" || a.Link != "self" || a.State != "accepted" ||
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
	if home.Name != "Example Home" || !home.Owned || home.Error != nil || home.Connection == nil ||
		libraryTitles(home) != "Family Movies/movie, Movies/movie, TV Shows/show" {
		t.Fatalf("home server: %+v", home)
	}

	// The tokens are stored sealed only: the plain tokens are nowhere in the
	// database, and the sealed ones open to the right tokens.
	for _, table := range []string{"media_accounts", "media_servers", "media_server_access", "media_libraries", "media_library_access", "app_settings"} {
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
	if err := env.db.QueryRow(`SELECT token_sealed FROM media_accounts WHERE id = ?`, a.ID).Scan(&sealed); err != nil {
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

func TestPlexFriendSeesOnlySharedLibraries(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	boris, _ := userWithClient(t, env, admin, "boris@example.com", newPassword())
	env.plex.SignInAs("friend")
	connectPlex(t, boris)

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
	anna, _ := userWithClient(t, env, admin, "anna@example.com", newPassword())
	env.plex.SignInAs("owner")
	connectPlex(t, anna)
	home := myMedia(t, anna)[0].Servers[1]
	if home.ID != shared.ID || libraryTitles(home) != "Family Movies/movie, Movies/movie, TV Shows/show" {
		t.Fatalf("owner's view: %+v", home)
	}
	if again := myMedia(t, boris)[0].Servers[1]; libraryTitles(again) != "Movies/movie, TV Shows/show" {
		t.Fatalf("friend's view after the owner linked: %+v", again)
	}
}

func TestPlexAccountBelongsToOneUser(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := userWithClient(t, env, admin, "anna@example.com", newPassword())
	boris, _ := userWithClient(t, env, admin, "boris@example.com", newPassword())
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
	anna, _ := userWithClient(t, env, admin, "anna@example.com", newPassword())
	boris, _ := userWithClient(t, env, admin, "boris@example.com", newPassword())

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
	if s := checkPIN(t, anna, p.ID); s.State != "waiting" || s.AccountID != nil {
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
	anna, _ := userWithClient(t, env, admin, "anna@example.com", newPassword())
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
	resp := anna.do(t, http.MethodPost, "/api/me/media/accounts/"+strconv.FormatInt(a.ID, 10)+"/refresh", nil)
	expectStatus(t, resp, http.StatusOK)
	readMediaBody(t, resp)
	for _, sv := range myMedia(t, anna)[0].Servers {
		if sv.Error == nil || *sv.Error != "unreachable" {
			t.Fatalf("unreachable: %+v", sv)
		}
	}

	// A check that works again brings the libraries back.
	env.setPlexHook(nil)
	resp = anna.do(t, http.MethodPost, "/api/me/media/accounts/"+strconv.FormatInt(a.ID, 10)+"/refresh", nil)
	expectStatus(t, resp, http.StatusOK)
	readMediaBody(t, resp)
	for _, sv := range myMedia(t, anna)[0].Servers {
		if sv.Error != nil || len(sv.Libraries) == 0 {
			t.Fatalf("again: %+v", sv)
		}
	}
}

func TestPlexRefreshDropsWhatIsGoneAndMarksARefusedSignIn(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := userWithClient(t, env, admin, "anna@example.com", newPassword())
	id := connectPlex(t, anna)
	path := "/api/me/media/accounts/" + strconv.FormatInt(id, 10) + "/refresh"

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
	expectStatus(t, anna.do(t, http.MethodPost, path, nil), http.StatusOK)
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
	expectStatus(t, anna.do(t, http.MethodPost, path, nil), http.StatusOK)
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
	expectError(t, anna.do(t, http.MethodPost, path, nil), http.StatusBadGateway, "plex_unavailable")
	expectError(t, anna.do(t, http.MethodPost, "/api/me/media/plex/pin", nil), http.StatusBadGateway, "plex_unavailable")
}

func TestPlexDisconnect(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := userWithClient(t, env, admin, "anna@example.com", newPassword())
	boris, _ := userWithClient(t, env, admin, "boris@example.com", newPassword())
	id := connectPlex(t, anna)
	path := "/api/me/media/accounts/" + strconv.FormatInt(id, 10)

	// Only the user's own link.
	expectError(t, boris.do(t, http.MethodDelete, path, nil), http.StatusNotFound, "media_account_not_found")
	expectError(t, boris.do(t, http.MethodPost, path+"/refresh", nil), http.StatusNotFound, "media_account_not_found")
	expectError(t, anna.do(t, http.MethodDelete, "/api/me/media/accounts/x", nil), http.StatusNotFound, "media_account_not_found")

	expectStatus(t, anna.do(t, http.MethodDelete, path, nil), http.StatusNoContent)
	if got := myMedia(t, anna); len(got) != 0 {
		t.Fatalf("after: %+v", got)
	}
	for _, table := range []string{"media_accounts", "media_servers", "media_server_access", "media_libraries", "media_library_access"} {
		var n int
		if err := env.db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s: %d %v", table, n, err)
		}
	}
	expectError(t, anna.do(t, http.MethodDelete, path, nil), http.StatusNotFound, "media_account_not_found")

	// Now another user may link it.
	connectPlex(t, boris)
}

func TestPlexLinkGoesWithTheUser(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, annaID := userWithClient(t, env, admin, "anna@example.com", newPassword())
	connectPlex(t, anna)
	expectStatus(t, admin.do(t, http.MethodDelete, "/api/admin/users/"+strconv.FormatInt(annaID, 10), nil), http.StatusNoContent)
	for _, table := range []string{"media_accounts", "media_servers", "media_libraries"} {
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
		{http.MethodPost, "/api/me/media/accounts/1/refresh"},
		{http.MethodDelete, "/api/me/media/accounts/1"},
	} {
		expectError(t, c.do(t, r.method, r.path, nil), http.StatusUnauthorized, "unauthenticated")
	}
}
