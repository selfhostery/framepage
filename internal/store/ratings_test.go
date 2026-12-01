package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRatingsLifecycle(t *testing.T) {
	s, _, titles := seedCatalog(t)
	ctx := context.Background()
	inter, spirited := titles[0], titles[1]
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	week := 7 * 24 * time.Hour

	// Nothing was ever fetched: every movie is due, oldest id first.
	due, err := s.TitlesNeedingRatings(ctx, now.Add(-week), 10)
	if err != nil || len(due) != 4 || due[0].TitleID != inter.ID || due[0].TMDBID != 157336 {
		t.Fatalf("due = %+v err=%v", due, err)
	}
	if limited, _ := s.TitlesNeedingRatings(ctx, now.Add(-week), 2); len(limited) != 2 {
		t.Fatalf("limit ignored: %d", len(limited))
	}

	votes := 2200000
	url := "https://example.com/m"
	err = s.SaveTitleRatings(ctx, inter.ID, "tt0816692", []TitleRating{
		{Source: RatingIMDb, Value: 8.7, Votes: &votes, URL: &url},
		{Source: RatingPopcorn, Value: 86},
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.TitleRatings(ctx, inter.ID)
	if err != nil || len(got) != 2 || got[0].Source != RatingIMDb || *got[0].Votes != votes || *got[0].URL != url ||
		got[1].Source != RatingPopcorn || got[1].Votes != nil || got[1].URL != nil {
		t.Fatalf("ratings = %+v err=%v", got, err)
	}
	title, _ := s.TitleByID(ctx, inter.ID)
	if title.IMDbID == nil || *title.IMDbID != "tt0816692" {
		t.Fatalf("imdb id = %v", title.IMDbID)
	}

	// An empty answer is also "fetched": the movie is not due again until stale.
	if err := s.SaveTitleRatings(ctx, spirited.ID, "", nil, now); err != nil {
		t.Fatal(err)
	}
	if got, err := s.TitleRatings(ctx, spirited.ID); err != nil || len(got) != 0 {
		t.Fatalf("empty ratings = %+v err=%v", got, err)
	}
	due, _ = s.TitlesNeedingRatings(ctx, now.Add(-week), 10)
	if len(due) != 2 {
		t.Fatalf("after two saves %d movies are due, want 2: %+v", len(due), due)
	}
	// Later: the fetched ones become stale, never-fetched ones still come first.
	due, _ = s.TitlesNeedingRatings(ctx, now.Add(time.Hour), 10)
	if len(due) != 4 || due[0].TitleID == inter.ID || due[0].TitleID == spirited.ID || due[2].TitleID != inter.ID {
		t.Fatalf("stale order wrong: %+v", due)
	}

	// A new answer replaces the old rows, keeps TMDB's imdb id.
	if err := s.SaveTitleRatings(ctx, inter.ID, "tt9999999", []TitleRating{{Source: RatingMetacritic, Value: 74}}, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, _ = s.TitleRatings(ctx, inter.ID)
	if len(got) != 1 || got[0].Source != RatingMetacritic {
		t.Fatalf("replaced ratings = %+v", got)
	}
	title, _ = s.TitleByID(ctx, inter.ID)
	if *title.IMDbID != "tt0816692" {
		t.Fatalf("imdb id changed to %v; the first one stays", *title.IMDbID)
	}

	if err := s.SaveTitleRatings(ctx, 99999, "", nil, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown title: %v", err)
	}
	if err := s.SaveTitleRatings(ctx, inter.ID, "", []TitleRating{{Source: "trakt", Value: 1}}, now); err == nil {
		t.Fatal("an unknown source must be refused by the table")
	}
	if got, _ := s.TitleRatings(ctx, inter.ID); len(got) != 1 {
		t.Fatal("a failed save must leave the old ratings (one transaction)")
	}
}

func TestImportKeepsAndFillsIMDbID(t *testing.T) {
	s := openTemp(t, t.TempDir()+"/test.db")
	ctx := context.Background()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	imdb := "tt0816692"
	tt := Title{Type: TitleTypeMovie, TMDBID: 157336, OriginalTitle: "Interstellar", IMDbID: &imdb,
		Texts: map[string]TitleText{"en": {Title: "Interstellar"}}}
	got, err := s.UpsertTitle(ctx, tt, now)
	if err != nil || got.IMDbID == nil || *got.IMDbID != imdb {
		t.Fatalf("imported: %+v err=%v", got.IMDbID, err)
	}
	// A refresh that doesn't know the id doesn't wipe it.
	tt.IMDbID = nil
	got, err = s.UpsertTitle(ctx, tt, now.Add(time.Hour))
	if err != nil || got.IMDbID == nil || *got.IMDbID != imdb {
		t.Fatalf("after refresh: %v err=%v", got.IMDbID, err)
	}
}

func TestDeletingATitleDeletesItsRatings(t *testing.T) {
	s, _, titles := seedCatalog(t)
	ctx := context.Background()
	now := time.Now()
	if err := s.SaveTitleRatings(ctx, titles[0].ID, "", []TitleRating{{Source: RatingIMDb, Value: 8}}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM titles WHERE id = ?`, titles[0].ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.TitleRatings(ctx, titles[0].ID); len(got) != 0 {
		t.Fatalf("orphan ratings: %+v", got)
	}
}
