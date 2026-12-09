package tmdb_test

import (
	"context"
	"errors"
	"testing"

	"framepage/internal/tmdb"
	"framepage/internal/tmdb/tmdbfake"
)

func TestFind(t *testing.T) {
	c := fakeClient(t)
	ctx := context.Background()
	key := tmdb.Key{Value: tmdbfake.ValidAPIKey, Format: tmdb.FormatAPIKey}

	f, err := c.Find(ctx, key, tmdb.SourceIMDb, "tt0816692", "ru")
	if err != nil || len(f.Movies) != 1 || len(f.Series) != 0 || f.Movies[0].ID != 157336 ||
		f.Movies[0].Title != "Интерстеллар" || f.Movies[0].ReleaseDate != "2014-11-05" || f.Movies[0].MediaType != tmdb.MediaMovie {
		t.Fatalf("a movie by IMDb id: %+v %v", f, err)
	}
	f, err = c.Find(ctx, key, tmdb.SourceTVDB, "371980", "en")
	if err != nil || len(f.Movies) != 0 || len(f.Series) != 1 || f.Series[0].ID != 95396 ||
		f.Series[0].Title != "Severance" || f.Series[0].ReleaseDate != "2022-02-18" || f.Series[0].MediaType != tmdb.MediaTV {
		t.Fatalf("a series by TVDB id: %+v %v", f, err)
	}
	f, err = c.Find(ctx, key, tmdb.SourceIMDb, "tt0000001", "en")
	if err != nil || len(f.Movies)+len(f.Series) != 0 {
		t.Fatalf("an unknown id: %+v %v", f, err)
	}
	if _, err := c.Find(ctx, tmdb.Key{Value: tmdbfake.RejectedAPIKey, Format: tmdb.FormatAPIKey}, tmdb.SourceIMDb, "tt0816692", "en"); !errors.Is(err, tmdb.ErrRejected) {
		t.Fatalf("bad key: %v", err)
	}
}
