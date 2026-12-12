package server

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"framepage/internal/auth"
	"framepage/internal/store"
)

type adminAccountBody struct {
	ID           int64   `json:"id"`
	Email        string  `json:"email"`
	DisplayName  string  `json:"displayName"`
	Role         string  `json:"role"`
	CreatedAt    string  `json:"createdAt"`
	LastSignInAt *string `json:"lastSignInAt"`
	Titles       int     `json:"titles"`
	BlockedAt    *string `json:"blockedAt"`
}

type adminAccountsBody struct {
	Total    int                `json:"total"`
	Accounts []adminAccountBody `json:"accounts"`
}

func listAccounts(t *testing.T, c *client, query string) adminAccountsBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/admin/accounts"+query, nil)
	expectStatus(t, resp, http.StatusOK)
	var b adminAccountsBody
	decode(t, resp, &b)
	return b
}

// accountWithClient opens registration (as admin) and signs up an account; it returns
// the user's own client and their id.
func accountWithClient(t *testing.T, env *testEnv, admin *client, email, password string) (*client, int64) {
	t.Helper()
	setRegistration(t, admin, true)
	c := env.registerAccount(t, email, password)
	resp := c.do(t, http.MethodGet, "/api/me", nil)
	var me accountBody
	decode(t, resp, &me)
	return c, me.ID
}

func createReset(t *testing.T, admin *client, id int64) string {
	t.Helper()
	resp := admin.do(t, http.MethodPost, "/api/admin/accounts/"+strconv.FormatInt(id, 10)+"/password-reset", nil)
	expectStatus(t, resp, http.StatusCreated)
	var b struct {
		Token     string `json:"token"`
		ExpiresAt string `json:"expiresAt"`
	}
	decode(t, resp, &b)
	if len(b.Token) < 40 {
		t.Fatalf("token too short: %q", b.Token)
	}
	return b.Token
}

func TestAdminAccountsOnlyForAdministrators(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	account, id := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	visitor := env.newClient()
	idPath := "/api/admin/accounts/" + strconv.FormatInt(id, 10)

	for _, c := range []struct {
		who    *client
		status int
		code   string
	}{{visitor, http.StatusUnauthorized, "unauthenticated"}, {account, http.StatusForbidden, "forbidden"}} {
		expectError(t, c.who.do(t, http.MethodGet, "/api/admin/accounts", nil), c.status, c.code)
		expectError(t, c.who.do(t, http.MethodDelete, idPath, nil), c.status, c.code)
		expectError(t, c.who.do(t, http.MethodPost, idPath+"/password-reset", nil), c.status, c.code)
	}
	if listAccounts(t, admin, "").Total != 2 {
		t.Fatal("nothing must have been deleted")
	}
}

func TestAdminAccountsList(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	expectStatus(t, anna.do(t, http.MethodPatch, "/api/me", map[string]string{"displayName": "Анна Ёлкина"}), http.StatusOK)
	env.advance(time.Second)
	accountWithClient(t, env, admin, "boris@example.com", newPassword())
	withMovieKey(t, admin)
	addToLibrary(t, anna, 157336, "planning", http.StatusCreated)

	all := listAccounts(t, admin, "")
	if all.Total != 3 || len(all.Accounts) != 3 {
		t.Fatalf("list: %+v", all)
	}
	// Newest first.
	if all.Accounts[0].Email != "boris@example.com" || all.Accounts[2].Email != adminEmail || all.Accounts[2].Role != "admin" {
		t.Fatalf("order: %+v", all.Accounts)
	}
	a := all.Accounts[1]
	if a.Email != "anna@example.com" || a.DisplayName != "Анна Ёлкина" || a.Role != "user" || a.Titles != 1 || a.LastSignInAt == nil || a.CreatedAt == "" {
		t.Fatalf("anna: %+v", a)
	}

	// By a part of the e-mail or of the name, any case (ё as е).
	for q, want := range map[string]string{"BORIS": "boris@example.com", "елкина": "anna@example.com", "анна": "anna@example.com"} {
		got := listAccounts(t, admin, "?q="+q)
		if got.Total != 1 || got.Accounts[0].Email != want {
			t.Fatalf("q=%s: %+v", q, got)
		}
	}
	if got := listAccounts(t, admin, "?q=%25"); got.Total != 0 {
		t.Fatalf("%% is literal: %+v", got)
	}
	page := listAccounts(t, admin, "?offset=1&limit=1")
	if page.Total != 3 || len(page.Accounts) != 1 || page.Accounts[0].Email != "anna@example.com" {
		t.Fatalf("page: %+v", page)
	}
	expectError(t, admin.do(t, http.MethodGet, "/api/admin/accounts?limit=0", nil), http.StatusUnprocessableEntity, "validation_failed")
}

func TestLastSignInIsRecorded(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	pw := newPassword()
	_, id := accountWithClient(t, env, admin, "anna@example.com", pw)
	if _, err := env.db.Exec(`UPDATE accounts SET last_sign_in_at = NULL WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	if u := listAccounts(t, admin, "?q=anna").Accounts[0]; u.LastSignInAt != nil {
		t.Fatalf("not signed in yet: %+v", u)
	}
	expectStatus(t, env.newClient().login(t, "anna@example.com", pw), http.StatusOK)
	if u := listAccounts(t, admin, "?q=anna").Accounts[0]; u.LastSignInAt == nil {
		t.Fatalf("signed in: %+v", u)
	}
}

func TestPasswordResetFlow(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	old := newPassword()
	anna, id := accountWithClient(t, env, admin, "anna@example.com", old)
	tok := createToken(t, anna, good("assistant"), http.StatusCreated)
	other := env.newClient()
	expectStatus(t, other.login(t, "anna@example.com", old), http.StatusOK)

	token := createReset(t, admin, id)
	visitor := env.newClient()
	resp := visitor.do(t, http.MethodPost, "/api/password-reset/check", map[string]string{"token": token})
	expectStatus(t, resp, http.StatusOK)
	var check struct {
		Email string `json:"email"`
	}
	decode(t, resp, &check)
	if check.Email != "anna@example.com" {
		t.Fatalf("check: %+v", check)
	}
	// Only the hash is stored.
	var stored string
	if err := env.db.QueryRow(`SELECT token_hash FROM password_resets WHERE account_id = ?`, id).Scan(&stored); err != nil || stored != auth.HashToken(token) {
		t.Fatalf("stored %q, %v", stored, err)
	}

	// The password rules apply, and a refused password doesn't use the link up.
	expectError(t, visitor.do(t, http.MethodPost, "/api/password-reset", map[string]string{"token": token, "password": "short"}),
		http.StatusUnprocessableEntity, "validation_failed")

	fresh := newPassword()
	expectStatus(t, visitor.do(t, http.MethodPost, "/api/password-reset", map[string]string{"token": token, "password": fresh}), http.StatusNoContent)
	if visitor.cookie(sessionCookie) != nil {
		t.Fatal("a reset signs no one in")
	}

	// Every session and access token of the account is revoked.
	for _, c := range []*client{anna, other} {
		expectError(t, c.do(t, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")
	}
	if _, _, err := verifier(env).accountByAccessToken(context.Background(), tok.Token); err == nil {
		t.Fatal("the access token must be revoked")
	}
	// The old password is gone, the new one works.
	expectError(t, env.newClient().login(t, "anna@example.com", old), http.StatusUnauthorized, "invalid_credentials")
	expectStatus(t, env.newClient().login(t, "anna@example.com", fresh), http.StatusOK)

	// The link works once.
	expectError(t, visitor.do(t, http.MethodPost, "/api/password-reset", map[string]string{"token": token, "password": newPassword()}),
		http.StatusNotFound, "reset_link_invalid")
	expectError(t, visitor.do(t, http.MethodPost, "/api/password-reset/check", map[string]string{"token": token}),
		http.StatusNotFound, "reset_link_invalid")
}

func TestPasswordResetExpiresAfterADay(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	_, id := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	token := createReset(t, admin, id)
	env.advance(23 * time.Hour)
	visitor := env.newClient()
	expectStatus(t, visitor.do(t, http.MethodPost, "/api/password-reset/check", map[string]string{"token": token}), http.StatusOK)
	env.advance(time.Hour)
	expectError(t, visitor.do(t, http.MethodPost, "/api/password-reset", map[string]string{"token": token, "password": newPassword()}),
		http.StatusNotFound, "reset_link_invalid")
	n, err := env.store.DeleteExpiredPasswordResets(context.Background(), env.now())
	if err != nil || n != 1 {
		t.Fatalf("cleanup: %d, %v", n, err)
	}
}

func TestNewResetLinkReplacesTheOld(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	_, id := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	first := createReset(t, admin, id)
	second := createReset(t, admin, id)
	visitor := env.newClient()
	expectError(t, visitor.do(t, http.MethodPost, "/api/password-reset", map[string]string{"token": first, "password": newPassword()}),
		http.StatusNotFound, "reset_link_invalid")
	expectStatus(t, visitor.do(t, http.MethodPost, "/api/password-reset", map[string]string{"token": second, "password": newPassword()}),
		http.StatusNoContent)
}

func TestPasswordResetErrors(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	expectError(t, admin.do(t, http.MethodPost, "/api/admin/accounts/999/password-reset", nil), http.StatusNotFound, "account_not_found")
	expectError(t, admin.do(t, http.MethodPost, "/api/admin/accounts/abc/password-reset", nil), http.StatusNotFound, "account_not_found")
	visitor := env.newClient()
	for _, body := range []map[string]string{{"token": ""}, {"token": "nope"}} {
		expectError(t, visitor.do(t, http.MethodPost, "/api/password-reset/check", body), http.StatusNotFound, "reset_link_invalid")
	}
	expectError(t, visitor.do(t, http.MethodPost, "/api/password-reset", map[string]string{"token": "nope", "password": newPassword()}),
		http.StatusNotFound, "reset_link_invalid")
	expectError(t, visitor.do(t, http.MethodPost, "/api/password-reset", map[string]any{"token": "x", "password": newPassword(), "role": "admin"}),
		http.StatusBadRequest, "bad_request")
}

// Wrong links count against the client address like failed sign-ins.
func TestWrongResetLinksAreLimited(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	expectStatus(t, admin.do(t, http.MethodPut, "/api/admin/security", map[string]int{"maxLoginAttempts": 3}), http.StatusOK)
	_, id := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	token := createReset(t, admin, id)
	visitor := env.newClient()
	// Wrong and malformed (empty) links both count.
	for i := range 3 * ipLimitFactor {
		bad := map[string]string{"token": "wrong"}
		if i%2 == 1 {
			bad["token"] = ""
		}
		expectError(t, visitor.do(t, http.MethodPost, "/api/password-reset/check", bad), http.StatusNotFound, "reset_link_invalid")
	}
	resp := visitor.do(t, http.MethodPost, "/api/password-reset", map[string]string{"token": token, "password": newPassword()})
	expectError(t, resp, http.StatusTooManyRequests, "too_many_attempts")
	if resp.Header.Get("Retry-After") == "" {
		t.Fatal("Retry-After missing")
	}
}

func TestOneResetLinkWinsOnce(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	_, id := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	token := createReset(t, admin, id)
	var wg sync.WaitGroup
	codes := make([]int, 4)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp := env.newClient().do(t, http.MethodPost, "/api/password-reset", map[string]string{"token": token, "password": newPassword()})
			codes[i] = resp.StatusCode
		}()
	}
	wg.Wait()
	ok := 0
	for _, c := range codes {
		switch c {
		case http.StatusNoContent:
			ok++
		case http.StatusNotFound:
		default:
			t.Fatalf("status %d", c)
		}
	}
	if ok != 1 {
		t.Fatalf("%d requests succeeded, want 1: %v", ok, codes)
	}
}

func TestDeleteAccountRemovesItsData(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	pw := newPassword()
	anna, id := accountWithClient(t, env, admin, "anna@example.com", pw)
	withMovieKey(t, admin)
	addToLibrary(t, anna, 157336, "planning", http.StatusCreated)
	createToken(t, anna, good("assistant"), http.StatusCreated)
	createReset(t, admin, id)

	expectStatus(t, admin.do(t, http.MethodDelete, "/api/admin/accounts/"+strconv.FormatInt(id, 10), nil), http.StatusNoContent)

	expectError(t, anna.do(t, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")
	expectError(t, env.newClient().login(t, "anna@example.com", pw), http.StatusUnauthorized, "invalid_credentials")
	for _, table := range []string{"sessions", "access_tokens", "library_entries", "password_resets", "poster_choices", "episode_watches"} {
		var n int
		if err := env.db.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE account_id = ?`, id).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s: %d rows left, %v", table, n, err)
		}
	}
	// The shared catalog stays.
	var titles int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM titles`).Scan(&titles); err != nil || titles == 0 {
		t.Fatalf("catalog: %d, %v", titles, err)
	}
	if got := listAccounts(t, admin, ""); got.Total != 1 {
		t.Fatalf("users: %+v", got)
	}
	expectError(t, admin.do(t, http.MethodDelete, "/api/admin/accounts/"+strconv.FormatInt(id, 10), nil), http.StatusNotFound, "account_not_found")
}

func TestCannotDeleteSelfOrLastAdmin(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	resp := admin.do(t, http.MethodGet, "/api/me", nil)
	var me accountBody
	decode(t, resp, &me)
	expectError(t, admin.do(t, http.MethodDelete, "/api/admin/accounts/"+strconv.FormatInt(me.ID, 10), nil), http.StatusUnprocessableEntity, "cannot_delete_self")

	// The store refuses the last administrator whoever asks.
	if err := env.store.DeleteAccount(context.Background(), me.ID); err != store.ErrLastAdmin {
		t.Fatalf("delete last admin: %v", err)
	}
}

// Two administrators deleting each other at the same time: one stays.
func TestTwoAdminsCantDeleteEachOther(t *testing.T) {
	env := newTestEnv(t)
	first := env.setupAdmin(t)
	pw := newPassword()
	hash, err := auth.HashPassword(context.Background(), pw)
	if err != nil {
		t.Fatal(err)
	}
	second, err := env.store.CreateAccount(context.Background(), "second@example.com", hash, store.RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	other := env.newClient()
	expectStatus(t, other.login(t, "second@example.com", pw), http.StatusOK)
	var me accountBody
	decode(t, first.do(t, http.MethodGet, "/api/me", nil), &me)

	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, c := range []struct {
		who    *client
		target int64
	}{{first, second.ID}, {other, me.ID}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = c.who.do(t, http.MethodDelete, "/api/admin/accounts/"+strconv.FormatInt(c.target, 10), nil).StatusCode
		}()
	}
	wg.Wait()
	var admins int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM accounts WHERE role = 'admin'`).Scan(&admins); err != nil || admins != 1 {
		t.Fatalf("admins left: %d (%v), statuses %v", admins, err, codes)
	}
}
