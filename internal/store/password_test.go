package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// A password change keeps the asking session and ends the others; it changes
// nothing when the password changed meanwhile or the asking session is gone.
func TestChangePassword(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	u, err := s.CreateFirstAdmin(ctx, "victor@example.com", "old")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"mine", "other"} {
		if err := s.CreateSession(ctx, id, u.ID, u.PasswordHash, testNow, testNow.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ChangePassword(ctx, u.ID, "stale", "new", "mine", testNow); !errors.Is(err, ErrPasswordChanged) {
		t.Fatalf("stale password: err = %v, want ErrPasswordChanged", err)
	}
	if err := s.ChangePassword(ctx, u.ID, "old", "new", "gone", testNow); !errors.Is(err, ErrNotFound) {
		t.Fatalf("session gone: err = %v, want ErrNotFound", err)
	}
	if _, err := s.AccountBySession(ctx, "other", testNow); err != nil {
		t.Fatalf("a refused change must end no session: %v", err)
	}
	if err := s.ChangePassword(ctx, u.ID, "old", "new", "mine", testNow); err != nil {
		t.Fatal(err)
	}
	got, err := s.AccountBySession(ctx, "mine", testNow)
	if err != nil || got.PasswordHash != "new" {
		t.Fatalf("mine: %+v, %v", got, err)
	}
	if _, err := s.AccountBySession(ctx, "other", testNow); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other session: err = %v, want ErrNotFound", err)
	}
}
