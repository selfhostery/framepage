package tmdbfake

// A tiny movie database for tests, with Russian and English texts.
// Descriptions are short placeholders written for the tests. Like the real
// TMDB, people's names and the chosen poster/backdrop differ by language.

type text struct {
	Title, Overview  string
	Genres           []string
	Poster, Backdrop string
	Directors        []string
}

// Movie is one movie the fake knows.
type Movie struct {
	ID               int
	OriginalTitle    string
	OriginalLanguage string
	ReleaseDate      string
	Runtime          int
	VoteAverage      float64
	VoteCount        int
	Countries        []string
	RU, EN           text
}

// Movies the fake TMDB knows. Tests rely on these ids, titles, names and posters.
var Movies = []Movie{
	{ID: 157336, OriginalTitle: "Interstellar", OriginalLanguage: "en", ReleaseDate: "2014-11-05", Runtime: 169,
		VoteAverage: 8.4, VoteCount: 37200, Countries: []string{"US", "GB"},
		RU: text{"Интерстеллар", "Исследователи летят через червоточину, чтобы найти новый дом.", []string{"приключения", "драма", "фантастика"},
			"/interstellar-ru.jpg", "/interstellar-bg.jpg", []string{"Кристофер Нолан"}},
		EN: text{"Interstellar", "Explorers travel through a wormhole to find a new home.", []string{"Adventure", "Drama", "Science Fiction"},
			"/interstellar.jpg", "/interstellar-bg.jpg", []string{"Christopher Nolan"}}},
	{ID: 27205, OriginalTitle: "Inception", OriginalLanguage: "en", ReleaseDate: "2010-07-15", Runtime: 148,
		VoteAverage: 8.4, VoteCount: 37500, Countries: []string{"US", "GB"},
		RU: text{"Начало", "Вор, крадущий секреты из снов, должен внедрить идею.", []string{"боевик", "фантастика"},
			"/inception-ru.jpg", "/inception-bg.jpg", []string{"Кристофер Нолан"}},
		EN: text{"Inception", "A thief who steals secrets from dreams must plant an idea.", []string{"Action", "Science Fiction"},
			"/inception.jpg", "/inception-bg.jpg", []string{"Christopher Nolan"}}},
	{ID: 329865, OriginalTitle: "Arrival", OriginalLanguage: "en", ReleaseDate: "2016-11-10", Runtime: 116,
		VoteAverage: 7.6, VoteCount: 19000, Countries: []string{"US"},
		RU: text{"Прибытие", "Лингвист ищет общий язык с пришельцами.", []string{"драма", "фантастика"},
			"/arrival-ru.jpg", "/arrival-bg.jpg", []string{"Дени Вильнёв"}},
		EN: text{"Arrival", "A linguist works to talk with alien visitors.", []string{"Drama", "Science Fiction"},
			"/arrival.jpg", "/arrival-bg.jpg", []string{"Denis Villeneuve"}}},
	{ID: 129, OriginalTitle: "千と千尋の神隠し", OriginalLanguage: "ja", ReleaseDate: "2001-07-20", Runtime: 125,
		VoteAverage: 8.5, VoteCount: 17300, Countries: []string{"JP"},
		RU: text{"Унесённые призраками", "Девочка работает в бане духов, чтобы спасти родителей.", []string{"мультфильм", "семейный", "фэнтези"},
			"/spirited-ru.jpg", "/spirited-bg-ru.jpg", []string{"Хаяо Миядзаки"}},
		EN: text{"Spirited Away", "A girl works in a spirit bathhouse to save her parents.", []string{"Animation", "Family", "Fantasy"},
			"/spirited.jpg", "/spirited-bg.jpg", []string{"Hayao Miyazaki"}}},
	{ID: 496243, OriginalTitle: "기생충", OriginalLanguage: "ko", ReleaseDate: "2019-05-30", Runtime: 132,
		VoteAverage: 8.5, VoteCount: 19200, Countries: []string{"KR"},
		RU: text{"Паразиты", "Бедная семья хитростью устраивается работать к богатым.", []string{"комедия", "триллер", "драма"},
			"/parasite-ru.jpg", "", []string{"Пон Джун-хо"}},
		EN: text{"Parasite", "A poor family schemes its way into a rich household.", []string{"Comedy", "Thriller", "Drama"},
			"/parasite.jpg", "", []string{"Bong Joon-ho"}}},
}

// extraPosters are more posters (file, language; "" = textless) a movie has
// besides its default Russian and English ones. Interstellar has two more
// English, one more Russian, and two that tests must never be offered
// (textless and French); Spirited Away has only its defaults.
var extraPosters = map[int][][2]string{
	157336: {
		{"/interstellar-en-2.jpg", "en"}, {"/interstellar-textless.jpg", ""}, {"/interstellar-fr.jpg", "fr"},
		{"/interstellar-ru-2.jpg", "ru"}, {"/interstellar-en-3.jpg", "en"},
	},
}

type poster struct {
	File string
	ISO  any // "ru", "en", … or nil for no text
}

// postersOf lists a movie's posters: the default Russian and English ones
// first, then the extras. Sizes are made up but fixed.
func postersOf(m Movie) []poster {
	var out []poster
	if m.RU.Poster != "" {
		out = append(out, poster{m.RU.Poster, "ru"})
	}
	if m.EN.Poster != "" {
		out = append(out, poster{m.EN.Poster, "en"})
	}
	for _, e := range extraPosters[m.ID] {
		var iso any
		if e[1] != "" {
			iso = e[1]
		}
		out = append(out, poster{e[0], iso})
	}
	return out
}

func movieByID(id int) (Movie, bool) {
	for _, m := range Movies {
		if m.ID == id {
			return m, true
		}
	}
	return Movie{}, false
}

func (m Movie) text(lang string) text {
	if lang == "ru-RU" {
		return m.RU
	}
	return m.EN
}

// PNG is a 1×1 image the fake serves for every poster and backdrop.
var PNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
	0x89, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0xf8, 0xcf, 0xc0, 0xf0,
	0x1f, 0x00, 0x05, 0x00, 0x01, 0xff, 0x89, 0x99, 0x3d, 0x1d, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45,
	0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
}
