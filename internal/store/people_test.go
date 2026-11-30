package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"framepage/internal/publicid"
)

func TestSavePersonKeepsTheFilmographyPerLanguage(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	now := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	pub := publicid.MustFor(publicid.TMDBPerson, 525)

	// A movie's credits brought the person first: no details yet.
	m := importMovie(t, s, 157336, "Interstellar", movieCredits())
	p, err := s.PersonByPublicID(ctx, pub)
	if err != nil || p.DetailsAt != nil || p.Birthday != "" || len(p.Filmography) != 0 {
		t.Fatalf("from credits only: %+v %v", p, err)
	}

	d := PersonDetails{
		TMDBID: 525, ProfilePath: "/nolan.jpg", KnownFor: "Directing", Birthday: "1970-07-30",
		PlaceOfBirth: "London", IMDbID: "nm0634240",
		Texts: map[string]PersonText{
			"en": {Name: "Christopher Nolan", Biography: "English bio"},
			"ru": {Name: "Кристофер Нолан", Biography: ""},
		},
		Filmography: map[string][]FilmCredit{
			"en": {{TMDBID: 155, Title: "The Dark Knight", ReleaseDate: "2008-07-16", Kind: CreditCrew, Department: "Directing", Job: "Director"}},
			"ru": {{TMDBID: 155, Title: "Тёмный рыцарь", ReleaseDate: "2008-07-16", Kind: CreditCrew, Department: "Directing", Job: "Director"}},
		},
	}
	if err := s.SavePerson(ctx, d, now); err != nil {
		t.Fatal(err)
	}
	p, err = s.PersonByPublicID(ctx, pub)
	if err != nil {
		t.Fatal(err)
	}
	if p.DetailsAt == nil || !p.DetailsAt.Equal(now) || p.Birthday != "1970-07-30" || p.PlaceOfBirth != "London" || p.IMDbID != "nm0634240" {
		t.Fatalf("details: %+v", p)
	}
	if p.Texts["en"].Biography != "English bio" || p.Texts["ru"].Name != "Кристофер Нолан" {
		t.Fatalf("texts: %+v", p.Texts)
	}
	if got := p.Filmography["ru"]; len(got) != 1 || got[0].Title != "Тёмный рыцарь" || p.Filmography["en"][0].Title != "The Dark Knight" {
		t.Fatalf("filmography: %+v", p.Filmography)
	}
	// The same person, not a second row: the movie's credits still point at them.
	if rows, err := s.CreditsOf(ctx, m.ID); err != nil || len(rows) == 0 || rows[1].PersonPub != pub {
		t.Fatalf("credits: %+v %v", rows, err)
	}

	// Saving again replaces the snapshot; a language without a name keeps the old one,
	// and a missing photo does not wipe the known one.
	d.ProfilePath = ""
	d.Texts["ru"] = PersonText{}
	d.Filmography = map[string][]FilmCredit{"en": nil}
	if err := s.SavePerson(ctx, d, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	p, _ = s.PersonByPublicID(ctx, pub)
	if p.ProfilePath != "/nolan.jpg" || p.Texts["ru"].Name != "Кристофер Нолан" || len(p.Filmography["en"]) != 0 || len(p.Filmography["ru"]) != 1 {
		t.Fatalf("second save: %+v", p)
	}

	if _, err := s.PersonByPublicID(ctx, publicid.MustFor(publicid.TMDBPerson, 999)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown person: %v", err)
	}
}
