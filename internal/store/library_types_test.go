package store

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
)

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
