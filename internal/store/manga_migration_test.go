package store

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Migration 41 makes titles, people, title_categories and
// account_library_types anew for manga: every row stays with its id, and
// the new source, categories and type are accepted.
func TestMangaMigrationKeepsEverything(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	old, err := openUpTo(ctx, path, 40)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, q := range []string{
		`INSERT INTO accounts (id, email, password_hash, role) VALUES (7, 'anna@example.com', 'hash', 'user')`,
		`INSERT INTO account_library_types (account_id, type) VALUES (7, 'book')`,
		`INSERT INTO titles (id, public_id, type, tmdb_id, original_title, created_at, refreshed_at) VALUES (11, 'aaaaaaaaaa', 'movie', 157336, 'Interstellar', '` + now + `', '` + now + `')`,
		`INSERT INTO titles (id, public_id, type, openlibrary_id, original_title, created_at, refreshed_at) VALUES (12, 'bbbbbbbbbb', 'book', 81633, 'The Shining', '` + now + `', '` + now + `')`,
		`INSERT INTO title_categories (title_id, category) VALUES (11, 'live_action'), (12, 'fiction')`,
		`INSERT INTO people (id, public_id, tmdb_id, created_at) VALUES (21, 'cccccccccc', 525, '` + now + `')`,
		`INSERT INTO people (id, public_id, openlibrary_id, created_at) VALUES (22, 'dddddddddd', 2162284, '` + now + `')`,
		`INSERT INTO library_entries (account_id, title_id, status, added_at, updated_at) VALUES (7, 12, 'watching', '` + now + `', '` + now + `')`,
	} {
		if _, err := old.db.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	old.Close()

	s := openTemp(t, path)
	count := func(q string) int {
		var n int
		if err := s.db.QueryRowContext(ctx, q).Scan(&n); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return n
	}
	if n := count(`SELECT COUNT(*) FROM titles WHERE (id = 11 AND tmdb_id = 157336) OR (id = 12 AND openlibrary_id = 81633)`); n != 2 {
		t.Fatalf("titles: %d", n)
	}
	if n := count(`SELECT COUNT(*) FROM people WHERE (id = 21 AND tmdb_id = 525) OR (id = 22 AND openlibrary_id = 2162284)`); n != 2 {
		t.Fatalf("people: %d", n)
	}
	if n := count(`SELECT COUNT(*) FROM title_categories`); n != 2 {
		t.Fatalf("categories: %d", n)
	}
	if n := count(`SELECT COUNT(*) FROM library_entries WHERE account_id = 7 AND title_id = 12`); n != 1 {
		t.Fatalf("library: %d", n)
	}
	u, err := s.AccountByEmail(ctx, "anna@example.com")
	if err != nil || !slices.Equal(u.LibraryTypes, []string{TitleTypeMovie, TitleTypeSeries, TitleTypeBook}) {
		t.Fatalf("library types: %v %v", u.LibraryTypes, err)
	}
	// The new type, source and categories.
	if u, err := s.UpdateProfile(ctx, u.ID, Profile{LibraryTypes: []string{TitleTypeBook, TitleTypeManga}}); err != nil || !slices.Equal(u.LibraryTypes, []string{TitleTypeBook, TitleTypeManga}) {
		t.Fatalf("manga on: %v %v", u.LibraryTypes, err)
	}
	m, err := s.SaveManga(ctx, Title{Type: TitleTypeManga, AniListID: 30002, OriginalTitle: "ベルセルク", Countries: []string{"KR"},
		Texts: map[string]TitleText{"en": {Title: "Berserk"}}, Manga: &MangaInput{MangaInfo: MangaInfo{Format: "manga"}}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Categories, []string{CategoryManhwa}) {
		t.Fatalf("manga: %+v", m)
	}
	// A new account still gets movies and series.
	c, err := s.CreateAccount(ctx, "clara@example.com", "hash", RoleUser)
	if err != nil || !slices.Equal(c.LibraryTypes, []string{TitleTypeMovie, TitleTypeSeries}) {
		t.Fatalf("new account: %v %v", c.LibraryTypes, err)
	}
}
