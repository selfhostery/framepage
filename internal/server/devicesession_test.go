package server

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"framepage/internal/auth"
)

type deviceSessionBody struct {
	Token     string      `json:"token"`
	ExpiresAt string      `json:"expiresAt"`
	Account   accountBody `json:"account"`
}

// deviceLogin is an app's sign-in; the client keeps no cookie from it.
func deviceLogin(t *testing.T, c *client, email, password, device string) *http.Response {
	t.Helper()
	return c.do(t, http.MethodPost, "/api/auth/sessions", map[string]string{"email": email, "password": password, "deviceName": device})
}

// signInDevice signs an app in and returns its session's key.
func signInDevice(t *testing.T, env *testEnv, email, password string) string {
	t.Helper()
	resp := deviceLogin(t, env.newClient(), email, password, "Android · Pixel 8")
	expectStatus(t, resp, http.StatusCreated)
	var b deviceSessionBody
	decode(t, resp, &b)
	return b.Token
}

// withKey sends a request as the app does: the key in the Authorization header.
func withKey(t *testing.T, c *client, key, method, path string, body any) *http.Response {
	t.Helper()
	return c.doWith(t, method, path, body, map[string]string{"Authorization": "Bearer " + key})
}

// app is a client without cookies, the way an app talks to the server.
func (e *testEnv) app() *client { return e.newClient() }

func TestDeviceSignInGivesKeyNotCookie(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	pw := newPassword()
	_, id := accountWithClient(t, env, admin, "anna@example.com", pw)

	c := env.app()
	before := env.now()
	resp := deviceLogin(t, c, "Anna@Example.com ", pw, "  Android · Pixel 8 ")
	after := env.now()
	expectStatus(t, resp, http.StatusCreated)
	if sc := resp.Header.Get("Set-Cookie"); sc != "" {
		t.Fatalf("no cookie for an app, got %q", sc)
	}
	var b deviceSessionBody
	decode(t, resp, &b)
	if b.Token == "" || strings.HasPrefix(b.Token, auth.AccessTokenPrefix) || b.Account.ID != id || b.Account.Email != "anna@example.com" {
		t.Fatalf("answer = %+v", b)
	}
	exp, err := time.Parse(time.RFC3339Nano, b.ExpiresAt)
	if err != nil || exp.Before(before.Add(sessionLifetime)) || exp.After(after.Add(sessionLifetime)) {
		t.Fatalf("expiresAt = %q (%v), want 30 days from now", b.ExpiresAt, err)
	}

	// The same kind of session as a browser's: only its hash is stored, with the device's name.
	var device string
	var accountID int64
	if err := env.db.QueryRow(`SELECT account_id, device FROM sessions WHERE id = ?`, auth.HashToken(b.Token)).Scan(&accountID, &device); err != nil {
		t.Fatal(err)
	}
	if accountID != id || device != "Android · Pixel 8" {
		t.Fatalf("session row: account %d, device %q", accountID, device)
	}
	var raw int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE id = ?`, b.Token).Scan(&raw); err != nil || raw != 0 {
		t.Fatalf("the key itself must not be stored: %d, %v", raw, err)
	}

	// Requests with the key work, with the rights of a session.
	var me accountBody
	decode(t, withKey(t, c, b.Token, http.MethodGet, "/api/me", nil), &me)
	if me.ID != id {
		t.Fatalf("me = %+v", me)
	}
	expectStatus(t, withKey(t, c, b.Token, http.MethodPatch, "/api/me", map[string]string{"displayName": "Anna"}), http.StatusOK)
	// It is not an access token: Settings → API & MCP doesn't list it.
	resp = withKey(t, c, b.Token, http.MethodGet, "/api/me/tokens", nil)
	expectStatus(t, resp, http.StatusOK)
	var list struct {
		Tokens []tokenBody `json:"tokens"`
	}
	decode(t, resp, &list)
	if len(list.Tokens) != 0 {
		t.Fatalf("tokens = %+v, want none", list.Tokens)
	}
}

func TestDeviceSignInValidation(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setMaxAttempts(t, admin, 3)
	pw := newPassword()
	accountWithClient(t, env, admin, "anna@example.com", pw)
	c := env.app()

	for name, tc := range map[string]struct {
		device, want string
	}{
		"missing":       {"", problemRequired},
		"only spaces":   {"   ", problemRequired},
		"too long":      {strings.Repeat("я", deviceNameMax+1), problemTooLong},
		"control chars": {"Pixel\n8", problemInvalid},
		"zero width":    {"Pixel\u200b8", problemInvalid},
		"bidi override": {"Pixel \u202e8", problemInvalid},
	} {
		e := expectError(t, deviceLogin(t, c, "anna@example.com", wrongPassword, tc.device), http.StatusUnprocessableEntity, "validation_failed")
		if e.Fields["deviceName"] != tc.want {
			t.Errorf("%s: fields = %v, want deviceName %s", name, e.Fields, tc.want)
		}
	}
	e := expectError(t, c.do(t, http.MethodPost, "/api/auth/sessions", map[string]string{"deviceName": "Pixel"}), http.StatusUnprocessableEntity, "validation_failed")
	if e.Fields["email"] != problemRequired || e.Fields["password"] != problemRequired {
		t.Fatalf("fields = %v", e.Fields)
	}
	expectError(t, c.do(t, http.MethodPost, "/api/auth/sessions", map[string]any{"email": "anna@example.com", "password": pw, "deviceName": "Pixel", "scopes": []string{"read"}}),
		http.StatusBadRequest, "bad_request")
	// None of these was counted as an attempt: the longest name passes, and the right password signs in.
	expectStatus(t, deviceLogin(t, c, "anna@example.com", pw, strings.Repeat("я", deviceNameMax)), http.StatusCreated)
}

func TestDeviceKeyRefusals(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	pw := newPassword()
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", pw)
	key := signInDevice(t, env, "anna@example.com", pw)
	tok := createToken(t, anna, good("assistant"), http.StatusCreated)
	c := env.app()

	expectError(t, c.do(t, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")
	for name, h := range map[string]string{
		"wrong key":       "Bearer " + strings.Repeat("x", 43),
		"empty key":       "Bearer ",
		"access token":    "Bearer " + tok.Token,
		"another scheme":  "Basic " + key,
		"key with no tag": key,
	} {
		resp := c.doWith(t, http.MethodGet, "/api/me", nil, map[string]string{"Authorization": h})
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s: status %d, want 401", name, resp.StatusCode)
		}
	}
	// The scheme's name is case-insensitive.
	expectStatus(t, c.doWith(t, http.MethodGet, "/api/me", nil, map[string]string{"Authorization": "bearer " + key}), http.StatusOK)
	// The table decides, not the shape: a random session key that happens to
	// start like an access token still works, and signing out ends it.
	odd := auth.AccessTokenPrefix + strings.Repeat("y", 38)
	if _, err := env.db.Exec(`INSERT INTO sessions (id, account_id, created_at, expires_at, device)
		SELECT ?, account_id, created_at, expires_at, device FROM sessions WHERE id = ?`, auth.HashToken(odd), auth.HashToken(key)); err != nil {
		t.Fatal(err)
	}
	expectStatus(t, withKey(t, c, odd, http.MethodGet, "/api/me", nil), http.StatusOK)
	expectStatus(t, withKey(t, c, odd, http.MethodPost, "/api/auth/logout", nil), http.StatusNoContent)
	expectError(t, withKey(t, c, odd, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")

	// A request with a Bearer key is judged by it alone: a wrong key with a
	// good cookie is signed out, and the cookie is neither used nor cleared.
	resp := anna.doWith(t, http.MethodGet, "/api/me", nil, map[string]string{"Authorization": "Bearer " + strings.Repeat("x", 43)})
	expectError(t, resp, http.StatusUnauthorized, "unauthenticated")
	if sc := resp.Header.Get("Set-Cookie"); sc != "" {
		t.Fatalf("the cookie must be left alone, got %q", sc)
	}
	getMe(t, anna)

	// The same 30 days as a browser's session.
	env.advance(29 * 24 * time.Hour)
	expectStatus(t, withKey(t, c, key, http.MethodGet, "/api/me", nil), http.StatusOK)
	env.advance(2 * 24 * time.Hour)
	expectError(t, withKey(t, c, key, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")
}

func TestDeviceSignOutEndsOnlyThatSession(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	pw := newPassword()
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", pw)
	phone := signInDevice(t, env, "anna@example.com", pw)
	tablet := signInDevice(t, env, "anna@example.com", pw)
	c := env.app()

	resp := withKey(t, anna, phone, http.MethodPost, "/api/auth/logout", nil)
	expectStatus(t, resp, http.StatusNoContent)
	if sc := resp.Header.Get("Set-Cookie"); sc != "" {
		t.Fatalf("signing an app out must not touch the cookie, got %q", sc)
	}
	expectError(t, withKey(t, c, phone, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")
	expectStatus(t, withKey(t, c, tablet, http.MethodGet, "/api/me", nil), http.StatusOK)
	getMe(t, anna)
	// Signing out again, or with an unknown key, is fine.
	expectStatus(t, withKey(t, c, phone, http.MethodPost, "/api/auth/logout", nil), http.StatusNoContent)

	// A new sign-in with the old key replaces that session.
	resp = c.doWith(t, http.MethodPost, "/api/auth/sessions",
		map[string]string{"email": "anna@example.com", "password": pw, "deviceName": "Android · Pixel 8"},
		map[string]string{"Authorization": "Bearer " + tablet})
	expectStatus(t, resp, http.StatusCreated)
	var b deviceSessionBody
	decode(t, resp, &b)
	expectError(t, withKey(t, c, tablet, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")
	expectStatus(t, withKey(t, c, b.Token, http.MethodGet, "/api/me", nil), http.StatusOK)
	getMe(t, anna)
}

// A password change on the website ends the app's session like any other;
// one made in the app keeps that app's session and ends the rest.
func TestPasswordChangeAndDeviceSessions(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	pw := newPassword()
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", pw)
	key := signInDevice(t, env, "anna@example.com", pw)
	c := env.app()

	next := newPassword()
	expectStatus(t, changePassword(t, anna, pw, next), http.StatusNoContent)
	expectError(t, withKey(t, c, key, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")
	getMe(t, anna)

	phone := signInDevice(t, env, "anna@example.com", next)
	tablet := signInDevice(t, env, "anna@example.com", next)
	tok := createToken(t, anna, good("assistant"), http.StatusCreated)
	last := newPassword()
	expectStatus(t, withKey(t, c, phone, http.MethodPost, "/api/me/password", map[string]string{"currentPassword": next, "newPassword": last}), http.StatusNoContent)
	expectStatus(t, withKey(t, c, phone, http.MethodGet, "/api/me", nil), http.StatusOK)
	expectError(t, withKey(t, c, tablet, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")
	expectError(t, anna.do(t, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")
	if _, _, err := verifier(env).accountByAccessToken(t.Context(), tok.Token); err != nil {
		t.Fatalf("access tokens are kept: %v", err)
	}
	expectStatus(t, deviceLogin(t, env.app(), "anna@example.com", last, "Pixel"), http.StatusCreated)
}

func TestBlockingAndDeletingEndDeviceSessions(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	pw := newPassword()
	_, id := accountWithClient(t, env, admin, "anna@example.com", pw)
	key := signInDevice(t, env, "anna@example.com", pw)
	c := env.app()

	expectStatus(t, admin.do(t, http.MethodPost, accountURL(id, "block"), nil), http.StatusNoContent)
	expectError(t, withKey(t, c, key, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")
	expectError(t, deviceLogin(t, c, "anna@example.com", pw, "Pixel"), http.StatusForbidden, "account_blocked")
	// Blocked or not, a wrong password reveals nothing.
	expectError(t, deviceLogin(t, c, "anna@example.com", wrongPassword, "Pixel"), http.StatusUnauthorized, "invalid_credentials")

	expectStatus(t, admin.do(t, http.MethodPost, accountURL(id, "unblock"), nil), http.StatusNoContent)
	key = signInDevice(t, env, "anna@example.com", pw)
	expectStatus(t, admin.do(t, http.MethodDelete, "/api/admin/accounts/"+strconv.FormatInt(id, 10), nil), http.StatusNoContent)
	expectError(t, withKey(t, c, key, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")
}

// The app's sign-in shares the website's protection against guessing: the
// same counters and lock.
func TestDeviceSignInLocksLikeWebsite(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setMaxAttempts(t, admin, 3)
	pw := newPassword()
	accountWithClient(t, env, admin, "anna@example.com", pw)
	c := env.app()

	for range 3 {
		expectError(t, deviceLogin(t, c, "anna@example.com", wrongPassword, "Pixel"), http.StatusUnauthorized, "invalid_credentials")
	}
	expectLocked(t, deviceLogin(t, c, "anna@example.com", pw, "Pixel"), 15*60)
	expectLocked(t, env.newClient().login(t, "anna@example.com", pw), 15*60)

	// Failures on the website lock the app's sign-in too.
	failLogins(t, env.newClient(), adminEmail, 3)
	expectLocked(t, deviceLogin(t, c, adminEmail, adminPassword, "Pixel"), 15*60)

	env.advance(16 * time.Minute)
	expectStatus(t, deviceLogin(t, c, "anna@example.com", pw, "Pixel"), http.StatusCreated)
}

// The cross-site checks are for cookies: a request with a Bearer key and no
// cookie passes them (JSON is still required); with a cookie they stay.
func TestCrossSiteChecksAndDeviceKeys(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	pw := newPassword()
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", pw)
	key := signInDevice(t, env, "anna@example.com", pw)
	c := env.app()
	patch := map[string]string{"displayName": "Anna"}
	foreign := map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"}

	bearerForeign := map[string]string{"Authorization": "Bearer " + key}
	for k, v := range foreign {
		bearerForeign[k] = v
	}
	expectStatus(t, c.doWith(t, http.MethodPatch, "/api/me", patch, bearerForeign), http.StatusOK)
	jsonless := map[string]string{"Authorization": "Bearer " + key, "Content-Type": "text/plain"}
	expectError(t, c.doWith(t, http.MethodPatch, "/api/me", patch, jsonless), http.StatusUnsupportedMediaType, "json_required")

	// With the session cookie the checks apply, also when a Bearer key comes along.
	expectError(t, anna.doWith(t, http.MethodPatch, "/api/me", patch, foreign), http.StatusForbidden, "cross_site")
	expectError(t, anna.doWith(t, http.MethodPatch, "/api/me", patch, bearerForeign), http.StatusForbidden, "cross_site")
	expectError(t, anna.doWith(t, http.MethodPost, "/api/auth/logout", nil, bearerForeign), http.StatusForbidden, "cross_site")
	expectStatus(t, withKey(t, c, key, http.MethodGet, "/api/me", nil), http.StatusOK)
	// A foreign page can't sign in with an empty Bearer either: no key, no pass.
	expectError(t, c.doWith(t, http.MethodPost, "/api/auth/sessions",
		map[string]string{"email": "anna@example.com", "password": pw, "deviceName": "Pixel"},
		map[string]string{"Authorization": "Bearer ", "Origin": "https://evil.example"}), http.StatusForbidden, "cross_site")
}

// A device session's key is no access token: /mcp refuses it, and an access
// token still works there (and only there).
func TestMCPRefusesDeviceSessionKey(t *testing.T) {
	env, _, anna := movieEnv(t)
	key := signInDevice(t, env, annaEmail, annaPassword)
	tok := newMCPToken(t, anna, "read")
	post := func(token string) *http.Response {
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
	if resp := post(key); resp.StatusCode != http.StatusUnauthorized || errorCode(t, resp) != "unauthenticated" {
		t.Fatalf("device key on /mcp: status %d", resp.StatusCode)
	}
	if resp := post(tok); resp.StatusCode != http.StatusOK {
		t.Fatalf("access token on /mcp: status %d", resp.StatusCode)
	}
	expectError(t, withKey(t, env.app(), tok, http.MethodGet, "/api/library", nil), http.StatusUnauthorized, "unauthenticated")
	expectStatus(t, withKey(t, env.app(), key, http.MethodGet, "/api/library", nil), http.StatusOK)
}
