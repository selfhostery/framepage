package server

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const (
	annaEmail = "anna@example.com"
)

// Generated at run time: no passwords written in the code.
var annaPassword = newPassword()

var anna = map[string]string{"email": annaEmail, "password": annaPassword}

func registrationOpen(t *testing.T, c *client) bool {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/registration", nil)
	expectStatus(t, resp, http.StatusOK)
	var body struct {
		Open bool `json:"open"`
	}
	decode(t, resp, &body)
	return body.Open
}

func setRegistration(t *testing.T, c *client, open bool) {
	t.Helper()
	expectStatus(t, c.do(t, http.MethodPut, "/api/admin/registration", map[string]bool{"open": open}), http.StatusOK)
}

// registerAccount signs up a regular user (registration must be open) and
// returns a client signed in as them.
func (e *testEnv) registerAccount(t *testing.T, email, password string) *client {
	t.Helper()
	c := e.newClient()
	expectStatus(t, c.do(t, http.MethodPost, "/api/register", map[string]string{
		"email": email, "password": password,
	}), http.StatusCreated)
	return c
}

func TestRegistrationClosedByDefault(t *testing.T) {
	env := newTestEnv(t)
	env.setupAdmin(t)
	visitor := env.newClient()
	if registrationOpen(t, visitor) {
		t.Fatal("registration must be closed until the administrator opens it")
	}
	expectError(t, visitor.do(t, http.MethodPost, "/api/register", anna), http.StatusForbidden, "registration_closed")
	// Closed means closed before anything else: even an invalid body gets the same answer.
	expectError(t, visitor.do(t, http.MethodPost, "/api/register", map[string]string{"email": "", "password": ""}),
		http.StatusForbidden, "registration_closed")
	if visitor.cookie(sessionCookie) != nil {
		t.Fatal("a refused sign-up must not sign anyone in")
	}
	if _, err := env.store.AccountByEmail(context.Background(), annaEmail); err == nil {
		t.Fatal("a refused sign-up must not create an account")
	}
}

func TestAdminOpensAndClosesRegistration(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	visitor := env.newClient()

	setRegistration(t, admin, true)
	if !registrationOpen(t, visitor) {
		t.Fatal("registration should be open")
	}

	resp := visitor.do(t, http.MethodPost, "/api/register", map[string]string{"email": "  Anna@Example.COM ", "password": annaPassword})
	expectStatus(t, resp, http.StatusCreated)
	var u accountBody
	decode(t, resp, &u)
	if u.Email != annaEmail || u.DisplayName != "" || u.Role != "user" || u.ID == 0 {
		t.Fatalf("registered user = %+v", u)
	}
	if ck := visitor.cookie(sessionCookie); ck == nil || ck.Value == "" {
		t.Fatal("sign-up must sign the new user in (session cookie)")
	}
	me := visitor.do(t, http.MethodGet, "/api/me", nil)
	expectStatus(t, me, http.StatusOK)
	var meBody accountBody
	decode(t, me, &meBody)
	if meBody != u {
		t.Fatalf("me = %+v, want %+v", meBody, u)
	}

	setRegistration(t, admin, false)
	late := env.newClient()
	if registrationOpen(t, late) {
		t.Fatal("registration should be closed again")
	}
	expectError(t, late.do(t, http.MethodPost, "/api/register",
		map[string]string{"email": "boris@example.com", "password": newPassword()}),
		http.StatusForbidden, "registration_closed")

	// Closing sign-up doesn't lock out people who already have accounts.
	again := env.newClient()
	expectStatus(t, again.login(t, annaEmail, annaPassword), http.StatusOK)
}

func TestOnlyAdminControlsRegistration(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setRegistration(t, admin, true)
	account := env.registerAccount(t, annaEmail, annaPassword)

	closeIt := map[string]bool{"open": false}
	expectError(t, account.do(t, http.MethodPut, "/api/admin/registration", closeIt), http.StatusForbidden, "forbidden")
	expectError(t, env.newClient().do(t, http.MethodPut, "/api/admin/registration", closeIt), http.StatusUnauthorized, "unauthenticated")
	if !registrationOpen(t, admin) {
		t.Fatal("refused requests must not change registration")
	}
	// Anyone may read the status.
	if !registrationOpen(t, env.newClient()) || !registrationOpen(t, account) {
		t.Fatal("the status is public")
	}
}

func TestSetRegistrationValidation(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	e := expectError(t, admin.do(t, http.MethodPut, "/api/admin/registration", map[string]string{}),
		http.StatusUnprocessableEntity, "validation_failed")
	if e.Fields["open"] != "required" {
		t.Fatalf("fields = %v, want open=required", e.Fields)
	}
	expectError(t, admin.do(t, http.MethodPut, "/api/admin/registration", `{"open":"yes"}`), http.StatusBadRequest, "bad_request")
	expectError(t, admin.do(t, http.MethodPut, "/api/admin/registration", `{"open":true,"extra":1}`), http.StatusBadRequest, "bad_request")
	if registrationOpen(t, admin) {
		t.Fatal("invalid requests must not change registration")
	}
}

func TestRegisterEmailTaken(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setRegistration(t, admin, true)
	env.registerAccount(t, annaEmail, annaPassword)

	for _, email := range []string{annaEmail, "ANNA@example.com", " Anna@Example.com ", adminEmail} {
		visitor := env.newClient()
		e := expectError(t, visitor.do(t, http.MethodPost, "/api/register",
			map[string]string{"email": email, "password": goodPassword}),
			http.StatusUnprocessableEntity, "validation_failed")
		if e.Fields["email"] != "taken" {
			t.Fatalf("%q: fields = %v, want email=taken", email, e.Fields)
		}
		if visitor.cookie(sessionCookie) != nil {
			t.Fatal("a refused sign-up must not sign anyone in")
		}
	}
}

func TestRegisterValidation(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setRegistration(t, admin, true)
	c := env.newClient()
	cases := []struct {
		name  string
		body  map[string]string
		field string
		code  string
	}{
		{"empty email", map[string]string{"email": "", "password": goodPassword}, "email", "required"},
		{"not an email", map[string]string{"email": "anna", "password": goodPassword}, "email", "invalid"},
		{"long email", map[string]string{"email": strings.Repeat("a", 250) + "@x.io", "password": goodPassword}, "email", "too_long"},
		{"empty password", map[string]string{"email": annaEmail, "password": ""}, "password", "required"},
		{"short password", map[string]string{"email": annaEmail, "password": "Ab1!short"}, "password", "too_short"},
		{"weak password", map[string]string{"email": annaEmail, "password": "long-enough-1"}, "password", "weak"},
		{"long password", map[string]string{"email": annaEmail, "password": strings.Repeat("Aa1!", 65)}, "password", "too_long"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := expectError(t, c.do(t, http.MethodPost, "/api/register", tc.body), http.StatusUnprocessableEntity, "validation_failed")
			if got := e.Fields[tc.field]; got != tc.code {
				t.Fatalf("fields = %v, want %s=%s", e.Fields, tc.field, tc.code)
			}
		})
	}
	// Nothing was created by the failed attempts.
	if _, err := env.store.AccountByEmail(context.Background(), annaEmail); err == nil {
		t.Fatal("failed sign-ups must not create an account")
	}
}

// Nobody can make themselves an administrator by sending extra fields, and
// a registered user is a regular user everywhere.
func TestRegisteredAccountIsNotAdmin(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setRegistration(t, admin, true)
	expectError(t, env.newClient().do(t, http.MethodPost, "/api/register",
		fmt.Sprintf(`{"email":"mallory@example.com","password":%q,"role":"admin"}`, newPassword())),
		http.StatusBadRequest, "bad_request")

	account := env.registerAccount(t, annaEmail, annaPassword)
	resp := account.do(t, http.MethodGet, "/api/me", nil)
	var u accountBody
	decode(t, resp, &u)
	if u.Role != "user" {
		t.Fatalf("role = %q", u.Role)
	}
	// Setup stays closed for registered users too.
	expectError(t, account.do(t, http.MethodPost, "/api/setup",
		map[string]string{"email": "anna2@example.com", "password": annaPassword}), http.StatusConflict, "already_set_up")
}

func TestRegisteredUserCanSignInAgain(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setRegistration(t, admin, true)
	first := env.registerAccount(t, annaEmail, annaPassword)
	expectStatus(t, first.do(t, http.MethodPost, "/api/auth/logout", nil), http.StatusNoContent)

	again := env.newClient()
	expectError(t, again.login(t, annaEmail, newPassword()), http.StatusUnauthorized, "invalid_credentials")
	resp := again.login(t, "ANNA@example.com", annaPassword)
	expectStatus(t, resp, http.StatusOK)
	var u accountBody
	decode(t, resp, &u)
	if u.Email != annaEmail || u.Role != "user" {
		t.Fatalf("user = %+v", u)
	}
}

func TestRegisterCrossSiteRefused(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setRegistration(t, admin, true)
	c := env.newClient()
	expectError(t, c.doWith(t, http.MethodPost, "/api/register", anna, map[string]string{"Origin": "https://evil.example"}),
		http.StatusForbidden, "cross_site")
	expectError(t, admin.doWith(t, http.MethodPut, "/api/admin/registration", map[string]bool{"open": false},
		map[string]string{"Sec-Fetch-Site": "cross-site"}), http.StatusForbidden, "cross_site")
	if !registrationOpen(t, c) {
		t.Fatal("a refused request must not change registration")
	}
}

// A demoted administrator loses the admin endpoints at once: the role is read
// from the database on every request.
func TestAdminRoleChecksDatabaseEveryRequest(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	if _, err := env.db.ExecContext(context.Background(), `UPDATE accounts SET role = 'user'`); err != nil {
		t.Fatal(err)
	}
	expectError(t, admin.do(t, http.MethodPut, "/api/admin/registration", map[string]bool{"open": true}),
		http.StatusForbidden, "forbidden")
}
