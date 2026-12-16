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
		Filmography: map[string][]TitleCredit{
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
	d.Filmography = map[string][]TitleCredit{"en": nil}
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

func TestPeoplePage(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	if rows, total, loaded, err := s.PeoplePage(ctx, "", 0, 10); err != nil || len(rows) != 0 || total != 0 || loaded != 0 {
		t.Fatalf("empty: %v %d %d %v", rows, total, loaded, err)
	}
	importMovie(t, s, 157336, "Interstellar", movieCredits())
	importMovie(t, s, 27205, "Inception", []CreditInput{
		{Person: nolan, Kind: CreditCrew, Department: "Directing", Job: "Director", Position: 0},
		{Person: person(777, "Сто% Процентов", "100%_Real", ""), Kind: CreditCast, Department: CastDepartment, Job: CastJob, Position: 0},
	})
	if err := s.SavePerson(ctx, PersonDetails{TMDBID: 525, KnownFor: "Directing", Texts: map[string]PersonText{"en": {Name: "Christopher Nolan"}, "de": {Name: "Christopher Nolan (de)"}}}, time.Now()); err != nil {
		t.Fatal(err)
	}

	rows, total, loaded, err := s.PeoplePage(ctx, "", 0, 10)
	if err != nil || total != 4 || loaded != 1 || len(rows) != 4 {
		t.Fatalf("all: %+v %d %d %v", rows, total, loaded, err)
	}
	byID := map[string]PersonRow{}
	for _, r := range rows {
		byID[r.PublicID] = r
	}
	n := byID[publicid.MustFor(publicid.TMDBPerson, 525)]
	// Three credits on Interstellar and one on Inception are two movies; page loaded.
	if n.Movies != 2 || !n.PageLoaded || n.Names["ru"] != "Кристофер Нолан" || n.Names["en"] != "Christopher Nolan" || n.Names["de"] != "Christopher Nolan (de)" || n.KnownFor != "Directing" || n.ProfilePath != "/nolan.jpg" {
		t.Fatalf("Nolan: %+v", n)
	}
	if z := byID[publicid.MustFor(publicid.TMDBPerson, 947)]; z.Movies != 1 || z.PageLoaded {
		t.Fatalf("Zimmer: %+v", z)
	}
	// Newest first: the person the second movie brought is first.
	if rows[0].PublicID != publicid.MustFor(publicid.TMDBPerson, 777) {
		t.Fatalf("order: %+v", rows)
	}
	if page, total, _, err := s.PeoplePage(ctx, "", 1, 2); err != nil || total != 4 || len(page) != 2 || page[0].PublicID != rows[1].PublicID {
		t.Fatalf("page: %+v %d %v", page, total, err)
	}

	// Any language, any case (also Cyrillic), any part of a name, ё as е.
	for q, want := range map[string]int{"ZIMMER": 1, "циммер": 1, "ЦИММЕР": 1, "mmer": 1, " han ": 1, "нолан": 1, "Christopher": 1, "o": 2} {
		if _, total, _, err := s.PeoplePage(ctx, q, 0, 10); err != nil || total != want {
			t.Fatalf("search %q: %d, want %d (%v)", q, total, want, err)
		}
	}
	// % and _ are letters of the name, not wildcards.
	for q, want := range map[string]int{"%": 1, "_": 1, "100%_": 1, "%_r": 1, "0_r": 0, "1%r": 0, "n_lan": 0, `\`: 0, "%%": 0} {
		if _, total, _, err := s.PeoplePage(ctx, q, 0, 10); err != nil || total != want {
			t.Fatalf("search %q: %d, want %d (%v)", q, total, want, err)
		}
	}
}
