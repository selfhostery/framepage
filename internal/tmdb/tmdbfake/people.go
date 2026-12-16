package tmdbfake

import "strings"

// People's own pages (/person/{id}). Every person the fake credits use has
// one, the fake series' people too; the credits on it (combined_credits) are
// the fake movies' (from creditsOf) and series' (SeriesList: the cast and
// crew of a series, of its seasons and the guest stars of its episodes) plus
// a few movies and series the fake has no page for (extraMovies,
// extraSeriesOf): a filmography lists titles a catalog doesn't have.
//
//   - Adam Scott: the lead of Severance and of a series the fake doesn't
//     have; Patricia Arquette is only in Severance's first season; Michael
//     Chernus is a guest star of two of its episodes. Facts are given for a few people only, the rest have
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
	550:     {550, "Fight Club", "Бойцовский клуб", "Fight Club", "1999-10-15", "/fight-club.jpg"},
	807:     {807, "Se7en", "Семь", "Se7en", "1995-09-22", "/se7en.jpg"},
	9000001: {9000001, "Untitled Christopher Nolan Project", "Новый фильм Кристофера Нолана", "Untitled Christopher Nolan Project", "", ""},
}

// germanTitles are the German titles of the extra movies that have one of
// their own; the others keep the English title in German, as on TMDB.
var germanTitles = map[int]string{
	1124:    "Prestige – Die Meister der Magie",
	807:     "Sieben",
	9000001: "Neues Projekt von Christopher Nolan",
}

// title is the extra movie's title in lang.
func (e extraMovie) title(lang string) string {
	switch lang {
	case "ru-RU":
		return e.RU
	case "de-DE":
		if de, ok := germanTitles[e.ID]; ok {
			return de
		}
	}
	return e.EN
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
	Pitt.ID:   {{Movie: 550, Cast: true, EN: "Tyler Durden", RU: "Тайлер Дёрден"}, {Movie: 807, Cast: true, EN: "Detective David Mills", RU: "Детектив Дэвид Миллс"}},
	zimmer.ID: {{Movie: 155, Dept: "Sound", Job: "Original Music Composer"}},
	murphy.ID: {{Movie: 155, Cast: true, EN: "Scarecrow", RU: "Пугало"}, {Movie: 872585, Cast: true, EN: "J. Robert Oppenheimer", RU: "Роберт Оппенгеймер"}},
}

// extraSeries is a series the fake has no page for, with one role in it.
type extraSeries struct {
	ID               int
	EN, RU, Original string
	Date, Poster     string
	Character        string
	Episodes         int
}

var extraSeriesOf = map[int][]extraSeries{
	55536: {{8592, "Parks and Recreation", "Парки и зоны отдыха", "Parks and Recreation", "2009-04-09", "/parks.jpg", "Ben Wyatt", 46}},
}

// personFacts are what TMDB knows about a few people besides their credits.
type personFacts struct {
	Birthday, Deathday, Place, IMDb string
	NoRussianBio                    bool
}

// wikidataOf are the people's Wikidata ids (external_ids). Ted Chiang's is
// the fake Open Library's Ted Chiang's: they are one person.
var wikidataOf = map[int]string{
	chiang.ID: "Q1364710",
	nolan.ID:  "Q25191",
}

var factsOf = map[int]personFacts{
	nolan.ID:      {"1970-07-30", "", "London, England, UK", "nm0634240", false},
	caine.ID:      {"1933-03-14", "", "London, England, UK", "nm0000323", true},
	mcConaug.ID:   {"1969-11-04", "", "Uvalde, Texas, USA", "nm0000190", false},
	johannsson.ID: {"1969-09-19", "2018-02-09", "Reykjavik, Iceland", "nm0425210", false},
	miyazaki.ID:   {"1941-01-05", "", "Tokyo, Japan", "nm0594503", false},
}

// peopleByID has every person the fake credits use, of movies and series.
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
	all[Pitt.ID] = Pitt
	add := func(id int, en, ru, profile, dept string) {
		if _, ok := all[id]; !ok {
			all[id] = person{ID: id, EN: en, RU: ru, Profile: profile, KnownFor: dept}
		}
	}
	for _, s := range SeriesList {
		for _, c := range s.Creators {
			add(c.ID, c.EN, c.RU, "", "Writing")
		}
		for _, c := range s.Cast {
			add(c.ID, c.EN, c.RU, c.Profile, "Acting")
		}
		for _, c := range s.Crew {
			add(c.ID, c.EN, c.RU, "", c.Department)
		}
		for _, se := range s.Seasons {
			for _, c := range se.Cast {
				add(c.ID, c.EN, c.RU, c.Profile, "Acting")
			}
			for _, c := range se.Crew {
				add(c.ID, c.EN, c.RU, "", c.Department)
			}
			for _, e := range se.Episodes {
				for _, g := range e.Guests {
					add(g.ID, g.EN, g.RU, g.Profile, "Acting")
				}
				for _, c := range e.Crew {
					add(c.ID, c.EN, c.RU, "", c.Department)
				}
			}
		}
	}
	return all
}

// seriesCreditsOf is a person's credits on the fake series, as TMDB's
// combined_credits lists them: one per series and character for an actor (a
// season's actor or a guest star counted with the episodes they are in), one
// per job for the crew.
func seriesCreditsOf(id int, lang string) (cast, crew []map[string]any) {
	ru := lang == "ru-RU"
	for _, s := range SeriesList {
		tx := s.text(lang)
		base := func() map[string]any {
			return map[string]any{"id": s.ID, "media_type": "tv", "name": tx.Name, "original_name": s.OriginalName,
				"first_air_date": s.FirstAirDate, "poster_path": nullable(tx.Poster)}
		}
		inCast := false
		for i, c := range s.Cast {
			if c.ID == id {
				inCast = true
				m := base()
				m["character"], m["episode_count"], m["order"] = strings.Join(c.Characters, " / "), c.Episodes, i
				cast = append(cast, m)
			}
		}
		if !inCast {
			episodes, character := 0, ""
			for _, se := range s.Seasons {
				for _, c := range se.Cast {
					if c.ID == id {
						episodes += c.Episodes
						character = strings.Join(c.Characters, " / ")
					}
				}
				for _, e := range se.Episodes {
					for _, g := range e.Guests {
						if g.ID == id {
							episodes++
							character = g.Character
							if ru {
								character = g.CharacterRU
							}
						}
					}
				}
			}
			if episodes > 0 {
				m := base()
				m["character"], m["episode_count"], m["order"] = character, episodes, 99
				cast = append(cast, m)
			}
		}
		for _, c := range s.Crew {
			if c.ID != id {
				continue
			}
			for _, j := range c.Jobs {
				m := base()
				m["department"], m["job"], m["episode_count"] = c.Department, j, c.Episodes
				crew = append(crew, m)
			}
		}
	}
	for _, x := range extraSeriesOf[id] {
		name := x.EN
		if ru {
			name = x.RU
		}
		cast = append(cast, map[string]any{"id": x.ID, "media_type": "tv", "name": name, "original_name": x.Original,
			"first_air_date": x.Date, "poster_path": nullable(x.Poster), "character": x.Character, "episode_count": x.Episodes, "order": 0})
	}
	return cast, crew
}

func (p person) biography(lang string) string {
	if lang == "de-DE" {
		return p.EN + " – eine erfundene Biografie für die Tests."
	}
	if lang == "ru-RU" {
		if f := factsOf[p.ID]; f.NoRussianBio {
			return ""
		}
		return p.RU + " — вымышленная биография для тестов."
	}
	return p.EN + " is a made-up biography for the tests."
}

// personJSON is the answer of /person/{id} in lang ("ru-RU"/"en-US"/"de-DE").
func personJSON(p person, lang string, withCredits, withExternal bool) map[string]any {
	f := factsOf[p.ID]
	body := map[string]any{
		"id": p.ID, "name": p.name(lang), "biography": p.biography(lang),
		"birthday": nullable(f.Birthday), "deathday": nullable(f.Deathday),
		"place_of_birth": nullable(f.Place), "imdb_id": nullable(f.IMDb),
		"profile_path": nullable(p.Profile), "known_for_department": p.KnownFor,
	}
	if withExternal {
		body["external_ids"] = map[string]any{"wikidata_id": nullable(wikidataOf[p.ID]), "imdb_id": nullable(f.IMDb)}
	}
	if !withCredits {
		return body
	}
	movie := func(id int) map[string]any {
		if m, ok := movieByID(id); ok {
			tx := m.text(lang)
			return map[string]any{
				"id": id, "media_type": "movie", "title": tx.Title, "original_title": m.OriginalTitle,
				"release_date": m.ReleaseDate, "poster_path": nullable(tx.Poster),
			}
		}
		e := extraMovies[id]
		title := e.title(lang)
		return map[string]any{
			"id": id, "media_type": "movie", "title": title, "original_title": e.Original,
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
			add(&cast, mv.ID, map[string]any{"character": character(a.EN, a.RU, lang), "order": i})
		}
		for _, m := range c.Crew {
			if m.P.ID == p.ID {
				add(&crew, mv.ID, map[string]any{"department": m.Dept, "job": m.Job})
			}
		}
	}
	for _, x := range extraCreditsOf[p.ID] {
		if x.Cast {
			add(&cast, x.Movie, map[string]any{"character": character(x.EN, x.RU, lang), "order": 0})
		} else {
			add(&crew, x.Movie, map[string]any{"department": x.Dept, "job": x.Job})
		}
	}
	tvCast, tvCrew := seriesCreditsOf(p.ID, lang)
	body["combined_credits"] = map[string]any{"cast": append(cast, tvCast...), "crew": append(crew, tvCrew...)}
	return body
}
