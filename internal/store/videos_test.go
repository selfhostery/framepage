package store

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestVideosAreReplacedAsAWholeWithTheImportAndByTheBackfill(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	// An older import: no videos, waiting for the backfill.
	old := importMovie(t, s, 1, "Old", nil)
	if ref, ok, err := s.NextWithoutVideosCheck(ctx, 0); err != nil || !ok || ref.ID != old.ID || ref.TMDBID != 1 {
		t.Fatalf("next: %+v %v %v", ref, ok, err)
	}
	if got, err := s.VideosOf(ctx, old.ID); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("no videos: %v %v", got, err)
	}
	first := []Video{
		{Key: "aaaaaaaaaa1", Lang: "en", Type: "Trailer", Name: "A", Official: true, PublishedAt: "2014-10-01T00:00:00.000Z"},
		{Key: "aaaaaaaaaa2", Lang: "", Type: "Clip", Name: "B", PublishedAt: "2014-11-01T00:00:00.000Z"},
		{Key: "aaaaaaaaaa1", Lang: "ru", Type: "Teaser", Name: "listed twice"},
	}
	if err := s.SaveVideos(ctx, old.ID, first, now); err != nil {
		t.Fatal(err)
	}
	got, err := s.VideosOf(ctx, old.ID)
	// Newest first; a key listed twice keeps its first entry.
	if err != nil || !reflect.DeepEqual(got, []Video{first[1], first[0]}) {
		t.Fatalf("saved: %+v %v", got, err)
	}
	if _, ok, _ := s.NextWithoutVideosCheck(ctx, 0); ok {
		t.Fatal("still waiting")
	}
	if err := s.SaveVideos(ctx, 9999, first, now); err != ErrNotFound {
		t.Fatalf("unknown title: %v", err)
	}
	if ok, _ := s.HasVideo(ctx, "aaaaaaaaaa2"); !ok {
		t.Fatal("the key is known")
	}
	if ok, _ := s.HasVideo(ctx, "zzzzzzzzzzz"); ok {
		t.Fatal("an unknown key is not")
	}

	// An import with videos replaces them; one fetched without leaves them.
	in := Title{Type: TitleTypeMovie, TMDBID: 1, OriginalTitle: "Old", Texts: map[string]TitleText{"en": {Title: "Old"}}}
	if _, err := s.UpsertTitle(ctx, in, now); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.VideosOf(ctx, old.ID); len(got) != 2 {
		t.Fatalf("an import without videos keeps them: %+v", got)
	}
	in.Videos, in.VideosChecked = []Video{{Key: "bbbbbbbbbb1", Type: "Teaser", Name: "C"}}, true
	if _, err := s.UpsertTitle(ctx, in, now); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.VideosOf(ctx, old.ID); len(got) != 1 || got[0].Key != "bbbbbbbbbb1" {
		t.Fatalf("replaced: %+v", got)
	}
	if ok, _ := s.HasVideo(ctx, "aaaaaaaaaa2"); ok {
		t.Fatal("a replaced video is gone")
	}
	// A new movie fetched with no videos at all is checked too.
	none := Title{Type: TitleTypeMovie, TMDBID: 2, OriginalTitle: "None", Texts: map[string]TitleText{"en": {Title: "None"}}, VideosChecked: true}
	saved, err := s.UpsertTitle(ctx, none, now)
	if err != nil {
		t.Fatal(err)
	}
	if ref, ok, _ := s.NextWithoutVideosCheck(ctx, 0); ok {
		t.Fatalf("checked: %+v", ref)
	}
	// Deleting a movie removes its videos.
	if _, err := s.db.ExecContext(ctx, `DELETE FROM titles WHERE id = ?`, old.ID); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, "title_videos"); n != 0 {
		t.Fatalf("%d videos left (title %d)", n, saved.ID)
	}
}
