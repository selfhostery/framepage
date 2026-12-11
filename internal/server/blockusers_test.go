package server

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"framepage/internal/auth"
	"framepage/internal/store"
)

func userURL(id int64, action string) string {
	return "/api/admin/users/" + strconv.FormatInt(id, 10) + "/" + action
}

func userRow(t *testing.T, admin *client, id int64) adminUserBody {
	t.Helper()
	for _, u := range listUsers(t, admin, "").Users {
		if u.ID == id {
			return u
		}
	}
	t.Fatalf("user %d is not in the library", id)
	return adminUserBody{}
}

func TestBlockingClosesSessionsAndKeepsData(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	pw := newPassword()
	anna, id := userWithClient(t, env, admin, "anna@example.com", pw)
	other := env.newClient()
	expectStatus(t, other.login(t, "anna@example.com", pw), http.StatusOK)
	withMovieKey(t, admin)
	addToLibrary(t, anna, 157336, "planning", http.StatusCreated)

	if row := userRow(t, admin, id); row.BlockedAt != nil {
		t.Fatalf("not blocked yet: %+v", row)
	}
	expectStatus(t, admin.do(t, http.MethodPost, userURL(id, "block"), nil), http.StatusNoContent)

	// Every session is gone: the next action sends the user to sign in.
	for _, c := range []*client{anna, other} {
		expectError(t, c.do(t, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")
	}
	var sessions int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE user_id = ?`, id).Scan(&sessions); err != nil || sessions != 0 {
		t.Fatalf("sessions left: %d, %v", sessions, err)
	}
	// The list shows it, and the data stays.
	row := userRow(t, admin, id)
	if row.BlockedAt == nil || row.Titles != 1 {
		t.Fatalf("row after block: %+v", row)
	}
	first := *row.BlockedAt

	// Blocking again changes nothing (the date stays).
	env.advance(time.Hour)
	expectStatus(t, admin.do(t, http.MethodPost, userURL(id, "block"), nil), http.StatusNoContent)
	if row := userRow(t, admin, id); row.BlockedAt == nil || *row.BlockedAt != first {
		t.Fatalf("date changed: %v, was %v", row.BlockedAt, first)
	}

	// Unblocking: signing in works again, the list is as it was.
	expectStatus(t, admin.do(t, http.MethodPost, userURL(id, "unblock"), nil), http.StatusNoContent)
	if row := userRow(t, admin, id); row.BlockedAt != nil {
		t.Fatalf("still blocked: %+v", row)
	}
	back := env.newClient()
	expectStatus(t, back.login(t, "anna@example.com", pw), http.StatusOK)
	var n int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM library_entries WHERE user_id = ?`, id).Scan(&n); err != nil || n != 1 {
		t.Fatalf("library entries: %d, %v", n, err)
	}
	// Unblocking an account that isn't blocked is fine too.
	expectStatus(t, admin.do(t, http.MethodPost, userURL(id, "unblock"), nil), http.StatusNoContent)
}

func TestBlockedSignInSaysSoOnlyWithTheRightPassword(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	pw := newPassword()
	_, id := userWithClient(t, env, admin, "anna@example.com", pw)
	expectStatus(t, admin.do(t, http.MethodPost, userURL(id, "block"), nil), http.StatusNoContent)

	// A wrong password, and an unknown account, get the usual answer.
	c := env.newClient()
	expectError(t, c.login(t, "anna@example.com", newPassword()), http.StatusUnauthorized, "invalid_credentials")
	expectError(t, c.login(t, "nobody@example.com", pw), http.StatusUnauthorized, "invalid_credentials")
	// The right password: the account says it is blocked, and no session starts.
	expectError(t, c.login(t, "anna@example.com", pw), http.StatusForbidden, "account_blocked")
	if c.cookie(sessionCookie) != nil {
		t.Fatal("a blocked account gets no session")
	}
}

func TestSessionIsNotCreatedForABlockedAccount(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	_, id := userWithClient(t, env, admin, "anna@example.com", newPassword())
	u, err := env.store.UserByID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	// The account was blocked after the sign-in checked the password.
	if err := env.store.BlockUser(context.Background(), id, time.Now()); err != nil {
		t.Fatal(err)
	}
	_, hash, err := auth.NewSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := env.store.CreateSession(context.Background(), hash, id, u.PasswordHash, now, now.Add(time.Hour)); err != store.ErrBlocked {
		t.Fatalf("CreateSession: %v, want ErrBlocked", err)
	}
}

func TestBlockingRules(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, id := userWithClient(t, env, admin, "anna@example.com", newPassword())
	var me userBody
	decode(t, admin.do(t, http.MethodGet, "/api/me", nil), &me)

	// Not oneself, not an administrator.
	expectError(t, admin.do(t, http.MethodPost, userURL(me.ID, "block"), nil), http.StatusForbidden, "cannot_block_admin")
	hash, err := auth.HashPassword(context.Background(), newPassword())
	if err != nil {
		t.Fatal(err)
	}
	second, err := env.store.CreateUser(context.Background(), "second@example.com", hash, store.RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	expectError(t, admin.do(t, http.MethodPost, userURL(second.ID, "block"), nil), http.StatusForbidden, "cannot_block_admin")
	if row := userRow(t, admin, second.ID); row.BlockedAt != nil {
		t.Fatalf("an administrator was blocked: %+v", row)
	}

	// Unknown accounts.
	expectError(t, admin.do(t, http.MethodPost, userURL(9999, "block"), nil), http.StatusNotFound, "user_not_found")
	expectError(t, admin.do(t, http.MethodPost, userURL(9999, "unblock"), nil), http.StatusNotFound, "user_not_found")
	expectError(t, admin.do(t, http.MethodPost, "/api/admin/users/abc/block", nil), http.StatusNotFound, "user_not_found")

	// Only administrators.
	expectError(t, anna.do(t, http.MethodPost, userURL(id, "block"), nil), http.StatusForbidden, "forbidden")
	expectError(t, anna.do(t, http.MethodPost, userURL(id, "unblock"), nil), http.StatusForbidden, "forbidden")
	expectError(t, env.newClient().do(t, http.MethodPost, userURL(id, "block"), nil), http.StatusUnauthorized, "unauthenticated")
	if row := userRow(t, admin, id); row.BlockedAt != nil {
		t.Fatalf("a user blocked themselves: %+v", row)
	}
}

func TestBlockedAccountsTokensAreRefusedUntilUnblocked(t *testing.T) {
	env, admin, anna := movieEnv(t)
	var me userBody
	decode(t, anna.do(t, http.MethodGet, "/api/me", nil), &me)
	token := newMCPToken(t, anna, "read")

	post := func() *http.Response {
		req, _ := http.NewRequest(http.MethodPost, env.srv.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { resp.Body.Close() })
		return resp
	}
	if resp := post(); resp.StatusCode != http.StatusOK {
		t.Fatalf("before blocking: status %d", resp.StatusCode)
	}

	expectStatus(t, admin.do(t, http.MethodPost, userURL(me.ID, "block"), nil), http.StatusNoContent)
	resp := post()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("blocked: status %d", resp.StatusCode)
	}
	if code := errorCode(t, resp); code != "account_blocked" {
		t.Fatalf("blocked: error code %q", code)
	}
	// The token is not deleted.
	var tokens int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM access_tokens WHERE user_id = ?`, me.ID).Scan(&tokens); err != nil || tokens != 1 {
		t.Fatalf("tokens: %d, %v", tokens, err)
	}

	expectStatus(t, admin.do(t, http.MethodPost, userURL(me.ID, "unblock"), nil), http.StatusNoContent)
	if resp := post(); resp.StatusCode != http.StatusOK {
		t.Fatalf("after unblocking: status %d", resp.StatusCode)
	}
	s := connectMCP(t, env, token)
	if _, err := s.ListTools(context.Background(), nil); err != nil {
		t.Fatalf("tools after unblocking: %v", err)
	}
}
