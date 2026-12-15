package server

import (
	"context"
	"errors"
	"fmt"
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

func (f *flakyStore) HasAccounts(ctx context.Context) (bool, error) {
	if f.failing("HasAccounts") {
		return false, errDiskOnFire
	}
	return f.DataStore.HasAccounts(ctx)
}

func (f *flakyStore) CreateFirstAdmin(ctx context.Context, email, hash string) (store.Account, error) {
	if f.failing("CreateFirstAdmin") {
		return store.Account{}, errDiskOnFire
	}
	return f.DataStore.CreateFirstAdmin(ctx, email, hash)
}

func (f *flakyStore) RegisterAccount(ctx context.Context, email, hash string) (store.Account, error) {
	if f.failing("RegisterAccount") {
		return store.Account{}, errDiskOnFire
	}
	return f.DataStore.RegisterAccount(ctx, email, hash)
}

func (f *flakyStore) UpdateProfile(ctx context.Context, accountID int64, p store.Profile) (store.Account, error) {
	if f.failing("UpdateProfile") {
		return store.Account{}, errDiskOnFire
	}
	return f.DataStore.UpdateProfile(ctx, accountID, p)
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

func (f *flakyStore) AccountByEmail(ctx context.Context, email string) (store.Account, error) {
	if f.failing("UserByEmail") {
		return store.Account{}, errDiskOnFire
	}
	return f.DataStore.AccountByEmail(ctx, email)
}

func (f *flakyStore) CreateSession(ctx context.Context, tokenHash string, accountID int64, passwordHash string, now, expires time.Time) error {
	if f.failing("CreateSession") {
		return errDiskOnFire
	}
	return f.DataStore.CreateSession(ctx, tokenHash, accountID, passwordHash, now, expires)
}

func (f *flakyStore) AccountBySession(ctx context.Context, tokenHash string, now time.Time) (store.Account, error) {
	if f.failing("UserBySession") {
		return store.Account{}, errDiskOnFire
	}
	return f.DataStore.AccountBySession(ctx, tokenHash, now)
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

func (f *flakyStore) GetMDBListKey(ctx context.Context) (store.MDBListKey, bool, error) {
	if f.failing("GetMDBListKey") {
		return store.MDBListKey{}, false, errDiskOnFire
	}
	return f.DataStore.GetMDBListKey(ctx)
}

func (f *flakyStore) SetMDBListKey(ctx context.Context, k store.MDBListKey) error {
	if f.failing("SetMDBListKey") {
		return errDiskOnFire
	}
	return f.DataStore.SetMDBListKey(ctx, k)
}

func (f *flakyStore) DeleteMDBListKey(ctx context.Context) error {
	if f.failing("DeleteMDBListKey") {
		return errDiskOnFire
	}
	return f.DataStore.DeleteMDBListKey(ctx)
}

func (f *flakyStore) SearchTitles(ctx context.Context, accountID int64, query string, limit int, typ string) ([]store.SearchHit, error) {
	if f.failing("SearchTitles") {
		return nil, errDiskOnFire
	}
	return f.DataStore.SearchTitles(ctx, accountID, query, limit, typ)
}

func (f *flakyStore) LookupTMDB(ctx context.Context, accountID int64, typ string, tmdbIDs []int) (map[int]store.KnownTMDB, error) {
	if f.failing("LookupTMDB") {
		return nil, errDiskOnFire
	}
	return f.DataStore.LookupTMDB(ctx, accountID, typ, tmdbIDs)
}

func (f *flakyStore) TitleByTMDB(ctx context.Context, typ string, tmdbID int) (store.Title, error) {
	if f.failing("TitleByTMDB") {
		return store.Title{}, errDiskOnFire
	}
	return f.DataStore.TitleByTMDB(ctx, typ, tmdbID)
}

func (f *flakyStore) TitleByPublicID(ctx context.Context, publicID string) (store.Title, error) {
	if f.failing("TitleByPublicID") {
		return store.Title{}, errDiskOnFire
	}
	return f.DataStore.TitleByPublicID(ctx, publicID)
}

func (f *flakyStore) ImportTitle(ctx context.Context, t store.Title, credits []store.CreditInput, now time.Time) (store.Title, error) {
	if f.failing("ImportTitle") {
		return store.Title{}, errDiskOnFire
	}
	return f.DataStore.ImportTitle(ctx, t, credits, now)
}

func (f *flakyStore) CreditsOf(ctx context.Context, titleID int64) ([]store.CreditRow, error) {
	if f.failing("CreditsOf") {
		return nil, errDiskOnFire
	}
	return f.DataStore.CreditsOf(ctx, titleID)
}

func (f *flakyStore) AddLibraryEntry(ctx context.Context, accountID, titleID int64, status string, now time.Time) (store.LibraryEntry, bool, error) {
	if f.failing("AddLibraryEntry") {
		return store.LibraryEntry{}, false, errDiskOnFire
	}
	return f.DataStore.AddLibraryEntry(ctx, accountID, titleID, status, now)
}

func (f *flakyStore) LibraryEntryFor(ctx context.Context, accountID, titleID int64) (store.LibraryEntry, error) {
	if f.failing("LibraryEntryFor") {
		return store.LibraryEntry{}, errDiskOnFire
	}
	return f.DataStore.LibraryEntryFor(ctx, accountID, titleID)
}

func (f *flakyStore) LibraryEntries(ctx context.Context, accountID int64, typ string) ([]store.LibraryItem, error) {
	if f.failing("LibraryEntries") {
		return nil, errDiskOnFire
	}
	return f.DataStore.LibraryEntries(ctx, accountID, typ)
}

func (f *flakyStore) UpdateLibraryEntry(ctx context.Context, accountID, titleID int64, p store.LibraryEntryPatch, now time.Time) (store.LibraryEntry, error) {
	if f.failing("UpdateLibraryEntry") {
		return store.LibraryEntry{}, errDiskOnFire
	}
	return f.DataStore.UpdateLibraryEntry(ctx, accountID, titleID, p, now)
}

func (f *flakyStore) DeleteLibraryEntry(ctx context.Context, accountID, titleID int64, now time.Time) (store.LibraryEntry, error) {
	if f.failing("DeleteLibraryEntry") {
		return store.LibraryEntry{}, errDiskOnFire
	}
	return f.DataStore.DeleteLibraryEntry(ctx, accountID, titleID, now)
}

func (f *flakyStore) PutLibraryEntry(ctx context.Context, e store.LibraryEntry) (store.LibraryEntry, error) {
	if f.failing("PutLibraryEntry") {
		return store.LibraryEntry{}, errDiskOnFire
	}
	return f.DataStore.PutLibraryEntry(ctx, e)
}

func (f *flakyStore) TitleByID(ctx context.Context, id int64) (store.Title, error) {
	if f.failing("TitleByID") {
		return store.Title{}, errDiskOnFire
	}
	return f.DataStore.TitleByID(ctx, id)
}

func (f *flakyStore) SetPosterChoice(ctx context.Context, accountID, titleID int64, lang, path string, now time.Time) (string, error) {
	if f.failing("SetPosterChoice") {
		return "", errDiskOnFire
	}
	return f.DataStore.SetPosterChoice(ctx, accountID, titleID, lang, path, now)
}

func (f *flakyStore) ClearPosterChoice(ctx context.Context, accountID, titleID int64, lang string) (string, error) {
	if f.failing("ClearPosterChoice") {
		return "", errDiskOnFire
	}
	return f.DataStore.ClearPosterChoice(ctx, accountID, titleID, lang)
}

func (f *flakyStore) ApplyPosterChoices(ctx context.Context, accountID int64, titles []store.Title) error {
	if f.failing("ApplyPosterChoices") {
		return errDiskOnFire
	}
	return f.DataStore.ApplyPosterChoices(ctx, accountID, titles)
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
	fs.set("HasAccounts", true)
	expectInternal(t, env.newClient().do(t, http.MethodGet, "/api/setup", nil))
}

func TestSetupDatabaseErrors(t *testing.T) {
	for _, method := range []string{"HasAccounts", "CreateFirstAdmin"} {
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
	expectStatus(t, c.do(t, http.MethodGet, "/api/me", nil), http.StatusOK)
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
	expectStatus(t, c.do(t, http.MethodGet, "/api/me", nil), http.StatusOK)
	expectStatus(t, c.do(t, http.MethodPost, "/api/auth/logout", nil), http.StatusNoContent)
	expectError(t, c.do(t, http.MethodGet, "/api/me", nil), http.StatusUnauthorized, "unauthenticated")
}

// A database error while reading the session is a 500, not "signed out":
// the cookie stays, and the next request works again.
func TestSessionLoadDatabaseError(t *testing.T) {
	env, fs := newFlakyEnv(t)
	c := env.setupAdmin(t)
	fs.set("UserBySession", true)
	expectInternal(t, c.do(t, http.MethodGet, "/api/me", nil))
	if c.cookie(sessionCookie) == nil {
		t.Fatal("a database error must not clear the session cookie")
	}
	fs.set("UserBySession", false)
	expectStatus(t, c.do(t, http.MethodGet, "/api/me", nil), http.StatusOK)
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
	for _, method := range []string{"RegistrationOpen", "RegisterAccount", "CreateSession"} {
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
			if method == "RegisterAccount" {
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
	var u accountBody
	decode(t, c.do(t, http.MethodGet, "/api/me", nil), &u)
	if u.DisplayName != "" || u.Preferences.Theme != "system" {
		t.Fatalf("a failed save must change nothing: %+v", u)
	}
	fs.set("UpdateProfile", false)
	expectStatus(t, c.do(t, http.MethodPatch, "/api/me", map[string]string{"displayName": "Victor"}), http.StatusOK)
}

// movieClient is a signed-in user of a flaky server that has a working TMDB key.
func movieClient(t *testing.T) (*testEnv, *flakyStore, *client) {
	t.Helper()
	env, fs := newFlakyEnv(t)
	admin := env.setupAdmin(t)
	setRegistration(t, admin, true)
	withMovieKey(t, admin)
	return env, fs, env.registerAccount(t, annaEmail, annaPassword)
}

func TestSearchDatabaseErrors(t *testing.T) {
	const path = "/api/search/sections?q=inter"
	// The catalog's search failing is the server's fault.
	t.Run("SearchTitles", func(t *testing.T) {
		_, fs, account := movieClient(t)
		fs.set("SearchTitles", true)
		expectInternal(t, account.do(t, http.MethodGet, path, nil))
		fs.set("SearchTitles", false)
		expectStatus(t, account.do(t, http.MethodGet, path, nil), http.StatusOK)
	})
	// The key can't be read: TMDB isn't searched, the catalog's answer says "failed".
	t.Run("GetTMDBKey", func(t *testing.T) {
		_, fs, account := movieClient(t)
		fs.set("GetTMDBKey", true)
		if b := searchPath(t, account, path); b.TMDB == nil || *b.TMDB != "failed" {
			t.Fatalf("tmdb: %+v", b.TMDB)
		}
		fs.set("GetTMDBKey", false)
		if b := searchPath(t, account, path); b.TMDB == nil || *b.TMDB != "ok" {
			t.Fatalf("tmdb: %+v", b.TMDB)
		}
	})
	// Matching TMDB's results with the catalog fails: the server's fault.
	t.Run("LookupTMDB", func(t *testing.T) {
		_, fs, account := movieClient(t)
		fs.set("LookupTMDB", true)
		expectInternal(t, account.do(t, http.MethodGet, path, nil))
		fs.set("LookupTMDB", false)
		expectStatus(t, account.do(t, http.MethodGet, path, nil), http.StatusOK)
	})
}

func TestPreviewDatabaseErrors(t *testing.T) {
	// A movie that is not in the catalog yet: looking it up, or reading the key, fails.
	for _, method := range []string{"TitleByPublicID", "TitleByTMDB", "GetTMDBKey"} {
		t.Run(method, func(t *testing.T) {
			_, fs, account := movieClient(t)
			fs.set(method, true)
			expectInternal(t, account.do(t, http.MethodGet, "/api/movies/"+pidOf(157336), nil))
			fs.set(method, false)
			expectStatus(t, account.do(t, http.MethodGet, "/api/movies/"+pidOf(157336), nil), http.StatusOK)
		})
	}
	// A movie in the catalog: the user's status can't be read.
	t.Run("LibraryEntryFor", func(t *testing.T) {
		_, fs, account := movieClient(t)
		addToLibrary(t, account, 157336, "planning", http.StatusCreated)
		fs.set("LibraryEntryFor", true)
		expectInternal(t, account.do(t, http.MethodGet, "/api/movies/"+pidOf(157336), nil))
		fs.set("LibraryEntryFor", false)
		expectStatus(t, account.do(t, http.MethodGet, "/api/movies/"+pidOf(157336), nil), http.StatusOK)
	})
}

// A failed add changes nothing; the same request works once the database is back.
func TestAddDatabaseErrors(t *testing.T) {
	for _, method := range []string{"TitleByPublicID", "TitleByTMDB", "GetTMDBKey", "ImportTitle", "AddLibraryEntry"} {
		t.Run(method, func(t *testing.T) {
			_, fs, account := movieClient(t)
			fs.set(method, true)
			expectInternal(t, account.do(t, http.MethodPost, "/api/library", map[string]any{"id": pidOf(157336), "status": "planning"}))
			fs.set(method, false)
			if l := inLibrary(t, account, "en"); len(l) != 0 {
				t.Fatalf("a failed add must not change the library: %+v", l)
			}
			addToLibrary(t, account, 157336, "planning", http.StatusCreated)
		})
	}
}

func TestLibraryDatabaseError(t *testing.T) {
	_, fs, account := movieClient(t)
	fs.set("LibraryEntries", true)
	expectInternal(t, account.do(t, http.MethodGet, "/api/library", nil))
	fs.set("LibraryEntries", false)
	expectStatus(t, account.do(t, http.MethodGet, "/api/library", nil), http.StatusOK)
}

// Changing, removing and restoring an entry: a failed request changes nothing,
// and the same request works once the database is back.
func TestEntryDatabaseErrors(t *testing.T) {
	update := func(account *client, id string) *http.Response {
		return account.do(t, http.MethodPatch, fmt.Sprintf("/api/library/%s", id), map[string]any{"rating": 8})
	}
	t.Run("UpdateLibraryEntry", func(t *testing.T) {
		_, fs, account := movieClient(t)
		m := addToLibrary(t, account, 157336, "completed", http.StatusCreated) // a planned movie can't be rated
		fs.set("UpdateLibraryEntry", true)
		expectInternal(t, update(account, m.ID))
		fs.set("UpdateLibraryEntry", false)
		if l := inLibrary(t, account, "en"); l[0].Entry.Rating != nil {
			t.Fatalf("a failed update must not change the entry: %+v", l[0])
		}
		expectStatus(t, update(account, m.ID), http.StatusOK)
	})
	t.Run("DeleteLibraryEntry", func(t *testing.T) {
		_, fs, account := movieClient(t)
		m := addToLibrary(t, account, 157336, "planning", http.StatusCreated)
		fs.set("DeleteLibraryEntry", true)
		expectInternal(t, account.do(t, http.MethodDelete, fmt.Sprintf("/api/library/%s", m.ID), nil))
		fs.set("DeleteLibraryEntry", false)
		if l := inLibrary(t, account, "en"); len(l) != 1 {
			t.Fatalf("a failed removal must keep the entry: %+v", l)
		}
		expectStatus(t, account.do(t, http.MethodDelete, fmt.Sprintf("/api/library/%s", m.ID), nil), http.StatusOK)
	})
	for _, method := range []string{"TitleByID", "PutLibraryEntry"} {
		t.Run(method, func(t *testing.T) {
			_, fs, account := movieClient(t)
			m := addToLibrary(t, account, 157336, "planning", http.StatusCreated)
			body := map[string]any{"status": "completed"}
			path := fmt.Sprintf("/api/library/%s", m.ID)
			expectStatus(t, account.do(t, http.MethodDelete, path, nil), http.StatusOK)
			fs.set(method, true)
			expectInternal(t, account.do(t, http.MethodPost, path+"/restore", body))
			fs.set(method, false)
			if l := inLibrary(t, account, "en"); len(l) != 0 {
				t.Fatalf("a failed restore must not add the entry: %+v", l)
			}
			expectStatus(t, account.do(t, http.MethodPost, path+"/restore", body), http.StatusCreated)
		})
	}
}

// The poster endpoints: a failed request changes nothing, and the same request
// works once the database is back.
func TestPosterDatabaseErrors(t *testing.T) {
	t.Run("posters list", func(t *testing.T) {
		for _, method := range []string{"LibraryEntryFor", "TitleByID", "GetTMDBKey", "ApplyPosterChoices"} {
			t.Run(method, func(t *testing.T) {
				_, fs, account := movieClient(t)
				m := addEN(t, account, 157336)
				path := fmt.Sprintf("/api/library/%s/posters?lang=en", m.ID)
				fs.set(method, true)
				expectInternal(t, account.do(t, http.MethodGet, path, nil))
				fs.set(method, false)
				expectStatus(t, account.do(t, http.MethodGet, path, nil), http.StatusOK)
			})
		}
	})
	t.Run("set poster", func(t *testing.T) {
		for _, method := range []string{"LibraryEntryFor", "TitleByID", "SetPosterChoice"} {
			t.Run(method, func(t *testing.T) {
				_, fs, account := movieClient(t)
				m := addEN(t, account, 157336)
				fs.set(method, true)
				expectInternal(t, account.do(t, http.MethodPut, fmt.Sprintf("/api/library/%s/poster?lang=en", m.ID), map[string]any{"path": "/interstellar-en-2.jpg"}))
				fs.set(method, false)
				if d := details(t, account, 157336, "en"); d.PosterCustom {
					t.Fatalf("a failed save must change nothing: %+v", d)
				}
				setPoster(t, account, m.ID, "en", "/interstellar-en-2.jpg")
			})
		}
	})
	t.Run("clear poster", func(t *testing.T) {
		_, fs, account := movieClient(t)
		m := addEN(t, account, 157336)
		setPoster(t, account, m.ID, "en", "/interstellar-en-2.jpg")
		fs.set("ClearPosterChoice", true)
		expectInternal(t, account.do(t, http.MethodPut, fmt.Sprintf("/api/library/%s/poster?lang=en", m.ID), map[string]any{"path": nil}))
		fs.set("ClearPosterChoice", false)
		if d := details(t, account, 157336, "en"); !d.PosterCustom {
			t.Fatalf("a failed clear must keep the choice: %+v", d)
		}
		if got := setPoster(t, account, m.ID, "en", nil); got.PosterCustom {
			t.Fatalf("clear: %+v", got)
		}
	})
	// The choice is applied in one place. Search and the library apply it inside
	// the store itself (not through the wrapper), so only the places where the
	// service calls it can fail here: details and add.
	t.Run("apply in details", func(t *testing.T) {
		_, fs, account := movieClient(t)
		addEN(t, account, 157336)
		fs.set("ApplyPosterChoices", true)
		expectInternal(t, account.do(t, http.MethodGet, "/api/movies/"+pidOf(157336)+"?lang=en", nil))
		fs.set("ApplyPosterChoices", false)
		expectStatus(t, account.do(t, http.MethodGet, "/api/movies/"+pidOf(157336)+"?lang=en", nil), http.StatusOK)
	})
	t.Run("apply in add", func(t *testing.T) {
		_, fs, account := movieClient(t)
		fs.set("ApplyPosterChoices", true)
		// The entry is saved, so the add succeeds (with the default poster) even
		// though the user's own poster could not be applied.
		resp := account.do(t, http.MethodPost, "/api/library?lang=en", map[string]any{"id": pidOf(157336), "status": "planning"})
		expectStatus(t, resp, http.StatusCreated)
		fs.set("ApplyPosterChoices", false)
		if d := details(t, account, 157336, "en"); d.PosterPath == "" {
			t.Fatalf("the movie must still show its default poster: %+v", d)
		}
		if got := libraryPoster(t, account, "en"); got != "/interstellar.jpg" {
			t.Fatalf("the entry must be in the user's library with the default poster, got %q", got)
		}
	})
}

func (f *flakyStore) MediaUnmatchedCount(ctx context.Context, accountID int64) (int, error) {
	if f.failing("MediaUnmatchedCount") {
		return 0, errDiskOnFire
	}
	return f.DataStore.MediaUnmatchedCount(ctx, accountID)
}

func (f *flakyStore) UnmatchedMediaServerItems(ctx context.Context, accountID int64) ([]store.UnmatchedMediaServerItem, int, error) {
	if f.failing("UnmatchedMediaServerItems") {
		return nil, 0, errDiskOnFire
	}
	return f.DataStore.UnmatchedMediaServerItems(ctx, accountID)
}
