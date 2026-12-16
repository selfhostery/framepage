package tmdb_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"framepage/internal/tmdb"
	"framepage/internal/tmdb/tmdbfake"
)

func fakeClient(t *testing.T) *tmdb.Client {
	t.Helper()
	srv := httptest.NewServer(tmdbfake.Handler())
	t.Cleanup(srv.Close)
	return tmdb.New(srv.URL + "/3")
}

func TestSearchMovies(t *testing.T) {
	c := fakeClient(t)
	ctx := context.Background()
	for _, key := range []tmdb.Key{
		{Value: tmdbfake.ValidToken, Format: tmdb.FormatToken},
		{Value: tmdbfake.ValidAPIKey, Format: tmdb.FormatAPIKey},
	} {
		res, err := c.SearchMovies(ctx, key, "интерстел", "ru")
		if err != nil || len(res) != 1 || res[0].ID != 157336 || res[0].Title != "Интерстеллар" || res[0].OriginalTitle != "Interstellar" {
			t.Fatalf("%s: %+v %v", key.Format, res, err)
		}
	}
	res, err := c.SearchMovies(ctx, tmdb.Key{Value: tmdbfake.ValidToken, Format: tmdb.FormatToken}, "nothing like this", "en")
	if err != nil || len(res) != 0 {
		t.Fatalf("no results: %+v %v", res, err)
	}
	if _, err := c.SearchMovies(ctx, tmdb.Key{Value: tmdbfake.RejectedAPIKey, Format: tmdb.FormatAPIKey}, "x", "en"); !errors.Is(err, tmdb.ErrRejected) {
		t.Fatalf("bad key: %v", err)
	}
}

func TestMoviePosters(t *testing.T) {
	c := fakeClient(t)
	key := tmdb.Key{Value: tmdbfake.ValidToken, Format: tmdb.FormatToken}
	ctx := context.Background()
	en, err := c.MoviePosters(ctx, key, 157336, "en")
	if err != nil || len(en) != 3 || en[0].FilePath != "/interstellar.jpg" || en[1].FilePath != "/interstellar-en-2.jpg" ||
		en[0].Width == 0 || en[0].Height == 0 || *en[0].ISO != "en" {
		t.Fatalf("en: %+v %v", en, err)
	}
	ru, err := c.MoviePosters(ctx, key, 157336, "ru")
	if err != nil || len(ru) != 2 || ru[0].FilePath != "/interstellar-ru.jpg" {
		t.Fatalf("ru: %+v %v", ru, err)
	}
	one, err := c.MoviePosters(ctx, key, 129, "en")
	if err != nil || len(one) != 1 {
		t.Fatalf("spirited: %+v %v", one, err)
	}
	if _, err := c.MoviePosters(ctx, key, 1, "en"); !errors.Is(err, tmdb.ErrNotFound) {
		t.Fatalf("missing movie: %v", err)
	}
	if _, err := c.MoviePosters(ctx, tmdb.Key{Value: tmdbfake.RejectedAPIKey, Format: tmdb.FormatAPIKey}, 129, "en"); !errors.Is(err, tmdb.ErrRejected) {
		t.Fatalf("bad key: %v", err)
	}
}

func TestMovieDetails(t *testing.T) {
	c := fakeClient(t)
	key := tmdb.Key{Value: tmdbfake.ValidToken, Format: tmdb.FormatToken}
	m, err := c.Movie(context.Background(), key, 129, "ru")
	if err != nil {
		t.Fatal(err)
	}
	if m.Title != "Унесённые призраками" || m.OriginalTitle != "千と千尋の神隠し" || m.Runtime != 125 ||
		len(m.Directors()) != 1 || m.Directors()[0] != "Хаяо Миядзаки" || m.PosterPath != "/spirited-ru.jpg" ||
		m.GenreNames()[0] != "мультфильм" || m.Countries()[0] != "JP" {
		t.Fatalf("details: %+v", m)
	}
	if _, err := c.Movie(context.Background(), key, 1, "en"); !errors.Is(err, tmdb.ErrNotFound) {
		t.Fatalf("missing movie: %v", err)
	}
}

// TMDB's own failures reach the caller as the errors the client already knows.
func TestMovieRequestsReportTMDBTrouble(t *testing.T) {
	c := fakeClient(t)
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		key  string
		want error
	}{
		{"rejected", tmdbfake.RejectedAPIKey, tmdb.ErrRejected},
		{"busy", tmdbfake.BusyAPIKey, tmdb.ErrRateLimited},
		{"down", tmdbfake.BrokenAPIKey, tmdb.ErrUnavailable},
	} {
		key := tmdb.Key{Value: tc.key, Format: tmdb.FormatAPIKey}
		if _, err := c.SearchMovies(ctx, key, "inter", "en"); !errors.Is(err, tc.want) {
			t.Errorf("%s: search: %v", tc.name, err)
		}
		if _, err := c.Movie(ctx, key, 157336, "en"); !errors.Is(err, tc.want) {
			t.Errorf("%s: movie: %v", tc.name, err)
		}
	}
}

// The key must never end up in an error: it would reach the logs.
func TestMovieRequestsNeverPutTheKeyInErrors(t *testing.T) {
	srv := httptest.NewServer(tmdbfake.Handler())
	url := srv.URL + "/3"
	srv.Close() // nobody listens any more
	key := tmdb.Key{Value: tmdbfake.ValidAPIKey, Format: tmdb.FormatAPIKey}
	_, err := tmdb.New(url).SearchMovies(context.Background(), key, "inter", "en")
	if !errors.Is(err, tmdb.ErrUnavailable) || strings.Contains(err.Error(), tmdbfake.ValidAPIKey) {
		t.Fatalf("unreachable TMDB: %v", err)
	}
}

// The language names TMDB understands, and a bad body.
func TestMovieLanguagesAndBadBody(t *testing.T) {
	c := fakeClient(t)
	key := tmdb.Key{Value: tmdbfake.ValidToken, Format: tmdb.FormatToken}
	en, err := c.Movie(context.Background(), key, 157336, "en")
	if err != nil || en.Title != "Interstellar" || en.Directors()[0] != "Christopher Nolan" || en.PosterPath != "/interstellar.jpg" {
		t.Fatalf("en: %+v %v", en, err)
	}
	ru, err := c.Movie(context.Background(), key, 157336, "ru")
	if err != nil || ru.Title != "Интерстеллар" || ru.Directors()[0] != "Кристофер Нолан" || ru.PosterPath != "/interstellar-ru.jpg" {
		t.Fatalf("ru: %+v %v", ru, err)
	}

	html := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("<html>")) }))
	defer html.Close()
	if _, err := tmdb.New(html.URL).Movie(context.Background(), key, 1, "en"); !errors.Is(err, tmdb.ErrUnavailable) {
		t.Fatalf("not JSON: %v", err)
	}
}

func TestPerson(t *testing.T) {
	c := fakeClient(t)
	ctx := context.Background()
	key := tmdb.Key{Value: tmdbfake.ValidToken, Format: tmdb.FormatToken}
	ru, err := c.Person(ctx, key, 525, "ru")
	if err != nil || ru.ID != 525 || ru.Name != "Кристофер Нолан" || ru.Birthday != "1970-07-30" || ru.IMDbID == "" ||
		ru.KnownFor != "Directing" || ru.ProfilePath != "/nolan.jpg" || ru.Biography == "" {
		t.Fatalf("ru: %+v %v", ru, err)
	}
	if len(ru.CombinedCredits.Cast) != 0 || len(ru.CombinedCredits.Crew) < 10 {
		t.Fatalf("credits: %d cast, %d crew", len(ru.CombinedCredits.Cast), len(ru.CombinedCredits.Crew))
	}
	en, err := c.Person(ctx, key, 3895, "en")
	if err != nil || en.Name != "Michael Caine" || len(en.CombinedCredits.Cast) == 0 || en.CombinedCredits.Cast[0].Character == "" {
		t.Fatalf("en: %+v %v", en, err)
	}
	if dead, err := c.Person(ctx, key, 1129, "en"); err != nil || dead.Deathday != "2018-02-09" {
		t.Fatalf("deathday: %+v %v", dead, err)
	}
	if _, err := c.Person(ctx, key, 1, "en"); !errors.Is(err, tmdb.ErrNotFound) {
		t.Fatalf("unknown person: %v", err)
	}
}

func TestCollection(t *testing.T) {
	c := fakeClient(t)
	ctx := context.Background()
	key := tmdb.Key{Value: tmdbfake.ValidToken, Format: tmdb.FormatToken}
	ru, err := c.Collection(ctx, key, tmdbfake.CollectionID, "ru")
	if err != nil || ru.ID != tmdbfake.CollectionID || ru.Name != tmdbfake.CollectionName("ru-RU") || ru.Overview == "" ||
		ru.PosterPath == "" || ru.BackdropPath == "" || len(ru.Parts) != 5 {
		t.Fatalf("ru: %+v %v", ru, err)
	}
	en, err := c.Collection(ctx, key, tmdbfake.CollectionID, "en")
	if err != nil || en.Name != "Stargazers Collection" {
		t.Fatalf("en: %+v %v", en, err)
	}
	var interstellar, undated tmdb.CollectionPart
	for _, p := range en.Parts {
		switch p.ID {
		case 157336:
			interstellar = p
		case tmdbfake.UndatedID:
			undated = p
		}
	}
	if interstellar.Title != "Interstellar" || interstellar.ReleaseDate != "2014-11-05" || interstellar.PosterPath == "" || undated.ReleaseDate != "" {
		t.Fatalf("parts: %+v %+v", interstellar, undated)
	}
	if _, err := c.Collection(ctx, key, 1, "en"); !errors.Is(err, tmdb.ErrNotFound) {
		t.Fatalf("unknown collection: %v", err)
	}
	busy := tmdb.Key{Value: tmdbfake.BusyAPIKey, Format: tmdb.FormatAPIKey}
	if _, err := c.Collection(ctx, busy, tmdbfake.CollectionID, "en"); !errors.Is(err, tmdb.ErrRateLimited) {
		t.Fatalf("busy: %v", err)
	}
}

func TestMovieSaysWhichCollectionItBelongsTo(t *testing.T) {
	c := fakeClient(t)
	key := tmdb.Key{Value: tmdbfake.ValidToken, Format: tmdb.FormatToken}
	in, err := c.Movie(context.Background(), key, 27205, "en")
	if err != nil || in.BelongsToCollection == nil || in.BelongsToCollection.ID != tmdbfake.CollectionID {
		t.Fatalf("Inception: %+v %v", in.BelongsToCollection, err)
	}
	alone, err := c.Movie(context.Background(), key, 129, "en")
	if err != nil || alone.BelongsToCollection != nil {
		t.Fatalf("Spirited Away: %+v %v", alone.BelongsToCollection, err)
	}
}

func TestMovieFacts(t *testing.T) {
	c := fakeClient(t)
	key := tmdb.Key{Value: tmdbfake.ValidToken, Format: tmdb.FormatToken}
	m, err := c.Movie(context.Background(), key, 157336, "en")
	if err != nil {
		t.Fatal(err)
	}
	if m.Budget != 165000000 || m.Revenue != 701729206 {
		t.Fatalf("money: %d %d", m.Budget, m.Revenue)
	}
	if got := strings.Join(m.CompanyNames(), "|"); got != "Legendary Pictures|Syncopy|Lynda Obst Productions" {
		t.Fatalf("companies: %s", got)
	}
	var ru *tmdb.CountryReleases
	for i, r := range m.ReleaseDates.Results {
		if r.Country == "RU" {
			ru = &m.ReleaseDates.Results[i]
		}
	}
	if len(m.ReleaseDates.Results) != 3 || ru == nil || len(ru.Releases) != 3 || ru.Releases[2].Certification != "12+" ||
		ru.Releases[2].Type != 3 || ru.Releases[2].Date != "2014-11-06T00:00:00.000Z" {
		t.Fatalf("releases: %+v", m.ReleaseDates.Results)
	}

	none, err := c.Movie(context.Background(), key, 496243, "en")
	if err != nil || none.Budget != 0 || none.Revenue != 0 || len(none.CompanyNames()) != 0 || len(none.ReleaseDates.Results) != 0 {
		t.Fatalf("a movie with no facts: %+v %v", none, err)
	}
}

func TestMovieVideosKeepOnlyYouTubeWithAGoodKey(t *testing.T) {
	var asked url.Values
	fake := tmdbfake.Handler()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/3/movie/157336" {
			asked = r.URL.Query()
		}
		fake.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	c := tmdb.New(srv.URL + "/3")
	key := tmdb.Key{Value: tmdbfake.ValidToken, Format: tmdb.FormatToken}

	m, err := c.Movie(context.Background(), key, 157336, "ru")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(asked.Get("append_to_response"), "videos") || asked.Get("include_video_language") != "ru,en,de,null" {
		t.Fatalf("request: %v", asked)
	}
	// The request asked for Russian, English, German and no language: no French video comes.
	var ru, de, other int
	for _, v := range m.Videos.Results {
		switch v.Language {
		case "ru":
			ru++
		case "de":
			de++
		case "en":
		default:
			other++
		}
	}
	if ru != 2 || de != 1 || other != 0 {
		t.Fatalf("videos: %+v", m.Videos.Results)
	}
	kept := tmdb.YouTubeVideos(m.Videos.Results)
	for _, v := range kept {
		if v.Site != "YouTube" || !tmdb.ValidVideoKey(v.Key) {
			t.Fatalf("kept %+v", v)
		}
	}
	if len(kept) != len(m.Videos.Results)-2 { // the Vimeo one and the bad key
		t.Fatalf("kept %d of %d", len(kept), len(m.Videos.Results))
	}
	none, err := c.Movie(context.Background(), key, 496243, "en")
	if err != nil || len(none.Videos.Results) != 0 {
		t.Fatalf("a movie with no videos: %+v %v", none.Videos, err)
	}
}

func TestVideosInOtherLanguages(t *testing.T) {
	c := fakeClient(t)
	key := tmdb.Key{Value: tmdbfake.ValidToken, Format: tmdb.FormatToken}
	ja, err := c.Videos(context.Background(), key, 129, "ja")
	if err != nil || len(ja) != 1 || ja[0].Key != "jaTrailer01" || ja[0].Language != "ja" || !ja[0].Official {
		t.Fatalf("ja: %+v %v", ja, err)
	}
	all, err := c.Videos(context.Background(), key, 157336, "ru", "fr")
	if err != nil || len(all) != 3 {
		t.Fatalf("ru and fr: %+v %v", all, err)
	}
	if _, err := c.Videos(context.Background(), key, 1, "en"); !errors.Is(err, tmdb.ErrNotFound) {
		t.Fatalf("unknown movie: %v", err)
	}
	if tmdb.ValidVideoKey("short") || tmdb.ValidVideoKey("has space!!") || tmdb.ValidVideoKey("twelve_chars") || !tmdb.ValidVideoKey("aB-_1234567") {
		t.Fatal("key shapes")
	}
}
