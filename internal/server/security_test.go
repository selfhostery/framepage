package server

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"framepage/internal/store"
)

type securityBody struct {
	MaxLoginAttempts int `json:"maxLoginAttempts"`
}

// Generated at run time: no passwords written in the code.
var wrongPassword = newPassword()

// failLogins sends n wrong-password attempts and expects each to be a plain 401.
func failLogins(t *testing.T, c *client, email string, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		expectError(t, c.login(t, email, wrongPassword), http.StatusUnauthorized, "invalid_credentials")
	}
}

// expectLocked checks a 429 with matching retryAfter (body) and Retry-After
// (header) of at most maxSeconds, and returns that wait.
func expectLocked(t *testing.T, resp *http.Response, maxSeconds int) int {
	t.Helper()
	header, err := strconv.Atoi(resp.Header.Get("Retry-After"))
	if err != nil {
		t.Fatalf("Retry-After = %q", resp.Header.Get("Retry-After"))
	}
	e := expectError(t, resp, http.StatusTooManyRequests, "too_many_attempts")
	if e.RetryAfter != header || header < 1 || header > maxSeconds {
		t.Fatalf("retryAfter = %d, header = %d, want equal and in 1..%d", e.RetryAfter, header, maxSeconds)
	}
	return header
}

func setMaxAttempts(t *testing.T, admin *client, n int) {
	t.Helper()
	expectStatus(t, admin.do(t, http.MethodPut, "/api/admin/security", map[string]int{"maxLoginAttempts": n}), http.StatusOK)
}

func TestLoginLocksAfterDefaultFiveFailures(t *testing.T) {
	env := newTestEnv(t)
	env.setupAdmin(t)
	c := env.newClient()

	failLogins(t, c, adminEmail, 5)
	wait := expectLocked(t, c.login(t, adminEmail, wrongPassword), 15*60)
	if wait < 15*60-5 {
		t.Fatalf("wait = %d s, want about 15 minutes", wait)
	}
	if c.cookie(sessionCookie) != nil {
		t.Fatal("a locked login must not set a session")
	}
	// Another e-mail is not locked.
	expectError(t, c.login(t, "other@example.com", wrongPassword), http.StatusUnauthorized, "invalid_credentials")
}

func TestLoginLockRefusesCorrectPasswordToo(t *testing.T) {
	env := newTestEnv(t)
	env.setupAdmin(t)
	c := env.newClient()

	failLogins(t, c, adminEmail, 5)
	expectLocked(t, c.login(t, adminEmail, adminPassword), 15*60)
	// Case and spaces do not matter for the e-mail counter.
	expectLocked(t, c.login(t, "  ADMIN@example.com ", adminPassword), 15*60)
	if c.cookie(sessionCookie) != nil {
		t.Fatal("the correct password must not sign in while locked")
	}
}

// While locked, the account is not even looked up, let alone the password
// hashed: a database that fails on that lookup is never reached.
func TestLockedLoginDoesNoPasswordWork(t *testing.T) {
	env, fs := newFlakyEnv(t)
	env.setupAdmin(t)
	c := env.newClient()
	failLogins(t, c, adminEmail, 5)

	fs.set("UserByEmail", true)
	expectLocked(t, c.login(t, adminEmail, adminPassword), 15*60)
	expectLocked(t, c.login(t, adminEmail, wrongPassword), 15*60)
	// The same request for an e-mail that is not locked does reach the lookup.
	expectInternal(t, c.login(t, "other@example.com", wrongPassword))
}

func TestLoginLockEndsAfterFifteenMinutes(t *testing.T) {
	env := newTestEnv(t)
	env.setupAdmin(t)
	c := env.newClient()

	failLogins(t, c, adminEmail, 5)
	expectLocked(t, c.login(t, adminEmail, adminPassword), 15*60)

	env.advance(14 * time.Minute)
	wait := expectLocked(t, c.login(t, adminEmail, adminPassword), 60+5)
	if wait < 50 {
		t.Fatalf("wait after 14 minutes = %d s, want about 60", wait)
	}
	env.advance(61 * time.Second)
	expectStatus(t, c.login(t, adminEmail, adminPassword), http.StatusOK)
}

func TestLoginFailuresOutsideWindowDoNotAddUp(t *testing.T) {
	env := newTestEnv(t)
	env.setupAdmin(t)
	c := env.newClient()

	failLogins(t, c, adminEmail, 4)
	env.advance(16 * time.Minute)
	failLogins(t, c, adminEmail, 4) // would be 8 in total, but 4 + 4 in separate windows
	expectStatus(t, c.login(t, adminEmail, adminPassword), http.StatusOK)
}

func TestLoginSuccessResetsEmailCounter(t *testing.T) {
	env := newTestEnv(t)
	env.setupAdmin(t)
	c := env.newClient()

	failLogins(t, c, adminEmail, 4)
	expectStatus(t, c.login(t, adminEmail, adminPassword), http.StatusOK)
	// Without the reset the next failure would be the 5th and lock.
	failLogins(t, c, adminEmail, 4)
	expectStatus(t, c.login(t, adminEmail, adminPassword), http.StatusOK)
}

func TestLoginUnknownEmailLocksTheSameWay(t *testing.T) {
	env := newTestEnv(t)
	env.setupAdmin(t)
	c := env.newClient()

	failLogins(t, c, "nobody@example.com", 5)
	expectLocked(t, c.login(t, "nobody@example.com", wrongPassword), 15*60)
	// The same answer as for an existing account (never reveals which exist).
	failLogins(t, c, adminEmail, 5)
	expectLocked(t, c.login(t, adminEmail, wrongPassword), 15*60)
}

func TestLoginLockIsKeptInTheDatabase(t *testing.T) {
	env := newTestEnv(t)
	env.setupAdmin(t)
	c := env.newClient()
	failLogins(t, c, adminEmail, 5)
	// The counters live in the database, not in memory: the store alone (as
	// after a restart) sees the lock.
	d, err := env.store.LoginLockRemaining(context.Background(), time.Now(), "email:"+adminEmail)
	if err != nil || d <= 0 {
		t.Fatalf("lock in database: d=%v err=%v", d, err)
	}
}

func TestLoginIPLimitIsFourTimesLarger(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	// N = 3, so the address limit is 12. All test requests come from one address.
	setMaxAttempts(t, admin, 3)
	c := env.newClient()

	for i := 0; i < 12; i++ {
		// A different e-mail each time: no single e-mail reaches 3.
		expectError(t, c.login(t, fmt.Sprintf("guess%d@example.com", i), wrongPassword), http.StatusUnauthorized, "invalid_credentials")
	}
	// The address is locked: even the administrator's right password is refused...
	expectLocked(t, c.login(t, adminEmail, adminPassword), 15*60)
	// ...for a brand-new e-mail too.
	expectLocked(t, c.login(t, "fresh@example.com", wrongPassword), 15*60)

	env.advance(15*time.Minute + time.Second)
	expectStatus(t, c.login(t, adminEmail, adminPassword), http.StatusOK)
}

func TestLoginSuccessDoesNotResetIPCounter(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setMaxAttempts(t, admin, 3)
	c := env.newClient()

	for i := 0; i < 11; i++ {
		expectError(t, c.login(t, fmt.Sprintf("guess%d@example.com", i), wrongPassword), http.StatusUnauthorized, "invalid_credentials")
	}
	// A success clears only the e-mail counter.
	expectStatus(t, c.login(t, adminEmail, adminPassword), http.StatusOK)
	// The 12th failure from this address locks it.
	expectError(t, c.login(t, "guess99@example.com", wrongPassword), http.StatusUnauthorized, "invalid_credentials")
	expectLocked(t, c.login(t, adminEmail, adminPassword), 15*60)
}

func TestLoginIgnoresForwardedFor(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setMaxAttempts(t, admin, 3)
	c := env.newClient()

	for i := 0; i < 12; i++ {
		// A fake address per attempt must not help.
		resp := c.doWith(t, http.MethodPost, "/api/auth/login",
			map[string]string{"email": fmt.Sprintf("guess%d@example.com", i), "password": wrongPassword},
			map[string]string{"X-Forwarded-For": fmt.Sprintf("10.0.0.%d", i)})
		expectStatus(t, resp, http.StatusUnauthorized)
	}
	expectLocked(t, c.login(t, "x@example.com", wrongPassword), 15*60)
}

func TestLoginNewLimitAppliesToNextAttempt(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	c := env.newClient()

	setMaxAttempts(t, admin, 3)
	failLogins(t, c, "someone@example.com", 3)
	expectLocked(t, c.login(t, "someone@example.com", wrongPassword), 15*60)

	// Raised again: for another e-mail, 5 failures are fine; the 6th locks.
	setMaxAttempts(t, admin, 6)
	env.advance(16 * time.Minute)
	failLogins(t, c, "other@example.com", 6)
	expectLocked(t, c.login(t, "other@example.com", wrongPassword), 15*60)
}

func TestLoginProtectionDatabaseErrors(t *testing.T) {
	for _, method := range []string{"LoginMaxAttempts", "ReserveLoginAttempt", "ClearLoginAttempts", "ReleaseLoginAttempt"} {
		t.Run(method, func(t *testing.T) {
			env, fs := newFlakyEnv(t)
			env.setupAdmin(t)
			fs.set(method, true)
			c := env.newClient()
			password := wrongPassword
			if method == "ClearLoginAttempts" || method == "ReleaseLoginAttempt" {
				password = adminPassword // only a successful sign-in clears or gives back
			}
			expectInternal(t, c.login(t, adminEmail, password))
			if c.cookie(sessionCookie) != nil {
				t.Fatal("a failed login must not set a session cookie")
			}
		})
	}
}

func TestAdminSecurityDatabaseErrors(t *testing.T) {
	env, fs := newFlakyEnv(t)
	admin := env.setupAdmin(t)

	fs.set("LoginMaxAttempts", true)
	expectInternal(t, admin.do(t, http.MethodGet, "/api/admin/security", nil))
	fs.set("LoginMaxAttempts", false)

	fs.set("SetLoginMaxAttempts", true)
	expectInternal(t, admin.do(t, http.MethodPut, "/api/admin/security", map[string]int{"maxLoginAttempts": 9}))
	fs.set("SetLoginMaxAttempts", false)
	var b securityBody
	decode(t, admin.do(t, http.MethodGet, "/api/admin/security", nil), &b)
	if b.MaxLoginAttempts != store.DefaultLoginMaxAttempts {
		t.Fatalf("a failed save must change nothing: %d", b.MaxLoginAttempts)
	}
}

func TestAdminSecurityGetAndSet(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)

	resp := admin.do(t, http.MethodGet, "/api/admin/security", nil)
	expectStatus(t, resp, http.StatusOK)
	var b securityBody
	decode(t, resp, &b)
	if b.MaxLoginAttempts != store.DefaultLoginMaxAttempts {
		t.Fatalf("default = %d", b.MaxLoginAttempts)
	}

	for _, n := range []int{3, 20, 7} {
		resp = admin.do(t, http.MethodPut, "/api/admin/security", map[string]int{"maxLoginAttempts": n})
		expectStatus(t, resp, http.StatusOK)
		decode(t, resp, &b)
		if b.MaxLoginAttempts != n {
			t.Fatalf("PUT %d answered %d", n, b.MaxLoginAttempts)
		}
		decode(t, admin.do(t, http.MethodGet, "/api/admin/security", nil), &b)
		if b.MaxLoginAttempts != n {
			t.Fatalf("GET after PUT %d = %d", n, b.MaxLoginAttempts)
		}
	}
}

func TestAdminSecurityValidation(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)

	for name, body := range map[string]string{
		"too small": `{"maxLoginAttempts": 2}`,
		"too big":   `{"maxLoginAttempts": 21}`,
		"zero":      `{"maxLoginAttempts": 0}`,
		"negative":  `{"maxLoginAttempts": -5}`,
		"string":    `{"maxLoginAttempts": "5"}`,
		"fraction":  `{"maxLoginAttempts": 5.5}`,
		"bool":      `{"maxLoginAttempts": true}`,
		"huge":      `{"maxLoginAttempts": 1e300}`,
	} {
		e := expectError(t, admin.do(t, http.MethodPut, "/api/admin/security", body), http.StatusUnprocessableEntity, "validation_failed")
		if e.Fields["maxLoginAttempts"] != "invalid" {
			t.Errorf("%s: fields = %v", name, e.Fields)
		}
	}
	for name, body := range map[string]string{"missing": `{}`, "null": `{"maxLoginAttempts": null}`} {
		e := expectError(t, admin.do(t, http.MethodPut, "/api/admin/security", body), http.StatusUnprocessableEntity, "validation_failed")
		if e.Fields["maxLoginAttempts"] != "required" {
			t.Errorf("%s: fields = %v", name, e.Fields)
		}
	}
	expectError(t, admin.do(t, http.MethodPut, "/api/admin/security", `{"max": 5}`), http.StatusBadRequest, "bad_request")
	// Nothing was saved.
	var b securityBody
	decode(t, admin.do(t, http.MethodGet, "/api/admin/security", nil), &b)
	if b.MaxLoginAttempts != store.DefaultLoginMaxAttempts {
		t.Fatalf("after rejected requests = %d", b.MaxLoginAttempts)
	}
}

func TestAdminSecurityAdministratorsOnly(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setRegistration(t, admin, true)
	account := env.registerAccount(t, annaEmail, annaPassword)
	guest := env.newClient()

	for _, method := range []string{http.MethodGet, http.MethodPut} {
		var body any
		if method == http.MethodPut {
			body = map[string]int{"maxLoginAttempts": 4}
		}
		expectError(t, account.do(t, method, "/api/admin/security", body), http.StatusForbidden, "forbidden")
		expectError(t, guest.do(t, method, "/api/admin/security", body), http.StatusUnauthorized, "unauthenticated")
	}
	var b securityBody
	decode(t, admin.do(t, http.MethodGet, "/api/admin/security", nil), &b)
	if b.MaxLoginAttempts != store.DefaultLoginMaxAttempts {
		t.Fatalf("a normal user changed the limit: %d", b.MaxLoginAttempts)
	}
}

// The lock check can't be raced: requests sent at the same time are counted
// before their passwords are checked, so no more than the limit get an answer
// about the password; the rest are refused as locked.
func TestConcurrentSignInsCantPassTheLimit(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	setMaxAttempts(t, admin, 3)
	const n = 10
	codes := make(chan int, n)
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp := env.newClient().login(t, "race@example.com", wrongPassword)
			codes <- resp.StatusCode
		}()
	}
	wg.Wait()
	close(codes)
	checked, locked := 0, 0
	for code := range codes {
		switch code {
		case http.StatusUnauthorized:
			checked++
		case http.StatusTooManyRequests:
			locked++
		default:
			t.Errorf("unexpected status %d", code)
		}
	}
	if checked != 3 || locked != n-3 {
		t.Fatalf("checked=%d locked=%d, want 3 and %d", checked, locked, n-3)
	}
}

// When the database fails while reading how long a lock lasts, the refusal is a 500.
func TestLockedSignInDatabaseError(t *testing.T) {
	env, fs := newFlakyEnv(t)
	admin := env.setupAdmin(t)
	setMaxAttempts(t, admin, 3)
	c := env.newClient()
	failLogins(t, c, "locked@example.com", 3)
	fs.set("LoginLockRemaining", true)
	expectInternal(t, c.login(t, "locked@example.com", wrongPassword))
}

// A sign-in that fails inside the server is not a failed attempt: it doesn't
// count towards the lock, so the right password works once the database is back.
func TestInternalErrorsDontLockSignIn(t *testing.T) {
	env, fs := newFlakyEnv(t)
	admin := env.setupAdmin(t)
	setMaxAttempts(t, admin, 3)
	c := env.newClient()
	fs.set("UserByEmail", true)
	for i := 0; i < 5; i++ {
		expectInternal(t, c.login(t, adminEmail, adminPassword))
	}
	fs.set("UserByEmail", false)
	expectStatus(t, c.login(t, adminEmail, adminPassword), http.StatusOK)
}
