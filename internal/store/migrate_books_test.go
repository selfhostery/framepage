package store

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"framepage/internal/publicid"
)

// 0039: titles and people are made anew with an Open Library id beside the
// TMDB one; every row and every reference to them stays, and books fit in.
func TestMigrationForBooksKeepsEverything(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()
	old, err := openUpTo(ctx, path, 38)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO accounts (id, email, password_hash, role) VALUES (1, 'anna@example.com', 'hash', 'user')`,
		`INSERT INTO titles (id, public_id, type, tmdb_id, original_title, created_at, refreshed_at) VALUES
			(1, 'aaaaaaaaaa', 'movie', 10, 'A movie', '2026', '2026'), (2, 'bbbbbbbbbb', 'series', 10, 'A series', '2026', '2026')`,
		`INSERT INTO title_categories (title_id, category) VALUES (1, 'animation'), (2, 'live_action')`,
		`INSERT INTO people (id, public_id, tmdb_id, imdb_id, details_at, created_at) VALUES (1, 'cccccccccc', 9, 'nm1', '2026', '2026')`,
		`INSERT INTO credits (title_id, person_id, kind, department, job, position) VALUES (1, 1, 'crew', 'Directing', 'Director', 0)`,
		`INSERT INTO library_entries (account_id, title_id, status, added_at, updated_at) VALUES (1, 1, 'completed', '2026', '2026')`,
	} {
		if _, err := old.db.ExecContext(ctx, q); err != nil {
			t.Fatalf("%.60s: %v", q, err)
		}
	}
	old.Close()

	s := openTemp(t, path)
	count := func(q string) int {
		t.Helper()
		var n int
		if err := s.db.QueryRowContext(ctx, q).Scan(&n); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return n
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM titles WHERE tmdb_id = 10 AND openlibrary_id IS NULL`:                         2,
		`SELECT count(*) FROM title_categories`:                                                             2,
		`SELECT count(*) FROM people WHERE id = 1 AND tmdb_id = 9 AND imdb_id = 'nm1' AND wikidata_id = ''`: 1,
		`SELECT count(*) FROM credits WHERE title_id = 1 AND person_id = 1`:                                 1,
		`SELECT count(*) FROM library_entries WHERE account_id = 1 AND title_id = 1`:                        1,
		`SELECT count(*) FROM account_library_types WHERE account_id = 1`:                                   2,
	} {
		if n := count(q); n != want {
			t.Fatalf("%s: %d, want %d", q, n, want)
		}
	}
	// A new account still starts with movies and series.
	u, err := s.CreateAccount(ctx, "boris@example.com", "hash", RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(u.LibraryTypes, []string{TitleTypeMovie, TitleTypeSeries}) {
		t.Fatalf("new account: %v", u.LibraryTypes)
	}
	// A title has one source at least.
	if _, err := s.db.ExecContext(ctx, `INSERT INTO titles (type, original_title, created_at, refreshed_at) VALUES ('book', 'X', '2026', '2026')`); err == nil {
		t.Fatal("a title without a source id was saved")
	}
	// A book saves, with its category by its subjects.
	b, err := s.SaveBook(ctx, Title{Type: TitleTypeBook, OpenLibraryID: 81633, OriginalTitle: "The Shining",
		Texts: map[string]TitleText{"en": {Title: "The Shining"}}, Book: &BookInput{Subjects: []string{"Horror", "Fiction"}}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(b.Categories, []string{CategoryFiction}) || b.OpenLibraryID != 81633 || b.TMDBID != 0 {
		t.Fatalf("book: %+v", b)
	}
}

// An author is tied to a person already in the catalog by Wikidata or IMDb
// only: a person of the same name stays another one.
func TestSaveBookTiesAuthorsByIDsOnly(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	now := time.Now()
	if err := s.SavePerson(ctx, PersonDetails{TMDBID: 9, IMDbID: "nm9", Texts: map[string]PersonText{"en": {Name: "Same Name"}}}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePerson(ctx, PersonDetails{TMDBID: 8, WikidataID: "Q8", Texts: map[string]PersonText{"en": {Name: "Wiki Person"}}}, now); err != nil {
		t.Fatal(err)
	}
	book, err := s.SaveBook(ctx, Title{Type: TitleTypeBook, OpenLibraryID: 1, OriginalTitle: "B", Texts: map[string]TitleText{"en": {Title: "B"}},
		Book: &BookInput{Authors: []AuthorInput{
			{OpenLibraryID: 100, Name: "Same Name"},                   // same name, no ids: a new person
			{OpenLibraryID: 101, Name: "By IMDb", IMDb: "nm9"},        // the TMDB person 9
			{OpenLibraryID: 102, Name: "By Wikidata", Wikidata: "Q8"}, // the TMDB person 8
		}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	var tmdbOf []int
	rows, err := s.db.QueryContext(ctx, `SELECT COALESCE(p.tmdb_id, 0) FROM credits c JOIN people p ON p.id = c.person_id
		WHERE c.title_id = ? ORDER BY c.position`, book.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var n int
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		tmdbOf = append(tmdbOf, n)
	}
	if !slices.Equal(tmdbOf, []int{0, 9, 8}) {
		t.Fatalf("authors' TMDB ids: %v", tmdbOf)
	}
	// The names of people from TMDB stay TMDB's.
	p, err := s.PersonByPublicID(ctx, publicid.MustFor(publicid.TMDBPerson, 9))
	if err != nil {
		t.Fatal(err)
	}
	if p.Texts["en"].Name != "Same Name" || p.OpenLibraryID != 101 {
		t.Fatalf("person 9: %+v", p)
	}
}

// SaveAuthor ties an author to the person TMDB found only when that person
// is no other author and no known id disagrees; a merge keeps the author's
// dates where TMDB has none.
func TestSaveAuthorTiesOnlyAgreeingPeople(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	now := time.Now()
	tmdbOf := func(olID int) int {
		t.Helper()
		var n int
		if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(tmdb_id, 0) FROM people WHERE openlibrary_id = ?`, olID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// TMDB's person 9 has another IMDb id than the author: no tie.
	if err := s.SavePerson(ctx, PersonDetails{TMDBID: 9, IMDbID: "nm9", Texts: map[string]PersonText{"en": {Name: "P"}}}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveAuthor(ctx, AuthorDetails{AuthorInput: AuthorInput{OpenLibraryID: 1, Name: "A", IMDb: "nm1", Wikidata: "Q1"}, TMDBID: 9}, now); err != nil {
		t.Fatal(err)
	}
	if tmdbOf(1) != 0 {
		t.Fatal("an author with another IMDb id was tied")
	}
	// Person 8 agrees: the author's dates fill TMDB's empty ones.
	if err := s.SavePerson(ctx, PersonDetails{TMDBID: 8, Texts: map[string]PersonText{"en": {Name: "B"}}}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveAuthor(ctx, AuthorDetails{AuthorInput: AuthorInput{OpenLibraryID: 2, Name: "B"}, Birthday: "1950-01-02"}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveAuthor(ctx, AuthorDetails{AuthorInput: AuthorInput{OpenLibraryID: 2, Name: "B"}, Birthday: "1950-01-02", TMDBID: 8}, now); err != nil {
		t.Fatal(err)
	}
	p, err := s.PersonByPublicID(ctx, publicid.MustFor(publicid.TMDBPerson, 8))
	if err != nil {
		t.Fatal(err)
	}
	if p.OpenLibraryID != 2 || p.Birthday != "1950-01-02" {
		t.Fatalf("merged: %+v", p)
	}
	// Another author for whom TMDB finds person 8 stays apart.
	if _, err := s.SaveAuthor(ctx, AuthorDetails{AuthorInput: AuthorInput{OpenLibraryID: 3, Name: "C"}, TMDBID: 8}, now); err != nil {
		t.Fatal(err)
	}
	if tmdbOf(3) != 0 || tmdbOf(2) != 8 {
		t.Fatalf("second author: %d, first: %d", tmdbOf(3), tmdbOf(2))
	}
}

// Merging an author into the person from TMDB opened later keeps the dates
// Open Library gave when TMDB has none.
func TestMergeKeepsAuthorDates(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	now := time.Now()
	if _, err := s.SaveAuthor(ctx, AuthorDetails{AuthorInput: AuthorInput{OpenLibraryID: 5, Name: "D", Wikidata: "Q5"},
		Birthday: "1940-03-04", Deathday: "2000-05-06"}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePerson(ctx, PersonDetails{TMDBID: 7, WikidataID: "Q5", Texts: map[string]PersonText{"en": {Name: "D"}}}, now); err != nil {
		t.Fatal(err)
	}
	p, err := s.PersonByPublicID(ctx, publicid.MustFor(publicid.OpenLibraryAuthor, 5))
	if err != nil {
		t.Fatal(err)
	}
	if p.TMDBID != 7 || p.Birthday != "1940-03-04" || p.Deathday != "2000-05-06" {
		t.Fatalf("merged: %+v", p)
	}
}
