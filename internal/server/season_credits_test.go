package server

import (
	"net/http"
	"testing"

	"framepage/internal/tmdb/tmdbfake"
)

type seriesCastBody struct {
	Person    personBody `json:"person"`
	Character *string    `json:"character"`
	Episodes  *int       `json:"episodes"`
}

type departmentBody struct {
	Department string      `json:"department"`
	People     []makerBody `json:"people"`
}

type seriesCreditsBody struct {
	Cast        []seriesCastBody `json:"cast"`
	Departments []departmentBody `json:"departments"`
}

type seasonPeopleBody struct {
	Cast      []seriesCastBody `json:"cast"`
	Makers    []makerBody      `json:"makers"`
	CastCount int              `json:"castCount"`
	CrewCount int              `json:"crewCount"`
}

type episodeCreditsBody struct {
	Cast       []seriesCastBody `json:"cast"`
	GuestStars []struct {
		Person    personBody `json:"person"`
		Character *string    `json:"character"`
	} `json:"guestStars"`
	Makers      []makerBody      `json:"makers"`
	Departments []departmentBody `json:"departments"`
}

func getJSON(t *testing.T, c *client, path string, out any) {
	t.Helper()
	resp := c.do(t, http.MethodGet, path, nil)
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, out)
}

// A season's own people come with the season and in a full list; an
// episode has its guest stars and crew beside the season's cast. All of it
// was imported with the series and is read without asking TMDB.
func TestSeasonAndEpisodeCredits(t *testing.T) {
	env, _, account := movieEnv(t)
	id := seriesPid(95396)
	// Not in the catalog yet: the credits never import.
	expectError(t, account.do(t, http.MethodGet, "/api/series/"+id+"/seasons/1/credits", nil), http.StatusNotFound, "series_not_found")
	expectError(t, account.do(t, http.MethodGet, "/api/series/"+id+"/seasons/1/episodes/1/credits", nil), http.StatusNotFound, "series_not_found")
	getSeason(t, account, id, "1", "en")

	before := tmdbfake.Requests.Load()
	var s1 seasonPeopleBody
	getJSON(t, account, "/api/series/"+id+"/seasons/1?lang=en", &s1)
	if len(s1.Cast) != 3 || s1.Cast[0].Person.Name != "Adam Scott" || *s1.Cast[0].Episodes != 3 || *s1.Cast[0].Character != "Mark Scout" ||
		s1.Cast[2].Person.Name != "Patricia Arquette" || s1.CastCount != 3 || s1.CrewCount != 2 || len(s1.Makers) != 0 {
		t.Fatalf("season 1 people: %+v", s1)
	}
	var s2 seasonPeopleBody
	getJSON(t, account, "/api/series/"+id+"/seasons/2?lang=ru", &s2)
	if len(s2.Cast) != 2 || s2.Cast[0].Person.Name != "Адам Скотт" || *s2.Cast[1].Character != "Helly R. / Helena Eagan" || *s2.Cast[1].Episodes != 2 {
		t.Fatalf("season 2 people: %+v", s2)
	}
	// TMDB has no people for the Specials.
	var sp seasonPeopleBody
	getJSON(t, account, "/api/series/"+id+"/seasons/0?lang=en", &sp)
	if len(sp.Cast) != 0 || sp.CastCount != 0 || sp.CrewCount != 0 {
		t.Fatalf("specials people: %+v", sp)
	}

	var full seriesCreditsBody
	getJSON(t, account, "/api/series/"+id+"/seasons/1/credits?lang=en", &full)
	if len(full.Cast) != 3 || len(full.Departments) != 2 || full.Departments[0].Department != "Directing" ||
		full.Departments[0].People[0].Person.Name != "Ben Stiller" || full.Departments[1].People[0].Jobs[0] != "Writer" {
		t.Fatalf("season credits: %+v", full)
	}
	// The series' own cast stays the whole series': the season's own actor
	// is not in it.
	var series seriesCreditsBody
	getJSON(t, account, "/api/series/"+id+"/credits?lang=en", &series)
	if len(series.Cast) != 2 {
		t.Fatalf("series cast: %+v", series.Cast)
	}

	var e1 episodeCreditsBody
	getJSON(t, account, "/api/series/"+id+"/seasons/1/episodes/1/credits?lang=en", &e1)
	if len(e1.Cast) != 3 || len(e1.GuestStars) != 1 || e1.GuestStars[0].Person.Name != "Michael Chernus" || *e1.GuestStars[0].Character != "Ricken" {
		t.Fatalf("episode 1 cast: %+v", e1)
	}
	if len(e1.Makers) != 2 || e1.Makers[0].Person.Name != "Ben Stiller" || e1.Makers[0].Jobs[0] != "Director" ||
		e1.Makers[1].Person.Name != "Dan Erickson" || e1.Makers[1].Jobs[0] != "Writer" {
		t.Fatalf("episode 1 makers: %+v", e1.Makers)
	}
	if len(e1.Departments) != 3 || e1.Departments[2].Department != "Camera" {
		t.Fatalf("episode 1 crew: %+v", e1.Departments)
	}
	var ru episodeCreditsBody
	getJSON(t, account, "/api/series/"+id+"/seasons/1/episodes/1/credits?lang=ru", &ru)
	if ru.GuestStars[0].Person.Name != "Майкл Чернус" || *ru.GuestStars[0].Character != "Рикен" {
		t.Fatalf("ru guest stars: %+v", ru.GuestStars)
	}
	var e3 episodeCreditsBody
	getJSON(t, account, "/api/series/"+id+"/seasons/1/episodes/3/credits?lang=en", &e3)
	if len(e3.GuestStars) != 0 || len(e3.Makers) != 1 || e3.Makers[0].Person.Name != "Dan Erickson" {
		t.Fatalf("episode 3: %+v", e3)
	}
	if tmdbfake.Requests.Load() != before {
		t.Fatal("season or episode people were fetched from TMDB")
	}

	expectError(t, account.do(t, http.MethodGet, "/api/series/"+id+"/seasons/9/credits", nil), http.StatusNotFound, "season_not_found")
	expectError(t, account.do(t, http.MethodGet, "/api/series/"+id+"/seasons/x/credits", nil), http.StatusNotFound, "season_not_found")
	expectError(t, account.do(t, http.MethodGet, "/api/series/"+id+"/seasons/9/episodes/1/credits", nil), http.StatusNotFound, "season_not_found")
	expectError(t, account.do(t, http.MethodGet, "/api/series/"+id+"/seasons/1/episodes/9/credits", nil), http.StatusNotFound, "episode_not_found")
	expectError(t, account.do(t, http.MethodGet, "/api/series/"+id+"/seasons/1/episodes/0/credits", nil), http.StatusNotFound, "episode_not_found")
	expectError(t, account.do(t, http.MethodGet, "/api/series/"+pidOf(157336)+"/seasons/1/credits", nil), http.StatusNotFound, "series_not_found")
	expectError(t, env.newClient().do(t, http.MethodGet, "/api/series/"+id+"/seasons/1/credits", nil), http.StatusUnauthorized, "unauthenticated")
}

// A person's filmography has their series beside their movies: the episodes
// TMDB counts, the seasons of a series in the catalog, the user's entry, and
// the series' id to open it.
func TestPersonFilmographyWithSeries(t *testing.T) {
	_, _, account := movieEnv(t)
	sev := seriesPid(95396)
	getSeries(t, account, sev, "en")
	expectStatus(t, account.do(t, http.MethodPost, "/api/library", map[string]any{"id": sev, "status": "watching"}), http.StatusCreated)

	scott := personPage(t, account, 55536, "en")
	if scott.InLibrary.Total != 1 || len(scott.Filmography) != 1 || scott.Filmography[0].Job != "Actor" {
		t.Fatalf("Adam Scott: %+v", scott)
	}
	items := scott.Filmography[0].Items
	if len(items) != 2 {
		t.Fatalf("items: %+v", items)
	}
	// Newest first: Severance (2022), then a series the catalog doesn't have.
	s, parks := items[0], items[1]
	if s.Title.Type != "series" || s.Title.ID != sev || s.Title.Title != "Severance" || *s.Character != "Mark Scout" ||
		*s.Episodes != 19 || s.Seasons == nil || *s.Seasons != 2 || s.Title.Entry == nil || s.Title.Entry.Status != "watching" {
		t.Fatalf("Severance: %+v", s)
	}
	if parks.Title.Type != "series" || parks.Title.ID != seriesPid(8592) || *parks.Episodes != 46 || parks.Seasons != nil ||
		parks.Title.Entry != nil || *parks.Title.Year != 2009 {
		t.Fatalf("Parks and Recreation: %+v", parks)
	}

	// An actor of one season, a guest star of two episodes of it.
	arquette := personPage(t, account, 4430, "en")
	if it := arquette.Filmography[0].Items[0]; *it.Episodes != 2 || *it.Seasons != 1 || *it.Character != "Harmony Cobel" {
		t.Fatalf("Patricia Arquette: %+v", it)
	}
	chernus := personPage(t, account, 1502449, "ru")
	if it := chernus.Filmography[0].Items[0]; *it.Episodes != 2 || *it.Seasons != 1 || *it.Character != "Рикен" || it.Title.Title != "Разделение" {
		t.Fatalf("Michael Chernus: %+v", it)
	}
	// The crew of a series: the episodes, no seasons.
	stiller := personPage(t, account, 7399, "en")
	var director *filmItemBody
	for _, g := range stiller.Filmography {
		if g.Job == "Director" {
			director = &g.Items[0]
		}
	}
	if director == nil || director.Title.Type != "series" || *director.Episodes != 9 || director.Seasons != nil {
		t.Fatalf("Ben Stiller: %+v", stiller.Filmography)
	}

	// A movie keeps its type and has no episodes.
	nolan := personPage(t, account, 525, "en")
	if it := nolan.Filmography[0].Items[0]; it.Title.Type != "movie" || it.Episodes != nil || it.Seasons != nil {
		t.Fatalf("Nolan: %+v", it)
	}
}
