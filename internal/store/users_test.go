package store

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

var testNow = time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

func TestFirstAdminOnlyOnce(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()

	has, err := s.HasUsers(ctx)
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
	if has, _ := s.HasUsers(ctx); !has {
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
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("users = %d err=%v, want 1", count, err)
	}
}

func TestCreateUser(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	u, err := s.CreateUser(ctx, "anna@example.com", "hash", RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	if u.Role != RoleUser || u.Email != "anna@example.com" || u.DisplayName != "" || u.PasswordHash != "hash" || u.ID == 0 || u.CreatedAt.IsZero() {
		t.Fatalf("unexpected user: %+v", u)
	}
	if got, err := s.UserByEmail(ctx, "anna@example.com"); err != nil || got != u {
		t.Fatalf("UserByEmail: %+v %v", got, err)
	}
	if _, err := s.CreateUser(ctx, "anna@example.com", "other", RoleUser); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("same e-mail: err = %v, want ErrEmailTaken", err)
	}
	// An administrator's address is taken too.
	if _, err := s.CreateUser(ctx, "victor@example.com", "hash", RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateUser(ctx, "victor@example.com", "hash", RoleUser); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("admin's e-mail: err = %v, want ErrEmailTaken", err)
	}
	// A role the table doesn't know is a plain database error, not "taken".
	if _, err := s.CreateUser(ctx, "x@example.com", "hash", Role("root")); err == nil || errors.Is(err, ErrEmailTaken) {
		t.Fatalf("unknown role: err = %v", err)
	}
}

func TestUserLookups(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	u, err := s.CreateFirstAdmin(ctx, "victor@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	byEmail, err := s.UserByEmail(ctx, "victor@example.com")
	if err != nil || byEmail != u {
		t.Fatalf("UserByEmail: %+v %v", byEmail, err)
	}
	byID, err := s.UserByID(ctx, u.ID)
	if err != nil || byID != u {
		t.Fatalf("UserByID: %+v %v", byID, err)
	}
	if _, err := s.UserByEmail(ctx, "nobody@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown e-mail: err = %v", err)
	}
	if _, err := s.UserByID(ctx, u.ID+1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown id: err = %v", err)
	}
}

// E-mails are stored lower-case (the HTTP layer normalizes them, and its
// tests check that sign-in ignores case); the database refuses a second
// account with the same address and an unknown role.
func TestUserConstraints(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	if _, err := s.CreateFirstAdmin(ctx, "victor@example.com", "hash"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO users (email, password_hash, role) VALUES ('victor@example.com', 'h', 'user')`); err == nil {
		t.Fatal("the same e-mail twice must be refused by the database")
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO users (email, password_hash, role) VALUES ('x@example.com', 'h', 'root')`); err == nil {
		t.Fatal("an unknown role must be refused by the database (CHECK)")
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
	if err := s.CreateSession(ctx, "h1", u.ID, now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, err := s.UserBySession(ctx, "h1", now.Add(30*time.Minute))
	if err != nil || got.ID != u.ID || got.Email != u.Email {
		t.Fatalf("live session: %+v %v", got, err)
	}
	if _, err := s.UserBySession(ctx, "h1", now.Add(time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("session at its expiry moment: err = %v, want ErrNotFound", err)
	}
	if _, err := s.UserBySession(ctx, "h1", now.Add(2*time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired session: err = %v, want ErrNotFound", err)
	}
	if _, err := s.UserBySession(ctx, "nope", now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown session: err = %v", err)
	}

	// Time zones don't matter: a session made with a non-UTC clock expires at the same instant.
	zone := time.FixedZone("test", 5*3600)
	if err := s.CreateSession(ctx, "h2", u.ID, now.In(zone), now.Add(time.Hour).In(zone)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UserBySession(ctx, "h2", now.Add(59*time.Minute)); err != nil {
		t.Fatalf("h2 before expiry: %v", err)
	}
	if _, err := s.UserBySession(ctx, "h2", now.Add(61*time.Minute)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("h2 after expiry: err = %v", err)
	}
}

func TestDeleteSession(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	u, _ := s.CreateFirstAdmin(ctx, "victor@example.com", "hash")
	for _, id := range []string{"a", "b"} {
		if err := s.CreateSession(ctx, id, u.ID, testNow, testNow.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DeleteSession(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UserBySession(ctx, "a", testNow); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted session: err = %v", err)
	}
	if _, err := s.UserBySession(ctx, "b", testNow); err != nil {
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
		if err := s.CreateSession(ctx, id, u.ID, testNow, testNow.Add(ttl)); err != nil {
			t.Fatal(err)
		}
	}
	later := testNow.Add(3 * time.Hour)
	n, err := s.DeleteExpiredSessions(ctx, later)
	if err != nil || n != 2 {
		t.Fatalf("cleanup: n=%d err=%v, want 2", n, err)
	}
	if _, err := s.UserBySession(ctx, "live", later); err != nil {
		t.Fatalf("live session must survive: %v", err)
	}
}

func TestDeletingUserDeletesSessions(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	u, _ := s.CreateFirstAdmin(ctx, "victor@example.com", "hash")
	if err := s.CreateSession(ctx, "h1", u.ID, testNow, testNow.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, u.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sessions`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("sessions left = %d err=%v, want 0 (ON DELETE CASCADE)", n, err)
	}
	// A session for a user that doesn't exist is refused (foreign keys are on).
	if err := s.CreateSession(ctx, "h2", 999, testNow, testNow.Add(time.Hour)); err == nil {
		t.Fatal("session for a missing user must be refused")
	}
}

func TestRegisterUserOnlyWhileOpen(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	if _, err := s.RegisterUser(ctx, "anna@example.com", "hash"); !errors.Is(err, ErrRegistrationClosed) {
		t.Fatalf("closed by default: err = %v, want ErrRegistrationClosed", err)
	}
	if err := s.SetRegistrationOpen(ctx, true); err != nil {
		t.Fatal(err)
	}
	u, err := s.RegisterUser(ctx, "anna@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if u.Role != RoleUser || u.Email != "anna@example.com" {
		t.Fatalf("user = %+v", u)
	}
	if _, err := s.RegisterUser(ctx, "anna@example.com", "hash"); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("same e-mail: err = %v, want ErrEmailTaken", err)
	}
	// Closing stops a sign-up that was already admitted by the handler's early check.
	if err := s.SetRegistrationOpen(ctx, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RegisterUser(ctx, "boris@example.com", "hash"); !errors.Is(err, ErrRegistrationClosed) {
		t.Fatalf("after closing: err = %v, want ErrRegistrationClosed", err)
	}
	if _, err := s.UserByEmail(ctx, "boris@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no account may be created after closing: err = %v", err)
	}
}
