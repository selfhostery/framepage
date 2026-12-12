package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"framepage/internal/store"
)

type tokenBody struct {
	Token      string   `json:"token"`
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	Scopes     []string `json:"scopes"`
	CreatedAt  string   `json:"createdAt"`
	ExpiresAt  *string  `json:"expiresAt"`
	LastUsedAt *string  `json:"lastUsedAt"`
	Expired    bool     `json:"expired"`
}

func createToken(t *testing.T, c *client, body any, status int) tokenBody {
	t.Helper()
	resp := c.do(t, http.MethodPost, "/api/me/tokens", body)
	expectStatus(t, resp, status)
	var b tokenBody
	if status == http.StatusCreated {
		decode(t, resp, &b)
	}
	return b
}

func listTokens(t *testing.T, c *client) []tokenBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/me/tokens", nil)
	expectStatus(t, resp, http.StatusOK)
	var b struct {
		Tokens []tokenBody `json:"tokens"`
	}
	decode(t, resp, &b)
	return b.Tokens
}

// verifier is the server's token check, as the MCP endpoint will call it.
func verifier(env *testEnv) *server {
	return &server{Deps: Deps{Store: env.store, Now: env.now}}
}

func good(name string) map[string]any {
	return map[string]any{"name": name, "scopes": []string{"read"}, "expiresInDays": 30}
}

func TestCreateTokenWorksAndIsListedWithoutSecret(t *testing.T) {
	env := newTestEnv(t)
	c := env.setupAdmin(t)
	v := verifier(env)

	tok := createToken(t, c, map[string]any{"name": "  Claude Code  ", "scopes": []string{"write", "read"}}, http.StatusCreated)
	if !strings.HasPrefix(tok.Token, "fpat_") || len(tok.Token) != 48 || tok.Name != "Claude Code" || tok.ID == 0 ||
		len(tok.Scopes) != 2 || tok.ExpiresAt == nil || tok.LastUsedAt != nil || tok.Expired {
		t.Fatalf("created: %+v", tok)
	}
	exp, err := time.Parse(time.RFC3339Nano, *tok.ExpiresAt)
	created, _ := time.Parse(time.RFC3339Nano, tok.CreatedAt)
	if err != nil || exp.Sub(created) < 89*24*time.Hour || exp.Sub(created) > 91*24*time.Hour {
		t.Fatalf("default expiry is 90 days: %s -> %s", tok.CreatedAt, *tok.ExpiresAt)
	}

	u, rec, err := v.accountByAccessToken(context.Background(), tok.Token)
	if err != nil || u.Email != adminEmail || rec.ID != tok.ID || len(rec.Scopes) != 2 {
		t.Fatalf("verify: %+v %+v %v", u, rec, err)
	}

	list := listTokens(t, c)
	if len(list) != 1 || list[0].ID != tok.ID || list[0].Token != "" {
		t.Fatalf("list: %+v", list)
	}
}

func TestLibraryShowsNoTokenOrHash(t *testing.T) {
	env := newTestEnv(t)
	c := env.setupAdmin(t)
	createToken(t, c, good("a"), http.StatusCreated)
	resp := c.do(t, http.MethodGet, "/api/me/tokens", nil)
	buf := new(strings.Builder)
	var raw struct {
		Tokens []map[string]any `json:"tokens"`
	}
	decode(t, resp, &raw)
	for k := range raw.Tokens[0] {
		buf.WriteString(k + " ")
	}
	if got := buf.String(); strings.Contains(got, "token") || strings.Contains(got, "hash") {
		t.Fatalf("list fields: %s", got)
	}
}

func TestExpiryChoices(t *testing.T) {
	env := newTestEnv(t)
	c := env.setupAdmin(t)
	never := createToken(t, c, map[string]any{"name": "n", "scopes": []string{"read"}, "expiresInDays": nil}, http.StatusCreated)
	if never.ExpiresAt != nil {
		t.Fatalf("null means never: %+v", never)
	}
	for _, d := range []int{30, 90, 365} {
		b := createToken(t, c, map[string]any{"name": "n", "scopes": []string{"read"}, "expiresInDays": d}, http.StatusCreated)
		exp, _ := time.Parse(time.RFC3339Nano, *b.ExpiresAt)
		created, _ := time.Parse(time.RFC3339Nano, b.CreatedAt)
		if days := int(exp.Sub(created).Hours() / 24); days < d-1 || days > d+1 {
			t.Fatalf("%d days: got %d", d, days)
		}
	}
}

func TestCreateTokenValidation(t *testing.T) {
	env := newTestEnv(t)
	c := env.setupAdmin(t)
	cases := []struct {
		name  string
		body  string
		field string
		code  string
	}{
		{"no name", `{"name":"","scopes":["read"]}`, "name", "required"},
		{"blank name", `{"name":"   ","scopes":["read"]}`, "name", "required"},
		{"long name", `{"name":"` + strings.Repeat("a", 101) + `","scopes":["read"]}`, "name", "too_long"},
		{"no scopes", `{"name":"a","scopes":[]}`, "scopes", "invalid"},
		{"missing scopes", `{"name":"a"}`, "scopes", "invalid"},
		{"write only", `{"name":"a","scopes":["write"]}`, "scopes", "invalid"},
		{"unknown scope", `{"name":"a","scopes":["read","admin"]}`, "scopes", "invalid"},
		{"duplicate scope", `{"name":"a","scopes":["read","read"]}`, "scopes", "invalid"},
		{"bad days", `{"name":"a","scopes":["read"],"expiresInDays":7}`, "expiresInDays", "invalid"},
		{"text days", `{"name":"a","scopes":["read"],"expiresInDays":"30"}`, "expiresInDays", "invalid"},
	}
	for _, tc := range cases {
		b := expectError(t, c.do(t, http.MethodPost, "/api/me/tokens", tc.body), http.StatusUnprocessableEntity, "validation_failed")
		if b.Fields[tc.field] != tc.code {
			t.Errorf("%s: fields = %v, want %s=%s", tc.name, b.Fields, tc.field, tc.code)
		}
	}
	if n := len(listTokens(t, c)); n != 0 {
		t.Fatalf("refused requests created %d tokens", n)
	}
	// A name of exactly 100 characters is fine.
	createToken(t, c, map[string]any{"name": strings.Repeat("я", 100), "scopes": []string{"read"}}, http.StatusCreated)
}

func TestTokenLimit(t *testing.T) {
	env := newTestEnv(t)
	c := env.setupAdmin(t)
	for range store.MaxAccessTokens {
		createToken(t, c, good("t"), http.StatusCreated)
	}
	expectError(t, c.do(t, http.MethodPost, "/api/me/tokens", good("t")), http.StatusConflict, "too_many_tokens")
	list := listTokens(t, c)
	expectStatus(t, c.do(t, http.MethodDelete, "/api/me/tokens/"+itoa(list[0].ID), nil), http.StatusNoContent)
	createToken(t, c, good("t"), http.StatusCreated)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestDeleteTokenRevokesIt(t *testing.T) {
	env := newTestEnv(t)
	c := env.setupAdmin(t)
	v := verifier(env)
	tok := createToken(t, c, good("t"), http.StatusCreated)
	expectStatus(t, c.do(t, http.MethodDelete, "/api/me/tokens/"+itoa(tok.ID), nil), http.StatusNoContent)
	if _, _, err := v.accountByAccessToken(context.Background(), tok.Token); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("revoked token: %v", err)
	}
	if n := len(listTokens(t, c)); n != 0 {
		t.Fatalf("still listed: %d", n)
	}
	expectError(t, c.do(t, http.MethodDelete, "/api/me/tokens/"+itoa(tok.ID), nil), http.StatusNotFound, "token_not_found")
	for _, id := range []string{"0", "-1", "abc", "99999"} {
		expectError(t, c.do(t, http.MethodDelete, "/api/me/tokens/"+id, nil), http.StatusNotFound, "token_not_found")
	}
}

func TestTokensArePrivate(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setRegistration(t, admin, true)
	anna := env.registerAccount(t, annaEmail, annaPassword)
	v := verifier(env)

	mine := createToken(t, admin, good("admin's"), http.StatusCreated)
	if n := len(listTokens(t, anna)); n != 0 {
		t.Fatalf("anna sees %d tokens", n)
	}
	expectError(t, anna.do(t, http.MethodDelete, "/api/me/tokens/"+itoa(mine.ID), nil), http.StatusNotFound, "token_not_found")
	if _, _, err := v.accountByAccessToken(context.Background(), mine.Token); err != nil {
		t.Fatalf("owner's token must still work: %v", err)
	}
	if n := len(listTokens(t, admin)); n != 1 {
		t.Fatalf("admin lost a token: %d", n)
	}
}

func TestTokensNeedASession(t *testing.T) {
	env := newTestEnv(t)
	c := env.setupAdmin(t)
	tok := createToken(t, c, good("t"), http.StatusCreated)
	anon := env.newClient()
	expectError(t, anon.do(t, http.MethodGet, "/api/me/tokens", nil), http.StatusUnauthorized, "unauthenticated")
	expectError(t, anon.do(t, http.MethodPost, "/api/me/tokens", good("t")), http.StatusUnauthorized, "unauthenticated")
	expectError(t, anon.do(t, http.MethodDelete, "/api/me/tokens/"+itoa(tok.ID), nil), http.StatusUnauthorized, "unauthenticated")
	// A token is not a session: it can't manage tokens.
	bearer := anon.doWith(t, http.MethodGet, "/api/me/tokens", nil, map[string]string{"Authorization": "Bearer " + tok.Token})
	expectError(t, bearer, http.StatusUnauthorized, "unauthenticated")
}

func TestExpiredTokenStopsWorking(t *testing.T) {
	env := newTestEnv(t)
	c := env.setupAdmin(t)
	v := verifier(env)
	short := createToken(t, c, good("short"), http.StatusCreated)
	forever := createToken(t, c, map[string]any{"name": "forever", "scopes": []string{"read"}, "expiresInDays": nil}, http.StatusCreated)

	env.advance(31 * 24 * time.Hour)
	expectStatus(t, c.login(t, adminEmail, adminPassword), http.StatusOK) // the session ran out too
	if _, _, err := v.accountByAccessToken(context.Background(), short.Token); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expired token: %v", err)
	}
	if _, _, err := v.accountByAccessToken(context.Background(), forever.Token); err != nil {
		t.Fatalf("token without expiry: %v", err)
	}
	byID := map[int64]tokenBody{}
	for _, b := range listTokens(t, c) {
		byID[b.ID] = b
	}
	if !byID[short.ID].Expired || byID[forever.ID].Expired {
		t.Fatalf("expired flags: %+v", byID)
	}
	// An expired token can still be deleted.
	expectStatus(t, c.do(t, http.MethodDelete, "/api/me/tokens/"+itoa(short.ID), nil), http.StatusNoContent)
}

func TestVerifierRejectsStrangers(t *testing.T) {
	env := newTestEnv(t)
	env.setupAdmin(t)
	v := verifier(env)
	for _, tok := range []string{"", "fpat_", "fpat_unknown", "not-a-token", "Bearer x"} {
		if _, _, err := v.accountByAccessToken(context.Background(), tok); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("%q: %v", tok, err)
		}
	}
}

func TestLastUsedIsRecordedOncePerHour(t *testing.T) {
	env := newTestEnv(t)
	c := env.setupAdmin(t)
	v := verifier(env)
	tok := createToken(t, c, good("t"), http.StatusCreated)
	use := func() {
		t.Helper()
		if _, _, err := v.accountByAccessToken(context.Background(), tok.Token); err != nil {
			t.Fatal(err)
		}
	}
	lastUsed := func() string {
		t.Helper()
		l := listTokens(t, c)[0].LastUsedAt
		if l == nil {
			return ""
		}
		return *l
	}
	if lastUsed() != "" {
		t.Fatal("never used yet")
	}
	use()
	first := lastUsed()
	if first == "" {
		t.Fatal("use must set lastUsedAt")
	}
	env.advance(30 * time.Minute)
	use()
	if got := lastUsed(); got != first {
		t.Fatalf("rewritten within an hour: %s -> %s", first, got)
	}
	env.advance(40 * time.Minute)
	use()
	if got := lastUsed(); got == first {
		t.Fatal("not updated after an hour")
	}
}

// A repeated key counts as a whole: the last value wins, never mixed with an
// earlier null (which would make a token that never expires).
func TestCreateTokenRepeatedExpiryKey(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	resp := admin.do(t, http.MethodPost, "/api/me/tokens", `{"name":"x","scopes":["read"],"expiresInDays":null,"expiresInDays":30}`)
	expectStatus(t, resp, http.StatusCreated)
	var b struct {
		ExpiresAt *time.Time `json:"expiresAt"`
	}
	decode(t, resp, &b)
	if b.ExpiresAt == nil {
		t.Fatal("the last value (30 days) must win over an earlier null")
	}
	e := expectError(t, admin.do(t, http.MethodPost, "/api/me/tokens", `{"name":"x","scopes":["read"],"expiresInDays":null,"expiresInDays":7}`), http.StatusUnprocessableEntity, "validation_failed")
	if e.Fields["expiresInDays"] != "invalid" {
		t.Fatalf("fields = %v", e.Fields)
	}
}
