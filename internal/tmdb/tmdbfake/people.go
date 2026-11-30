package tmdbfake

// People's own pages (/person/{id}). Every person the fake credits use has
// one; the credits on it are the fake movies' (from creditsOf) plus a few
// movies the fake has no page for (extraMovies): a filmography lists movies a
// catalog doesn't have. Facts are given for a few people only, the rest have
// only a name and a placeholder biography, like many people on TMDB.
//
//   - Nolan: directing, writing and producing, on movies of the fake and not; one
//     movie without a release date.
//   - Michael Caine: many roles, two characters in one movie; no Russian
//     biography (the page falls back to English).
//   - Jóhann Jóhannsson: has a deathday.

type extraMovie struct {
	ID               int
	EN, RU, Original string
	Date             string // "" = no release date yet
	Poster           string
}

var extraMovies = map[int]extraMovie{
	872585:  {872585, "Oppenheimer", "Оппенгеймер", "Oppenheimer", "2023-07-19", "/oppenheimer.jpg"},
	155:     {155, "The Dark Knight", "Тёмный рыцарь", "The Dark Knight", "2008-07-16", "/dark-knight.jpg"},
	272:     {272, "Batman Begins", "Бэтмен: Начало", "Batman Begins", "2005-06-10", "/batman-begins.jpg"},
	1124:    {1124, "The Prestige", "Престиж", "The Prestige", "2006-10-17", "/prestige.jpg"},
	11660:   {11660, "Following", "Преследование", "Following", "1998-09-12", ""},
	9000001: {9000001, "Untitled Christopher Nolan Project", "Новый фильм Кристофера Нолана", "Untitled Christopher Nolan Project", "", ""},
}

type extraCredit struct {
	Movie     int
	Cast      bool
	EN, RU    string // the character (cast)
	Dept, Job string // crew
}

var extraCreditsOf = map[int][]extraCredit{
	nolan.ID: {
		{Movie: 872585, Dept: "Directing", Job: "Director"}, {Movie: 872585, Dept: "Writing", Job: "Screenplay"},
		{Movie: 872585, Dept: "Production", Job: "Producer"},
		{Movie: 155, Dept: "Directing", Job: "Director"}, {Movie: 155, Dept: "Writing", Job: "Screenplay"},
		{Movie: 155, Dept: "Production", Job: "Producer"},
		{Movie: 11660, Dept: "Directing", Job: "Director"}, {Movie: 11660, Dept: "Writing", Job: "Screenplay"},
		{Movie: 11660, Dept: "Writing", Job: "Writer"}, {Movie: 11660, Dept: "Production", Job: "Executive Producer"},
		{Movie: 9000001, Dept: "Directing", Job: "Director"},
	},
	caine.ID: {
		{Movie: 155, Cast: true, EN: "Alfred Pennyworth", RU: "Альфред Пенниуорт"},
		{Movie: 272, Cast: true, EN: "Alfred", RU: "Альфред"},
		{Movie: 1124, Cast: true, EN: "Cutter", RU: "Катер"},
		{Movie: 1124, Cast: true, EN: "Narrator", RU: "Рассказчик"},
	},
	zimmer.ID: {{Movie: 155, Dept: "Sound", Job: "Original Music Composer"}},
	murphy.ID: {{Movie: 155, Cast: true, EN: "Scarecrow", RU: "Пугало"}, {Movie: 872585, Cast: true, EN: "J. Robert Oppenheimer", RU: "Роберт Оппенгеймер"}},
}

// personFacts are what TMDB knows about a few people besides their credits.
type personFacts struct {
	Birthday, Deathday, Place, IMDb string
	NoRussianBio                    bool
}

var factsOf = map[int]personFacts{
	nolan.ID:      {"1970-07-30", "", "London, England, UK", "nm0634240", false},
	caine.ID:      {"1933-03-14", "", "London, England, UK", "nm0000323", true},
	mcConaug.ID:   {"1969-11-04", "", "Uvalde, Texas, USA", "nm0000190", false},
	johannsson.ID: {"1969-09-19", "2018-02-09", "Reykjavik, Iceland", "nm0425210", false},
	miyazaki.ID:   {"1941-01-05", "", "Tokyo, Japan", "nm0594503", false},
}

// peopleByID has every person the fake credits use.
func peopleByID() map[int]person {
	all := map[int]person{}
	for _, c := range creditsOf {
		for _, a := range c.Cast {
			all[a.P.ID] = a.P
		}
		for _, m := range c.Crew {
			all[m.P.ID] = m.P
		}
	}
	return all
}

func (p person) biography(lang string) string {
	if lang == "ru-RU" {
		if f := factsOf[p.ID]; f.NoRussianBio {
			return ""
		}
		return p.RU + " — вымышленная биография для тестов."
	}
	return p.EN + " is a made-up biography for the tests."
}

// personJSON is the answer of /person/{id} in lang ("ru-RU"/"en-US").
func personJSON(p person, lang string, withCredits bool) map[string]any {
	f := factsOf[p.ID]
	body := map[string]any{
		"id": p.ID, "name": p.name(lang), "biography": p.biography(lang),
		"birthday": nullable(f.Birthday), "deathday": nullable(f.Deathday),
		"place_of_birth": nullable(f.Place), "imdb_id": nullable(f.IMDb),
		"profile_path": nullable(p.Profile), "known_for_department": p.KnownFor,
	}
	if !withCredits {
		return body
	}
	ru := lang == "ru-RU"
	movie := func(id int) map[string]any {
		if m, ok := movieByID(id); ok {
			tx := m.text(lang)
			return map[string]any{
				"id": id, "title": tx.Title, "original_title": m.OriginalTitle,
				"release_date": m.ReleaseDate, "poster_path": nullable(tx.Poster),
			}
		}
		e := extraMovies[id]
		title := e.EN
		if ru {
			title = e.RU
		}
		return map[string]any{
			"id": id, "title": title, "original_title": e.Original,
			"release_date": e.Date, "poster_path": nullable(e.Poster),
		}
	}
	cast, crew := []map[string]any{}, []map[string]any{}
	add := func(list *[]map[string]any, id int, more map[string]any) {
		m := movie(id)
		for k, v := range more {
			m[k] = v
		}
		*list = append(*list, m)
	}
	// Movies in the order of the fake's list, so the answer is stable.
	for _, mv := range Movies {
		c := creditsOf[mv.ID]
		for i, a := range c.Cast {
			if a.P.ID != p.ID {
				continue
			}
			ch := a.EN
			if ru {
				ch = a.RU
			}
			add(&cast, mv.ID, map[string]any{"character": ch, "order": i})
		}
		for _, m := range c.Crew {
			if m.P.ID == p.ID {
				add(&crew, mv.ID, map[string]any{"department": m.Dept, "job": m.Job})
			}
		}
	}
	for _, x := range extraCreditsOf[p.ID] {
		if x.Cast {
			ch := x.EN
			if ru {
				ch = x.RU
			}
			add(&cast, x.Movie, map[string]any{"character": ch, "order": 0})
		} else {
			add(&crew, x.Movie, map[string]any{"department": x.Dept, "job": x.Job})
		}
	}
	body["movie_credits"] = map[string]any{"cast": cast, "crew": crew}
	return body
}
