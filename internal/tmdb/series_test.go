package tmdb_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"

	"framepage/internal/tmdb"
	"framepage/internal/tmdb/tmdbfake"
)

func TestSeriesWithSeasonsAndCredits(t *testing.T) {
	c := fakeClient(t)
	key := tmdb.Key{Value: tmdbfake.ValidAPIKey, Format: tmdb.FormatAPIKey}
	tmdbfake.Requests.Store(0)
	tmdbfake.SeasonCreditRequests.Store(0)
	s, err := c.Series(context.Background(), key, 95396, "en")
	if err != nil {
		t.Fatal(err)
	}
	// One request for the series and its seasons, then one per season for its
	// people (Specials have none: TMDB answers 404, which is no error).
	if n, sc := tmdbfake.Requests.Load(), tmdbfake.SeasonCreditRequests.Load(); n-sc != 1 || sc != 3 {
		t.Errorf("a short series takes one request and one per season, took %d and %d", n-sc, sc)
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
	s1 := s.SeasonDetails[1]
	if len(s1.AggregateCredits.Cast) != 3 || s1.AggregateCredits.Cast[2].Name != "Patricia Arquette" ||
		s1.AggregateCredits.Cast[0].TotalEpisodeCount != 3 || len(s1.AggregateCredits.Crew) != 2 {
		t.Fatalf("season 1 credits: %+v", s1.AggregateCredits)
	}
	if sp := s.SeasonDetails[0].AggregateCredits; len(sp.Cast)+len(sp.Crew) != 0 {
		t.Fatalf("specials credits: %+v", sp)
	}
	if e := s1.Episodes[0]; len(e.GuestStars) != 1 || e.GuestStars[0].Character != "Ricken" || len(e.Crew) != 3 ||
		e.Crew[0].Job != "Director" || e.Crew[0].Name != "Ben Stiller" {
		t.Fatalf("episode people: %+v %+v", e.GuestStars, e.Crew)
	}
	ru, err := c.Series(context.Background(), key, 95396, "ru")
	if err != nil || ru.Name != "Разделение" || ru.SeasonDetails[1].Episodes[1].Name != "Эпизод 2" {
		t.Fatalf("ru: %+v %v", ru.SeasonDetails[1], err)
	}
	if g := ru.SeasonDetails[1].Episodes[0].GuestStars; len(g) != 1 || g[0].Name != "Майкл Чернус" || g[0].Character != "Рикен" {
		t.Fatalf("ru guest stars: %+v", g)
	}
	if c := ru.SeasonDetails[1].AggregateCredits.Cast; len(c) != 3 || c[0].Name != "Адам Скотт" {
		t.Fatalf("ru season cast: %+v", c)
	}
}

// A season's people that TMDB can't send fail the whole series: an import
// never stores a season without them.
func TestSeasonCreditsFailureFailsTheSeries(t *testing.T) {
	fake := httptest.NewServer(tmdbfake.Handler())
	t.Cleanup(fake.Close)
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/aggregate_credits") {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		u, _ := url.Parse(fake.URL)
		httputil.NewSingleHostReverseProxy(u).ServeHTTP(w, r)
	}))
	t.Cleanup(broken.Close)
	key := tmdb.Key{Value: tmdbfake.ValidAPIKey, Format: tmdb.FormatAPIKey}
	if _, err := tmdb.New(broken.URL+"/3").Series(context.Background(), key, 95396, "en"); !errors.Is(err, tmdb.ErrUnavailable) {
		t.Fatalf("err = %v, want unavailable", err)
	}
}

// 18 seasons don't fit next to the extras in one request (at most 20
// appended items): the seasons left out come with a second one.
func TestLongSeriesTakesMoreRequests(t *testing.T) {
	c := fakeClient(t)
	key := tmdb.Key{Value: tmdbfake.ValidAPIKey, Format: tmdb.FormatAPIKey}
	tmdbfake.Requests.Store(0)
	tmdbfake.SeasonCreditRequests.Store(0)
	s, err := c.Series(context.Background(), key, 456, "en")
	if err != nil {
		t.Fatal(err)
	}
	if n, sc := tmdbfake.Requests.Load(), tmdbfake.SeasonCreditRequests.Load(); n-sc != 2 || sc != 18 {
		t.Errorf("requests = %d and %d for the seasons' people, want 2 and 18", n-sc, sc)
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

// Series search fills the movie fields from the series' own; the mixed search
// keeps movies and series in TMDB's order and leaves people out.
func TestSearchSeriesAndMulti(t *testing.T) {
	c := fakeClient(t)
	key := tmdb.Key{Value: tmdbfake.ValidAPIKey, Format: tmdb.FormatAPIKey}
	res, err := c.SearchSeries(context.Background(), key, "сим", "ru")
	if err != nil || len(res) != 1 || res[0].ID != 456 || res[0].Title != "Симпсоны" || res[0].OriginalTitle != "The Simpsons" ||
		res[0].ReleaseDate != "1989-12-17" || res[0].MediaType != tmdb.MediaTV {
		t.Fatalf("series: %+v %v", res, err)
	}
	all, err := c.SearchMulti(context.Background(), key, "s", "en")
	if err != nil || len(all) == 0 {
		t.Fatalf("multi: %+v %v", all, err)
	}
	var movies, series int
	for _, r := range all {
		switch r.MediaType {
		case tmdb.MediaMovie:
			movies++
		case tmdb.MediaTV:
			series++
			if r.Title == "" {
				t.Fatalf("a series without its title: %+v", r)
			}
		default:
			t.Fatalf("a person in the results: %+v", r)
		}
	}
	if movies == 0 || series == 0 {
		t.Fatalf("both kinds expected: %d movies, %d series", movies, series)
	}
}
