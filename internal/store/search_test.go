package store

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"framepage/internal/publicid"
)

// peopleIDs is the TMDB ids (else the Open Library numbers, negative) of the people a search finds.
func peopleIDs(t *testing.T, s *Store, q string) []int {
	t.Helper()
	hits, err := s.SearchPeople(context.Background(), q, 10)
	if err != nil {
		t.Fatal(err)
	}
	var out []int
	for _, h := range hits {
		if h.TMDBID != 0 {
			out = append(out, h.TMDBID)
		} else {
			out = append(out, -h.OpenLibraryID)
		}
	}
	return out
}

// The people's index follows their names wherever they are written: a
// movie's credits, a person's page, an author of a book, a merge.
func TestSearchPeopleFollowsTheirNames(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	now := time.Now()
	importMovie(t, s, 157336, "Interstellar", movieCredits())
	if got := peopleIDs(t, s, "matthew"); !slices.Equal(got, []int{10297}) {
		t.Fatalf("from the credits: %v", got)
	}
	// A person's page renames them in a language.
	if err := s.SavePerson(ctx, PersonDetails{TMDBID: 10297, WikidataID: "Q1", Texts: map[string]PersonText{"en": {Name: "Matt McConaughey"}}}, now); err != nil {
		t.Fatal(err)
	}
	if got := peopleIDs(t, s, "matthew"); len(got) != 0 {
		t.Fatalf("the old name: %v", got)
	}
	if got := peopleIDs(t, s, "Мэттью"); !slices.Equal(got, []int{10297}) {
		t.Fatalf("the other language stays: %v", got)
	}
	// An author by name; when their record ties them to the person, one person.
	if _, err := s.SaveBook(ctx, Title{Type: TitleTypeBook, OpenLibraryID: 1, OriginalTitle: "Book", Texts: map[string]TitleText{"en": {Title: "Book"}},
		Book: &BookInput{Authors: []AuthorInput{{OpenLibraryID: 50, Name: "Matthew David McConaughey"}}}}, now); err != nil {
		t.Fatal(err)
	}
	if got := peopleIDs(t, s, "mcconaughey"); len(got) != 2 {
		t.Fatalf("two people before the tie: %v", got)
	}
	if err := s.UpdateAuthor(ctx, AuthorInput{OpenLibraryID: 50, Name: "Matthew David McConaughey", Wikidata: "Q1", PhotoPath: "/olphoto-1.jpg"}, 0, now); err != nil {
		t.Fatal(err)
	}
	if got := peopleIDs(t, s, "mcconaughey"); !slices.Equal(got, []int{10297}) {
		t.Fatalf("one person after the tie: %v", got)
	}
	// The author's English name filled nothing (TMDB's stays); the book is the person's.
	hits, err := s.PeopleByOpenLibrary(ctx, []int{50})
	if err != nil || hits[50].TMDBID != 10297 || hits[50].Names["en"] != "Matt McConaughey" || hits[50].Titles != 1 || hits[50].Books != 1 ||
		hits[50].PublicID != publicid.MustFor(publicid.TMDBPerson, 10297) {
		t.Fatalf("merged: %+v %v", hits, err)
	}
	// A record without ids only fills in; an author the catalog lacks is left alone.
	if err := s.UpdateAuthor(ctx, AuthorInput{OpenLibraryID: 999, Name: "Nobody"}, 0, now); err != nil {
		t.Fatal(err)
	}
	if got := peopleIDs(t, s, "nobody"); len(got) != 0 {
		t.Fatalf("an unknown author: %v", got)
	}
}

// A person's known works: their titles with the most votes, a person on a
// book has it, at most n.
func TestKnownWorks(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	for i, votes := range []int{10, 300, 20} {
		v := votes
		if _, err := s.ImportTitle(ctx, Title{Type: TitleTypeMovie, TMDBID: 100 + i, OriginalTitle: "M", VoteCount: &v,
			Texts: map[string]TitleText{"en": {Title: []string{"Ten", "Three hundred", "Twenty"}[i]}}}, movieCredits(), time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	nolanHit, err := s.PeopleByTMDB(ctx, []int{525})
	if err != nil {
		t.Fatal(err)
	}
	works, err := s.KnownWorks(ctx, []int64{nolanHit[525].ID}, 2)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, w := range works[nolanHit[525].ID] {
		names = append(names, w.Text("en").Title)
	}
	if !slices.Equal(names, []string{"Three hundred", "Twenty"}) {
		t.Fatalf("known works: %v", names)
	}
}

// Version 40 indexes the titles by their names only and the people by theirs.
func TestSearchByNameMigration(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	old, err := openUpTo(ctx, path, 39)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO titles (id, public_id, type, tmdb_id, original_title, created_at, refreshed_at) VALUES (1, 'x1', 'movie', 1, 'Interstellar', '2026-11-29T12:00:00Z', '2026-11-29T12:00:00Z')`,
		`INSERT INTO title_texts (title_id, lang, title) VALUES (1, 'ru', 'Интерстеллар'), (1, 'en', 'Interstellar')`,
		`INSERT INTO titles_fts (rowid, names) VALUES (1, 'interstellar interstellar christopher nolan')`,
		`INSERT INTO people (id, public_id, tmdb_id, created_at) VALUES (7, 'p7', 525, '2026-11-29T12:00:00Z')`,
		`INSERT INTO person_texts (person_id, lang, name) VALUES (7, 'en', 'Christopher Nolan'), (7, 'ru', 'Кристофер Нолан')`,
	} {
		if _, err := old.db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()
	s := openTemp(t, path)
	if hits, _ := s.SearchTitles(ctx, 1, "nolan", 10, ""); len(hits) != 0 {
		t.Fatalf("a director's name finds the movie: %+v", hits)
	}
	if hits, _ := s.SearchTitles(ctx, 1, "интерст", 10, ""); len(hits) != 1 {
		t.Fatalf("by its Russian title: %+v", hits)
	}
	if got := peopleIDs(t, s, "кристофер"); !slices.Equal(got, []int{525}) {
		t.Fatalf("people: %v", got)
	}
	// The triggers keep the index: a name removed is no longer found, a person deleted is gone.
	if _, err := s.db.ExecContext(ctx, `DELETE FROM person_texts WHERE person_id = 7 AND lang = 'ru'`); err != nil {
		t.Fatal(err)
	}
	if got := peopleIDs(t, s, "кристофер"); len(got) != 0 {
		t.Fatalf("a removed name: %v", got)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM people WHERE id = 7`); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM people_fts`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("index rows: %d %v", n, err)
	}
}
