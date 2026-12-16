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
