package server

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"framepage/internal/mdblist/mdblistfake"
)

type mdblistKeyBody struct {
	Configured bool    `json:"configured"`
	Last4      string  `json:"last4"`
	CheckedAt  *string `json:"checkedAt"`
}

func getMDBListKey(t *testing.T, c *client) mdblistKeyBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/admin/mdblist", nil)
	expectStatus(t, resp, http.StatusOK)
	var b mdblistKeyBody
	decode(t, resp, &b)
	return b
}

func putMDBListKey(c *client, t *testing.T, key string) *http.Response {
	t.Helper()
	return c.do(t, http.MethodPut, "/api/admin/mdblist", map[string]string{"key": key})
}

func rawMDBListSetting(t *testing.T, env *testEnv) string {
	t.Helper()
	var v string
	if err := env.db.QueryRow(`SELECT value FROM app_settings WHERE key = 'mdblist_key'`).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestMDBListKeyNotSetOnNewServer(t *testing.T) {
	admin := newTestEnv(t).setupAdmin(t)
	if b := getMDBListKey(t, admin); b.Configured || b.Last4 != "" || b.CheckedAt != nil {
		t.Fatalf("new server: %+v", b)
	}
}

func TestSetMDBListKey(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	resp := putMDBListKey(admin, t, "  "+mdblistfake.ValidKey+"\n")
	expectStatus(t, resp, http.StatusOK)
	var b mdblistKeyBody
	decode(t, resp, &b)
	if !b.Configured || b.Last4 != mdblistfake.ValidKey[len(mdblistfake.ValidKey)-4:] || b.CheckedAt == nil {
		t.Fatalf("PUT: %+v", b)
	}
	if got := getMDBListKey(t, admin); got.Last4 != b.Last4 || *got.CheckedAt != *b.CheckedAt {
		t.Fatalf("GET after PUT: %+v, PUT said %+v", got, b)
	}
	// Encrypted at rest, readable with the key file, and not the TMDB setting.
	raw := rawMDBListSetting(t, env)
	if strings.Contains(raw, mdblistfake.ValidKey) || strings.Contains(raw, mdblistfake.ValidKey[:8]) {
		t.Fatalf("the database holds the key as plain text: %s", raw)
	}
	stored, ok, err := env.store.GetMDBListKey(context.Background())
	if err != nil || !ok {
		t.Fatalf("stored: ok=%v err=%v", ok, err)
	}
	if got, err := env.box.Open(stored.Sealed); err != nil || got != mdblistfake.ValidKey {
		t.Fatalf("opening the stored key: %q, %v", got, err)
	}
	if _, ok, _ := env.store.GetTMDBKey(context.Background()); ok {
		t.Fatal("the MDBList key must not become the TMDB key")
	}
	var m map[string]any
	decode(t, admin.do(t, http.MethodGet, "/api/admin/mdblist", nil), &m)
	if _, has := m["key"]; has {
		t.Fatal("the answer has a key field")
	}
}

func TestSetMDBListKeyErrors(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	for _, tc := range []struct{ name, key, code string }{
		{"empty", "", "required"},
		{"blank", "  \n", "required"},
		{"not a key", "hello world!", "invalid"},
		{"too short", "abc", "invalid"},
		{"rejected by MDBList", mdblistfake.RejectedKey, "rejected"},
	} {
		e := expectError(t, putMDBListKey(admin, t, tc.key), http.StatusUnprocessableEntity, "validation_failed")
		if e.Fields["key"] != tc.code {
			t.Errorf("%s: fields = %v, want key=%s", tc.name, e.Fields, tc.code)
		}
	}
	expectError(t, putMDBListKey(admin, t, mdblistfake.BrokenKey), http.StatusBadGateway, "mdblist_unavailable")
	expectError(t, putMDBListKey(admin, t, mdblistfake.BusyKey), http.StatusTooManyRequests, "mdblist_rate_limited")
	expectError(t, admin.do(t, http.MethodPut, "/api/admin/mdblist", `{"token": "x"}`), http.StatusBadRequest, "bad_request")
	if b := getMDBListKey(t, admin); b.Configured {
		t.Fatal("failed checks must not save anything")
	}
	env.mdblist.Close()
	expectError(t, putMDBListKey(admin, t, mdblistfake.ValidKey), http.StatusBadGateway, "mdblist_unavailable")
}

// Opening the settings never waits for MDBList, and a failed replacement keeps the key that works.
func TestMDBListKeyReplaceAndKeep(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	expectStatus(t, putMDBListKey(admin, t, mdblistfake.ValidKey), http.StatusOK)
	raw := rawMDBListSetting(t, env)
	for _, k := range []string{"", "hello world!", mdblistfake.RejectedKey, mdblistfake.BrokenKey, mdblistfake.BusyKey} {
		if resp := putMDBListKey(admin, t, k); resp.StatusCode < 400 {
			t.Fatalf("%q was accepted", k)
		}
	}
	if rawMDBListSetting(t, env) != raw {
		t.Fatal("the stored key changed after failed replacements")
	}
	env.mdblist.Close()
	if b := getMDBListKey(t, admin); !b.Configured {
		t.Fatal("GET with MDBList down must still answer from the database")
	}
}

func TestDeleteMDBListKey(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	expectStatus(t, putMDBListKey(admin, t, mdblistfake.ValidKey), http.StatusOK)
	expectStatus(t, admin.do(t, http.MethodDelete, "/api/admin/mdblist", nil), http.StatusNoContent)
	if b := getMDBListKey(t, admin); b.Configured {
		t.Fatalf("after delete: %+v", b)
	}
	var rows int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM app_settings WHERE key = 'mdblist_key'`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("rows = %d err = %v, want 0", rows, err)
	}
	expectStatus(t, admin.do(t, http.MethodDelete, "/api/admin/mdblist", nil), http.StatusNoContent)
}

func TestMDBListKeyAdministratorsOnly(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setRegistration(t, admin, true)
	account := env.registerAccount(t, annaEmail, annaPassword)
	guest := env.newClient()
	expectStatus(t, putMDBListKey(admin, t, mdblistfake.ValidKey), http.StatusOK)
	raw := rawMDBListSetting(t, env)
	for _, c := range []struct {
		client *client
		status int
		code   string
	}{
		{account, http.StatusForbidden, "forbidden"},
		{guest, http.StatusUnauthorized, "unauthenticated"},
	} {
		expectError(t, c.client.do(t, http.MethodGet, "/api/admin/mdblist", nil), c.status, c.code)
		expectError(t, putMDBListKey(c.client, t, mdblistfake.ValidKey), c.status, c.code)
		expectError(t, c.client.do(t, http.MethodDelete, "/api/admin/mdblist", nil), c.status, c.code)
	}
	if rawMDBListSetting(t, env) != raw {
		t.Fatal("refused requests changed the key")
	}
}

func TestMDBListKeyDatabaseErrors(t *testing.T) {
	env, fs := newFlakyEnv(t)
	admin := env.setupAdmin(t)
	expectStatus(t, putMDBListKey(admin, t, mdblistfake.ValidKey), http.StatusOK)

	fs.set("GetMDBListKey", true)
	expectInternal(t, admin.do(t, http.MethodGet, "/api/admin/mdblist", nil))
	fs.set("GetMDBListKey", false)

	fs.set("SetMDBListKey", true)
	expectInternal(t, putMDBListKey(admin, t, mdblistfake.ValidKey))
	fs.set("SetMDBListKey", false)

	fs.set("DeleteMDBListKey", true)
	expectInternal(t, admin.do(t, http.MethodDelete, "/api/admin/mdblist", nil))
	fs.set("DeleteMDBListKey", false)
	if b := getMDBListKey(t, admin); !b.Configured {
		t.Fatal("a failed delete must keep the key")
	}
}
