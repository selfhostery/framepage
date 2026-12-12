package server

import (
	"net/http"
	"strings"
	"testing"
)

func patchMe(t *testing.T, c *client, body any) *http.Response {
	t.Helper()
	return c.do(t, http.MethodPatch, "/api/me", body)
}

func getMe(t *testing.T, c *client) accountBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/me", nil)
	expectStatus(t, resp, http.StatusOK)
	var u accountBody
	decode(t, resp, &u)
	return u
}

func TestNewAccountPreferencesDefaults(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setRegistration(t, admin, true)
	account := env.registerAccount(t, annaEmail, annaPassword)
	for name, c := range map[string]*client{"admin": admin, "user": account} {
		u := getMe(t, c)
		if u.Preferences.Locale != nil || u.Preferences.Theme != "system" {
			t.Fatalf("%s: preferences = %+v, want locale null and theme system", name, u.Preferences)
		}
	}
	// Sign-in returns them too.
	var u accountBody
	decode(t, env.newClient().login(t, adminEmail, adminPassword), &u)
	if u.Preferences.Locale != nil || u.Preferences.Theme != "system" {
		t.Fatalf("login: preferences = %+v", u.Preferences)
	}
}

func TestUpdateMeEachField(t *testing.T) {
	env := newTestEnv(t)
	c := env.setupAdmin(t)

	var u accountBody
	resp := patchMe(t, c, map[string]string{"displayName": "Victor"})
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &u)
	if u.DisplayName != "Victor" || u.Email != adminEmail || u.Role != "admin" {
		t.Fatalf("after name: %+v", u)
	}

	resp = patchMe(t, c, map[string]string{"locale": "ru"})
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &u)
	if u.Preferences.Locale != "ru" || u.DisplayName != "Victor" {
		t.Fatalf("after locale: %+v", u)
	}

	resp = patchMe(t, c, map[string]string{"theme": "dark"})
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &u)
	if u.Preferences.Theme != "dark" || u.Preferences.Locale != "ru" || u.DisplayName != "Victor" {
		t.Fatalf("after theme: %+v", u)
	}

	if got := getMe(t, c); got != u {
		t.Fatalf("me = %+v, want %+v", got, u)
	}
}

// Only the fields sent change; everything else, including other accounts, stays.
func TestUpdateMeChangesOnlyGivenFields(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setRegistration(t, admin, true)
	account := env.registerAccount(t, annaEmail, annaPassword)

	expectStatus(t, patchMe(t, account, map[string]string{"displayName": "Anna", "locale": "en", "theme": "light"}), http.StatusOK)
	expectStatus(t, patchMe(t, account, map[string]string{"theme": "dark"}), http.StatusOK)
	got := getMe(t, account)
	if got.DisplayName != "Anna" || got.Preferences.Locale != "en" || got.Preferences.Theme != "dark" {
		t.Fatalf("user = %+v", got)
	}
	if a := getMe(t, admin); a.DisplayName != "" || a.Preferences.Locale != nil || a.Preferences.Theme != "system" {
		t.Fatalf("another account changed: %+v", a)
	}
}

func TestUpdateMeDisplayName(t *testing.T) {
	env := newTestEnv(t)
	c := env.setupAdmin(t)

	var u accountBody
	resp := patchMe(t, c, map[string]string{"displayName": "  Victor  "})
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &u)
	if u.DisplayName != "Victor" {
		t.Fatalf("name = %q, want it trimmed", u.DisplayName)
	}

	// 64 characters is allowed, counted as characters and not bytes.
	long := strings.Repeat("я", 64)
	resp = patchMe(t, c, map[string]string{"displayName": long})
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &u)
	if u.DisplayName != long {
		t.Fatalf("name = %q", u.DisplayName)
	}

	// "" and spaces clear it.
	for _, empty := range []string{"", "   "} {
		expectStatus(t, patchMe(t, c, map[string]string{"displayName": "Victor"}), http.StatusOK)
		resp = patchMe(t, c, map[string]string{"displayName": empty})
		expectStatus(t, resp, http.StatusOK)
		decode(t, resp, &u)
		if u.DisplayName != "" {
			t.Fatalf("name after %q = %q, want cleared", empty, u.DisplayName)
		}
	}
}

func TestUpdateMeValidation(t *testing.T) {
	env := newTestEnv(t)
	c := env.setupAdmin(t)
	expectStatus(t, patchMe(t, c, map[string]string{"displayName": "Victor", "locale": "en", "theme": "light"}), http.StatusOK)

	cases := []struct {
		name  string
		body  any
		field string
		code  string
	}{
		{"name too long", map[string]string{"displayName": strings.Repeat("a", 65)}, "displayName", "too_long"},
		{"name too long after trimming spaces", map[string]string{"displayName": " " + strings.Repeat("я", 65) + " "}, "displayName", "too_long"},
		{"unknown locale", map[string]string{"locale": "de"}, "locale", "invalid"},
		{"empty locale", map[string]string{"locale": ""}, "locale", "invalid"},
		{"unknown theme", map[string]string{"theme": "neon"}, "theme", "invalid"},
		{"empty theme", map[string]string{"theme": ""}, "theme", "invalid"},
		{"no fields", map[string]string{}, "body", "required"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := expectError(t, patchMe(t, c, tc.body), http.StatusUnprocessableEntity, "validation_failed")
			if got := e.Fields[tc.field]; got != tc.code {
				t.Fatalf("fields = %v, want %s=%s", e.Fields, tc.field, tc.code)
			}
		})
	}

	// An explicit null is refused, also next to a valid field: nothing is saved.
	for _, body := range []string{`{"locale":null,"theme":"dark"}`, `{"theme":null}`, `{"displayName":null,"locale":"ru"}`} {
		e := expectError(t, patchMe(t, c, body), http.StatusUnprocessableEntity, "validation_failed")
		if len(e.Fields) != 1 {
			t.Fatalf("%s: fields = %v, want one invalid field", body, e.Fields)
		}
	}
	if u := getMe(t, c); u.DisplayName != "Victor" || u.Preferences.Locale != "en" || u.Preferences.Theme != "light" {
		t.Fatalf("a request with null changed something: %+v", u)
	}

	// One wrong field refuses the whole request: nothing is saved.
	e := expectError(t, patchMe(t, c, map[string]string{"displayName": "Other", "theme": "neon"}), http.StatusUnprocessableEntity, "validation_failed")
	if len(e.Fields) != 1 || e.Fields["theme"] != "invalid" {
		t.Fatalf("fields = %v", e.Fields)
	}
	if u := getMe(t, c); u.DisplayName != "Victor" || u.Preferences.Locale != "en" || u.Preferences.Theme != "light" {
		t.Fatalf("a refused request changed something: %+v", u)
	}
}

func TestUpdateMeBadBodies(t *testing.T) {
	env := newTestEnv(t)
	c := env.setupAdmin(t)
	for name, body := range map[string]string{
		"unknown field": `{"role":"admin"}`,
		"email":         `{"email":"x@example.com"}`,
		"not json":      `nope`,
		"empty body":    ``,
		"wrong type":    `{"theme":1}`,
	} {
		t.Run(name, func(t *testing.T) {
			expectError(t, patchMe(t, c, body), http.StatusBadRequest, "bad_request")
		})
	}
	if u := getMe(t, c); u.Role != "admin" || u.Email != adminEmail {
		t.Fatalf("user = %+v", u)
	}
}

func TestUpdateMeNeedsSignIn(t *testing.T) {
	env := newTestEnv(t)
	env.setupAdmin(t)
	expectError(t, patchMe(t, env.newClient(), map[string]string{"theme": "dark"}), http.StatusUnauthorized, "unauthenticated")
}

func TestUpdateMeCrossSiteRefused(t *testing.T) {
	env := newTestEnv(t)
	c := env.setupAdmin(t)
	expectError(t, c.doWith(t, http.MethodPatch, "/api/me", map[string]string{"theme": "dark"},
		map[string]string{"Origin": "https://evil.example"}), http.StatusForbidden, "cross_site")
	expectError(t, c.doWith(t, http.MethodPatch, "/api/me", map[string]string{"theme": "dark"},
		map[string]string{"Content-Type": ""}), http.StatusUnsupportedMediaType, "json_required")
	if u := getMe(t, c); u.Preferences.Theme != "system" {
		t.Fatalf("a refused request changed the theme: %+v", u)
	}
}

// The choice belongs to the account: another device (another session) sees it,
// including one that signs in afterwards.
func TestPreferencesFollowTheAccount(t *testing.T) {
	env := newTestEnv(t)
	phone := env.setupAdmin(t)
	laptop := env.newClient()
	expectStatus(t, laptop.login(t, adminEmail, adminPassword), http.StatusOK)

	expectStatus(t, patchMe(t, phone, map[string]string{"displayName": "Victor", "locale": "ru", "theme": "dark"}), http.StatusOK)

	later := env.newClient()
	expectStatus(t, later.login(t, adminEmail, adminPassword), http.StatusOK)
	for name, c := range map[string]*client{"already signed in": laptop, "later sign-in": later} {
		u := getMe(t, c)
		if u.DisplayName != "Victor" || u.Preferences.Locale != "ru" || u.Preferences.Theme != "dark" {
			t.Fatalf("%s: %+v", name, u)
		}
	}
	var u accountBody
	decode(t, env.newClient().login(t, adminEmail, adminPassword), &u)
	if u.Preferences.Locale != "ru" || u.Preferences.Theme != "dark" {
		t.Fatalf("login answer: %+v", u.Preferences)
	}
}
