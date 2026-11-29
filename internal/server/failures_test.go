package server

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"framepage/internal/store"
)

// flakyStore is the real store with failures switched on per method.
type flakyStore struct {
	DataStore
	mu   sync.Mutex
	fail map[string]bool
}

var errDiskOnFire = errors.New("disk on fire")

func (f *flakyStore) set(method string, failing bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail[method] = failing
}

func (f *flakyStore) failing(method string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fail[method]
}

func (f *flakyStore) HasUsers(ctx context.Context) (bool, error) {
	if f.failing("HasUsers") {
		return false, errDiskOnFire
	}
	return f.DataStore.HasUsers(ctx)
}

func (f *flakyStore) CreateFirstAdmin(ctx context.Context, email, hash string) (store.User, error) {
	if f.failing("CreateFirstAdmin") {
		return store.User{}, errDiskOnFire
	}
	return f.DataStore.CreateFirstAdmin(ctx, email, hash)
}

func (f *flakyStore) RegisterUser(ctx context.Context, email, hash string) (store.User, error) {
	if f.failing("RegisterUser") {
		return store.User{}, errDiskOnFire
	}
	return f.DataStore.RegisterUser(ctx, email, hash)
}

func (f *flakyStore) UpdateProfile(ctx context.Context, userID int64, p store.Profile) (store.User, error) {
	if f.failing("UpdateProfile") {
		return store.User{}, errDiskOnFire
	}
	return f.DataStore.UpdateProfile(ctx, userID, p)
}

func (f *flakyStore) RegistrationOpen(ctx context.Context) (bool, error) {
	if f.failing("RegistrationOpen") {
		return false, errDiskOnFire
	}
	return f.DataStore.RegistrationOpen(ctx)
}

func (f *flakyStore) SetRegistrationOpen(ctx context.Context, open bool) error {
	if f.failing("SetRegistrationOpen") {
		return errDiskOnFire
	}
	return f.DataStore.SetRegistrationOpen(ctx, open)
}

func (f *flakyStore) UserByEmail(ctx context.Context, email string) (store.User, error) {
	if f.failing("UserByEmail") {
		return store.User{}, errDiskOnFire
	}
	return f.DataStore.UserByEmail(ctx, email)
}

func (f *flakyStore) CreateSession(ctx context.Context, tokenHash string, userID int64, now, expires time.Time) error {
	if f.failing("CreateSession") {
		return errDiskOnFire
	}
	return f.DataStore.CreateSession(ctx, tokenHash, userID, now, expires)
}

func (f *flakyStore) UserBySession(ctx context.Context, tokenHash string, now time.Time) (store.User, error) {
	if f.failing("UserBySession") {
		return store.User{}, errDiskOnFire
	}
	return f.DataStore.UserBySession(ctx, tokenHash, now)
}

func (f *flakyStore) DeleteSession(ctx context.Context, tokenHash string) error {
	if f.failing("DeleteSession") {
		return errDiskOnFire
	}
	return f.DataStore.DeleteSession(ctx, tokenHash)
}

func (f *flakyStore) LoginMaxAttempts(ctx context.Context) (int, error) {
	if f.failing("LoginMaxAttempts") {
		return 0, errDiskOnFire
	}
	return f.DataStore.LoginMaxAttempts(ctx)
}

func (f *flakyStore) SetLoginMaxAttempts(ctx context.Context, n int) error {
	if f.failing("SetLoginMaxAttempts") {
		return errDiskOnFire
	}
	return f.DataStore.SetLoginMaxAttempts(ctx, n)
}

func (f *flakyStore) LoginLockRemaining(ctx context.Context, now time.Time, keys ...string) (time.Duration, error) {
	if f.failing("LoginLockRemaining") {
		return 0, errDiskOnFire
	}
	return f.DataStore.LoginLockRemaining(ctx, now, keys...)
}

func (f *flakyStore) ReserveLoginAttempt(ctx context.Context, key string, limit int, now time.Time) (bool, error) {
	if f.failing("ReserveLoginAttempt") {
		return false, errDiskOnFire
	}
	return f.DataStore.ReserveLoginAttempt(ctx, key, limit, now)
}

func (f *flakyStore) ReleaseLoginAttempt(ctx context.Context, key string, limit int) error {
	if f.failing("ReleaseLoginAttempt") {
		return errDiskOnFire
	}
	return f.DataStore.ReleaseLoginAttempt(ctx, key, limit)
}

func (f *flakyStore) ClearLoginAttempts(ctx context.Context, key string) error {
	if f.failing("ClearLoginAttempts") {
		return errDiskOnFire
	}
	return f.DataStore.ClearLoginAttempts(ctx, key)
}

func (f *flakyStore) GetTMDBKey(ctx context.Context) (store.TMDBKey, bool, error) {
	if f.failing("GetTMDBKey") {
		return store.TMDBKey{}, false, errDiskOnFire
	}
	return f.DataStore.GetTMDBKey(ctx)
}

func (f *flakyStore) SetTMDBKey(ctx context.Context, k store.TMDBKey) error {
	if f.failing("SetTMDBKey") {
		return errDiskOnFire
	}
	return f.DataStore.SetTMDBKey(ctx, k)
}

func (f *flakyStore) DeleteTMDBKey(ctx context.Context) error {
	if f.failing("DeleteTMDBKey") {
		return errDiskOnFire
	}
	return f.DataStore.DeleteTMDBKey(ctx)
}

func newFlakyEnv(t *testing.T) (*testEnv, *flakyStore) {
	t.Helper()
	var fs *flakyStore
	env := newTestEnvWith(t, func(s *store.Store) DataStore {
		fs = &flakyStore{DataStore: s, fail: map[string]bool{}}
		return fs
	})
	return env, fs
}

func expectInternal(t *testing.T, resp *http.Response) {
	t.Helper()
	e := expectError(t, resp, http.StatusInternalServerError, "internal")
	if e.Message != "internal server error" {
		t.Fatalf("message = %q: internal details must not leak", e.Message)
	}
}

var adminCreds = map[string]string{"email": adminEmail, "password": adminPassword}

func TestSetupStatusDatabaseError(t *testing.T) {
	env, fs := newFlakyEnv(t)
	fs.set("HasUsers", true)
	expectInternal(t, env.newClient().do(t, http.MethodGet, "/api/setup", nil))
}

func TestSetupDatabaseErrors(t *testing.T) {
	for _, method := range []string{"HasUsers", "CreateFirstAdmin"} {
		t.Run(method, func(t *testing.T) {
			env, fs := newFlakyEnv(t)
			fs.set(method, true)
			c := env.newClient()
			expectInternal(t, c.do(t, http.MethodPost, "/api/setup", adminCreds))
			if c.cookie(sessionCookie) != nil {
				t.Fatal("a failed setup must not set a session cookie")
			}
			fs.set(method, false)
			if !needsSetup(t, c) {
				t.Fatal("a failed setup must not create the administrator")
			}
		})
	}
}

// The administrator is created, then the session can't be saved: setup
// answers 500 without a cookie, and the administrator can still sign in.
func TestSetupSessionFailureThenSignIn(t *testing.T) {
	env, fs := newFlakyEnv(t)
	fs.set("CreateSession", true)
	c := env.newClient()
	expectInternal(t, c.do(t, http.MethodPost, "/api/setup", adminCreds))
	if c.cookie(sessionCookie) != nil {
		t.Fatal("no session was saved, so no cookie may be set")
	}
	if needsSetup(t, c) {
		t.Fatal("the administrator was created before the session failed")
	}
	expectError(t, c.do(t, http.MethodPost, "/api/setup", adminCreds), http.StatusConflict, "already_set_up")
	fs.set("CreateSession", false)
	expectStatus(t, c.login(t, adminEmail, adminPassword), http.StatusOK)
	expectStatus(t, c.do(t, http.MethodGet, "/api/auth/me", nil), http.StatusOK)
}

func TestLoginDatabaseErrors(t *testing.T) {
	for _, method := range []string{"UserByEmail", "CreateSession"} {
		t.Run(method, func(t *testing.T) {
			env, fs := newFlakyEnv(t)
			env.setupAdmin(t)
			fs.set(method, true)
			c := env.newClient()
			expectInternal(t, c.login(t, adminEmail, adminPassword))
			if c.cookie(sessionCookie) != nil {
				t.Fatal("a failed login must not set a session cookie")
			}
		})
	}
}

// If the session can't be deleted, sign-out reports it and the cookie stays,
// so the user can try again (the session is still valid on the server).
func TestLogoutDatabaseError(t *testing.T) {
	env, fs := newFlakyEnv(t)
	c := env.setupAdmin(t)
	fs.set("DeleteSession", true)
	expectInternal(t, c.do(t, http.MethodPost, "/api/auth/logout", nil))
	if c.cookie(sessionCookie) == nil {
		t.Fatal("the cookie must stay when the session wasn't deleted")
	}
	fs.set("DeleteSession", false)
	expectStatus(t, c.do(t, http.MethodGet, "/api/auth/me", nil), http.StatusOK)
	expectStatus(t, c.do(t, http.MethodPost, "/api/auth/logout", nil), http.StatusNoContent)
	expectError(t, c.do(t, http.MethodGet, "/api/auth/me", nil), http.StatusUnauthorized, "unauthenticated")
}

// A database error while reading the session is a 500, not "signed out":
// the cookie stays, and the next request works again.
func TestSessionLoadDatabaseError(t *testing.T) {
	env, fs := newFlakyEnv(t)
	c := env.setupAdmin(t)
	fs.set("UserBySession", true)
	expectInternal(t, c.do(t, http.MethodGet, "/api/auth/me", nil))
	if c.cookie(sessionCookie) == nil {
		t.Fatal("a database error must not clear the session cookie")
	}
	fs.set("UserBySession", false)
	expectStatus(t, c.do(t, http.MethodGet, "/api/auth/me", nil), http.StatusOK)
}

func TestRegistrationStatusDatabaseError(t *testing.T) {
	env, fs := newFlakyEnv(t)
	fs.set("RegistrationOpen", true)
	expectInternal(t, env.newClient().do(t, http.MethodGet, "/api/registration", nil))
}

func TestSetRegistrationDatabaseError(t *testing.T) {
	env, fs := newFlakyEnv(t)
	admin := env.setupAdmin(t)
	fs.set("SetRegistrationOpen", true)
	expectInternal(t, admin.do(t, http.MethodPut, "/api/admin/registration", map[string]bool{"open": true}))
	fs.set("SetRegistrationOpen", false)
	if registrationOpen(t, admin) {
		t.Fatal("a failed change must leave registration closed")
	}
}

func TestRegisterDatabaseErrors(t *testing.T) {
	for _, method := range []string{"RegistrationOpen", "RegisterUser", "CreateSession"} {
		t.Run(method, func(t *testing.T) {
			env, fs := newFlakyEnv(t)
			setRegistration(t, env.setupAdmin(t), true)
			fs.set(method, true)
			c := env.newClient()
			expectInternal(t, c.do(t, http.MethodPost, "/api/register", anna))
			if c.cookie(sessionCookie) != nil {
				t.Fatal("a failed sign-up must not set a session cookie")
			}
			fs.set(method, false)
			if method == "RegisterUser" {
				// Nothing was created, so the same sign-up works once the database is back.
				expectStatus(t, c.do(t, http.MethodPost, "/api/register", anna), http.StatusCreated)
			}
		})
	}
}

// A failed save answers 500 and changes nothing; the same request works once the database is back.
func TestUpdateMeDatabaseError(t *testing.T) {
	env, fs := newFlakyEnv(t)
	c := env.setupAdmin(t)
	fs.set("UpdateProfile", true)
	expectInternal(t, c.do(t, http.MethodPatch, "/api/me", map[string]string{"displayName": "Victor", "theme": "dark"}))
	var u userBody
	decode(t, c.do(t, http.MethodGet, "/api/auth/me", nil), &u)
	if u.DisplayName != "" || u.Preferences.Theme != "system" {
		t.Fatalf("a failed save must change nothing: %+v", u)
	}
	fs.set("UpdateProfile", false)
	expectStatus(t, c.do(t, http.MethodPatch, "/api/me", map[string]string{"displayName": "Victor"}), http.StatusOK)
}
