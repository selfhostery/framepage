package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func person(tmdbID int, ru, en, photo string) PersonInput {
	return PersonInput{TMDBID: tmdbID, ProfilePath: photo, KnownFor: "Acting", Names: map[string]string{"ru": ru, "en": en}}
}

var (
	nolan = PersonInput{TMDBID: 525, ProfilePath: "/nolan.jpg", KnownFor: "Directing",
		Names: map[string]string{"ru": "Кристофер Нолан", "en": "Christopher Nolan"}}
	zimmer = PersonInput{TMDBID: 947, KnownFor: "Sound", Names: map[string]string{"ru": "Ханс Циммер", "en": "Hans Zimmer"}}
)

func movieCredits() []CreditInput {
	return []CreditInput{
		{Person: person(10297, "Мэттью МакКонахи", "Matthew McConaughey", "/m.jpg"), Kind: CreditCast, Department: CastDepartment, Job: CastJob,
			Position: 0, Characters: map[string]string{"ru": "Купер", "en": "Cooper"}},
		{Person: nolan, Kind: CreditCrew, Department: "Directing", Job: "Director", Position: 0},
		{Person: nolan, Kind: CreditCrew, Department: "Writing", Job: "Screenplay", Position: 1},
		{Person: zimmer, Kind: CreditCrew, Department: "Sound", Job: "Original Music Composer", Position: 2},
	}
}

func importMovie(t *testing.T, s *Store, tmdbID int, name string, credits []CreditInput) Title {
	t.Helper()
	got, err := s.ImportTitle(context.Background(), Title{Type: TitleTypeMovie, TMDBID: tmdbID, OriginalTitle: name,
		Texts: map[string]TitleText{"en": {Title: name}}}, credits, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func count(t *testing.T, s *Store, table string) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCreditsAreStoredPerLanguage(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	m := importMovie(t, s, 157336, "Interstellar", movieCredits())
	rows, err := s.CreditsOf(context.Background(), m.ID)
	if err != nil || len(rows) != 4 {
		t.Fatalf("%+v %v", rows, err)
	}
	// Cast first, then crew in the order they came.
	a := rows[0]
	if a.Kind != CreditCast || a.Job != "Actor" || a.Department != "Acting" || a.Names["ru"] != "Мэттью МакКонахи" ||
		a.Names["en"] != "Matthew McConaughey" || a.Characters["ru"] != "Купер" || a.Characters["en"] != "Cooper" ||
		a.ProfilePath != "/m.jpg" || a.PersonPub == "" || a.KnownFor != "Acting" {
		t.Fatalf("actor: %+v", a)
	}
	if rows[1].Job != "Director" || rows[2].Job != "Screenplay" || rows[1].PersonID != rows[2].PersonID || rows[3].ProfilePath != "" {
		t.Fatalf("crew: %+v", rows[1:])
	}
	if len(rows[1].Characters) != 0 {
		t.Fatalf("crew have no character: %+v", rows[1])
	}
}

func TestReimportReplacesTheCreditsAndPeopleAreShared(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	a := importMovie(t, s, 157336, "Interstellar", movieCredits())
	b := importMovie(t, s, 27205, "Inception", []CreditInput{
		{Person: nolan, Kind: CreditCrew, Department: "Directing", Job: "Director", Position: 0},
	})
	if n := count(t, s, "people"); n != 3 {
		t.Fatalf("people = %d, want 3: Nolan is one person on both movies", n)
	}
	ra, _ := s.CreditsOf(ctx, a.ID)
	rb, _ := s.CreditsOf(ctx, b.ID)
	if ra[1].PersonID != rb[0].PersonID || ra[1].PersonPub != rb[0].PersonPub {
		t.Fatalf("Nolan has two rows: %+v / %+v", ra[1], rb[0])
	}

	// A refresh replaces the movie's credits as a whole; the other movie keeps its own,
	// and a person nobody lists any more stays.
	importMovie(t, s, 157336, "Interstellar", []CreditInput{
		{Person: nolan, Kind: CreditCrew, Department: "Directing", Job: "Director", Position: 0},
	})
	ra, _ = s.CreditsOf(ctx, a.ID)
	if len(ra) != 1 || ra[0].Job != "Director" {
		t.Fatalf("replaced credits: %+v", ra)
	}
	if rb, _ = s.CreditsOf(ctx, b.ID); len(rb) != 1 {
		t.Fatalf("the other movie: %+v", rb)
	}
	if n := count(t, s, "people"); n != 3 {
		t.Fatalf("people = %d, nobody is deleted with a credit", n)
	}
	if n := count(t, s, "credit_texts"); n != 0 {
		t.Fatalf("credit_texts = %d: only the actor had a character, and the actor is gone", n)
	}

	// UpsertTitle (no credits) leaves them alone; an empty list removes them.
	if _, err := s.UpsertTitle(ctx, Title{Type: TitleTypeMovie, TMDBID: 157336, OriginalTitle: "Interstellar"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if ra, _ = s.CreditsOf(ctx, a.ID); len(ra) != 1 {
		t.Fatalf("UpsertTitle touched the credits: %+v", ra)
	}
	importMovie(t, s, 157336, "Interstellar", []CreditInput{})
	if ra, _ = s.CreditsOf(ctx, a.ID); len(ra) != 0 {
		t.Fatalf("empty import: %+v", ra)
	}
}

// A later import without a photo doesn't remove the one we have.
func TestAPersonKeepsTheirPhotoAndGainsNames(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	m := importMovie(t, s, 157336, "Interstellar", movieCredits())
	bare := PersonInput{TMDBID: 525, Names: map[string]string{"en": "Chris Nolan"}}
	importMovie(t, s, 157336, "Interstellar", []CreditInput{{Person: bare, Kind: CreditCrew, Department: "Directing", Job: "Director"}})
	rows, _ := s.CreditsOf(ctx, m.ID)
	if rows[0].ProfilePath != "/nolan.jpg" || rows[0].KnownFor != "Directing" || rows[0].Names["en"] != "Chris Nolan" || rows[0].Names["ru"] != "Кристофер Нолан" {
		t.Fatalf("person: %+v", rows[0])
	}
}

func TestDeletingATitleDeletesItsCreditsButNotThePeople(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	m := importMovie(t, s, 157336, "Interstellar", movieCredits())
	if _, err := s.db.Exec(`DELETE FROM titles WHERE id = ?`, m.ID); err != nil {
		t.Fatal(err)
	}
	if count(t, s, "credits") != 0 || count(t, s, "credit_texts") != 0 {
		t.Fatalf("credits left: %d, texts %d", count(t, s, "credits"), count(t, s, "credit_texts"))
	}
	if n := count(t, s, "people"); n != 3 || count(t, s, "person_texts") != 6 {
		t.Fatalf("people = %d, want 3 who stay with their names", n)
	}
	// A person with credits can't be deleted from under them.
	m = importMovie(t, s, 157336, "Interstellar", movieCredits())
	if _, err := s.db.Exec(`DELETE FROM people WHERE tmdb_id = 525`); err == nil {
		t.Fatal("a person on a movie must not be deletable")
	}
	_ = m
}

func TestSearchFindsAMovieByItsDirector(t *testing.T) {
	s, u, _ := seedCatalog(t)
	ctx := context.Background()
	if hits, _ := s.SearchTitles(ctx, u.ID, "nolan", 10, ""); len(hits) != 0 {
		t.Fatalf("before credits: %+v", hits)
	}
	importMovie(t, s, 157336, "Interstellar", movieCredits())
	// Director, in either language, by the start of a word; the composer and the cast don't count.
	for _, q := range []string{"christopher nolan", "нолан", "Крис"} {
		if hits, _ := s.SearchTitles(ctx, u.ID, q, 10, ""); len(hits) != 1 || hits[0].TMDBID != 157336 {
			t.Errorf("%q: %+v", q, hits)
		}
	}
	for _, q := range []string{"zimmer", "cooper", "mcconaughey"} {
		if hits, _ := s.SearchTitles(ctx, u.ID, q, 10, ""); len(hits) != 0 {
			t.Errorf("%q must not find the movie: %+v", q, hits)
		}
	}
	// A refresh without credits keeps the directors searchable; one that
	// replaces them reindexes.
	if _, err := s.UpsertTitle(ctx, Title{Type: TitleTypeMovie, TMDBID: 157336, OriginalTitle: "Interstellar"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if hits, _ := s.SearchTitles(ctx, u.ID, "nolan", 10, ""); len(hits) != 1 {
		t.Fatalf("after a refresh without credits: %+v", hits)
	}
	importMovie(t, s, 157336, "Interstellar", []CreditInput{})
	if hits, _ := s.SearchTitles(ctx, u.ID, "nolan", 10, ""); len(hits) != 0 {
		t.Fatalf("after the credits were removed: %+v", hits)
	}
}

func TestNextWithoutCredits(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	a := importMovie(t, s, 1, "A", nil)
	b := importMovie(t, s, 2, "B", movieCredits())
	c := importMovie(t, s, 3, "C", []CreditInput{})
	ref, ok, err := s.NextWithoutCredits(ctx, 0)
	if err != nil || !ok || ref.ID != a.ID || ref.TMDBID != 1 {
		t.Fatalf("first: %+v %v %v", ref, ok, err)
	}
	// After A: B has credits, so C.
	if ref, ok, _ = s.NextWithoutCredits(ctx, a.ID); !ok || ref.ID != c.ID {
		t.Fatalf("second: %+v %v (B is %d)", ref, ok, b.ID)
	}
	if _, ok, _ = s.NextWithoutCredits(ctx, c.ID); ok {
		t.Fatal("nothing after the last")
	}
}

func TestPersonNeedsAUsableTMDBID(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	_, err := s.ImportTitle(context.Background(), Title{Type: TitleTypeMovie, TMDBID: 5, OriginalTitle: "X"},
		[]CreditInput{{Person: PersonInput{TMDBID: 0}, Kind: CreditCrew, Department: "Directing", Job: "Director"}}, time.Now())
	if err == nil {
		t.Fatal("a person without an id can't be saved")
	}
	// The whole import failed with it: no half-saved movie.
	if _, err := s.TitleByTMDB(context.Background(), TitleTypeMovie, 5); err == nil {
		t.Fatal("the movie must not be saved without its credits")
	}
}

// A catalog from before credits: the movies stay, lose their old director
// lists, and have no credits until the background task fills them in.
func TestMigrationKeepsExistingTitlesWithoutCredits(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	old, err := openUpTo(ctx, path, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.db.ExecContext(ctx, `INSERT INTO titles (type, tmdb_id, original_title, directors, created_at, refreshed_at)
		VALUES ('movie', 27205, 'Inception', '["Christopher Nolan"]', '2026-11-29T12:00:00Z', '2026-11-29T12:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	old.Close()

	s := openTemp(t, path)
	got, err := s.TitleByTMDB(ctx, TitleTypeMovie, 27205)
	if err != nil || got.OriginalTitle != "Inception" {
		t.Fatalf("%+v %v", got, err)
	}
	if rows, err := s.CreditsOf(ctx, got.ID); err != nil || len(rows) != 0 {
		t.Fatalf("credits: %+v %v", rows, err)
	}
	if ref, ok, err := s.NextWithoutCredits(ctx, 0); err != nil || !ok || ref.TMDBID != 27205 {
		t.Fatalf("to fill: %+v %v %v", ref, ok, err)
	}
}
