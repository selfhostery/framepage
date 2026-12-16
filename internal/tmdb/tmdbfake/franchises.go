package tmdbfake

// Collections (franchises). The fake has one, made up for the tests:
//
//   - Inception, Interstellar and Arrival, movies the fake already knows (so
//     several tests start with them in the catalog);
//   - Stargazers: Beyond, a movie the fake serves details for but that no search
//     finds and no test imports first, so opening it from the franchise page is
//     what brings it into the catalog;
//   - one part TMDB has no release date for and no page of its own (opening it
//     fails like any unknown movie).
//
// Spirited Away and Parasite belong to no collection.

// Ids tests rely on.
const (
	CollectionID = 9000200 // the collection of the movies below
	// BeyondID is the part the fake serves details for but never lists in a search.
	BeyondID = 9000101
	// UndatedID is the part with no release date (the fake has no details for it).
	UndatedID = 9000102
)

// CollectionName is the collection's name per language ("ru-RU", "de-DE",
// else English).
func CollectionName(lang string) string {
	switch lang {
	case "ru-RU":
		return "Звездочёты: Коллекция"
	case "de-DE":
		return "Sterngucker – Filmreihe"
	}
	return "Stargazers Collection"
}

// beyond is a movie only the collection leads to.
var beyond = Movie{ID: BeyondID, OriginalTitle: "Stargazers: Beyond", OriginalLanguage: "en", ReleaseDate: "2019-06-14", Runtime: 110,
	VoteAverage: 6.9, VoteCount: 800, Countries: []string{"US"},
	RU: text{"Звездочёты: Дальше", "Продолжение истории о тех, кто смотрит на звёзды.", []string{"фантастика"},
		"/beyond-ru.jpg", "/beyond-bg.jpg"},
	EN: text{"Stargazers: Beyond", "The story of those who watch the stars goes on.", []string{"Science Fiction"},
		"/beyond.jpg", "/beyond-bg.jpg"},
	DE: text{"Sterngucker: Jenseits", "Die Geschichte derer, die zu den Sternen blicken, geht weiter.", []string{"Science Fiction"},
		"/beyond.jpg", "/beyond-bg.jpg"}}

// collectionParts lists the collection's parts as TMDB would: not in release
// order (the franchise page sorts them), the undated one among them.
var collectionParts = []int{BeyondID, 157336, UndatedID, 329865, 27205}

// collectionOf is the collection a movie belongs to (0: none).
func collectionOf(movieID int) int {
	for _, id := range collectionParts {
		if id == movieID {
			return CollectionID
		}
	}
	return 0
}

// collectionPartJSON describes one part in the language lang ("ru-RU"/"en-US").
func collectionPartJSON(id int, lang string) map[string]any {
	if id == UndatedID {
		title := "Stargazers: Untitled"
		switch lang {
		case "ru-RU":
			title = "Звездочёты: Без названия"
		case "de-DE":
			title = "Sterngucker: Ohne Titel"
		}
		return map[string]any{"id": id, "title": title, "original_title": "Stargazers: Untitled",
			"release_date": "", "poster_path": nil}
	}
	m, _ := movieByID(id)
	tx := m.text(lang)
	return map[string]any{"id": id, "title": tx.Title, "original_title": m.OriginalTitle,
		"release_date": m.ReleaseDate, "poster_path": nullable(tx.Poster)}
}

func collectionJSON(lang string) map[string]any {
	parts := []map[string]any{}
	for _, id := range collectionParts {
		parts = append(parts, collectionPartJSON(id, lang))
	}
	overview := "A made-up series about people who watch the stars."
	switch lang {
	case "ru-RU":
		overview = "Выдуманная серия о тех, кто смотрит на звёзды."
	case "de-DE":
		overview = "Eine erfundene Filmreihe über Menschen, die zu den Sternen blicken."
	}
	return map[string]any{
		"id": CollectionID, "name": CollectionName(lang), "overview": overview,
		"poster_path": "/stargazers.jpg", "backdrop_path": "/stargazers-bg.jpg", "parts": parts,
	}
}

// belongsToCollection is a movie's "belongs_to_collection": the object, or null.
func belongsToCollection(movieID int, lang string) any {
	if collectionOf(movieID) == 0 {
		return nil
	}
	return map[string]any{"id": CollectionID, "name": CollectionName(lang),
		"poster_path": "/stargazers.jpg", "backdrop_path": "/stargazers-bg.jpg"}
}
