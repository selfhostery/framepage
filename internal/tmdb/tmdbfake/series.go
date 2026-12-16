package tmdbfake

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// A few TV series for tests, with Russian, English and German texts. Like the
// real TMDB, an episode with no name in a language is called "Episode N" /
// "Эпизод N" / "Folge N" there, and a season with no German name "Staffel N".
// People's names and characters are the same in German as in English.
// Descriptions are short placeholders written for the tests.

// SeriesText is what differs by language for a series, a season or an episode.
type SeriesText struct {
	Name, Overview   string
	Genres           []string
	Poster, Backdrop string
}

// FakeEpisode is one episode the fake knows.
type FakeEpisode struct {
	ID, Number, Runtime int
	AirDate, Still      string
	Type                string // standard, finale, mid_season
	Vote                float64
	RU, EN, DE          SeriesText // Name and Overview only
	Guests              []FakeGuest
	Crew                []FakeJob
}

// FakeGuest is a guest star of an episode, with a translated character.
type FakeGuest struct {
	ID                     int
	RU, EN                 string // names
	Profile                string
	CharacterRU, Character string
}

// FakeJob is one job of a person on an episode.
type FakeJob struct {
	ID              int
	RU, EN          string
	Department, Job string
}

// FakeSeason is one season with its episodes and its own cast and crew
// (/tv/{id}/season/{n}/aggregate_credits; none = TMDB has none: 404).
type FakeSeason struct {
	ID, Number int
	AirDate    string
	RU, EN, DE SeriesText // Name, Overview and Poster
	Episodes   []FakeEpisode
	Cast       []FakeCast
	Crew       []FakeCrew
}

// FakeCast is an actor of a series with their characters (most episodes first).
type FakeCast struct {
	ID         int
	RU, EN     string // names
	Profile    string
	Characters []string
	Episodes   int
}

// FakeCrew is a crew member of a series with their jobs.
type FakeCrew struct {
	ID         int
	RU, EN     string
	Department string
	Jobs       []string
	Episodes   int
}

// FakeSeries is one series the fake knows.
type FakeSeries struct {
	ID                                int
	IMDbID                            string
	TVDBID                            int // 0 = unknown
	OriginalName, OriginalLanguage    string
	FirstAirDate, LastAirDate, Status string
	Type                              string
	NextAirDate                       string // "" = no next episode known
	Vote                              float64
	Votes                             int
	RunTime                           []int // episode_run_time, often empty on TMDB now
	Countries, Companies, Networks    []string
	Ratings                           map[string]string // country → age rating
	Creators                          []FakeCrew        // created_by (Jobs unused)
	Cast                              []FakeCast
	Crew                              []FakeCrew
	Seasons                           []FakeSeason
	Videos                            []Video
	RU, EN                            SeriesText
	// DE is the German text; a series without one is answered in English.
	DE SeriesText
	// Unsent are seasons the series lists but TMDB leaves out of its answer;
	// VideosDown makes /tv/{id}/videos fail as if TMDB were down.
	Unsent     []int
	VideosDown bool
}

func (s FakeSeries) text(lang string) SeriesText {
	switch {
	case strings.HasPrefix(lang, "ru"):
		return s.RU
	case strings.HasPrefix(lang, "de") && s.DE.Name != "":
		return s.DE
	}
	return s.EN
}

// longSeasons makes a series of n seasons with one episode each, to check that
// the client asks for the seasons that don't fit in one request.
func longSeasons(n int) []FakeSeason {
	out := make([]FakeSeason, 0, n)
	for i := 1; i <= n; i++ {
		num := strconv.Itoa(i)
		out = append(out, FakeSeason{ID: 9000 + i, Number: i, AirDate: strconv.Itoa(1989+i) + "-09-01",
			RU: SeriesText{Name: "Сезон " + num}, EN: SeriesText{Name: "Season " + num}, DE: SeriesText{Name: "Staffel " + num},
			Episodes: []FakeEpisode{{ID: 90000 + i, Number: 1, Runtime: 22, AirDate: strconv.Itoa(1989+i) + "-09-01", Type: "standard",
				RU: SeriesText{Name: "Начало сезона " + num}, EN: SeriesText{Name: "Season " + num + " opener"}}}})
	}
	return out
}

// SeriesList is what the fake TMDB knows about series. Tests rely on these
// ids, names and numbers. Severance has Specials, an episode with no Russian
// name and one with no German name, a season with no German name, an
// English, a Russian and a German video; The Simpsons has 18 seasons (more than
// one request holds); Attack on Titan is Japanese with a Japanese trailer
// TMDB gives only when that language is asked for.
var SeriesList = []FakeSeries{
	{ID: 95396, IMDbID: "tt11280740", TVDBID: 371980, OriginalName: "Severance", OriginalLanguage: "en",
		FirstAirDate: "2022-02-18", LastAirDate: "2025-03-21", Status: "Returning Series", Type: "Scripted",
		Vote: 8.4, Votes: 2900, Countries: []string{"US"}, Companies: []string{"Red Hour Productions", "Fifth Season"},
		Networks: []string{"Apple TV+"}, Ratings: map[string]string{"US": "TV-MA", "RU": "18+", "DE": "16"},
		Creators: []FakeCrew{{ID: 1910848, RU: "Дэн Эриксон", EN: "Dan Erickson"}},
		Cast: []FakeCast{
			{ID: 55536, RU: "Адам Скотт", EN: "Adam Scott", Profile: "/adam-scott.jpg", Characters: []string{"Mark Scout"}, Episodes: 19},
			{ID: 1240487, RU: "Бритт Лоуэр", EN: "Britt Lower", Characters: []string{"Helly R.", "Helena Eagan"}, Episodes: 19},
		},
		Crew: []FakeCrew{
			{ID: 7399, RU: "Бен Стиллер", EN: "Ben Stiller", Department: "Directing", Jobs: []string{"Director"}, Episodes: 9},
			{ID: 7399, RU: "Бен Стиллер", EN: "Ben Stiller", Department: "Production", Jobs: []string{"Executive Producer"}, Episodes: 19},
			{ID: 1910848, RU: "Дэн Эриксон", EN: "Dan Erickson", Department: "Writing", Jobs: []string{"Writer"}, Episodes: 6},
		},
		Seasons: []FakeSeason{
			{ID: 3001, Number: 0, AirDate: "2022-04-08", RU: SeriesText{Name: "Спецматериалы"}, EN: SeriesText{Name: "Specials"},
				DE: SeriesText{Name: "Specials"},
				Episodes: []FakeEpisode{{ID: 4001, Number: 1, Runtime: 12, AirDate: "2022-04-08", Type: "standard",
					RU: SeriesText{Name: "За кадром"}, EN: SeriesText{Name: "Behind the Scenes"}, DE: SeriesText{Name: "Hinter den Kulissen"}}}},
			{ID: 3002, Number: 1, AirDate: "2022-02-18",
				RU: SeriesText{Name: "Сезон 1", Overview: "Первый сезон.", Poster: "/severance-s1-ru.jpg"},
				EN: SeriesText{Name: "Season 1", Overview: "The first season.", Poster: "/severance-s1.jpg"},
				DE: SeriesText{Name: "Staffel 1", Overview: "Die erste Staffel."},
				Cast: []FakeCast{
					{ID: 55536, RU: "Адам Скотт", EN: "Adam Scott", Profile: "/adam-scott.jpg", Characters: []string{"Mark Scout"}, Episodes: 3},
					{ID: 1240487, RU: "Бритт Лоуэр", EN: "Britt Lower", Characters: []string{"Helly R."}, Episodes: 3},
					// Only in the first season, not in the series' own cast.
					{ID: 4430, RU: "Патрисия Аркетт", EN: "Patricia Arquette", Profile: "/arquette.jpg", Characters: []string{"Harmony Cobel"}, Episodes: 2},
				},
				Crew: []FakeCrew{
					{ID: 7399, RU: "Бен Стиллер", EN: "Ben Stiller", Department: "Directing", Jobs: []string{"Director"}, Episodes: 2},
					{ID: 1910848, RU: "Дэн Эриксон", EN: "Dan Erickson", Department: "Writing", Jobs: []string{"Writer"}, Episodes: 3},
				},
				Episodes: []FakeEpisode{
					{ID: 4101, Number: 1, Runtime: 57, AirDate: "2022-02-18", Still: "/sev-101.jpg", Type: "standard", Vote: 8.1,
						RU:     SeriesText{Name: "Хорошие новости об аде", Overview: "Хелли просыпается."},
						EN:     SeriesText{Name: "Good News About Hell", Overview: "Helly wakes up."},
						DE:     SeriesText{Name: "Gute Nachrichten über die Hölle", Overview: "Helly wacht auf."},
						Guests: []FakeGuest{{ID: 1502449, RU: "Майкл Чернус", EN: "Michael Chernus", Profile: "/chernus.jpg", CharacterRU: "Рикен", Character: "Ricken"}},
						Crew: []FakeJob{
							{ID: 7399, RU: "Бен Стиллер", EN: "Ben Stiller", Department: "Directing", Job: "Director"},
							{ID: 1910848, RU: "Дэн Эриксон", EN: "Dan Erickson", Department: "Writing", Job: "Writer"},
							{ID: 2001001, RU: "Джессика Ли Гагне", EN: "Jessica Lee Gagné", Department: "Camera", Job: "Director of Photography"},
						}},
					{ID: 4102, Number: 2, Runtime: 54, AirDate: "2022-02-18", Still: "/sev-102.jpg", Type: "standard", Vote: 7.9,
						RU:     SeriesText{Name: "Эпизод 2"},
						EN:     SeriesText{Name: "Half Loop", Overview: "A tour of the floor."},
						DE:     SeriesText{Name: "Halbe Schleife", Overview: "Ein Rundgang durch die Etage."},
						Guests: []FakeGuest{{ID: 1502449, RU: "Майкл Чернус", EN: "Michael Chernus", Profile: "/chernus.jpg", CharacterRU: "Рикен", Character: "Ricken"}},
						Crew: []FakeJob{
							{ID: 7399, RU: "Бен Стиллер", EN: "Ben Stiller", Department: "Directing", Job: "Director"},
							{ID: 1910848, RU: "Дэн Эриксон", EN: "Dan Erickson", Department: "Writing", Job: "Writer"},
						}},
					{ID: 4103, Number: 3, Runtime: 47, AirDate: "2022-02-25", Type: "finale", Vote: 7.8,
						RU: SeriesText{Name: "Навечно"}, EN: SeriesText{Name: "In Perpetuity"},
						Crew: []FakeJob{{ID: 1910848, RU: "Дэн Эриксон", EN: "Dan Erickson", Department: "Writing", Job: "Writer"}}},
				}},
			{ID: 3003, Number: 2, AirDate: "2025-01-17",
				RU: SeriesText{Name: "Сезон 2"}, EN: SeriesText{Name: "Season 2", Poster: "/severance-s2.jpg"},
				Cast: []FakeCast{
					{ID: 55536, RU: "Адам Скотт", EN: "Adam Scott", Profile: "/adam-scott.jpg", Characters: []string{"Mark Scout"}, Episodes: 2},
					{ID: 1240487, RU: "Бритт Лоуэр", EN: "Britt Lower", Characters: []string{"Helly R.", "Helena Eagan"}, Episodes: 2},
				},
				Crew: []FakeCrew{
					{ID: 7399, RU: "Бен Стиллер", EN: "Ben Stiller", Department: "Directing", Jobs: []string{"Director"}, Episodes: 1},
				},
				Episodes: []FakeEpisode{
					{ID: 4201, Number: 1, Runtime: 52, AirDate: "2025-01-17", Type: "standard",
						RU: SeriesText{Name: "Здравствуйте, мисс Кобел"}, EN: SeriesText{Name: "Hello, Ms. Cobel"}, DE: SeriesText{Name: "Hallo, Ms. Cobel"},
						Crew: []FakeJob{{ID: 7399, RU: "Бен Стиллер", EN: "Ben Stiller", Department: "Directing", Job: "Director"}}},
					{ID: 4202, Number: 2, Runtime: 54, AirDate: "2025-01-24", Type: "finale",
						RU: SeriesText{Name: "Прощайте, миссис Селвиг"}, EN: SeriesText{Name: "Goodbye, Mrs. Selvig"}, DE: SeriesText{Name: "Auf Wiedersehen, Mrs. Selvig"}},
				}},
		},
		Videos: []Video{
			{"sevTrailer1", "YouTube", "Trailer", "Severance - Official Trailer", true, "2022-01-13T17:00:00.000Z", "en"},
			{"sevTeaserRu", "YouTube", "Teaser", "Разделение - тизер", true, "2022-01-20T10:00:00.000Z", "ru"},
			{"sevTrailrDe", "YouTube", "Trailer", "Severance - Trailer (Deutsch)", true, "2022-01-14T10:00:00.000Z", "de"},
		},
		RU: SeriesText{Name: "Разделение", Overview: "Офисные работники с разделённой памятью.", Genres: []string{"драма", "детектив"},
			Poster: "/severance-ru.jpg", Backdrop: "/severance-bg.jpg"},
		EN: SeriesText{Name: "Severance", Overview: "Office workers whose memories are split.", Genres: []string{"Drama", "Mystery"},
			Poster: "/severance.jpg", Backdrop: "/severance-bg.jpg"},
		DE: SeriesText{Name: "Severance", Overview: "Büroangestellte, deren Erinnerungen in zwei Hälften geteilt sind.", Genres: []string{"Drama", "Mystery"},
			Poster: "/severance-de.jpg", Backdrop: "/severance-bg.jpg"}},
	{ID: 456, IMDbID: "tt0096697", OriginalName: "The Simpsons", OriginalLanguage: "en",
		FirstAirDate: "1989-12-17", LastAirDate: "2007-05-20", Status: "Returning Series", Type: "Scripted", NextAirDate: "2030-01-01",
		Vote: 8.0, Votes: 10000, RunTime: []int{22}, Countries: []string{"US"}, Networks: []string{"FOX"},
		Seasons: longSeasons(18),
		RU:      SeriesText{Name: "Симпсоны", Genres: []string{"мультфильм"}, Poster: "/simpsons.jpg"},
		EN:      SeriesText{Name: "The Simpsons", Genres: []string{"Animation"}, Poster: "/simpsons.jpg"},
		DE:      SeriesText{Name: "Die Simpsons", Genres: []string{"Animation"}, Poster: "/simpsons.jpg"}},
	{ID: 1429, OriginalName: "進撃の巨人", OriginalLanguage: "ja",
		FirstAirDate: "2013-04-07", LastAirDate: "2013-04-07", Status: "Ended", Type: "Scripted",
		Countries: []string{"JP"},
		Seasons: []FakeSeason{{ID: 7001, Number: 1, AirDate: "2013-04-07", RU: SeriesText{Name: "Сезон 1"}, EN: SeriesText{Name: "Season 1"},
			DE: SeriesText{Name: "Staffel 1"},
			Episodes: []FakeEpisode{{ID: 7101, Number: 1, Runtime: 24, AirDate: "2013-04-07", Type: "finale",
				RU: SeriesText{Name: "Тебе, через 2000 лет"}, EN: SeriesText{Name: "To You, in 2000 Years"}, DE: SeriesText{Name: "Dir, in 2000 Jahren"}}}}},
		Videos: []Video{{"aotTrailrJa", "YouTube", "Trailer", "進撃の巨人 PV", true, "2013-03-01T00:00:00.000Z", "ja"}},
		RU:     SeriesText{Name: "Атака титанов", Genres: []string{"мультфильм"}},
		EN:     SeriesText{Name: "Attack on Titan", Genres: []string{"Animation"}},
		DE:     SeriesText{Name: "Attack on Titan", Genres: []string{"Animation"}}},
	// A French series whose request for French videos fails, and a series
	// whose second season TMDB lists but doesn't send.
	{ID: 61, OriginalName: "Lupin", OriginalLanguage: "fr", FirstAirDate: "2021-01-08", Status: "Returning Series", VideosDown: true,
		Seasons: []FakeSeason{{ID: 6101, Number: 1, EN: SeriesText{Name: "Part 1"}, RU: SeriesText{Name: "Часть 1"},
			Episodes: []FakeEpisode{{ID: 61001, Number: 1, AirDate: "2021-01-08", Type: "standard", EN: SeriesText{Name: "Chapter 1"}}}}},
		Videos: []Video{{"lupinTrlrEn", "YouTube", "Trailer", "Lupin - Trailer", true, "2020-12-01T00:00:00.000Z", "en"},
			{"lupinTrlrFr", "YouTube", "Trailer", "Lupin - Bande-annonce", true, "2020-12-01T00:00:00.000Z", "fr"}},
		RU: SeriesText{Name: "Люпен"}, EN: SeriesText{Name: "Lupin"}},
	{ID: 62, OriginalName: "Gaps", OriginalLanguage: "en", FirstAirDate: "2020-01-01", Status: "Ended", Unsent: []int{2},
		Seasons: []FakeSeason{
			{ID: 6201, Number: 1, EN: SeriesText{Name: "Season 1"}, Episodes: []FakeEpisode{{ID: 62001, Number: 1, Type: "standard"}}},
			{ID: 6202, Number: 2, EN: SeriesText{Name: "Season 2"}, Episodes: []FakeEpisode{{ID: 62002, Number: 1, Type: "standard"}}},
		},
		RU: SeriesText{Name: "Пропуски"}, EN: SeriesText{Name: "Gaps"}, DE: SeriesText{Name: "Lücken"}},
	// A series still airing: its second episode airs in the far future.
	{ID: 63, OriginalName: "Upcoming", OriginalLanguage: "en", FirstAirDate: "2020-01-01", Status: "Returning Series", NextAirDate: "2099-01-01",
		Seasons: []FakeSeason{{ID: 6301, Number: 1, EN: SeriesText{Name: "Season 1"}, Episodes: []FakeEpisode{
			{ID: 63001, Number: 1, AirDate: "2020-01-01", Type: "standard", EN: SeriesText{Name: "Pilot"}},
			{ID: 63002, Number: 2, AirDate: "2099-01-01", Type: "standard", EN: SeriesText{Name: "Later"}},
		}}},
		RU: SeriesText{Name: "Скоро"}, EN: SeriesText{Name: "Upcoming"}, DE: SeriesText{Name: "Demnächst"}},
}

func seriesByID(id int) (FakeSeries, bool) {
	for _, s := range SeriesList {
		if s.ID == id {
			return s, true
		}
	}
	return FakeSeries{}, false
}

// placeholderName is what TMDB calls an episode with no name in a language.
func placeholderName(lang string, n int) string {
	switch {
	case strings.HasPrefix(lang, "ru"):
		return "Эпизод " + strconv.Itoa(n)
	case strings.HasPrefix(lang, "de"):
		return "Folge " + strconv.Itoa(n)
	}
	return "Episode " + strconv.Itoa(n)
}

func seasonJSON(s FakeSeason, lang string) map[string]any {
	tx := s.EN
	switch {
	case strings.HasPrefix(lang, "ru"):
		tx = s.RU
	case strings.HasPrefix(lang, "de"):
		tx = s.DE
		if tx.Name == "" {
			tx.Name = "Staffel " + strconv.Itoa(s.Number)
		}
	}
	eps := []map[string]any{}
	for _, e := range s.Episodes {
		et := e.EN
		switch {
		case strings.HasPrefix(lang, "ru"):
			et = e.RU
		case strings.HasPrefix(lang, "de"):
			et = e.DE
		}
		name := et.Name
		if name == "" {
			name = placeholderName(lang, e.Number)
		}
		ru := strings.HasPrefix(lang, "ru")
		pick := func(r, en string) string {
			if ru {
				return r
			}
			return en
		}
		guests := []map[string]any{}
		for i, g := range e.Guests {
			guests = append(guests, map[string]any{"id": g.ID, "name": pick(g.RU, g.EN), "profile_path": nullable(g.Profile),
				"known_for_department": "Acting", "character": pick(g.CharacterRU, g.Character), "order": i, "credit_id": "g"})
		}
		crew := []map[string]any{}
		for _, c := range e.Crew {
			crew = append(crew, map[string]any{"id": c.ID, "name": pick(c.RU, c.EN), "profile_path": nil,
				"known_for_department": c.Department, "department": c.Department, "job": c.Job, "credit_id": "j"})
		}
		eps = append(eps, map[string]any{
			"id": e.ID, "season_number": s.Number, "episode_number": e.Number, "name": name, "overview": et.Overview,
			"air_date": nullable(e.AirDate), "runtime": e.Runtime, "still_path": nullable(e.Still),
			"vote_average": e.Vote, "vote_count": 10, "episode_type": e.Type, "crew": crew, "guest_stars": guests,
		})
	}
	return map[string]any{
		"id": s.ID, "season_number": s.Number, "name": tx.Name, "overview": tx.Overview,
		"poster_path": nullable(tx.Poster), "air_date": nullable(s.AirDate), "vote_average": 7.5, "episodes": eps,
	}
}

func aggregateCreditsJSON(s FakeSeries, lang string) map[string]any {
	return aggregateJSON(s.Cast, s.Crew, lang)
}

// aggregateJSON is TMDB's aggregate_credits of a series or a season.
func aggregateJSON(castList []FakeCast, crewList []FakeCrew, lang string) map[string]any {
	name := func(ru, en string) string {
		if strings.HasPrefix(lang, "ru") {
			return ru
		}
		return en
	}
	cast := []map[string]any{}
	for i, c := range castList {
		roles := []map[string]any{}
		for j, ch := range c.Characters {
			roles = append(roles, map[string]any{"credit_id": "c" + strconv.Itoa(i) + strconv.Itoa(j), "character": ch, "episode_count": c.Episodes - j})
		}
		// TMDB doesn't promise an order: the fake lists the roles backwards.
		slices.Reverse(roles)
		cast = append(cast, map[string]any{"id": c.ID, "name": name(c.RU, c.EN), "profile_path": nullable(c.Profile),
			"known_for_department": "Acting", "order": i, "total_episode_count": c.Episodes, "roles": roles})
	}
	crew := []map[string]any{}
	for _, c := range crewList {
		jobs := []map[string]any{}
		for _, j := range c.Jobs {
			jobs = append(jobs, map[string]any{"credit_id": "j", "job": j, "episode_count": c.Episodes})
		}
		crew = append(crew, map[string]any{"id": c.ID, "name": name(c.RU, c.EN), "profile_path": nil,
			"known_for_department": c.Department, "department": c.Department, "total_episode_count": c.Episodes, "jobs": jobs})
	}
	return map[string]any{"cast": cast, "crew": crew}
}

func seriesVideosJSON(s FakeSeries, asked string) []map[string]any {
	want := map[string]bool{}
	for _, l := range strings.Split(asked, ",") {
		want[l] = true
	}
	out := []map[string]any{}
	for _, v := range s.Videos {
		l := v.Lang
		if l == "" {
			l = "null"
		}
		if !want[l] {
			continue
		}
		out = append(out, map[string]any{"key": v.Key, "site": v.Site, "type": v.Type, "name": v.Name,
			"official": v.Official, "published_at": v.Published, "iso_639_1": nullable(v.Lang)})
	}
	return out
}

// seriesSearchJSON is /search/tv's results for a query.
func seriesSearchJSON(query, lang string) []map[string]any {
	q := foldForSearch(query)
	results := []map[string]any{}
	for _, s := range SeriesList {
		if q == "" || !strings.Contains(foldForSearch(s.OriginalName+" "+s.RU.Name+" "+s.EN.Name+" "+s.DE.Name), q) {
			continue
		}
		results = append(results, seriesResultJSON(s, lang))
	}
	return results
}

// seriesResultJSON is a series as search and find list it.
func seriesResultJSON(s FakeSeries, lang string) map[string]any {
	tx := s.text(lang)
	return map[string]any{
		"id": s.ID, "name": tx.Name, "original_name": s.OriginalName, "original_language": s.OriginalLanguage,
		"first_air_date": s.FirstAirDate, "poster_path": nullable(tx.Poster), "backdrop_path": nullable(tx.Backdrop),
		"overview": tx.Overview, "vote_average": s.Vote, "vote_count": s.Votes, "origin_country": s.Countries, "genre_ids": []int{},
	}
}

func registerSeries(mux *http.ServeMux) {
	mux.HandleFunc("GET /3/search/tv", func(w http.ResponseWriter, r *http.Request) {
		Requests.Add(1)
		if !authorize(w, r) {
			return
		}
		results := seriesSearchJSON(r.URL.Query().Get("query"), r.URL.Query().Get("language"))
		writeJSON(w, http.StatusOK, map[string]any{"page": 1, "results": results, "total_pages": 1, "total_results": len(results)})
	})
	// Movies, series and people together, each marked with media_type (the
	// people first: the fake's titles never match a person's name).
	mux.HandleFunc("GET /3/search/multi", func(w http.ResponseWriter, r *http.Request) {
		Requests.Add(1)
		if !authorize(w, r) {
			return
		}
		q, lang := r.URL.Query().Get("query"), r.URL.Query().Get("language")
		results := []map[string]any{}
		for _, p := range peopleSearchJSON(q, lang) {
			p["media_type"] = "person"
			results = append(results, p)
		}
		for _, m := range movieSearchJSON(q, lang) {
			m["media_type"] = "movie"
			results = append(results, m)
		}
		for _, s := range seriesSearchJSON(q, lang) {
			s["media_type"] = "tv"
			results = append(results, s)
		}
		writeJSON(w, http.StatusOK, map[string]any{"page": 1, "results": results, "total_pages": 1, "total_results": len(results)})
	})
	mux.HandleFunc("GET /3/tv/{id}", func(w http.ResponseWriter, r *http.Request) {
		Requests.Add(1)
		if !authorize(w, r) {
			return
		}
		id, _ := strconv.Atoi(r.PathValue("id"))
		s, ok := seriesByID(id)
		if !ok {
			notFound(w)
			return
		}
		q := r.URL.Query()
		lang := q.Get("language")
		var appended []string
		if a := q.Get("append_to_response"); a != "" {
			appended = strings.Split(a, ",")
		}
		// TMDB refuses more than 20 appended items.
		if len(appended) > 20 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"status_code": 47, "status_message": "too many append items"})
			return
		}
		tx := s.text(lang)
		genres := []map[string]any{}
		for i, g := range tx.Genres {
			genres = append(genres, map[string]any{"id": i + 1, "name": g})
		}
		seasons := []map[string]any{}
		for _, se := range s.Seasons {
			seasons = append(seasons, map[string]any{"season_number": se.Number, "episode_count": len(se.Episodes),
				"name": seasonJSON(se, lang)["name"], "air_date": nullable(se.AirDate)})
		}
		creators := []map[string]any{}
		for _, c := range s.Creators {
			n := c.EN
			if strings.HasPrefix(lang, "ru") {
				n = c.RU
			}
			creators = append(creators, map[string]any{"id": c.ID, "name": n, "profile_path": nil})
		}
		networks := []map[string]any{}
		for _, n := range s.Networks {
			networks = append(networks, map[string]any{"id": 1, "name": n})
		}
		episodes := 0
		for _, se := range s.Seasons {
			if se.Number > 0 {
				episodes += len(se.Episodes)
			}
		}
		var next any
		if s.NextAirDate != "" {
			next = map[string]any{"air_date": s.NextAirDate}
		}
		runTime := s.RunTime
		if runTime == nil {
			runTime = []int{}
		}
		body := map[string]any{
			"id": s.ID, "name": tx.Name, "original_name": s.OriginalName, "original_language": s.OriginalLanguage,
			"first_air_date": s.FirstAirDate, "last_air_date": s.LastAirDate, "status": s.Status, "type": s.Type,
			"overview": tx.Overview, "poster_path": nullable(tx.Poster), "backdrop_path": nullable(tx.Backdrop),
			"vote_average": s.Vote, "vote_count": s.Votes, "number_of_seasons": len(s.Seasons), "number_of_episodes": episodes,
			"episode_run_time": runTime, "genres": genres, "origin_country": s.Countries,
			"production_companies": companiesJSON(s.Companies), "networks": networks, "created_by": creators,
			"seasons": seasons, "next_episode_to_air": next, "in_production": s.Status == "Returning Series",
		}
		for _, a := range appended {
			switch {
			case a == "aggregate_credits":
				body[a] = aggregateCreditsJSON(s, lang)
			case a == "content_ratings":
				results := []map[string]any{}
				for c, rating := range s.Ratings {
					results = append(results, map[string]any{"iso_3166_1": c, "rating": rating, "descriptors": []any{}})
				}
				body[a] = map[string]any{"results": results}
			case a == "external_ids":
				body[a] = map[string]any{"imdb_id": nullable(s.IMDbID), "tvdb_id": nil}
			case a == "videos":
				body[a] = map[string]any{"results": seriesVideosJSON(s, q.Get("include_video_language"))}
			case strings.HasPrefix(a, "season/"):
				n, err := strconv.Atoi(strings.TrimPrefix(a, "season/"))
				if err != nil {
					continue
				}
				for _, se := range s.Seasons {
					if se.Number == n && !slices.Contains(s.Unsent, n) {
						body[a] = seasonJSON(se, lang)
					}
				}
			}
		}
		writeJSON(w, http.StatusOK, body)
	})
	// A season's cast and crew; 404 for a season with none, as TMDB says
	// for a season it has no credits for.
	mux.HandleFunc("GET /3/tv/{id}/season/{n}/aggregate_credits", func(w http.ResponseWriter, r *http.Request) {
		Requests.Add(1)
		SeasonCreditRequests.Add(1)
		if !authorize(w, r) {
			return
		}
		id, _ := strconv.Atoi(r.PathValue("id"))
		n, _ := strconv.Atoi(r.PathValue("n"))
		s, ok := seriesByID(id)
		if !ok {
			notFound(w)
			return
		}
		for _, se := range s.Seasons {
			if se.Number == n && (len(se.Cast) > 0 || len(se.Crew) > 0) {
				body := aggregateJSON(se.Cast, se.Crew, r.URL.Query().Get("language"))
				body["id"] = se.ID
				writeJSON(w, http.StatusOK, body)
				return
			}
		}
		notFound(w)
	})
	mux.HandleFunc("GET /3/tv/{id}/videos", func(w http.ResponseWriter, r *http.Request) {
		Requests.Add(1)
		if !authorize(w, r) {
			return
		}
		id, _ := strconv.Atoi(r.PathValue("id"))
		s, ok := seriesByID(id)
		if !ok {
			notFound(w)
			return
		}
		if s.VideosDown {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status_message": "down"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": s.ID, "results": seriesVideosJSON(s, r.URL.Query().Get("include_video_language"))})
	})
}
