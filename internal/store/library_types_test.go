package store

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
)

// Accounts that existed before the library types hold everything there is
// and are not asked "What will your library hold?".
func TestMigrationHoldsEverythingForExistingAccounts(t *testing.T) {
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
		if !slices.Equal(u.LibraryTypes, []string{TitleTypeMovie, TitleTypeSeries}) || !u.LibraryTypesChosen {
			t.Fatalf("%s: types %v chosen %v, want movie and series, chosen", email, u.LibraryTypes, u.LibraryTypesChosen)
		}
	}
	// A new account holds movies and series too, but hasn't chosen yet.
	u, err := s.CreateAccount(ctx, "boris@example.com", "hash", RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(u.LibraryTypes, []string{TitleTypeMovie, TitleTypeSeries}) || u.LibraryTypesChosen {
		t.Fatalf("new account: types %v chosen %v", u.LibraryTypes, u.LibraryTypesChosen)
	}
}

// The library types are replaced as a whole and mark the choice made; the
// other fields of the profile are left alone, and nothing else is deleted.
func TestUpdateLibraryTypes(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	u, err := s.CreateFirstAdmin(ctx, "admin@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if u.LibraryTypesChosen || !u.HasLibraryType(TitleTypeMovie) || !u.HasLibraryType(TitleTypeSeries) {
		t.Fatalf("first administrator: %+v", u)
	}
	got, err := s.UpdateProfile(ctx, u.ID, Profile{LibraryTypes: []string{TitleTypeSeries}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.LibraryTypes, []string{TitleTypeSeries}) || !got.LibraryTypesChosen || got.Theme != "system" {
		t.Fatalf("series only: %+v", got)
	}
	// Changing the theme keeps the types and the choice.
	theme := "dark"
	if got, err = s.UpdateProfile(ctx, u.ID, Profile{Theme: &theme}); err != nil || !slices.Equal(got.LibraryTypes, []string{TitleTypeSeries}) || !got.LibraryTypesChosen {
		t.Fatalf("theme: %+v %v", got, err)
	}
	if got, err = s.UpdateProfile(ctx, u.ID, Profile{LibraryTypes: []string{TitleTypeSeries, TitleTypeMovie}}); err != nil ||
		!slices.Equal(got.LibraryTypes, []string{TitleTypeMovie, TitleTypeSeries}) {
		t.Fatalf("both: %+v %v", got, err)
	}
	// The last type is never turned off.
	if _, err := s.UpdateProfile(ctx, u.ID, Profile{LibraryTypes: []string{}}); err == nil {
		t.Fatal("no types: want an error")
	}
	if got, err = s.AccountByID(ctx, u.ID); err != nil || len(got.LibraryTypes) != 2 {
		t.Fatalf("after the refused change: %+v %v", got, err)
	}
	// Deleting the account deletes its types.
	var n int
	if _, err := s.db.ExecContext(ctx, `DELETE FROM accounts WHERE id = ?`, u.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM account_library_types`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows left: %d %v", n, err)
	}
}

// Tracked types became library types (0036): each account keeps its choice.
func TestMigrationKeepsLibraryTypes(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	old, err := openUpTo(ctx, path, 35)
	if err != nil {
		t.Fatal(err)
	}
	for _, email := range []string{"anna@example.com", "boris@example.com"} {
		if _, err := old.db.ExecContext(ctx, `INSERT INTO accounts (email, password_hash, role) VALUES (?, 'hash', 'user')`, email); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := old.db.ExecContext(ctx, `DELETE FROM account_tracked_types WHERE type = 'movie'
		AND account_id = (SELECT id FROM accounts WHERE email = 'anna@example.com')`); err != nil {
		t.Fatal(err)
	}
	if _, err := old.db.ExecContext(ctx, `UPDATE accounts SET tracked_types_chosen = 1 WHERE email = 'anna@example.com'`); err != nil {
		t.Fatal(err)
	}
	old.Close()

	s := openTemp(t, path)
	for email, want := range map[string]struct {
		types  []string
		chosen bool
	}{
		"anna@example.com":  {[]string{TitleTypeSeries}, true},
		"boris@example.com": {[]string{TitleTypeMovie, TitleTypeSeries}, false},
	} {
		u, err := s.AccountByEmail(ctx, email)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(u.LibraryTypes, want.types) || u.LibraryTypesChosen != want.chosen {
			t.Fatalf("%s: types %v chosen %v, want %v %v", email, u.LibraryTypes, u.LibraryTypesChosen, want.types, want.chosen)
		}
	}
	// The trigger under its new name still gives a new account both types.
	u, err := s.CreateAccount(ctx, "clara@example.com", "hash", RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(u.LibraryTypes, []string{TitleTypeMovie, TitleTypeSeries}) {
		t.Fatalf("new account: %v", u.LibraryTypes)
	}
}
