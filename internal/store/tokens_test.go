package store

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func tokenEnv(t *testing.T) (*Store, Account) {
	t.Helper()
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	u, err := s.CreateAccount(context.Background(), "anna@example.com", "hash", RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	return s, u
}

func newToken(u Account, name string, now time.Time, exp *time.Time) AccessToken {
	return AccessToken{AccountID: u.ID, Name: name, Scopes: []string{"read", "write"}, CreatedAt: now, ExpiresAt: exp}
}

func TestAccessTokenLifecycle(t *testing.T) {
	s, u := tokenEnv(t)
	ctx := context.Background()
	exp := testNow.Add(24 * time.Hour)
	a, err := s.CreateAccessToken(ctx, newToken(u, "laptop", testNow, &exp), "hash-a")
	if err != nil || a.ID == 0 {
		t.Fatalf("create: %+v, %v", a, err)
	}
	b, err := s.CreateAccessToken(ctx, newToken(u, "phone", testNow.Add(time.Minute), nil), "hash-b")
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.AccessTokens(ctx, u.ID)
	if err != nil || len(list) != 2 || list[0].ID != b.ID || list[1].ID != a.ID {
		t.Fatalf("list newest first: %+v, %v", list, err)
	}
	if list[1].ExpiresAt == nil || !list[1].ExpiresAt.Equal(exp) || list[0].ExpiresAt != nil || list[0].LastUsedAt != nil ||
		len(list[1].Scopes) != 2 || list[1].Name != "laptop" || !list[1].CreatedAt.Equal(testNow) {
		t.Fatalf("fields: %+v", list)
	}
	if err := s.DeleteAccessToken(ctx, u.ID+1, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone else's: %v", err)
	}
	if err := s.DeleteAccessToken(ctx, u.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteAccessToken(ctx, u.ID, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("twice: %v", err)
	}
	if _, _, err := s.AccountByAccessToken(ctx, "hash-a", testNow); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted token: %v", err)
	}
}

func TestAccessTokenLimit(t *testing.T) {
	s, u := tokenEnv(t)
	ctx := context.Background()
	for i := range MaxAccessTokens {
		if _, err := s.CreateAccessToken(ctx, newToken(u, "t", testNow, nil), fmt.Sprintf("h%d", i)); err != nil {
			t.Fatalf("token %d: %v", i, err)
		}
	}
	if _, err := s.CreateAccessToken(ctx, newToken(u, "t", testNow, nil), "extra"); !errors.Is(err, ErrTooManyTokens) {
		t.Fatalf("26th: %v", err)
	}
	// The limit is per account.
	o, _ := s.CreateAccount(ctx, "bob@example.com", "hash", RoleUser)
	if _, err := s.CreateAccessToken(ctx, newToken(o, "t", testNow, nil), "other"); err != nil {
		t.Fatalf("other user: %v", err)
	}
}

func TestAccountByAccessTokenExpiry(t *testing.T) {
	s, u := tokenEnv(t)
	ctx := context.Background()
	exp := testNow.Add(time.Hour)
	if _, err := s.CreateAccessToken(ctx, newToken(u, "t", testNow, &exp), "h"); err != nil {
		t.Fatal(err)
	}
	got, tok, err := s.AccountByAccessToken(ctx, "h", testNow)
	if err != nil || got.ID != u.ID || tok.Name != "t" {
		t.Fatalf("live: %+v %+v %v", got, tok, err)
	}
	if _, _, err := s.AccountByAccessToken(ctx, "h", exp); !errors.Is(err, ErrNotFound) {
		t.Fatalf("at expiry: %v", err)
	}
	if _, _, err := s.AccountByAccessToken(ctx, "unknown", testNow); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
}

func TestTouchAccessTokenIsThrottled(t *testing.T) {
	s, u := tokenEnv(t)
	ctx := context.Background()
	tok, _ := s.CreateAccessToken(ctx, newToken(u, "t", testNow, nil), "h")
	lastUsed := func() *time.Time {
		list, err := s.AccessTokens(ctx, u.ID)
		if err != nil || len(list) != 1 {
			t.Fatal(list, err)
		}
		return list[0].LastUsedAt
	}
	if lastUsed() != nil {
		t.Fatal("never used yet")
	}
	for _, step := range []struct {
		at   time.Duration
		want time.Duration
	}{{0, 0}, {59 * time.Minute, 0}, {61 * time.Minute, 61 * time.Minute}, {90 * time.Minute, 61 * time.Minute}} {
		if err := s.TouchAccessToken(ctx, tok.ID, testNow.Add(step.at)); err != nil {
			t.Fatal(err)
		}
		if got := lastUsed(); got == nil || !got.Equal(testNow.Add(step.want)) {
			t.Fatalf("after touch at +%v: last used = %v, want +%v", step.at, got, step.want)
		}
	}
}

func TestAccessTokensDieWithTheirAccount(t *testing.T) {
	s, u := tokenEnv(t)
	ctx := context.Background()
	if _, err := s.CreateAccessToken(ctx, newToken(u, "t", testNow, nil), "h"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM accounts WHERE id = ?`, u.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM access_tokens`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("tokens left: %d, %v", n, err)
	}
}

func TestMigrationAccessTokens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()
	old, err := openUpTo(ctx, path, 9)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.db.ExecContext(ctx, `SELECT 1 FROM access_tokens`); err == nil {
		t.Fatal("table must not exist before 0010")
	}
	old.Close()
	s := openTemp(t, path)
	if _, err := s.db.ExecContext(ctx, `SELECT id, account_id, name, token_hash, scopes, created_at, expires_at, last_used_at FROM access_tokens`); err != nil {
		t.Fatal(err)
	}
}

// A deleted token's id is never given to a newer one, so a late revoke of the
// old id can't delete the new token.
func TestTokenIDsAreNotReused(t *testing.T) {
	s, u := tokenEnv(t)
	ctx := context.Background()
	now := time.Now()
	first, err := s.CreateAccessToken(ctx, AccessToken{AccountID: u.ID, Name: "a", Scopes: []string{"read"}, CreatedAt: now}, "hash-a")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteAccessToken(ctx, u.ID, first.ID); err != nil {
		t.Fatal(err)
	}
	second, err := s.CreateAccessToken(ctx, AccessToken{AccountID: u.ID, Name: "b", Scopes: []string{"read"}, CreatedAt: now}, "hash-b")
	if err != nil || second.ID == first.ID {
		t.Fatalf("second id = %d (first %d), %v", second.ID, first.ID, err)
	}
	if err := s.DeleteAccessToken(ctx, u.ID, first.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("late revoke: %v", err)
	}
}
