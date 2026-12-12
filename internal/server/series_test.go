package server

import (
	"net/http"
	"testing"

	"framepage/internal/publicid"
	"framepage/internal/tmdb/tmdbfake"
)

func seriesPid(tmdbID int) string { return publicid.MustFor(publicid.TMDBSeries, tmdbID) }

type seriesBody struct {
	ID               string   `json:"id"`
	Categories       []string `json:"categories"`
	CategoriesManual bool     `json:"categoriesManual"`
	Title            string   `json:"title"`
	OriginalTitle    string   `json:"originalTitle"`
	Year             *int     `json:"year"`
	PosterPath       string   `json:"posterPath"`
	TMDBID           int      `json:"tmdbId"`
	FirstAirDate     *string  `json:"firstAirDate"`
	LastAirDate      *string  `json:"lastAirDate"`
	NextAirDate      *string  `json:"nextAirDate"`
	Status           *string  `json:"status"`
	SeasonCount      int      `json:"seasonCount"`
	EpisodeCount     int      `json:"episodeCount"`
	EpisodeRuntime   *int     `json:"episodeRuntime"`
	Genres           []string `json:"genres"`
	Networks         []string `json:"networks"`
	AgeRating        *struct {
		Country string `json:"country"`
		Rating  string `json:"rating"`
	} `json:"ageRating"`
	IMDbID *string `json:"imdbId"`
	Cast   []struct {
		Person    personBody `json:"person"`
		Character *string    `json:"character"`
		Episodes  *int       `json:"episodes"`
	} `json:"cast"`
	Makers  []makerBody `json:"makers"`
	Trailer *struct {
		Key string `json:"key"`
	} `json:"trailer"`
	VideoCount int `json:"videoCount"`
	Seasons    []struct {
		Number       int     `json:"number"`
		Name         *string `json:"name"`
		PosterPath   *string `json:"posterPath"`
		EpisodeCount int     `json:"episodeCount"`
	} `json:"seasons"`
}

type seasonBody struct {
	Series struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	} `json:"series"`
	Number   int     `json:"number"`
	Name     *string `json:"name"`
	Overview *string `json:"overview"`
	Episodes []struct {
		Number    int     `json:"number"`
		Name      *string `json:"name"`
		AirDate   *string `json:"airDate"`
		Runtime   *int    `json:"runtime"`
		StillPath *string `json:"stillPath"`
		Kind      *string `json:"kind"`
	} `json:"episodes"`
}

func getSeries(t *testing.T, c *client, id, lang string) seriesBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/series/"+id+"?lang="+lang, nil)
	expectStatus(t, resp, http.StatusOK)
	var out seriesBody
	decode(t, resp, &out)
	return out
}

func getSeason(t *testing.T, c *client, id string, n, lang string) seasonBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/series/"+id+"/seasons/"+n+"?lang="+lang, nil)
	expectStatus(t, resp, http.StatusOK)
	var out seasonBody
	decode(t, resp, &out)
	return out
}

func TestOpeningASeriesImportsItWithSeasonsAndCredits(t *testing.T) {
	_, _, account := movieEnv(t)
	id := seriesPid(95396)
	s := getSeries(t, account, id, "en")
	if s.ID != id || s.Title != "Severance" || s.TMDBID != 95396 || *s.Year != 2022 || *s.FirstAirDate != "2022-02-18" {
		t.Fatalf("series: %+v", s)
	}
	if *s.Status != "Returning Series" || s.SeasonCount != 2 || s.EpisodeCount != 5 || s.NextAirDate != nil {
		t.Fatalf("facts: %+v", s)
	}
	// TMDB gives no usual episode length: the most common one of the regular
	// episodes is taken (54 twice).
	if s.EpisodeRuntime == nil || *s.EpisodeRuntime != 54 {
		t.Fatalf("runtime: %v", s.EpisodeRuntime)
	}
	if len(s.Networks) != 1 || s.Networks[0] != "Apple TV+" || s.AgeRating == nil || s.AgeRating.Rating != "TV-MA" || *s.IMDbID != "tt11280740" {
		t.Fatalf("networks, age, imdb: %+v", s)
	}
	if len(s.Cast) != 2 || *s.Cast[1].Character != "Helly R. / Helena Eagan" || *s.Cast[0].Episodes != 19 {
		t.Fatalf("cast: %+v", s.Cast)
	}
	// The makers of a series are its creators, not every episode's director.
	if len(s.Makers) != 1 || s.Makers[0].Person.Name != "Dan Erickson" || s.Makers[0].Jobs[0] != "Creator" {
		t.Fatalf("makers: %+v", s.Makers)
	}
	if s.Trailer == nil || s.Trailer.Key != "sevTrailer1" || s.VideoCount != 1 {
		t.Fatalf("trailer: %+v %d", s.Trailer, s.VideoCount)
	}
	if len(s.Seasons) != 3 || s.Seasons[0].Number != 0 || *s.Seasons[0].Name != "Specials" || s.Seasons[1].EpisodeCount != 3 || *s.Seasons[1].PosterPath != "/severance-s1.jpg" {
		t.Fatalf("seasons: %+v", s.Seasons)
	}

	// Russian texts, its age rating; a season with no Russian poster falls back.
	ru := getSeries(t, account, id, "ru")
	if ru.Title != "Разделение" || ru.AgeRating.Rating != "18+" || *ru.Seasons[2].PosterPath != "/severance-s2.jpg" || ru.Cast[0].Person.Name != "Адам Скотт" {
		t.Fatalf("ru: %+v", ru)
	}
	if ru.Trailer == nil || ru.Trailer.Key != "sevTeaserRu" {
		t.Fatalf("ru trailer: %+v", ru.Trailer)
	}

	// Opening it again, and its seasons, never calls TMDB.
	before := tmdbfake.Requests.Load()
	getSeries(t, account, id, "en")
	season := getSeason(t, account, id, "1", "ru")
	if tmdbfake.Requests.Load() != before {
		t.Fatal("a series in the catalog was fetched from TMDB again")
	}
	if season.Series.ID != id || season.Series.Title != "Разделение" || season.Number != 1 || *season.Name != "Сезон 1" || *season.Overview != "Первый сезон." {
		t.Fatalf("season: %+v", season)
	}
	if len(season.Episodes) != 3 || *season.Episodes[0].Name != "Хорошие новости об аде" || *season.Episodes[0].Runtime != 57 ||
		*season.Episodes[0].StillPath != "/sev-101.jpg" || *season.Episodes[2].Kind != "finale" {
		t.Fatalf("episodes: %+v", season.Episodes)
	}
	// TMDB's "Эпизод 2" is no name: the English one is shown.
	if *season.Episodes[1].Name != "Half Loop" {
		t.Fatalf("placeholder name: %q", *season.Episodes[1].Name)
	}
	specials := getSeason(t, account, id, "0", "en")
	if len(specials.Episodes) != 1 || *specials.Episodes[0].Name != "Behind the Scenes" {
		t.Fatalf("specials: %+v", specials)
	}
}

func TestSeasonOpenedFirstImportsTheSeries(t *testing.T) {
	_, _, account := movieEnv(t)
	s := getSeason(t, account, seriesPid(456), "18", "en")
	if s.Series.Title != "The Simpsons" || len(s.Episodes) != 1 || *s.Episodes[0].Name != "Season 18 opener" {
		t.Fatalf("season 18: %+v", s)
	}
	if got := getSeries(t, account, seriesPid(456), "en"); got.SeasonCount != 18 || *got.EpisodeRuntime != 22 || *got.NextAirDate != "2030-01-01" {
		t.Fatalf("series: %+v", got)
	}
}

func TestSeriesCreditsAndVideos(t *testing.T) {
	_, _, account := movieEnv(t)
	id := seriesPid(1429)
	// Not in the catalog yet: credits and videos never import.
	expectError(t, account.do(t, http.MethodGet, "/api/series/"+id+"/credits", nil), http.StatusNotFound, "series_not_found")
	expectError(t, account.do(t, http.MethodGet, "/api/series/"+id+"/videos", nil), http.StatusNotFound, "series_not_found")
	s := getSeries(t, account, id, "en")
	// A Japanese series: its Japanese trailer comes with one more request.
	if s.Trailer == nil || s.Trailer.Key != "aotTrailrJa" || s.OriginalTitle != "進撃の巨人" {
		t.Fatalf("series: %+v", s)
	}
	resp := account.do(t, http.MethodGet, "/api/series/"+id+"/videos?lang=en", nil)
	expectStatus(t, resp, http.StatusOK)
	var v struct {
		Videos []struct {
			Key string `json:"key"`
		} `json:"videos"`
	}
	decode(t, resp, &v)
	if len(v.Videos) != 1 || v.Videos[0].Key != "aotTrailrJa" {
		t.Fatalf("videos: %+v", v)
	}

	sev := seriesPid(95396)
	getSeries(t, account, sev, "en")
	resp = account.do(t, http.MethodGet, "/api/series/"+sev+"/credits?lang=en", nil)
	expectStatus(t, resp, http.StatusOK)
	var c struct {
		Cast []struct {
			Person   personBody `json:"person"`
			Episodes *int       `json:"episodes"`
		} `json:"cast"`
		Departments []struct {
			Department string      `json:"department"`
			People     []makerBody `json:"people"`
		} `json:"departments"`
	}
	decode(t, resp, &c)
	if len(c.Cast) != 2 || *c.Cast[1].Episodes != 19 || len(c.Departments) != 3 || c.Departments[0].Department != "Directing" {
		t.Fatalf("credits: %+v", c)
	}
}

func TestSeriesNotFound(t *testing.T) {
	_, _, account := movieEnv(t)
	for _, path := range []string{
		"/api/series/not-an-id",
		"/api/series/" + seriesPid(1),  // TMDB doesn't know it
		"/api/series/" + pidOf(157336), // a movie's id
		"/api/series/" + seriesPid(1) + "/seasons/1",
	} {
		expectError(t, account.do(t, http.MethodGet, path, nil), http.StatusNotFound, "series_not_found")
	}
	id := seriesPid(95396)
	getSeries(t, account, id, "en")
	for _, n := range []string{"7", "-1", "x"} {
		expectError(t, account.do(t, http.MethodGet, "/api/series/"+id+"/seasons/"+n, nil), http.StatusNotFound, "season_not_found")
	}
	// A series is not a movie: the movie endpoints don't open it.
	expectError(t, account.do(t, http.MethodGet, "/api/movies/"+id, nil), http.StatusNotFound, "movie_not_found")
	expectError(t, account.do(t, http.MethodGet, "/api/movies/"+id+"/credits", nil), http.StatusNotFound, "movie_not_found")
}

// The catalog's search finds movies and series, each with its type; type
// narrows it to one. TMDB's search does the same (all: one mixed search).
func TestSearchBothTypes(t *testing.T) {
	_, _, account := movieEnv(t)
	getSeries(t, account, seriesPid(95396), "en")
	expectStatus(t, account.do(t, http.MethodGet, "/api/movies/"+pidOf(157336), nil), http.StatusOK)
	type hit struct {
		ID, Type, Title string
	}
	search := func(path string) []hit {
		t.Helper()
		resp := account.do(t, http.MethodGet, path, nil)
		expectStatus(t, resp, http.StatusOK)
		var out struct{ Results []hit }
		decode(t, resp, &out)
		return out.Results
	}
	if got := search("/api/search?q=severance"); len(got) != 1 || got[0].Type != "series" || got[0].ID != seriesPid(95396) {
		t.Fatalf("all: %+v", got)
	}
	if got := search("/api/search?q=severance&type=movie"); len(got) != 0 {
		t.Fatalf("movies only: %+v", got)
	}
	if got := search("/api/search?q=interstellar&type=series"); len(got) != 0 {
		t.Fatalf("series only: %+v", got)
	}
	if got := search("/api/search?q=interstellar&type=movie"); len(got) != 1 || got[0].Type != "movie" {
		t.Fatalf("movie: %+v", got)
	}
	// TMDB: all is one mixed search without people; one type asks for that type.
	if got := search("/api/search/tmdb?q=severance"); len(got) != 1 || got[0].Type != "series" || got[0].Title != "Severance" {
		t.Fatalf("tmdb all: %+v", got)
	}
	if got := search("/api/search/tmdb?q=inter&type=series"); len(got) != 0 {
		t.Fatalf("tmdb series: %+v", got)
	}
	if got := search("/api/search/tmdb?q=simpsons&type=series&lang=ru"); len(got) != 1 || got[0].Title != "Симпсоны" || got[0].ID != seriesPid(456) {
		t.Fatalf("tmdb series ru: %+v", got)
	}
	if got := search("/api/search/tmdb?q=inter&type=movie"); len(got) == 0 || got[0].Type != "movie" {
		t.Fatalf("tmdb movies: %+v", got)
	}
	for _, path := range []string{"/api/search?q=x&type=books", "/api/search/tmdb?q=x&type=books"} {
		e := expectValidation(t, account.do(t, http.MethodGet, path, nil))
		if e["type"] != "invalid" {
			t.Fatalf("%s: %+v", path, e)
		}
	}
}

func TestSeriesNeedsSignInAndTMDBForImport(t *testing.T) {
	env, _, account := movieEnv(t)
	anon := env.newClient()
	expectError(t, anon.do(t, http.MethodGet, "/api/series/"+seriesPid(95396), nil), http.StatusUnauthorized, "unauthenticated")
	storeKey(t, env, tmdbfake.BrokenAPIKey)
	expectError(t, account.do(t, http.MethodGet, "/api/series/"+seriesPid(95396), nil), http.StatusBadGateway, "tmdb_unavailable")
}

// A failed request for the original language's videos keeps the English and
// Russian ones; a series TMDB answers without one of its seasons isn't stored.
func TestSeriesImportWithTMDBGaps(t *testing.T) {
	_, _, account := movieEnv(t)
	s := getSeries(t, account, seriesPid(61), "en")
	if s.Trailer == nil || s.Trailer.Key != "lupinTrlrEn" {
		t.Fatalf("videos kept: %+v", s.Trailer)
	}
	expectError(t, account.do(t, http.MethodGet, "/api/series/"+seriesPid(62), nil), http.StatusBadGateway, "tmdb_unavailable")
}
