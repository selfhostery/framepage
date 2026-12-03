package tmdb_test

import (
	"context"
	"errors"
	"testing"

	"framepage/internal/tmdb"
	"framepage/internal/tmdb/tmdbfake"
)

func TestSeriesWithSeasonsAndCredits(t *testing.T) {
	c := fakeClient(t)
	key := tmdb.Key{Value: tmdbfake.ValidAPIKey, Format: tmdb.FormatAPIKey}
	tmdbfake.Requests.Store(0)
	s, err := c.Series(context.Background(), key, 95396, "en")
	if err != nil {
		t.Fatal(err)
	}
	if n := tmdbfake.Requests.Load(); n != 1 {
		t.Errorf("a short series takes one request, took %d", n)
	}
	if s.Name != "Severance" || s.Status != "Returning Series" || s.ExternalIDs.IMDbID != "tt11280740" || len(s.NetworkNames()) != 1 {
		t.Fatalf("details: %+v", s)
	}
	if len(s.SeasonDetails) != 3 || len(s.SeasonDetails[1].Episodes) != 3 || s.SeasonDetails[0].Name != "Specials" {
		t.Fatalf("seasons: %+v", s.SeasonDetails)
	}
	if e := s.SeasonDetails[1].Episodes[0]; e.ID != 4101 || e.Name != "Good News About Hell" || e.Runtime != 57 || e.AirDate != "2022-02-18" {
		t.Fatalf("episode: %+v", e)
	}
	if len(s.AggregateCredits.Cast) != 2 || len(s.AggregateCredits.Cast[1].Roles) != 2 || len(s.CreatedBy) != 1 {
		t.Fatalf("credits: %+v %+v", s.AggregateCredits, s.CreatedBy)
	}
	if len(s.ContentRatings.Results) != 2 || len(s.Videos.Results) != 2 {
		t.Fatalf("ratings and videos: %+v %+v", s.ContentRatings, s.Videos)
	}
	ru, err := c.Series(context.Background(), key, 95396, "ru")
	if err != nil || ru.Name != "Разделение" || ru.SeasonDetails[1].Episodes[1].Name != "Эпизод 2" {
		t.Fatalf("ru: %+v %v", ru.SeasonDetails[1], err)
	}
}

// 18 seasons don't fit next to the extras in one request (at most 20
// appended items): the seasons left out come with a second one.
func TestLongSeriesTakesMoreRequests(t *testing.T) {
	c := fakeClient(t)
	key := tmdb.Key{Value: tmdbfake.ValidAPIKey, Format: tmdb.FormatAPIKey}
	tmdbfake.Requests.Store(0)
	s, err := c.Series(context.Background(), key, 456, "en")
	if err != nil {
		t.Fatal(err)
	}
	if n := tmdbfake.Requests.Load(); n != 2 {
		t.Errorf("requests = %d, want 2", n)
	}
	for n := 1; n <= 18; n++ {
		if len(s.SeasonDetails[n].Episodes) != 1 {
			t.Fatalf("season %d missing: %+v", n, s.SeasonDetails[n])
		}
	}
}

func TestSeriesErrorsAndVideos(t *testing.T) {
	c := fakeClient(t)
	key := tmdb.Key{Value: tmdbfake.ValidAPIKey, Format: tmdb.FormatAPIKey}
	if _, err := c.Series(context.Background(), key, 1, "en"); !errors.Is(err, tmdb.ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
	if _, err := c.Series(context.Background(), tmdb.Key{Value: tmdbfake.BrokenAPIKey, Format: tmdb.FormatAPIKey}, 95396, "en"); !errors.Is(err, tmdb.ErrUnavailable) {
		t.Fatalf("broken: %v", err)
	}
	v, err := c.SeriesVideos(context.Background(), key, 1429, "ja")
	if err != nil || len(v) != 1 || v[0].Key != "aotTrailrJa" {
		t.Fatalf("videos: %+v %v", v, err)
	}
}

// A season the series lists but TMDB leaves out would be stored empty and
// never asked for again: the answer is refused.
func TestSeriesMissingASeasonIsAnError(t *testing.T) {
	c := fakeClient(t)
	key := tmdb.Key{Value: tmdbfake.ValidAPIKey, Format: tmdb.FormatAPIKey}
	if _, err := c.Series(context.Background(), key, 62, "en"); !errors.Is(err, tmdb.ErrUnavailable) {
		t.Fatalf("missing season: %v", err)
	}
}
