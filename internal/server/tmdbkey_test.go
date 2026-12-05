package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"framepage/internal/tmdb/tmdbfake"
	"framepage/internal/version"
)

type tmdbKeyBody struct {
	Configured bool    `json:"configured"`
	Format     string  `json:"format"`
	Last4      string  `json:"last4"`
	CheckedAt  *string `json:"checkedAt"`
}

func getTMDBKey(t *testing.T, c *client) tmdbKeyBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/admin/tmdb", nil)
	expectStatus(t, resp, http.StatusOK)
	var b tmdbKeyBody
	decode(t, resp, &b)
	return b
}

func putTMDBKey(c *client, t *testing.T, key string) *http.Response {
	t.Helper()
	return c.do(t, http.MethodPut, "/api/admin/tmdb", map[string]string{"key": key})
}

// rawTMDBSetting reads what is really in the database, past the store.
func rawTMDBSetting(t *testing.T, env *testEnv) string {
	t.Helper()
	var v string
	if err := env.db.QueryRow(`SELECT value FROM app_settings WHERE key = 'tmdb_key'`).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestTMDBKeyNotSetOnNewServer(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	if b := getTMDBKey(t, admin); b.Configured || b.Format != "" || b.Last4 != "" || b.CheckedAt != nil {
		t.Fatalf("new server: %+v", b)
	}
}

func TestSetTMDBKeyBothFormats(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	cases := []struct{ key, format string }{
		{tmdbfake.ValidToken, "token"},
		{"  " + tmdbfake.ValidAPIKey + "\n", "api_key"}, // pasted with spaces and a newline
	}
	for _, tc := range cases {
		resp := putTMDBKey(admin, t, tc.key)
		expectStatus(t, resp, http.StatusOK)
		var b tmdbKeyBody
		decode(t, resp, &b)
		k := strings.TrimSpace(tc.key)
		if !b.Configured || b.Format != tc.format || b.Last4 != k[len(k)-4:] || b.CheckedAt == nil {
			t.Fatalf("%s: %+v", tc.format, b)
		}
		if got := getTMDBKey(t, admin); got.Format != tc.format || got.Last4 != b.Last4 || *got.CheckedAt != *b.CheckedAt {
			t.Fatalf("GET after PUT: %+v, PUT said %+v", got, b)
		}
	}
}

// The key is encrypted in the database and never in an answer; the server can
// still read it back with its key file.
func TestTMDBKeyStoredEncryptedAndNeverReturned(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	put := putTMDBKey(admin, t, tmdbfake.ValidAPIKey)
	expectStatus(t, put, http.StatusOK)

	raw := rawTMDBSetting(t, env)
	if strings.Contains(raw, tmdbfake.ValidAPIKey) || strings.Contains(raw, tmdbfake.ValidAPIKey[:8]) {
		t.Fatalf("the database holds the key as plain text: %s", raw)
	}
	stored, ok, err := env.store.GetTMDBKey(context.Background())
	if err != nil || !ok {
		t.Fatalf("stored: ok=%v err=%v", ok, err)
	}
	if got, err := env.box.Open(stored.Sealed); err != nil || got != tmdbfake.ValidAPIKey {
		t.Fatalf("opening the stored key: %q, %v", got, err)
	}

	// Neither the answer to PUT nor the one to GET carries the key (or a good part of it).
	for name, resp := range map[string]*http.Response{"PUT": put, "GET": admin.do(t, http.MethodGet, "/api/admin/tmdb", nil)} {
		var m map[string]any
		decode(t, resp, &m)
		for field, v := range m {
			if s, isString := v.(string); isString && strings.Contains(s, tmdbfake.ValidAPIKey[:8]) {
				t.Fatalf("%s: field %q leaks the key", name, field)
			}
		}
		if _, has := m["key"]; has {
			t.Fatalf("%s: answer has a key field", name)
		}
	}
}

func TestSetTMDBKeyErrors(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	for _, tc := range []struct{ name, key, code string }{
		{"empty", "", "required"},
		{"blank", "  \n", "required"},
		{"not a key", "hello world", "invalid"},
		{"rejected by TMDB", tmdbfake.RejectedAPIKey, "rejected"},
	} {
		e := expectError(t, putTMDBKey(admin, t, tc.key), http.StatusUnprocessableEntity, "validation_failed")
		if e.Fields["key"] != tc.code {
			t.Errorf("%s: fields = %v, want key=%s", tc.name, e.Fields, tc.code)
		}
	}
	expectError(t, putTMDBKey(admin, t, tmdbfake.BrokenAPIKey), http.StatusBadGateway, "tmdb_unavailable")
	expectError(t, putTMDBKey(admin, t, tmdbfake.BusyAPIKey), http.StatusTooManyRequests, "tmdb_rate_limited")

	// A missing key and a body that isn't ours are plain bad requests or "required".
	e := expectError(t, admin.do(t, http.MethodPut, "/api/admin/tmdb", `{}`), http.StatusUnprocessableEntity, "validation_failed")
	if e.Fields["key"] != "required" {
		t.Errorf("{}: fields = %v", e.Fields)
	}
	expectError(t, admin.do(t, http.MethodPut, "/api/admin/tmdb", `{"token": "x"}`), http.StatusBadRequest, "bad_request")

	if b := getTMDBKey(t, admin); b.Configured {
		t.Fatal("failed checks must not save anything")
	}
}

func TestSetTMDBKeyWhenTMDBIsUnreachable(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	env.tmdb.Close()
	expectError(t, putTMDBKey(admin, t, tmdbfake.ValidToken), http.StatusBadGateway, "tmdb_unavailable")
	if b := getTMDBKey(t, admin); b.Configured {
		t.Fatal("an unreachable TMDB must not save anything")
	}
}

// Opening the settings never waits for TMDB: GET answers from the database alone.
func TestGetTMDBKeyDoesNotCallTMDB(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	expectStatus(t, putTMDBKey(admin, t, tmdbfake.ValidToken), http.StatusOK)
	env.tmdb.Close()
	if b := getTMDBKey(t, admin); !b.Configured || b.Format != "token" {
		t.Fatalf("GET with TMDB down: %+v", b)
	}
}

// Whatever goes wrong with a replacement, the key that works stays.
func TestFailedReplacementKeepsWorkingKey(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	first := putTMDBKey(admin, t, tmdbfake.ValidToken)
	expectStatus(t, first, http.StatusOK)
	var before tmdbKeyBody
	decode(t, first, &before)
	rawBefore := rawTMDBSetting(t, env)

	for _, k := range []string{"", "hello world", tmdbfake.RejectedAPIKey, tmdbfake.BrokenAPIKey, tmdbfake.BusyAPIKey} {
		if resp := putTMDBKey(admin, t, k); resp.StatusCode < 400 {
			t.Fatalf("%q was accepted", k)
		}
		if b := getTMDBKey(t, admin); b.Format != before.Format || b.Last4 != before.Last4 || *b.CheckedAt != *before.CheckedAt {
			t.Fatalf("after failed %q: %+v, was %+v", k, b, before)
		}
	}
	if rawTMDBSetting(t, env) != rawBefore {
		t.Fatal("the stored key changed after failed replacements")
	}
}

func TestReplaceTMDBKeySwitchesFormat(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	expectStatus(t, putTMDBKey(admin, t, tmdbfake.ValidToken), http.StatusOK)
	expectStatus(t, putTMDBKey(admin, t, tmdbfake.ValidAPIKey), http.StatusOK)
	if b := getTMDBKey(t, admin); b.Format != "api_key" || b.Last4 != tmdbfake.ValidAPIKey[28:] {
		t.Fatalf("after replacing: %+v", b)
	}
	stored, _, _ := env.store.GetTMDBKey(context.Background())
	if got, _ := env.box.Open(stored.Sealed); got != tmdbfake.ValidAPIKey {
		t.Fatal("the stored key is not the new one")
	}
	var rows int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM app_settings WHERE key = 'tmdb_key'`).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("rows = %d err = %v, want 1", rows, err)
	}
}

func TestDeleteTMDBKey(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	expectStatus(t, putTMDBKey(admin, t, tmdbfake.ValidToken), http.StatusOK)
	expectStatus(t, admin.do(t, http.MethodDelete, "/api/admin/tmdb", nil), http.StatusNoContent)
	if b := getTMDBKey(t, admin); b.Configured {
		t.Fatalf("after delete: %+v", b)
	}
	var rows int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM app_settings WHERE key = 'tmdb_key'`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("rows = %d err = %v, want 0: the key must be gone from the database", rows, err)
	}
	// Deleting again is fine, and a new key can be set afterwards.
	expectStatus(t, admin.do(t, http.MethodDelete, "/api/admin/tmdb", nil), http.StatusNoContent)
	expectStatus(t, putTMDBKey(admin, t, tmdbfake.ValidAPIKey), http.StatusOK)
}

func TestTMDBKeyAdministratorsOnly(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setRegistration(t, admin, true)
	user := env.registerUser(t, annaEmail, annaPassword)
	guest := env.newClient()
	expectStatus(t, putTMDBKey(admin, t, tmdbfake.ValidToken), http.StatusOK)
	raw := rawTMDBSetting(t, env)

	for _, c := range []struct {
		who    string
		client *client
		status int
		code   string
	}{
		{"user", user, http.StatusForbidden, "forbidden"},
		{"guest", guest, http.StatusUnauthorized, "unauthenticated"},
	} {
		expectError(t, c.client.do(t, http.MethodGet, "/api/admin/tmdb", nil), c.status, c.code)
		expectError(t, putTMDBKey(c.client, t, tmdbfake.ValidAPIKey), c.status, c.code)
		expectError(t, c.client.do(t, http.MethodDelete, "/api/admin/tmdb", nil), c.status, c.code)
	}
	if rawTMDBSetting(t, env) != raw {
		t.Fatal("refused requests changed the key")
	}
}

func TestTMDBKeyDatabaseErrors(t *testing.T) {
	env, fs := newFlakyEnv(t)
	admin := env.setupAdmin(t)
	expectStatus(t, putTMDBKey(admin, t, tmdbfake.ValidToken), http.StatusOK)

	fs.set("GetTMDBKey", true)
	expectInternal(t, admin.do(t, http.MethodGet, "/api/admin/tmdb", nil))
	fs.set("GetTMDBKey", false)

	// A failed save answers 500 and the earlier key stays.
	fs.set("SetTMDBKey", true)
	expectInternal(t, putTMDBKey(admin, t, tmdbfake.ValidAPIKey))
	fs.set("SetTMDBKey", false)
	if b := getTMDBKey(t, admin); b.Format != "token" {
		t.Fatalf("a failed save must change nothing: %+v", b)
	}

	fs.set("DeleteTMDBKey", true)
	expectInternal(t, admin.do(t, http.MethodDelete, "/api/admin/tmdb", nil))
	fs.set("DeleteTMDBKey", false)
	if b := getTMDBKey(t, admin); !b.Configured {
		t.Fatal("a failed delete must keep the key")
	}
}

// A value in the database that can't be read is a server error, not "no key".
func TestTMDBKeyUnreadableStoredValue(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	if _, err := env.db.Exec(`INSERT INTO app_settings (key, value) VALUES ('tmdb_key', 'damaged')`); err != nil {
		t.Fatal(err)
	}
	expectInternal(t, admin.do(t, http.MethodGet, "/api/admin/tmdb", nil))
	// Setting a new key repairs it.
	expectStatus(t, putTMDBKey(admin, t, tmdbfake.ValidToken), http.StatusOK)
	if b := getTMDBKey(t, admin); !b.Configured {
		t.Fatal("a new key must replace the damaged value")
	}
}

type setupStatusBody struct {
	NeedsSetup bool    `json:"needsSetup"`
	TMDB       bool    `json:"tmdb"`
	Version    *string `json:"version"`
}

func setupStatus(t *testing.T, c *client) (setupStatusBody, string) {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/setup", nil)
	expectStatus(t, resp, http.StatusOK)
	raw := readBody(t, resp)
	var b setupStatusBody
	if err := json.Unmarshal([]byte(raw), &b); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	return b, raw
}

// The footer's TMDB attribution follows the key: everyone (also a visitor on
// the sign-in page) learns whether one is set and nothing about the key; the
// version only a signed-in user.
func TestSetupStatusTellsWhetherTMDBKeyIsSet(t *testing.T) {
	env := newTestEnv(t)
	visitor := env.newClient()
	if b, _ := setupStatus(t, visitor); !b.NeedsSetup || b.TMDB || b.Version != nil {
		t.Fatalf("fresh server: %+v", b)
	}

	admin := env.setupAdmin(t)
	expectStatus(t, admin.do(t, http.MethodPut, "/api/admin/registration", map[string]bool{"open": true}), http.StatusOK)
	user := env.registerUser(t, "reader@example.com", goodPassword)
	clients := map[string]*client{"admin": admin, "user": user, "visitor": visitor}
	for name, c := range clients {
		if b, _ := setupStatus(t, c); b.NeedsSetup || b.TMDB {
			t.Fatalf("%s, no key: %+v", name, b)
		}
	}

	expectStatus(t, putTMDBKey(admin, t, tmdbfake.ValidAPIKey), http.StatusOK)
	k := tmdbfake.ValidAPIKey
	for name, c := range clients {
		b, raw := setupStatus(t, c)
		if !b.TMDB {
			t.Fatalf("%s, key set: %+v", name, b)
		}
		signedIn := name != "visitor"
		if signedIn != (b.Version != nil) || (signedIn && *b.Version != version.Version) {
			t.Fatalf("%s: version = %v", name, b.Version)
		}
		if strings.Contains(raw, k[:8]) || strings.Contains(raw, k[len(k)-4:]) || strings.Contains(raw, "api_key") {
			t.Fatalf("%s: the answer tells about the key: %s", name, raw)
		}
	}

	expectStatus(t, admin.do(t, http.MethodDelete, "/api/admin/tmdb", nil), http.StatusNoContent)
	if b, _ := setupStatus(t, user); b.TMDB {
		t.Fatalf("after deleting the key: %+v", b)
	}
}
