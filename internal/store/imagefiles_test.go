package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// Every place the database keeps a TMDB image path must be in the answer:
// a missed one would have the cleanup delete a picture that is in use.
func TestReferencedImageFilesCoversEverySource(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := s.db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	title, err := s.UpsertTitle(ctx, Title{Type: TitleTypeMovie, TMDBID: 1, OriginalTitle: "M",
		PosterPath: "/titles-poster.jpg", BackdropPath: "/titles-backdrop.jpg",
		Texts: map[string]TitleText{"en": {Title: "M", PosterPath: "/text-poster.jpg", BackdropPath: "/text-backdrop.jpg"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO seasons (id, title_id, number) VALUES (1, ?, 1)`, title.ID)
	exec(`INSERT INTO season_texts (season_id, lang, poster_path) VALUES (1, 'en', '/season-poster.jpg')`)
	exec(`INSERT INTO episodes (title_id, season_number, number, tmdb_id, still_path) VALUES (?, 1, 1, 10, '/episode-still.jpg')`, title.ID)
	exec(`INSERT INTO people (public_id, tmdb_id, profile_path, created_at) VALUES ('p1', 5, '/person-photo.jpg', 'x')`)
	exec(`INSERT INTO person_filmography (person_id, lang, items, fetched_at) VALUES (1, 'en',
		'[{"tmdbId":7,"posterPath":"/filmography-poster.jpg"},{"tmdbId":8,"posterPath":""}]', 'x')`)
	if err := s.SaveFranchise(ctx, title.ID, FranchiseInput{TMDBID: 9, PosterPath: "/franchise-poster.jpg", BackdropPath: "/franchise-backdrop.jpg",
		Texts: map[string]FranchiseText{"en": {Name: "F", Parts: []FranchisePart{{TMDBID: 7, Title: "P", PosterPath: "/franchise-part.jpg"}}}}}, now); err != nil {
		t.Fatal(err)
	}
	u, err := s.CreateAccount(ctx, "anna@example.com", "hash", RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO poster_choices (account_id, title_id, lang, poster_path, updated_at) VALUES (?, ?, 'en', '/own-poster.jpg', 'x')`, u.ID, title.ID)
	exec(`INSERT INTO title_videos (title_id, key, type, name) VALUES (?, 'abcdefghijk', 'Trailer', 'T')`, title.ID)

	got, err := s.ReferencedImageFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"titles-poster.jpg", "titles-backdrop.jpg", "text-poster.jpg", "text-backdrop.jpg", "season-poster.jpg",
		"episode-still.jpg", "person-photo.jpg", "filmography-poster.jpg", "franchise-poster.jpg", "franchise-backdrop.jpg",
		"franchise-part.jpg", "own-poster.jpg"}
	for _, name := range want {
		if _, ok := got[name]; !ok {
			t.Errorf("%s is not reported as in use", name)
		}
	}
	if len(got) != len(want) {
		t.Errorf("got %d files, want %d: %v", len(got), len(want), got)
	}

	thumbs, err := s.ReferencedVideoThumbs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := thumbs["abcdefghijk.jpg"]; !ok || len(thumbs) != 1 {
		t.Errorf("thumbs = %v", thumbs)
	}
}
