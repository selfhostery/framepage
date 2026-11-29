package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

func fail(t *testing.T, s *Store, key string, limit int, at time.Time) {
	t.Helper()
	if err := s.RecordLoginFailure(context.Background(), key, limit, at); err != nil {
		t.Fatal(err)
	}
}

func remaining(t *testing.T, s *Store, at time.Time, keys ...string) time.Duration {
	t.Helper()
	d, err := s.LoginLockRemaining(context.Background(), at, keys...)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestLoginMaxAttemptsSetting(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	if n, err := s.LoginMaxAttempts(ctx); err != nil || n != DefaultLoginMaxAttempts {
		t.Fatalf("default: n=%d err=%v", n, err)
	}
	if err := s.SetLoginMaxAttempts(ctx, 8); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.LoginMaxAttempts(ctx); n != 8 {
		t.Fatalf("n = %d, want 8", n)
	}
	// A damaged value falls back to the default instead of disabling the protection.
	if err := s.setSetting(ctx, settingLoginMaxAttempts, "0"); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.LoginMaxAttempts(ctx); n != DefaultLoginMaxAttempts {
		t.Fatalf("damaged value: n = %d", n)
	}
}

func TestLoginFailuresLockAtLimit(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	for i := 0; i < 2; i++ {
		fail(t, s, "email:a@x.org", 3, t0.Add(time.Duration(i)*time.Minute))
		if d := remaining(t, s, t0.Add(time.Duration(i)*time.Minute), "email:a@x.org"); d != 0 {
			t.Fatalf("locked after %d failures: %v", i+1, d)
		}
	}
	lockAt := t0.Add(2 * time.Minute)
	fail(t, s, "email:a@x.org", 3, lockAt)
	if d := remaining(t, s, lockAt, "email:a@x.org"); d != LoginLockDuration {
		t.Fatalf("remaining = %v, want %v", d, LoginLockDuration)
	}
	// Other keys are not affected; the longest lock among several keys wins.
	if d := remaining(t, s, lockAt, "email:b@x.org"); d != 0 {
		t.Fatalf("other key locked: %v", d)
	}
	fail(t, s, "ip:1.2.3.4", 1, lockAt.Add(time.Minute))
	if d := remaining(t, s, lockAt.Add(time.Minute), "email:a@x.org", "ip:1.2.3.4"); d != LoginLockDuration {
		t.Fatalf("longest = %v", d)
	}
	// The lock ends exactly LoginLockDuration after it began.
	if d := remaining(t, s, lockAt.Add(LoginLockDuration), "email:a@x.org"); d != 0 {
		t.Fatalf("still locked at the end: %v", d)
	}
	if d := remaining(t, s, lockAt.Add(LoginLockDuration-time.Second), "email:a@x.org"); d != time.Second {
		t.Fatalf("one second before the end: %v", d)
	}
}

func TestLoginWindowExpiryStartsOver(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	fail(t, s, "email:a@x.org", 3, t0)
	fail(t, s, "email:a@x.org", 3, t0.Add(time.Minute))
	// The third failure comes after the window has passed: it is the first of a new one.
	late := t0.Add(LoginWindow + time.Minute)
	fail(t, s, "email:a@x.org", 3, late)
	if d := remaining(t, s, late, "email:a@x.org"); d != 0 {
		t.Fatalf("locked by failures from different windows: %v", d)
	}
	fail(t, s, "email:a@x.org", 3, late.Add(time.Minute))
	fail(t, s, "email:a@x.org", 3, late.Add(2*time.Minute))
	if d := remaining(t, s, late.Add(2*time.Minute), "email:a@x.org"); d == 0 {
		t.Fatal("three failures in one window must lock")
	}
}

func TestLoginFailuresAfterLockExpiresStartOver(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	for i := 0; i < 3; i++ {
		fail(t, s, "k", 3, t0)
	}
	after := t0.Add(LoginLockDuration + time.Second)
	if d := remaining(t, s, after, "k"); d != 0 {
		t.Fatalf("lock must have ended: %v", d)
	}
	fail(t, s, "k", 3, after) // one new failure, not a straight re-lock
	if d := remaining(t, s, after, "k"); d != 0 {
		t.Fatalf("re-locked by one failure: %v", d)
	}
}

func TestLoginLowerLimitAppliesToNextFailure(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	fail(t, s, "k", 10, t0)
	fail(t, s, "k", 10, t0)
	fail(t, s, "k", 3, t0) // the administrator lowered the limit meanwhile
	if d := remaining(t, s, t0, "k"); d == 0 {
		t.Fatal("the new, lower limit must apply to the existing count")
	}
}

func TestClearLoginAttempts(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		fail(t, s, "email:a@x.org", 3, t0)
		fail(t, s, "ip:1.2.3.4", 12, t0)
	}
	if err := s.ClearLoginAttempts(ctx, "email:a@x.org"); err != nil {
		t.Fatal(err)
	}
	if d := remaining(t, s, t0, "email:a@x.org"); d != 0 {
		t.Fatalf("still locked after clearing: %v", d)
	}
	// After clearing the count starts from zero again.
	fail(t, s, "email:a@x.org", 3, t0)
	fail(t, s, "email:a@x.org", 3, t0)
	if d := remaining(t, s, t0, "email:a@x.org"); d != 0 {
		t.Fatalf("locked by 2 failures: %v", d)
	}
	// Clearing a missing key is not an error; other keys are untouched.
	if err := s.ClearLoginAttempts(ctx, "email:none@x.org"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT failures FROM login_attempts WHERE key = 'ip:1.2.3.4'`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("ip counter = %d err=%v, want 3", n, err)
	}
}

func TestDeleteExpiredLoginAttempts(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	fail(t, s, "old", 3, t0)                        // window over, never locked
	fail(t, s, "recent", 3, t0.Add(10*time.Minute)) // window still open
	for i := 0; i < 3; i++ {
		fail(t, s, "locked", 3, t0.Add(10*time.Minute)) // locked until t0+25m
	}
	now := t0.Add(20 * time.Minute)
	n, err := s.DeleteExpiredLoginAttempts(ctx, now)
	if err != nil || n != 1 {
		t.Fatalf("deleted %d err=%v, want 1 (old)", n, err)
	}
	// Once the lock has ended and the window has passed, the locked row goes too.
	n, err = s.DeleteExpiredLoginAttempts(ctx, t0.Add(10*time.Minute+LoginLockDuration+time.Second))
	if err != nil || n != 2 {
		t.Fatalf("deleted %d err=%v, want 2", n, err)
	}
}

func TestReserveLoginAttempt(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	key := "email:anna@example.com"
	// Three attempts are let through; the third reaches the limit and locks.
	for i := 1; i <= 3; i++ {
		ok, err := s.ReserveLoginAttempt(ctx, key, 3, now)
		if err != nil || !ok {
			t.Fatalf("attempt %d: ok=%v err=%v", i, ok, err)
		}
	}
	// Locked: refused, and nothing more is counted.
	ok, err := s.ReserveLoginAttempt(ctx, key, 3, now.Add(time.Second))
	if err != nil || ok {
		t.Fatalf("while locked: ok=%v err=%v, want refused", ok, err)
	}
	if d, _ := s.LoginLockRemaining(ctx, now, key); d != LoginLockDuration {
		t.Fatalf("lock = %v, want %v (not extended by refused attempts)", d, LoginLockDuration)
	}
	// After the lock a new window starts.
	ok, err = s.ReserveLoginAttempt(ctx, key, 3, now.Add(LoginLockDuration+time.Second))
	if err != nil || !ok {
		t.Fatalf("after the lock: ok=%v err=%v", ok, err)
	}
}

func TestReleaseLoginAttempt(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	key := "ip:192.0.2.1"
	for i := 0; i < 2; i++ {
		if _, err := s.ReserveLoginAttempt(ctx, key, 3, now); err != nil {
			t.Fatal(err)
		}
	}
	// Two given back: the next two still pass, the third of them locks.
	for i := 0; i < 2; i++ {
		if err := s.ReleaseLoginAttempt(ctx, key, 3); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i <= 3; i++ {
		if ok, _ := s.ReserveLoginAttempt(ctx, key, 3, now); !ok {
			t.Fatalf("attempt %d refused after releasing", i)
		}
	}
	if ok, _ := s.ReserveLoginAttempt(ctx, key, 3, now); ok {
		t.Fatal("the limit must still lock")
	}
	// Releasing an unknown key is not an error.
	if err := s.ReleaseLoginAttempt(ctx, "ip:198.51.100.1", 3); err != nil {
		t.Fatal(err)
	}
}

// A reserved attempt that reached the limit but was not a failure (a successful
// sign-in) takes its lock back with it.
func TestReleaseUndoesTheLockItSet(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	key := "ip:192.0.2.1"
	for i := 0; i < 3; i++ {
		if _, err := s.ReserveLoginAttempt(ctx, key, 3, now); err != nil {
			t.Fatal(err)
		}
	}
	if d, _ := s.LoginLockRemaining(ctx, now, key); d == 0 {
		t.Fatal("the third attempt must lock")
	}
	if err := s.ReleaseLoginAttempt(ctx, key, 3); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.LoginLockRemaining(ctx, now, key); d != 0 {
		t.Fatalf("lock = %v after giving back the attempt that set it", d)
	}
	if ok, _ := s.ReserveLoginAttempt(ctx, key, 3, now); !ok {
		t.Fatal("the next attempt must be let through")
	}
}
