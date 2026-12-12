package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// A deleted account's id is never given to a new account, so a late delete
// from an old page can't hit someone else.
func TestDeletedAccountIDIsNotReused(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	if _, err := s.CreateFirstAdmin(ctx, "admin@example.com", "hash"); err != nil {
		t.Fatal(err)
	}
	u, err := s.CreateAccount(ctx, "anna@example.com", "hash", RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteAccount(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	next, err := s.CreateAccount(ctx, "boris@example.com", "hash", RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	if next.ID == u.ID {
		t.Fatalf("id %d given again", u.ID)
	}
}

// A sign-in that checked the password before a reset replaced it gets no session.
func TestNoSessionAfterThePasswordChanged(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	u, err := s.CreateFirstAdmin(ctx, "admin@example.com", "old-hash")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := s.CreatePasswordReset(ctx, u.ID, "reset", now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ResetPassword(ctx, "reset", "new-hash", now); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateSession(ctx, "late", u.ID, "old-hash", now, now.Add(time.Hour)); !errors.Is(err, ErrPasswordChanged) {
		t.Fatalf("session with the old password: %v", err)
	}
	if _, err := s.AccountBySession(ctx, "late", now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the late session must not exist: %v", err)
	}
	if err := s.CreateSession(ctx, "fresh", u.ID, "new-hash", now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
}
