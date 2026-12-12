package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

var testNow = time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

func TestFirstAdminOnlyOnce(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()

	has, err := s.HasAccounts(ctx)
	if err != nil || has {
		t.Fatalf("fresh db: has=%v err=%v", has, err)
	}
	u, err := s.CreateFirstAdmin(ctx, "victor@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if u.Role != RoleAdmin || u.Email != "victor@example.com" || u.DisplayName != "" || u.PasswordHash != "hash" || u.ID == 0 || u.CreatedAt.IsZero() {
		t.Fatalf("unexpected admin: %+v", u)
	}
	if _, err := s.CreateFirstAdmin(ctx, "eve@example.com", "hash"); !errors.Is(err, ErrAlreadySetUp) {
		t.Fatalf("second admin: err = %v, want ErrAlreadySetUp", err)
	}
	if has, _ := s.HasAccounts(ctx); !has {
		t.Fatal("HasUsers must be true after setup")
	}
}

// The "only if there are no users" check is part of the INSERT, so many
// simultaneous setups produce exactly one administrator.
func TestFirstAdminConcurrent(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	const n = 20
	var wg sync.WaitGroup
	var mu sync.Mutex
	won, lost := 0, 0
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.CreateFirstAdmin(ctx, fmt.Sprintf("user%d@example.com", i), "hash")
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				won++
			case errors.Is(err, ErrAlreadySetUp):
				lost++
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()
	if won != 1 || lost != n-1 {
		t.Fatalf("won=%d lost=%d, want 1 and %d", won, lost, n-1)
	}
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM accounts`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("users = %d err=%v, want 1", count, err)
	}
}

func TestCreateAccount(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	u, err := s.CreateAccount(ctx, "anna@example.com", "hash", RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	if u.Role != RoleUser || u.Email != "anna@example.com" || u.DisplayName != "" || u.PasswordHash != "hash" || u.ID == 0 || u.CreatedAt.IsZero() {
		t.Fatalf("unexpected user: %+v", u)
	}
	if got, err := s.AccountByEmail(ctx, "anna@example.com"); err != nil || !reflect.DeepEqual(got, u) {
		t.Fatalf("UserByEmail: %+v %v", got, err)
	}
	if _, err := s.CreateAccount(ctx, "anna@example.com", "other", RoleUser); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("same e-mail: err = %v, want ErrEmailTaken", err)
	}
	// An administrator's address is taken too.
	if _, err := s.CreateAccount(ctx, "victor@example.com", "hash", RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAccount(ctx, "victor@example.com", "hash", RoleUser); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("admin's e-mail: err = %v, want ErrEmailTaken", err)
	}
	// A role the table doesn't know is a plain database error, not "taken".
	if _, err := s.CreateAccount(ctx, "x@example.com", "hash", Role("root")); err == nil || errors.Is(err, ErrEmailTaken) {
		t.Fatalf("unknown role: err = %v", err)
	}
}

func TestAccountLookups(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	u, err := s.CreateFirstAdmin(ctx, "victor@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	byEmail, err := s.AccountByEmail(ctx, "victor@example.com")
	if err != nil || !reflect.DeepEqual(byEmail, u) {
		t.Fatalf("UserByEmail: %+v %v", byEmail, err)
	}
	byID, err := s.AccountByID(ctx, u.ID)
	if err != nil || !reflect.DeepEqual(byID, u) {
		t.Fatalf("UserByID: %+v %v", byID, err)
	}
	if _, err := s.AccountByEmail(ctx, "nobody@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown e-mail: err = %v", err)
	}
	if _, err := s.AccountByID(ctx, u.ID+1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown id: err = %v", err)
	}
}

// E-mails are stored lower-case (the HTTP layer normalizes them, and its
// tests check that sign-in ignores case); the database refuses a second
// account with the same address and an unknown role.
func TestAccountConstraints(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	if _, err := s.CreateFirstAdmin(ctx, "victor@example.com", "hash"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO accounts (email, password_hash, role) VALUES ('victor@example.com', 'h', 'user')`); err == nil {
		t.Fatal("the same e-mail twice must be refused by the database")
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO accounts (email, password_hash, role) VALUES ('x@example.com', 'h', 'root')`); err == nil {
		t.Fatal("an unknown role must be refused by the database (CHECK)")
	}
}

// A device session is a session like a browser's, with the device's name;
// the column refuses an empty or overlong name.
func TestDeviceSessions(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	u, err := s.CreateFirstAdmin(ctx, "victor@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateDeviceSession(ctx, "d1", u.ID, u.PasswordHash, "Android · Pixel 8", testNow, testNow.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, err := s.AccountBySession(ctx, "d1", testNow); err != nil || got.ID != u.ID {
		t.Fatalf("device session: %+v %v", got, err)
	}
	if err := s.CreateSession(ctx, "b1", u.ID, u.PasswordHash, testNow, testNow.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	var device, browser sql.NullString
	if err := s.db.QueryRowContext(ctx, `SELECT (SELECT device FROM sessions WHERE id = 'd1'), (SELECT device FROM sessions WHERE id = 'b1')`).Scan(&device, &browser); err != nil {
		t.Fatal(err)
	}
	if device.String != "Android · Pixel 8" || browser.Valid {
		t.Fatalf("device = %v, browser = %v", device, browser)
	}
	for _, name := range []string{"", strings.Repeat("я", 65)} {
		if err := s.CreateDeviceSession(ctx, "d2", u.ID, u.PasswordHash, name, testNow, testNow.Add(time.Hour)); err == nil {
			t.Fatalf("a name of %d characters was accepted", len([]rune(name)))
		}
	}
	if err := s.CreateDeviceSession(ctx, "d2", u.ID, u.PasswordHash, strings.Repeat("я", 64), testNow, testNow.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
}

func TestSessions(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	u, err := s.CreateFirstAdmin(ctx, "victor@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	now := testNow
	if err := s.CreateSession(ctx, "h1", u.ID, u.PasswordHash, now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, err := s.AccountBySession(ctx, "h1", now.Add(30*time.Minute))
	if err != nil || got.ID != u.ID || got.Email != u.Email {
		t.Fatalf("live session: %+v %v", got, err)
	}
	if _, err := s.AccountBySession(ctx, "h1", now.Add(time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("session at its expiry moment: err = %v, want ErrNotFound", err)
	}
	if _, err := s.AccountBySession(ctx, "h1", now.Add(2*time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired session: err = %v, want ErrNotFound", err)
	}
	if _, err := s.AccountBySession(ctx, "nope", now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown session: err = %v", err)
	}

	// Time zones don't matter: a session made with a non-UTC clock expires at the same instant.
	zone := time.FixedZone("test", 5*3600)
	if err := s.CreateSession(ctx, "h2", u.ID, u.PasswordHash, now.In(zone), now.Add(time.Hour).In(zone)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AccountBySession(ctx, "h2", now.Add(59*time.Minute)); err != nil {
		t.Fatalf("h2 before expiry: %v", err)
	}
	if _, err := s.AccountBySession(ctx, "h2", now.Add(61*time.Minute)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("h2 after expiry: err = %v", err)
	}
}

func TestDeleteSession(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	u, _ := s.CreateFirstAdmin(ctx, "victor@example.com", "hash")
	for _, id := range []string{"a", "b"} {
		if err := s.CreateSession(ctx, id, u.ID, u.PasswordHash, testNow, testNow.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DeleteSession(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AccountBySession(ctx, "a", testNow); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted session: err = %v", err)
	}
	if _, err := s.AccountBySession(ctx, "b", testNow); err != nil {
		t.Fatalf("other session must stay: %v", err)
	}
	if err := s.DeleteSession(ctx, "missing"); err != nil {
		t.Fatalf("deleting a missing session: %v", err)
	}
}

func TestDeleteExpiredSessions(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	u, _ := s.CreateFirstAdmin(ctx, "victor@example.com", "hash")
	for id, ttl := range map[string]time.Duration{"old1": time.Hour, "old2": 2 * time.Hour, "live": 48 * time.Hour} {
		if err := s.CreateSession(ctx, id, u.ID, u.PasswordHash, testNow, testNow.Add(ttl)); err != nil {
			t.Fatal(err)
		}
	}
	later := testNow.Add(3 * time.Hour)
	n, err := s.DeleteExpiredSessions(ctx, later)
	if err != nil || n != 2 {
		t.Fatalf("cleanup: n=%d err=%v, want 2", n, err)
	}
	if _, err := s.AccountBySession(ctx, "live", later); err != nil {
		t.Fatalf("live session must survive: %v", err)
	}
}

func TestDeletingAccountDeletesSessions(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	u, _ := s.CreateFirstAdmin(ctx, "victor@example.com", "hash")
	if err := s.CreateSession(ctx, "h1", u.ID, u.PasswordHash, testNow, testNow.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM accounts WHERE id = ?`, u.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sessions`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("sessions left = %d err=%v, want 0 (ON DELETE CASCADE)", n, err)
	}
	// A session for a user that doesn't exist is refused (foreign keys are on).
	if err := s.CreateSession(ctx, "h2", 999, "x", testNow, testNow.Add(time.Hour)); err == nil {
		t.Fatal("session for a missing user must be refused")
	}
}

func TestRegisterAccountOnlyWhileOpen(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	if _, err := s.RegisterAccount(ctx, "anna@example.com", "hash"); !errors.Is(err, ErrRegistrationClosed) {
		t.Fatalf("closed by default: err = %v, want ErrRegistrationClosed", err)
	}
	if err := s.SetRegistrationOpen(ctx, true); err != nil {
		t.Fatal(err)
	}
	u, err := s.RegisterAccount(ctx, "anna@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if u.Role != RoleUser || u.Email != "anna@example.com" {
		t.Fatalf("user = %+v", u)
	}
	if _, err := s.RegisterAccount(ctx, "anna@example.com", "hash"); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("same e-mail: err = %v, want ErrEmailTaken", err)
	}
	// Closing stops a sign-up that was already admitted by the handler's early check.
	if err := s.SetRegistrationOpen(ctx, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RegisterAccount(ctx, "boris@example.com", "hash"); !errors.Is(err, ErrRegistrationClosed) {
		t.Fatalf("after closing: err = %v, want ErrRegistrationClosed", err)
	}
	if _, err := s.AccountByEmail(ctx, "boris@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no account may be created after closing: err = %v", err)
	}
}

func TestNewAccountHasDefaultPreferences(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	admin, err := s.CreateFirstAdmin(ctx, "victor@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	account, err := s.CreateAccount(ctx, "anna@example.com", "hash", RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []Account{admin, account} {
		if u.Locale != nil || u.Theme != "system" {
			t.Fatalf("%s: locale=%v theme=%q, want nil and system", u.Email, u.Locale, u.Theme)
		}
	}
}

func str(s string) *string { return &s }

func TestUpdateProfile(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	u, _ := s.CreateFirstAdmin(ctx, "victor@example.com", "hash")
	other, _ := s.CreateAccount(ctx, "anna@example.com", "hash", RoleUser)

	got, err := s.UpdateProfile(ctx, u.ID, Profile{DisplayName: str("Victor")})
	if err != nil || got.DisplayName != "Victor" || got.Locale != nil || got.Theme != "system" {
		t.Fatalf("name only: %+v %v", got, err)
	}
	got, err = s.UpdateProfile(ctx, u.ID, Profile{Locale: str("ru"), Theme: str("dark")})
	if err != nil || got.DisplayName != "Victor" || got.Locale == nil || *got.Locale != "ru" || got.Theme != "dark" {
		t.Fatalf("locale and theme: %+v %v", got, err)
	}
	// An empty name clears it (it is a value, not "leave as it is").
	got, err = s.UpdateProfile(ctx, u.ID, Profile{DisplayName: str("")})
	if err != nil || got.DisplayName != "" || got.Locale == nil || *got.Locale != "ru" {
		t.Fatalf("cleared name: %+v %v", got, err)
	}
	// Nothing given: the account is returned unchanged.
	same, err := s.UpdateProfile(ctx, u.ID, Profile{})
	if err != nil || same.Theme != "dark" || same.Locale == nil || *same.Locale != "ru" {
		t.Fatalf("empty profile: %+v %v", same, err)
	}
	// What was saved is what every read returns, and other accounts are untouched.
	if byID, _ := s.AccountByID(ctx, u.ID); byID.Theme != "dark" || byID.Locale == nil || *byID.Locale != "ru" {
		t.Fatalf("UserByID: %+v", byID)
	}
	if o, _ := s.AccountByID(ctx, other.ID); o.Locale != nil || o.Theme != "system" || o.DisplayName != "" {
		t.Fatalf("another account changed: %+v", o)
	}
	if _, err := s.UpdateProfile(ctx, u.ID+100, Profile{Theme: str("dark")}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown user: err = %v, want ErrNotFound", err)
	}
}

// The session lookup carries the preferences too.
func TestAccountBySessionHasPreferences(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	u, _ := s.CreateFirstAdmin(ctx, "victor@example.com", "hash")
	if err := s.CreateSession(ctx, "h1", u.ID, u.PasswordHash, testNow, testNow.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateProfile(ctx, u.ID, Profile{Locale: str("en"), Theme: str("light")}); err != nil {
		t.Fatal(err)
	}
	got, err := s.AccountBySession(ctx, "h1", testNow)
	if err != nil || got.Locale == nil || *got.Locale != "en" || got.Theme != "light" {
		t.Fatalf("UserBySession: %+v %v", got, err)
	}
}

// The database refuses what the HTTP layer would already have refused.
func TestPreferenceConstraints(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	u, _ := s.CreateFirstAdmin(ctx, "victor@example.com", "hash")
	if _, err := s.UpdateProfile(ctx, u.ID, Profile{Locale: str("de")}); err == nil {
		t.Fatal("an unknown locale must be refused by the database (CHECK)")
	}
	if _, err := s.UpdateProfile(ctx, u.ID, Profile{Theme: str("neon")}); err == nil {
		t.Fatal("an unknown theme must be refused by the database (CHECK)")
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO accounts (email, password_hash, role, theme) VALUES ('a@example.com', 'h', 'user', NULL)`); err == nil {
		t.Fatal("a NULL theme must be refused by the database")
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO accounts (email, password_hash, role, locale) VALUES ('a@example.com', 'h', 'user', 'de')`); err == nil {
		t.Fatal("an unknown locale must be refused by the database (CHECK)")
	}
}
