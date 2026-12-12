package server

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func changePassword(t *testing.T, c *client, current, next string) *http.Response {
	t.Helper()
	return c.do(t, http.MethodPost, "/api/me/password", map[string]string{"currentPassword": current, "newPassword": next})
}

// The password changes; this browser stays signed in, the account's other
// sessions end, access tokens keep working and other accounts are untouched.
func TestChangePassword(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	old := newPassword()
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", old)
	tok := createToken(t, anna, good("assistant"), http.StatusCreated)
	other := env.newClient()
	expectStatus(t, other.login(t, "anna@example.com", old), http.StatusOK)
	before := anna.cookie(sessionCookie).Value

	fresh := newPassword()
	expectStatus(t, changePassword(t, anna, old, fresh), http.StatusNoContent)

	// This session is the same one and still works.
	if got := anna.cookie(sessionCookie); got == nil || got.Value != before {
		t.Fatal("the session cookie must stay as it was")
	}
	if me := getMe(t, anna); me.Email != "anna@example.com" {
		t.Fatalf("me = %+v", me)
	}
	// The other session of the account has ended.
	expectError(t, other.do(t, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")
	// Access tokens are kept.
	if _, _, err := verifier(env).accountByAccessToken(context.Background(), tok.Token); err != nil {
		t.Fatalf("the access token must keep working: %v", err)
	}
	// Another account's session is untouched.
	getMe(t, admin)

	// The old password is gone, the new one signs in.
	expectError(t, env.newClient().login(t, "anna@example.com", old), http.StatusUnauthorized, "invalid_credentials")
	expectStatus(t, env.newClient().login(t, "anna@example.com", fresh), http.StatusOK)
}

// A reset link the administrator made before the change stops working: it
// would otherwise set a password over the one the user just chose.
func TestChangePasswordEndsResetLink(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	old := newPassword()
	anna, id := accountWithClient(t, env, admin, "anna@example.com", old)
	token := createReset(t, admin, id)

	expectStatus(t, changePassword(t, anna, old, newPassword()), http.StatusNoContent)

	visitor := env.newClient()
	expectError(t, visitor.do(t, http.MethodPost, "/api/password-reset/check", map[string]string{"token": token}),
		http.StatusNotFound, "reset_link_invalid")
	expectError(t, visitor.do(t, http.MethodPost, "/api/password-reset", map[string]string{"token": token, "password": newPassword()}),
		http.StatusNotFound, "reset_link_invalid")
	// This browser is still signed in.
	getMe(t, anna)
}

// A refused change (wrong current password) leaves the reset link working.
func TestChangePasswordRefusedKeepsResetLink(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, id := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	token := createReset(t, admin, id)

	expectValidation(t, changePassword(t, anna, wrongPassword, newPassword()))
	expectStatus(t, env.newClient().do(t, http.MethodPost, "/api/password-reset/check", map[string]string{"token": token}), http.StatusOK)
}

func TestChangePasswordWrongCurrent(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	old := newPassword()
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", old)
	other := env.newClient()
	expectStatus(t, other.login(t, "anna@example.com", old), http.StatusOK)

	fields := expectValidation(t, changePassword(t, anna, wrongPassword, newPassword()))
	if fields["currentPassword"] != "invalid" || len(fields) != 1 {
		t.Fatalf("fields = %v", fields)
	}
	// Nothing changed: the old password still works and no session ended.
	getMe(t, anna)
	getMe(t, other)
	expectStatus(t, env.newClient().login(t, "anna@example.com", old), http.StatusOK)
}

func TestChangePasswordValidation(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	old := newPassword()
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", old)

	for _, tc := range []struct {
		name          string
		current, next string
		want          map[string]string
	}{
		{"weak", old, "alllowercase", map[string]string{"newPassword": "weak"}},
		{"short", old, "Aa1!", map[string]string{"newPassword": "too_short"}},
		{"empty new", old, "", map[string]string{"newPassword": "required"}},
		{"empty current", "", newPassword(), map[string]string{"currentPassword": "required"}},
	} {
		fields := expectValidation(t, changePassword(t, anna, tc.current, tc.next))
		if len(fields) != len(tc.want) {
			t.Fatalf("%s: fields = %v, want %v", tc.name, fields, tc.want)
		}
		for k, v := range tc.want {
			if fields[k] != v {
				t.Fatalf("%s: fields = %v, want %v", tc.name, fields, tc.want)
			}
		}
	}
	expectError(t, anna.do(t, http.MethodPost, "/api/me/password", map[string]any{"currentPassword": old, "newPassword": newPassword(), "extra": 1}),
		http.StatusBadRequest, "bad_request")
	// The password is still the old one.
	expectStatus(t, env.newClient().login(t, "anna@example.com", old), http.StatusOK)
}

// The CSRF guard covers it: a cross-site request or one without JSON changes nothing.
func TestChangePasswordGuarded(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	old := newPassword()
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", old)
	other := env.newClient()
	expectStatus(t, other.login(t, "anna@example.com", old), http.StatusOK)
	body := map[string]string{"currentPassword": old, "newPassword": newPassword()}

	expectError(t, anna.doWith(t, http.MethodPost, "/api/me/password", body, map[string]string{"Origin": "https://evil.example.com"}),
		http.StatusForbidden, "cross_site")
	expectError(t, anna.doWith(t, http.MethodPost, "/api/me/password", body, map[string]string{"Content-Type": ""}),
		http.StatusUnsupportedMediaType, "json_required")

	// Nothing changed: no session ended and the old password still signs in.
	getMe(t, anna)
	getMe(t, other)
	expectStatus(t, env.newClient().login(t, "anna@example.com", old), http.StatusOK)
}

func TestChangePasswordNeedsSignIn(t *testing.T) {
	env := newTestEnv(t)
	env.setupAdmin(t)
	expectError(t, changePassword(t, env.newClient(), adminPassword, newPassword()), http.StatusUnauthorized, "unauthenticated")
}

// Guessing the current password is limited like signing in: after the limit
// the account's e-mail is locked, even for the right password.
func TestChangePasswordGuessingIsLimited(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	old := newPassword()
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", old)

	for i := 0; i < 5; i++ {
		expectValidation(t, changePassword(t, anna, wrongPassword, newPassword()))
	}
	expectLocked(t, changePassword(t, anna, old, newPassword()), 15*60)
	// The same lock as sign-in: it counts by the account's e-mail.
	expectLocked(t, env.newClient().login(t, "anna@example.com", old), 15*60)

	env.advance(16 * time.Minute)
	expectStatus(t, changePassword(t, anna, old, newPassword()), http.StatusNoContent)
}
