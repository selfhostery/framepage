package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"sync"
	"testing"
	"time"

	"framepage/internal/auth"
)

const (
	adminEmail    = "admin@example.com"
	adminPassword = "Admin-password-1"
	goodPassword  = "Long-enough-1"
)

// client is one "browser": it keeps its own cookies.
type client struct {
	env  *testEnv
	http *http.Client
}

func (e *testEnv) newClient() *client {
	jar, _ := cookiejar.New(nil)
	hc := *e.srv.Client() // a copy: srv.Client() returns one shared *http.Client
	hc.Jar = jar
	return &client{env: e, http: &hc}
}

// do sends a request like the web app does: a JSON body with its
// Content-Type for anything but GET/HEAD. A string body is sent as it is,
// anything else is encoded as JSON.
func (c *client) do(t *testing.T, method, path string, body any) *http.Response {
	t.Helper()
	return c.doWith(t, method, path, body, nil)
}

// doWith is do with extra headers; an empty value removes the header.
func (c *client) doWith(t *testing.T, method, path string, body any, headers map[string]string) *http.Response {
	t.Helper()
	var r io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		r = strings.NewReader(b)
	default:
		buf, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		r = bytes.NewReader(buf)
	}
	req, err := http.NewRequest(method, c.env.srv.URL+path, r)
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodGet && method != http.MethodHead {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		if v == "" {
			req.Header.Del(k)
		} else {
			req.Header.Set(k, v)
		}
	}
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// cookie returns the named cookie as the client would send it to the server.
func (c *client) cookie(name string) *http.Cookie {
	for _, ck := range c.http.Jar.Cookies(c.env.url) {
		if ck.Name == name {
			return ck
		}
	}
	return nil
}

func expectStatus(t *testing.T, resp *http.Response, want int) {
	t.Helper()
	if resp.StatusCode != want {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("%s %s: status = %d, want %d; body: %s", resp.Request.Method, resp.Request.URL.Path, resp.StatusCode, want, b)
	}
}

// expectError checks the status and the error code, and returns the error body.
func expectError(t *testing.T, resp *http.Response, status int, code string) errorBody {
	t.Helper()
	expectStatus(t, resp, status)
	var e apiError
	decode(t, resp, &e)
	if e.Error.Code != code || e.Error.Message == "" {
		t.Fatalf("error = %+v, want code %q with a message", e.Error, code)
	}
	return e.Error
}

type accountBody struct {
	ID          int64  `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
	Preferences struct {
		// Locale is nil (JSON null) until a language is chosen; kept as an
		// interface so accountBody stays comparable with ==.
		Locale    any    `json:"locale"`
		Theme     string `json:"theme"`
		AdminView bool   `json:"adminView"`
	} `json:"preferences"`
}

// setupAdmin runs first-run setup and returns a client signed in as the administrator.
func (e *testEnv) setupAdmin(t *testing.T) *client {
	t.Helper()
	c := e.newClient()
	expectStatus(t, c.do(t, http.MethodPost, "/api/setup", map[string]string{
		"email": adminEmail, "password": adminPassword,
	}), http.StatusCreated)
	return c
}

func (c *client) login(t *testing.T, email, password string) *http.Response {
	t.Helper()
	return c.do(t, http.MethodPost, "/api/auth/login", map[string]string{"email": email, "password": password})
}

func needsSetup(t *testing.T, c *client) bool {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/setup", nil)
	expectStatus(t, resp, http.StatusOK)
	var body struct {
		NeedsSetup bool `json:"needsSetup"`
	}
	decode(t, resp, &body)
	return body.NeedsSetup
}

func TestSetupCreatesAdminAndSignsIn(t *testing.T) {
	env := newTestEnv(t)
	c := env.newClient()
	if !needsSetup(t, c) {
		t.Fatal("a fresh server must need setup")
	}

	resp := c.do(t, http.MethodPost, "/api/setup", map[string]string{
		"email": "  Victor@Example.COM ", "password": goodPassword,
	})
	expectStatus(t, resp, http.StatusCreated)
	var u accountBody
	decode(t, resp, &u)
	if u.Email != "victor@example.com" || u.DisplayName != "" || u.Role != "admin" || u.ID == 0 {
		t.Fatalf("unexpected user: %+v", u)
	}
	if ck := c.cookie(sessionCookie); ck == nil || ck.Value == "" {
		t.Fatal("setup must sign the administrator in (session cookie)")
	}
	if needsSetup(t, c) {
		t.Fatal("needsSetup must be false after setup")
	}

	me := c.do(t, http.MethodGet, "/api/me", nil)
	expectStatus(t, me, http.StatusOK)
	var meBody accountBody
	decode(t, me, &meBody)
	if meBody != u {
		t.Fatalf("me = %+v, want %+v", meBody, u)
	}
}

func TestSetupCookieFlags(t *testing.T) {
	env := newTestEnv(t)
	start := time.Now()
	resp := env.newClient().do(t, http.MethodPost, "/api/setup", map[string]string{
		"email": "victor@example.com", "password": goodPassword,
	})
	expectStatus(t, resp, http.StatusCreated)
	var ck *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == sessionCookie {
			ck = c
		}
	}
	if ck == nil {
		t.Fatal("no session cookie")
	}
	if !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode || ck.Path != "/" || ck.Secure {
		t.Fatalf("cookie = %+v: want HttpOnly, SameSite=Lax, Path=/ and no Secure on plain HTTP (the browser would drop it)", ck)
	}
	if ck.MaxAge != 30*24*3600 {
		t.Fatalf("Max-Age = %d, want 30 days", ck.MaxAge)
	}
	if d := ck.Expires.Sub(start); d < 30*24*time.Hour-time.Minute || d > 30*24*time.Hour+time.Minute {
		t.Fatalf("Expires is %v from now, want 30 days", d)
	}
}

// The database holds only the SHA-256 of the cookie value, never the value.
func TestOnlyTokenHashIsStored(t *testing.T) {
	env := newTestEnv(t)
	c := env.setupAdmin(t)
	token := c.cookie(sessionCookie).Value
	if _, err := env.store.AccountBySession(context.Background(), auth.HashToken(token), time.Now()); err != nil {
		t.Fatalf("session under the token's hash: %v", err)
	}
	if _, err := env.store.AccountBySession(context.Background(), token, time.Now()); err == nil {
		t.Fatal("the raw token must not be a session key")
	}
}

func TestCookieSecureBehindHTTPSProxy(t *testing.T) {
	env := newTestEnv(t)
	proxied := map[string]string{"X-Forwarded-Proto": "https"}
	resp := env.newClient().doWith(t, http.MethodPost, "/api/setup",
		map[string]string{"email": adminEmail, "password": adminPassword}, proxied)
	expectStatus(t, resp, http.StatusCreated)
	if set := resp.Header.Get("Set-Cookie"); !strings.Contains(set, "Secure") {
		t.Fatalf("Set-Cookie %q must be Secure behind an HTTPS proxy", set)
	}
	resp = env.newClient().doWith(t, http.MethodPost, "/api/auth/login",
		map[string]string{"email": adminEmail, "password": adminPassword}, proxied)
	expectStatus(t, resp, http.StatusOK)
	if set := resp.Header.Get("Set-Cookie"); !strings.Contains(set, "Secure") {
		t.Fatalf("login Set-Cookie %q must be Secure behind an HTTPS proxy", set)
	}
	// Signing out clears the cookie with the same flags.
	resp = env.newClient().doWith(t, http.MethodPost, "/api/auth/logout", nil, proxied)
	expectStatus(t, resp, http.StatusNoContent)
	if set := resp.Header.Get("Set-Cookie"); !strings.Contains(set, "Secure") || !strings.Contains(set, "Max-Age=0") {
		t.Fatalf("logout Set-Cookie %q must expire a Secure cookie", set)
	}
}

func TestSetupOnlyOnce(t *testing.T) {
	env := newTestEnv(t)
	env.setupAdmin(t)
	other := env.newClient()
	expectError(t, other.do(t, http.MethodPost, "/api/setup", map[string]string{
		"email": "eve@example.com", "password": goodPassword,
	}), http.StatusConflict, "already_set_up")
	// Even an invalid body reveals nothing but "already set up".
	expectError(t, other.do(t, http.MethodPost, "/api/setup", map[string]string{
		"email": "", "password": "",
	}), http.StatusConflict, "already_set_up")
	if other.cookie(sessionCookie) != nil {
		t.Fatal("a refused setup must not sign anyone in")
	}
	if _, err := env.store.AccountByEmail(context.Background(), "eve@example.com"); err == nil {
		t.Fatal("a refused setup must not create an account")
	}
}

func TestSetupRaceCreatesOneAdmin(t *testing.T) {
	env := newTestEnv(t)
	const n = 6
	codes := make(chan int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			email := []string{"a", "b", "c", "d", "e", "f"}[i] + "@example.com"
			resp := env.newClient().do(t, http.MethodPost, "/api/setup", map[string]string{"email": email, "password": goodPassword})
			codes <- resp.StatusCode
		}()
	}
	wg.Wait()
	close(codes)
	created, conflicts := 0, 0
	for code := range codes {
		switch code {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			conflicts++
		default:
			t.Errorf("unexpected status %d", code)
		}
	}
	if created != 1 || conflicts != n-1 {
		t.Fatalf("created=%d conflicts=%d, want 1 and %d", created, conflicts, n-1)
	}
}

func TestSetupValidation(t *testing.T) {
	env := newTestEnv(t)
	c := env.newClient()
	cases := []struct {
		name  string
		body  map[string]string
		field string
		code  string
	}{
		{"empty email", map[string]string{"email": "", "password": goodPassword}, "email", "required"},
		{"blank email", map[string]string{"email": "   ", "password": goodPassword}, "email", "required"},
		{"not an email", map[string]string{"email": "victor", "password": goodPassword}, "email", "invalid"},
		{"no domain dot", map[string]string{"email": "victor@localhost", "password": goodPassword}, "email", "invalid"},
		{"long email", map[string]string{"email": strings.Repeat("v", 250) + "@x.io", "password": goodPassword}, "email", "too_long"},
		{"empty password", map[string]string{"email": "v@example.com", "password": ""}, "password", "required"},
		{"short password", map[string]string{"email": "v@example.com", "password": "Ab1!short"}, "password", "too_short"},
		{"no uppercase", map[string]string{"email": "v@example.com", "password": "long-enough-1"}, "password", "weak"},
		{"no symbol", map[string]string{"email": "v@example.com", "password": "LongEnough1"}, "password", "weak"},
		{"no digit", map[string]string{"email": "v@example.com", "password": "Long-enough!"}, "password", "weak"},
		{"long password", map[string]string{"email": "v@example.com", "password": strings.Repeat("Aa1!", 65)}, "password", "too_long"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := expectError(t, c.do(t, http.MethodPost, "/api/setup", tc.body), http.StatusUnprocessableEntity, "validation_failed")
			if got := e.Fields[tc.field]; got != tc.code {
				t.Fatalf("fields = %v, want %s=%s", e.Fields, tc.field, tc.code)
			}
		})
	}
	if !needsSetup(t, c) {
		t.Fatal("failed setups must not create the administrator")
	}
}

func TestRejectsBadJSON(t *testing.T) {
	c := newTestEnv(t).newClient()
	expectError(t, c.do(t, http.MethodPost, "/api/setup", "{not json"), http.StatusBadRequest, "bad_request")
	expectError(t, c.do(t, http.MethodPost, "/api/setup", ""), http.StatusBadRequest, "bad_request")
	expectError(t, c.do(t, http.MethodPost, "/api/setup", `{"email":"v@example.com","password":"Long-enough-1"} {}`), http.StatusBadRequest, "bad_request")
	// A stray closing bracket or other text after the object is refused too.
	expectError(t, c.do(t, http.MethodPost, "/api/setup", `{"email":"v@example.com","password":"Long-enough-1"}]`), http.StatusBadRequest, "bad_request")
	expectError(t, c.do(t, http.MethodPost, "/api/setup", `{"email":"v@example.com","password":"Long-enough-1"} x`), http.StatusBadRequest, "bad_request")
	if !needsSetup(t, c) {
		t.Fatal("a refused body must not create the administrator")
	}
	// Trailing whitespace is fine.
	expectStatus(t, c.do(t, http.MethodPost, "/api/setup", "{\"email\":\"v@example.com\",\"password\":\"Long-enough-1\"}\n  "), http.StatusCreated)
	// Unknown fields are refused, so a client can't think it set something the server ignored.
	e := expectError(t, c.do(t, http.MethodPost, "/api/setup", `{"email":"v@example.com","password":"Long-enough-1","role":"admin"}`), http.StatusBadRequest, "bad_request")
	if !strings.Contains(e.Message, "role") {
		t.Fatalf("message %q should name the unknown field", e.Message)
	}
	expectError(t, c.do(t, http.MethodPost, "/api/auth/login", `{"email":"v@example.com","password":"x","remember":true}`), http.StatusBadRequest, "bad_request")
}

func TestRejectsTooLargeBody(t *testing.T) {
	c := newTestEnv(t).newClient()
	big := `{"email":"v@example.com","password":"` + strings.Repeat("a", 1<<20+1024) + `"}`
	e := expectError(t, c.do(t, http.MethodPost, "/api/setup", big), http.StatusBadRequest, "bad_request")
	if !strings.Contains(e.Message, "too large") {
		t.Fatalf("message = %q", e.Message)
	}
	// The limit also covers whitespace after a valid object.
	padded := `{"email":"v@example.com","password":"Long-enough-1"}` + strings.Repeat(" ", 1<<20+1024)
	e = expectError(t, c.do(t, http.MethodPost, "/api/setup", padded), http.StatusBadRequest, "bad_request")
	if !strings.Contains(e.Message, "too large") {
		t.Fatalf("message = %q", e.Message)
	}
	if !needsSetup(t, c) {
		t.Fatal("a refused body must not create the administrator")
	}
}

func TestLoginAndMe(t *testing.T) {
	env := newTestEnv(t)
	env.setupAdmin(t)
	c := env.newClient()

	expectError(t, c.do(t, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")

	resp := c.login(t, strings.ToUpper(adminEmail), adminPassword) // e-mails are case-insensitive
	expectStatus(t, resp, http.StatusOK)
	var u accountBody
	decode(t, resp, &u)
	if u.Email != adminEmail || u.Role != "admin" || u.ID == 0 {
		t.Fatalf("unexpected user: %+v", u)
	}
	if c.cookie(sessionCookie) == nil {
		t.Fatal("login must set the session cookie")
	}
	me := c.do(t, http.MethodGet, "/api/me", nil)
	expectStatus(t, me, http.StatusOK)
	var meBody accountBody
	decode(t, me, &meBody)
	if meBody != u {
		t.Fatalf("me = %+v, want %+v", meBody, u)
	}
}

func TestLoginWrongCredentialsLookTheSame(t *testing.T) {
	env := newTestEnv(t)
	env.setupAdmin(t)
	c := env.newClient()
	var bodies []errorBody
	for _, body := range []map[string]string{
		{"email": adminEmail, "password": "Wrong-password-1"},
		{"email": "nobody@example.com", "password": adminPassword},
	} {
		resp := c.do(t, http.MethodPost, "/api/auth/login", body)
		bodies = append(bodies, expectError(t, resp, http.StatusUnauthorized, "invalid_credentials"))
		if resp.Header.Get("Set-Cookie") != "" {
			t.Fatal("a failed login must not set a cookie")
		}
	}
	if bodies[0].Message != bodies[1].Message {
		t.Fatalf("messages differ: %q vs %q", bodies[0].Message, bodies[1].Message)
	}
	if c.cookie(sessionCookie) != nil {
		t.Fatal("a failed login must not sign in")
	}
}

func TestLoginRequiresFields(t *testing.T) {
	env := newTestEnv(t)
	c := env.newClient()
	e := expectError(t, c.login(t, "", ""), http.StatusUnprocessableEntity, "validation_failed")
	if e.Fields["email"] != "required" || e.Fields["password"] != "required" {
		t.Fatalf("fields = %v", e.Fields)
	}
}

// Even when the e-mail is unknown, a password check runs, so the answer
// takes about as long as for a known one. We can't time it reliably in a
// test; this checks that the work happens (a real argon2 run costs milliseconds).
func TestLoginUnknownEmailBurnsTime(t *testing.T) {
	env := newTestEnv(t)
	c := env.newClient()
	start := time.Now()
	expectStatus(t, c.login(t, "nobody@example.com", "Whatever-1"), http.StatusUnauthorized)
	if d := time.Since(start); d < 2*time.Millisecond {
		t.Fatalf("answered in %v: no password work was done", d)
	}
}

func TestLogoutEndsOnlyThisSession(t *testing.T) {
	env := newTestEnv(t)
	desktop := env.setupAdmin(t)
	phone := env.newClient()
	expectStatus(t, phone.login(t, adminEmail, adminPassword), http.StatusOK)
	oldToken := phone.cookie(sessionCookie).Value

	resp := phone.do(t, http.MethodPost, "/api/auth/logout", nil)
	expectStatus(t, resp, http.StatusNoContent)
	if phone.cookie(sessionCookie) != nil {
		t.Fatal("logout must clear the cookie")
	}
	expectError(t, phone.do(t, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")
	// The session is dead on the server too, not just forgotten by the browser.
	replay := env.newClient()
	expectError(t, replay.doWith(t, http.MethodGet, "/api/me", nil,
		map[string]string{"Cookie": sessionCookie + "=" + oldToken}), http.StatusUnauthorized, "unauthenticated")
	// The other browser stays signed in.
	expectStatus(t, desktop.do(t, http.MethodGet, "/api/me", nil), http.StatusOK)
}

func TestLogoutWhenSignedOut(t *testing.T) {
	c := newTestEnv(t).newClient()
	expectStatus(t, c.do(t, http.MethodPost, "/api/auth/logout", nil), http.StatusNoContent)
}

func TestExpiredSessionIsRefused(t *testing.T) {
	env := newTestEnv(t)
	c := env.setupAdmin(t)
	expectStatus(t, c.do(t, http.MethodGet, "/api/me", nil), http.StatusOK)

	env.advance(29 * 24 * time.Hour)
	expectStatus(t, c.do(t, http.MethodGet, "/api/me", nil), http.StatusOK)

	env.advance(2 * 24 * time.Hour) // 31 days after sign-in
	resp := c.do(t, http.MethodGet, "/api/me", nil)
	expectError(t, resp, http.StatusUnauthorized, "unauthenticated")
	if !strings.Contains(resp.Header.Get("Set-Cookie"), "Max-Age=0") {
		t.Fatal("an expired session cookie should be cleared")
	}
}

func TestGarbageSessionCookieIsIgnored(t *testing.T) {
	c := newTestEnv(t).newClient()
	resp := c.doWith(t, http.MethodGet, "/api/me", nil, map[string]string{"Cookie": sessionCookie + "=garbage"})
	expectError(t, resp, http.StatusUnauthorized, "unauthenticated")
	if !strings.Contains(resp.Header.Get("Set-Cookie"), "Max-Age=0") {
		t.Fatal("an unknown session cookie should be cleared")
	}
}

// The role comes from the database on every request, not from the session.
func TestRoleIsReadFromDatabaseEveryRequest(t *testing.T) {
	env := newTestEnv(t)
	c := env.setupAdmin(t)
	var u accountBody
	decode(t, c.do(t, http.MethodGet, "/api/me", nil), &u)
	if u.Role != "admin" {
		t.Fatalf("role = %q", u.Role)
	}
	if _, err := env.db.ExecContext(context.Background(), `UPDATE accounts SET role = 'user' WHERE id = ?`, u.ID); err != nil {
		t.Fatal(err)
	}
	decode(t, c.do(t, http.MethodGet, "/api/me", nil), &u)
	if u.Role != "user" {
		t.Fatalf("role after the change = %q, want user", u.Role)
	}
}

// Deleting the account ends its sessions.
func TestSessionDiesWithItsAccount(t *testing.T) {
	env := newTestEnv(t)
	c := env.setupAdmin(t)
	if _, err := env.db.ExecContext(context.Background(), `DELETE FROM accounts`); err != nil {
		t.Fatal(err)
	}
	expectError(t, c.do(t, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")
}

func TestPasswordHashNeverReturned(t *testing.T) {
	env := newTestEnv(t)
	c := env.setupAdmin(t)
	for _, resp := range []*http.Response{
		c.do(t, http.MethodGet, "/api/me", nil),
		env.newClient().login(t, adminEmail, adminPassword),
	} {
		var raw map[string]any
		decode(t, resp, &raw)
		if len(raw) != 7 {
			t.Fatalf("user = %v, want exactly id, email, displayName, role, preferences, libraryTypes, libraryTypesChosen", raw)
		}
		for k := range raw {
			if l := strings.ToLower(k); strings.Contains(l, "password") || strings.Contains(l, "hash") {
				t.Fatalf("response leaks %q", k)
			}
		}
	}
}

func TestCrossSiteRequestsRefused(t *testing.T) {
	env := newTestEnv(t)
	c := env.newClient()
	body := map[string]string{"email": "victor@example.com", "password": goodPassword}
	post := func(headers map[string]string) *http.Response {
		return c.doWith(t, http.MethodPost, "/api/setup", body, headers)
	}

	expectError(t, post(map[string]string{"Origin": "https://evil.example"}), http.StatusForbidden, "cross_site")
	expectError(t, post(map[string]string{"Sec-Fetch-Site": "cross-site"}), http.StatusForbidden, "cross_site")
	expectError(t, post(map[string]string{"Sec-Fetch-Site": "same-site"}), http.StatusForbidden, "cross_site")
	expectError(t, post(map[string]string{"Content-Type": "application/x-www-form-urlencoded"}), http.StatusUnsupportedMediaType, "json_required")
	expectError(t, post(map[string]string{"Content-Type": "text/plain"}), http.StatusUnsupportedMediaType, "json_required")
	expectError(t, post(map[string]string{"Content-Type": ""}), http.StatusUnsupportedMediaType, "json_required")
	// The guard covers every state-changing method on every API path, signed in or not.
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		expectError(t, c.doWith(t, method, "/api/auth/logout", nil, map[string]string{"Origin": "https://evil.example"}),
			http.StatusForbidden, "cross_site")
	}
	if !needsSetup(t, c) {
		t.Fatal("refused requests must not change anything")
	}

	// Same-origin requests pass, with or without the browser's hints.
	expectStatus(t, post(map[string]string{"Origin": env.srv.URL, "Sec-Fetch-Site": "same-origin"}), http.StatusCreated)
}

func TestCrossSiteLogoutKeepsSession(t *testing.T) {
	env := newTestEnv(t)
	c := env.setupAdmin(t)
	expectError(t, c.doWith(t, http.MethodPost, "/api/auth/logout", nil, map[string]string{"Sec-Fetch-Site": "cross-site"}),
		http.StatusForbidden, "cross_site")
	expectStatus(t, c.do(t, http.MethodGet, "/api/me", nil), http.StatusOK)
}

func TestSafeMethodsSkipCrossSiteGuard(t *testing.T) {
	c := newTestEnv(t).newClient()
	// A page on another site may navigate to a GET; it only reads (and reads need the cookie, which SameSite=Lax allows).
	expectStatus(t, c.doWith(t, http.MethodGet, "/api/health", nil, map[string]string{"Sec-Fetch-Site": "cross-site"}), http.StatusOK)
}

func TestUnknownAPIPathStillJSONNotFoundForPost(t *testing.T) {
	c := newTestEnv(t).newClient()
	expectError(t, c.do(t, http.MethodPost, "/api/nope", map[string]string{}), http.StatusNotFound, "not_found")
}
