package tmdbfake

// A tiny movie database for tests, with Russian, English and German texts.
// Descriptions are short placeholders written for the tests. Like the real
// TMDB, people's names and the chosen poster/backdrop differ by language.

type text struct {
	Title, Overview  string
	Genres           []string
	Poster, Backdrop string
}

// Movie is one movie the fake knows.
type Movie struct {
	ID               int
	IMDbID           string // "" for a movie TMDB gives no IMDb id for
	OriginalTitle    string
	OriginalLanguage string
	ReleaseDate      string
	Runtime          int
	VoteAverage      float64
	VoteCount        int
	Countries        []string
	// The facts: zero Budget/Revenue and no Companies or Releases are what TMDB
	// sends for a movie it knows nothing about.
	Budget, Revenue int64
	Companies       []string
	Releases        []CountryReleases
	RU, EN          text
	// DE is the German text; a movie without one is answered in English.
	DE text
}

// CountryReleases are a movie's releases in one country (TMDB's release_dates).
type CountryReleases struct {
	Country  string
	Releases []Release
}

// Release is one entry of a country's releases; Type as in TMDB (3 theatrical).
type Release struct {
	Type          int
	Date          string // "2024-02-29T00:00:00.000Z"
	Certification string
}

// Movies the fake TMDB knows. Tests rely on these ids, titles, names and posters.
var Movies = []Movie{
	{ID: 157336, IMDbID: "tt0816692", OriginalTitle: "Interstellar", OriginalLanguage: "en", ReleaseDate: "2014-11-05", Runtime: 169,
		VoteAverage: 8.4, VoteCount: 37200, Countries: []string{"US", "GB"},
		Budget: 165000000, Revenue: 701729206,
		Companies: []string{"Legendary Pictures", "Syncopy", "Lynda Obst Productions"},
		Releases: []CountryReleases{
			{"US", []Release{{3, "2014-11-05T00:00:00.000Z", "PG-13"}}},
			// The Russian release is a day later than TMDB's primary date. The
			// premiere and the digital release come first but must not win.
			{"RU", []Release{{1, "2014-10-26T00:00:00.000Z", ""}, {4, "2015-02-10T00:00:00.000Z", ""}, {3, "2014-11-06T00:00:00.000Z", "12+"}}},
			{"DE", []Release{{3, "2014-11-06T00:00:00.000Z", "12"}}},
		},
		RU: text{"Интерстеллар", "Исследователи летят через червоточину, чтобы найти новый дом.", []string{"приключения", "драма", "фантастика"},
			"/interstellar-ru.jpg", "/interstellar-bg.jpg"},
		EN: text{"Interstellar", "Explorers travel through a wormhole to find a new home.", []string{"Adventure", "Drama", "Science Fiction"},
			"/interstellar.jpg", "/interstellar-bg.jpg"},
		DE: text{"Interstellar", "Forscher reisen durch ein Wurmloch, um eine neue Heimat zu finden.", []string{"Abenteuer", "Drama", "Science Fiction"},
			"/interstellar-de.jpg", "/interstellar-bg.jpg"}},
	{ID: 27205, OriginalTitle: "Inception", OriginalLanguage: "en", ReleaseDate: "2010-07-15", Runtime: 148,
		VoteAverage: 8.4, VoteCount: 37500, Countries: []string{"US", "GB"},
		Budget: 160000000, Revenue: 839030630,
		Companies: []string{"Legendary Pictures", "Syncopy"},
		Releases: []CountryReleases{
			{"US", []Release{{3, "2010-07-15T00:00:00.000Z", "PG-13"}}},
			{"RU", []Release{{3, "2010-07-15T00:00:00.000Z", "16+"}}},
			{"DE", []Release{{3, "2010-07-29T00:00:00.000Z", "12"}}},
		},
		RU: text{"Начало", "Вор, крадущий секреты из снов, должен внедрить идею.", []string{"боевик", "фантастика"},
			"/inception-ru.jpg", "/inception-bg.jpg"},
		EN: text{"Inception", "A thief who steals secrets from dreams must plant an idea.", []string{"Action", "Science Fiction"},
			"/inception.jpg", "/inception-bg.jpg"},
		DE: text{"Inception", "Ein Dieb, der Geheimnisse aus Träumen stiehlt, soll eine Idee einpflanzen.", []string{"Action", "Science Fiction"},
			"/inception.jpg", "/inception-bg.jpg"}},
	{ID: 329865, OriginalTitle: "Arrival", OriginalLanguage: "en", ReleaseDate: "2016-11-10", Runtime: 116,
		VoteAverage: 7.6, VoteCount: 19000, Countries: []string{"US"},
		RU: text{"Прибытие", "Лингвист ищет общий язык с пришельцами.", []string{"драма", "фантастика"},
			"/arrival-ru.jpg", "/arrival-bg.jpg"},
		EN: text{"Arrival", "A linguist works to talk with alien visitors.", []string{"Drama", "Science Fiction"},
			"/arrival.jpg", "/arrival-bg.jpg"},
		DE: text{"Arrival", "Eine Linguistin versucht, sich mit außerirdischen Besuchern zu verständigen.", []string{"Drama", "Science Fiction"},
			"/arrival.jpg", "/arrival-bg.jpg"}},
	{ID: 129, OriginalTitle: "千と千尋の神隠し", OriginalLanguage: "ja", ReleaseDate: "2001-07-20", Runtime: 125,
		VoteAverage: 8.5, VoteCount: 17300, Countries: []string{"JP"},
		RU: text{"Унесённые призраками", "Девочка работает в бане духов, чтобы спасти родителей.", []string{"мультфильм", "семейный", "фэнтези"},
			"/spirited-ru.jpg", "/spirited-bg-ru.jpg"},
		EN: text{"Spirited Away", "A girl works in a spirit bathhouse to save her parents.", []string{"Animation", "Family", "Fantasy"},
			"/spirited.jpg", "/spirited-bg.jpg"},
		DE: text{"Chihiros Reise ins Zauberland", "Ein Mädchen arbeitet in einem Badehaus der Geister, um seine Eltern zu retten.", []string{"Animation", "Familie", "Fantasy"},
			"/spirited-de.jpg", "/spirited-bg.jpg"}},
	{ID: 496243, OriginalTitle: "기생충", OriginalLanguage: "ko", ReleaseDate: "2019-05-30", Runtime: 132,
		VoteAverage: 8.5, VoteCount: 19200, Countries: []string{"KR"},
		RU: text{"Паразиты", "Бедная семья хитростью устраивается работать к богатым.", []string{"комедия", "триллер", "драма"},
			"/parasite-ru.jpg", ""},
		EN: text{"Parasite", "A poor family schemes its way into a rich household.", []string{"Comedy", "Thriller", "Drama"},
			"/parasite.jpg", ""},
		DE: text{"Parasite", "Eine arme Familie schleicht sich mit List in einen reichen Haushalt ein.", []string{"Komödie", "Thriller", "Drama"},
			"/parasite.jpg", ""}},
	// One movie per category of title (docs/title-categories.md) besides live action and
	// anime above: an animated film, a documentary and an animated documentary.
	{ID: 812, OriginalTitle: "Aladdin", OriginalLanguage: "en", ReleaseDate: "1992-11-25", Runtime: 90,
		VoteAverage: 7.7, VoteCount: 11000, Countries: []string{"US"},
		RU: text{"Аладдин", "Юноша из бедного квартала находит волшебную лампу.", []string{"мультфильм", "семейный", "приключения"},
			"/aladdin-ru.jpg", ""},
		EN: text{"Aladdin", "A street boy finds a magic lamp.", []string{"Animation", "Family", "Adventure"},
			"/aladdin.jpg", ""},
		DE: text{"Aladdin", "Ein Straßenjunge findet eine Wunderlampe.", []string{"Animation", "Familie", "Abenteuer"},
			"/aladdin.jpg", ""}},
	{ID: 515042, OriginalTitle: "Free Solo", OriginalLanguage: "en", ReleaseDate: "2018-08-31", Runtime: 100,
		VoteAverage: 7.9, VoteCount: 1500, Countries: []string{"US"},
		RU: text{"Альпинист", "Скалолаз поднимается по отвесной стене без страховки.", []string{"документальный"},
			"/free-solo-ru.jpg", ""},
		EN: text{"Free Solo", "A climber goes up a sheer wall without a rope.", []string{"Documentary"},
			"/free-solo.jpg", ""},
		DE: text{"Free Solo", "Ein Kletterer steigt ohne Seil eine senkrechte Felswand hinauf.", []string{"Dokumentarfilm"},
			"/free-solo.jpg", ""}},
	{ID: 8885, OriginalTitle: "ואלס עם באשיר", OriginalLanguage: "he", ReleaseDate: "2008-06-12", Runtime: 90,
		VoteAverage: 7.6, VoteCount: 1100, Countries: []string{"IL", "DE", "FR"},
		RU: text{"Вальс с Баширом", "Режиссёр восстанавливает свои воспоминания о войне.", []string{"мультфильм", "документальный", "военный"},
			"/bashir-ru.jpg", ""},
		EN: text{"Waltz with Bashir", "A director pieces together his memories of a war.", []string{"Animation", "Documentary", "War"},
			"/bashir.jpg", ""},
		DE: text{"Waltz with Bashir", "Ein Regisseur setzt seine Erinnerungen an einen Krieg wieder zusammen.", []string{"Animation", "Dokumentarfilm", "Kriegsfilm"},
			"/bashir.jpg", ""}},
	// Remakes with the same title, for matching a media server's items by
	// title and year (docs/media-servers.md, "Sync rules"): two Total Recalls
	// 22 years apart, two Solarises 30 years apart.
	{ID: 861, IMDbID: "tt0100802", OriginalTitle: "Total Recall", OriginalLanguage: "en", ReleaseDate: "1990-06-01", Runtime: 113,
		VoteAverage: 7.3, VoteCount: 8000, Countries: []string{"US"},
		RU: text{"Вспомнить всё", "Строитель узнаёт, что его память стёрли.", []string{"боевик", "фантастика"}, "/total-recall-ru.jpg", ""},
		EN: text{"Total Recall", "A construction worker learns his memory was erased.", []string{"Action", "Science Fiction"}, "/total-recall.jpg", ""},
		DE: text{"Die totale Erinnerung – Total Recall", "Ein Bauarbeiter erfährt, dass sein Gedächtnis gelöscht wurde.", []string{"Action", "Science Fiction"}, "/total-recall.jpg", ""}},
	{ID: 64635, IMDbID: "tt1386703", OriginalTitle: "Total Recall", OriginalLanguage: "en", ReleaseDate: "2012-08-02", Runtime: 118,
		VoteAverage: 5.9, VoteCount: 7000, Countries: []string{"US", "CA"},
		RU: text{"Вспомнить всё", "Рабочий завода подозревает, что он шпион.", []string{"боевик", "фантастика"}, "/total-recall-2012-ru.jpg", ""},
		EN: text{"Total Recall", "A factory worker suspects he is a spy.", []string{"Action", "Science Fiction"}, "/total-recall-2012.jpg", ""},
		DE: text{"Total Recall", "Ein Fabrikarbeiter hat den Verdacht, ein Spion zu sein.", []string{"Action", "Science Fiction"}, "/total-recall-2012.jpg", ""}},
	// Rebecca: a movie with the title of a book of the fake Open Library.
	{ID: 223, IMDbID: "tt0032976", OriginalTitle: "Rebecca", OriginalLanguage: "en", ReleaseDate: "1940-04-12", Runtime: 130,
		VoteAverage: 7.7, VoteCount: 1900, Countries: []string{"US"},
		RU: text{"Ребекка", "Молодая жена приезжает в поместье Мэндерли.", []string{"драма", "мелодрама"}, "/rebecca-ru.jpg", ""},
		EN: text{"Rebecca", "A young bride arrives at Manderley.", []string{"Drama", "Romance"}, "/rebecca.jpg", ""},
		DE: text{"Rebecca", "Eine junge Braut kommt nach Manderley.", []string{"Drama", "Liebesfilm"}, "/rebecca.jpg", ""}},
	{ID: 593, IMDbID: "tt0069293", OriginalTitle: "Солярис", OriginalLanguage: "ru", ReleaseDate: "1972-03-20", Runtime: 167,
		VoteAverage: 7.9, VoteCount: 1700, Countries: []string{"SU"},
		RU: text{"Солярис", "Психолог летит на станцию над океаном Соляриса.", []string{"драма", "фантастика"}, "/solaris-ru.jpg", ""},
		EN: text{"Solaris", "A psychologist flies to a station above the ocean of Solaris.", []string{"Drama", "Science Fiction"}, "/solaris.jpg", ""},
		DE: text{"Solaris", "Ein Psychologe fliegt zu einer Raumstation über dem Ozean des Planeten Solaris.", []string{"Drama", "Science Fiction"}, "/solaris.jpg", ""}},
	{ID: 2103, IMDbID: "tt0307479", OriginalTitle: "Solaris", OriginalLanguage: "en", ReleaseDate: "2002-11-27", Runtime: 99,
		VoteAverage: 6.2, VoteCount: 1500, Countries: []string{"US"},
		RU: text{"Солярис", "Психолог встречает на станции свою умершую жену.", []string{"драма", "фантастика"}, "/solaris-2002-ru.jpg", ""},
		EN: text{"Solaris", "A psychologist meets his late wife on a station.", []string{"Drama", "Science Fiction"}, "/solaris-2002.jpg", ""},
		DE: text{"Solaris", "Ein Psychologe begegnet auf einer Raumstation seiner verstorbenen Frau.", []string{"Drama", "Science Fiction"}, "/solaris-2002.jpg", ""}},
}

// extraPosters are more posters (file, language; "" = textless) a movie has
// besides its default Russian, English and German ones. Interstellar has two more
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

// postersOf lists a movie's posters: the default Russian, English and (when
// it is a poster of its own) German ones first, then the extras. Sizes are
// made up but fixed.
func postersOf(m Movie) []poster {
	var out []poster
	if m.RU.Poster != "" {
		out = append(out, poster{m.RU.Poster, "ru"})
	}
	if m.EN.Poster != "" {
		out = append(out, poster{m.EN.Poster, "en"})
	}
	if m.DE.Poster != "" && m.DE.Poster != m.EN.Poster {
		out = append(out, poster{m.DE.Poster, "de"})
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
	if id == beyond.ID {
		return beyond, true
	}
	return Movie{}, false
}

func (m Movie) text(lang string) text {
	switch {
	case lang == "ru-RU":
		return m.RU
	case lang == "de-DE" && m.DE.Title != "":
		return m.DE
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
