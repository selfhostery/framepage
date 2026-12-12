package store

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
)

// Accounts that existed before the tracked types track everything there is
// and are not asked "What do you want to track?".
func TestMigrationTracksEverythingForExistingAccounts(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	old, err := openUpTo(ctx, path, 30)
	if err != nil {
		t.Fatal(err)
	}
	for _, email := range []string{"admin@example.com", "anna@example.com"} {
		if _, err := old.db.ExecContext(ctx, `INSERT INTO users (email, password_hash, role) VALUES (?, 'hash', 'user')`, email); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()

	s := openTemp(t, path)
	for _, email := range []string{"admin@example.com", "anna@example.com"} {
		u, err := s.AccountByEmail(ctx, email)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(u.TrackedTypes, []string{TitleTypeMovie, TitleTypeSeries}) || !u.TrackedTypesChosen {
			t.Fatalf("%s: tracked %v chosen %v, want movie and series, chosen", email, u.TrackedTypes, u.TrackedTypesChosen)
		}
	}
	// A new account tracks movies and series too, but hasn't chosen yet.
	u, err := s.CreateAccount(ctx, "boris@example.com", "hash", RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(u.TrackedTypes, []string{TitleTypeMovie, TitleTypeSeries}) || u.TrackedTypesChosen {
		t.Fatalf("new account: tracked %v chosen %v", u.TrackedTypes, u.TrackedTypesChosen)
	}
}

// The tracked types are replaced as a whole and mark the choice made; the
// other fields of the profile are left alone, and nothing else is deleted.
func TestUpdateTrackedTypes(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	u, err := s.CreateFirstAdmin(ctx, "admin@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if u.TrackedTypesChosen || !u.Tracks(TitleTypeMovie) || !u.Tracks(TitleTypeSeries) {
		t.Fatalf("first administrator: %+v", u)
	}
	got, err := s.UpdateProfile(ctx, u.ID, Profile{TrackedTypes: []string{TitleTypeSeries}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.TrackedTypes, []string{TitleTypeSeries}) || !got.TrackedTypesChosen || got.Theme != "system" {
		t.Fatalf("series only: %+v", got)
	}
	// Changing the theme keeps the types and the choice.
	theme := "dark"
	if got, err = s.UpdateProfile(ctx, u.ID, Profile{Theme: &theme}); err != nil || !slices.Equal(got.TrackedTypes, []string{TitleTypeSeries}) || !got.TrackedTypesChosen {
		t.Fatalf("theme: %+v %v", got, err)
	}
	if got, err = s.UpdateProfile(ctx, u.ID, Profile{TrackedTypes: []string{TitleTypeSeries, TitleTypeMovie}}); err != nil ||
		!slices.Equal(got.TrackedTypes, []string{TitleTypeMovie, TitleTypeSeries}) {
		t.Fatalf("both: %+v %v", got, err)
	}
	// The last type is never turned off.
	if _, err := s.UpdateProfile(ctx, u.ID, Profile{TrackedTypes: []string{}}); err == nil {
		t.Fatal("no types: want an error")
	}
	if got, err = s.AccountByID(ctx, u.ID); err != nil || len(got.TrackedTypes) != 2 {
		t.Fatalf("after the refused change: %+v %v", got, err)
	}
	// Deleting the account deletes its types.
	var n int
	if _, err := s.db.ExecContext(ctx, `DELETE FROM accounts WHERE id = ?`, u.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM account_tracked_types`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows left: %d %v", n, err)
	}
}
