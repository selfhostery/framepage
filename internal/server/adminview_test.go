package server

import (
	"net/http"
	"testing"
)

// An administrator's clients show the administration until the administrator
// turns it off; the choice is kept in the account, so every client follows it.
func TestAdminViewFollowsTheAccount(t *testing.T) {
	env := newTestEnv(t)
	web := env.setupAdmin(t)
	if u := getMe(t, web); !u.Preferences.AdminView {
		t.Fatalf("a new administrator: preferences = %+v, want adminView true", u.Preferences)
	}

	var u accountBody
	resp := patchMe(t, web, map[string]bool{"adminView": false})
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &u)
	if u.Preferences.AdminView || u.Role != "admin" {
		t.Fatalf("after turning it off: %+v, want role admin and adminView false", u)
	}

	// Another client (a later sign-in) gets the same choice, in the sign-in's answer too.
	phone := env.newClient()
	resp = phone.login(t, adminEmail, adminPassword)
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &u)
	if u.Preferences.AdminView {
		t.Fatalf("sign-in answer: %+v, want adminView false", u.Preferences)
	}

	// Only the interface: the administrator's rights stay.
	expectStatus(t, web.do(t, http.MethodGet, "/api/admin/accounts", nil), http.StatusOK)

	// The other preferences don't touch it, and it doesn't touch them.
	expectStatus(t, patchMe(t, phone, map[string]string{"theme": "dark"}), http.StatusOK)
	if u := getMe(t, web); u.Preferences.AdminView || u.Preferences.Theme != "dark" {
		t.Fatalf("after the theme: %+v", u.Preferences)
	}
	expectStatus(t, patchMe(t, phone, map[string]bool{"adminView": true}), http.StatusOK)
	if u := getMe(t, web); !u.Preferences.AdminView || u.Preferences.Theme != "dark" {
		t.Fatalf("after turning it on: %+v", u.Preferences)
	}

	// null is refused and changes nothing.
	e := expectError(t, patchMe(t, web, `{"adminView":null}`), http.StatusUnprocessableEntity, "validation_failed")
	if e.Fields["adminView"] != "invalid" {
		t.Fatalf("null: fields = %v", e.Fields)
	}
	if u := getMe(t, web); !u.Preferences.AdminView {
		t.Fatalf("a refused request changed it: %+v", u.Preferences)
	}
}

// An ordinary user has no administration to show: adminView is always false
// for them, and they can't turn it on (nor send it at all).
func TestAdminViewNotForUsers(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setRegistration(t, admin, true)
	anna := env.registerAccount(t, annaEmail, annaPassword)
	if u := getMe(t, anna); u.Preferences.AdminView {
		t.Fatalf("a user: preferences = %+v, want adminView false", u.Preferences)
	}
	for _, body := range []any{map[string]bool{"adminView": true}, map[string]bool{"adminView": false}, map[string]any{"adminView": true, "theme": "dark"}} {
		e := expectError(t, patchMe(t, anna, body), http.StatusUnprocessableEntity, "validation_failed")
		if len(e.Fields) != 1 || e.Fields["adminView"] != "not_allowed" {
			t.Fatalf("%v: fields = %v, want adminView not_allowed", body, e.Fields)
		}
	}
	if u := getMe(t, anna); u.Preferences.AdminView || u.Preferences.Theme != "system" || u.Role != "user" {
		t.Fatalf("a refused request changed something: %+v", u)
	}
	expectStatus(t, anna.do(t, http.MethodGet, "/api/admin/accounts", nil), http.StatusForbidden)
}
