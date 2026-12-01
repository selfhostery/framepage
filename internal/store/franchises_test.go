package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"framepage/internal/publicid"
)

func duneInput() FranchiseInput {
	y21, y24 := 2021, 2024
	return FranchiseInput{
		TMDBID: 726871, PosterPath: "/dune.jpg", BackdropPath: "/dune-bg.jpg",
		Texts: map[string]FranchiseText{
			"en": {Name: "Dune Collection", Overview: "Sand.", Parts: []FranchisePart{
				{TMDBID: 438631, Title: "Dune", OriginalTitle: "Dune", ReleaseDate: "2021-09-15", Year: &y21, PosterPath: "/d1.jpg"},
				{TMDBID: 693134, Title: "Dune: Part Two", OriginalTitle: "Dune: Part Two", ReleaseDate: "2024-02-27", Year: &y24, PosterPath: "/d2.jpg"},
			}},
			"ru": {Name: "Дюна: Коллекция", Parts: []FranchisePart{
				{TMDBID: 438631, Title: "Дюна", OriginalTitle: "Dune", ReleaseDate: "2021-09-15", Year: &y21},
			}},
		},
	}
}

func TestSaveFranchiseLinksTheMovieAndKeepsTextsPerLanguage(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	a := importMovie(t, s, 438631, "Dune", nil)
	b := importMovie(t, s, 693134, "Dune: Part Two", nil)

	// Never looked up: no franchise, and the movie is waiting for the backfill.
	if f, err := s.FranchiseOfTitle(ctx, a.ID); err != nil || f != nil {
		t.Fatalf("before: %+v %v", f, err)
	}
	if ref, ok, err := s.NextWithoutFranchiseCheck(ctx, 0); err != nil || !ok || ref.ID != a.ID || ref.TMDBID != 438631 {
		t.Fatalf("next: %+v %v %v", ref, ok, err)
	}

	if err := s.SaveFranchise(ctx, a.ID, duneInput(), now); err != nil {
		t.Fatal(err)
	}
	// The second movie of the franchise reuses the row.
	if err := s.SaveFranchise(ctx, b.ID, duneInput(), now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, "franchises"); n != 1 {
		t.Fatalf("franchises = %d, want 1", n)
	}
	f, err := s.FranchiseOfTitle(ctx, b.ID)
	if err != nil || f == nil {
		t.Fatalf("franchise: %+v %v", f, err)
	}
	if f.PublicID != publicid.MustFor(publicid.TMDBCollection, 726871) || f.TMDBID != 726871 || f.PosterPath != "/dune.jpg" ||
		f.BackdropPath != "/dune-bg.jpg" || !f.FetchedAt.Equal(now.Add(time.Hour)) {
		t.Fatalf("facts: %+v", f)
	}
	if f.Texts["en"].Name != "Dune Collection" || len(f.Texts["en"].Parts) != 2 || f.Texts["ru"].Name != "Дюна: Коллекция" ||
		f.Texts["ru"].Parts[0].Title != "Дюна" || *f.Texts["en"].Parts[1].Year != 2024 || f.Texts["ru"].Overview != "" {
		t.Fatalf("texts: %+v", f.Texts)
	}
	byPub, err := s.FranchiseByPublicID(ctx, f.PublicID)
	if err != nil || byPub.ID != f.ID || len(byPub.Texts) != 2 {
		t.Fatalf("by public id: %+v %v", byPub, err)
	}
	if _, ok, _ := s.NextWithoutFranchiseCheck(ctx, 0); ok {
		t.Fatal("both movies are looked up")
	}

	// A save replaces the texts (a language TMDB sent no more is left as it was).
	in := duneInput()
	in.Texts = map[string]FranchiseText{"en": {Name: "Dune Saga"}}
	if err := s.SaveFranchise(ctx, a.ID, in, now); err != nil {
		t.Fatal(err)
	}
	if g, _ := s.FranchiseByPublicID(ctx, f.PublicID); g.Texts["en"].Name != "Dune Saga" || len(g.Texts["en"].Parts) != 0 || g.Texts["ru"].Name == "" {
		t.Fatalf("replaced: %+v", g.Texts)
	}
}

func TestClearFranchiseAndUnknowns(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	now := time.Now()
	a := importMovie(t, s, 438631, "Dune", nil)
	c := importMovie(t, s, 27205, "Inception", nil)
	if err := s.SaveFranchise(ctx, a.ID, duneInput(), now); err != nil {
		t.Fatal(err)
	}
	// Looked up and found alone: no franchise, not asked again.
	if err := s.ClearFranchise(ctx, c.ID, now); err != nil {
		t.Fatal(err)
	}
	if f, err := s.FranchiseOfTitle(ctx, c.ID); err != nil || f != nil {
		t.Fatalf("cleared: %+v %v", f, err)
	}
	if _, ok, _ := s.NextWithoutFranchiseCheck(ctx, 0); ok {
		t.Fatal("a movie without a franchise is looked up")
	}
	// A movie that left its franchise.
	if err := s.ClearFranchise(ctx, a.ID, now); err != nil {
		t.Fatal(err)
	}
	if f, _ := s.FranchiseOfTitle(ctx, a.ID); f != nil {
		t.Fatalf("still linked: %+v", f)
	}
	if n := count(t, s, "franchises"); n != 1 {
		t.Fatalf("the franchise stays in the catalog: %d", n)
	}
	for _, err := range []error{
		s.ClearFranchise(ctx, 9999, now),
		s.SaveFranchise(ctx, 9999, duneInput(), now),
		func() error { _, err := s.FranchiseByPublicID(ctx, "nothing"); return err }(),
		func() error { _, err := s.FranchiseOfTitle(ctx, 9999); return err }(),
	} {
		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
	}
	if err := s.SaveFranchise(ctx, a.ID, FranchiseInput{TMDBID: 0}, now); err == nil {
		t.Fatal("a franchise with no public id is refused")
	}
}
