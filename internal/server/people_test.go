package server

import (
	"net/http"
	"testing"

	"framepage/internal/publicid"
	"framepage/internal/tmdb/tmdbfake"
)

type filmItemBody struct {
	Title struct {
		movieBody
		Type string `json:"type"`
	} `json:"title"`
	Character *string  `json:"character"`
	Jobs      []string `json:"jobs"`
	Episodes  *int     `json:"episodes"`
	Seasons   *int     `json:"seasons"`
}

type personPageBody struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	OriginalName *string `json:"originalName"`
	KnownFor     *string `json:"knownFor"`
	ProfilePath  *string `json:"profilePath"`
	Birthday     *string `json:"birthday"`
	Deathday     *string `json:"deathday"`
	PlaceOfBirth *string `json:"placeOfBirth"`
	Biography    *string `json:"biography"`
	TMDBID       *int    `json:"tmdbId"`
	IMDbID       *string `json:"imdbId"`
	InLibrary    struct {
		Total           int `json:"total"`
		Completed       int `json:"completed"`
		MoviesAndSeries struct {
			Total     int `json:"total"`
			Completed int `json:"completed"`
		} `json:"moviesAndSeries"`
		Books struct {
			Total     int `json:"total"`
			Completed int `json:"completed"`
		} `json:"books"`
		Manga struct {
			Total     int `json:"total"`
			Completed int `json:"completed"`
		} `json:"manga"`
	} `json:"inLibrary"`
	Filmography []struct {
		Job        string         `json:"job"`
		Department string         `json:"department"`
		Items      []filmItemBody `json:"items"`
	} `json:"filmography"`
}

func personPid(tmdbID int) string { return publicid.MustFor(publicid.TMDBPerson, tmdbID) }

func personPage(t *testing.T, c *client, tmdbID int, lang string) personPageBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/people/"+personPid(tmdbID)+"?lang="+lang, nil)
	expectStatus(t, resp, http.StatusOK)
	var out personPageBody
	decode(t, resp, &out)
	return out
}

func TestPersonPageIsImportedOnceThenLocal(t *testing.T) {
	_, _, account := movieEnv(t)
	before := tmdbfake.Requests.Load()
	en := personPage(t, account, 525, "en")
	if tmdbfake.Requests.Load() == before {
		t.Fatal("the first open must import the person")
	}
	after := tmdbfake.Requests.Load()
	ru := personPage(t, account, 525, "ru")
	if tmdbfake.Requests.Load() != after {
		t.Fatal("the second open must not call TMDB")
	}
	if en.ID != personPid(525) || en.Name != "Christopher Nolan" || en.OriginalName != nil || en.TMDBID == nil || *en.TMDBID != 525 ||
		en.KnownFor == nil || *en.KnownFor != "Directing" || en.ProfilePath == nil || *en.ProfilePath != "/nolan.jpg" ||
		en.Birthday == nil || *en.Birthday != "1970-07-30" || en.Deathday != nil ||
		en.PlaceOfBirth == nil || en.IMDbID == nil || *en.IMDbID != "nm0634240" || en.Biography == nil {
		t.Fatalf("en: %+v", en)
	}
	if ru.Name != "Кристофер Нолан" || ru.OriginalName == nil || *ru.OriginalName != "Christopher Nolan" {
		t.Fatalf("ru: %+v", ru)
	}
	if len(en.Filmography) != 4 || en.Filmography[0].Job != "Director" || en.Filmography[0].Department != "Directing" ||
		len(en.Filmography[0].Items) != 6 {
		t.Fatalf("filmography: %+v", en.Filmography)
	}
	first := en.Filmography[0].Items[0]
	if first.Title.Title != "Oppenheimer" || first.Title.ID != pidOf(872585) || first.Title.Year == nil || *first.Title.Year != 2023 ||
		first.Title.Entry != nil || first.Character != nil || len(first.Jobs) != 1 || first.Jobs[0] != "Director" {
		t.Fatalf("first item: %+v", first)
	}
	if ru.Filmography[0].Items[0].Title.Title != "Оппенгеймер" {
		t.Fatalf("ru titles: %+v", ru.Filmography[0].Items[0])
	}
}

func TestPersonPageShowsTheUsersLibrary(t *testing.T) {
	env, _, account := movieEnv(t)
	addToLibrary(t, account, 157336, "completed", http.StatusCreated)
	addToLibrary(t, account, 27205, "planning", http.StatusCreated)
	p := personPage(t, account, 525, "en")
	if p.InLibrary.Total != 2 || p.InLibrary.Completed != 1 || p.InLibrary.MoviesAndSeries.Total != 2 ||
		p.InLibrary.MoviesAndSeries.Completed != 1 || p.InLibrary.Books.Total != 0 {
		t.Fatalf("my library: %+v", p.InLibrary)
	}
	byTitle := map[string]filmItemBody{}
	for _, it := range p.Filmography[0].Items {
		byTitle[it.Title.Title] = it
	}
	if e := byTitle["Interstellar"].Title.Entry; e == nil || e.Status != "completed" {
		t.Fatalf("Interstellar: %+v", byTitle["Interstellar"])
	}
	if e := byTitle["Inception"].Title.Entry; e == nil || e.Status != "planning" {
		t.Fatalf("Inception: %+v", byTitle["Inception"])
	}
	if byTitle["Oppenheimer"].Title.Entry != nil {
		t.Fatal("a movie not in the library has no entry")
	}
	// Someone else's library is theirs.
	if bob := env.registerAccount(t, "bob@example.com", newPassword()); personPage(t, bob, 525, "en").InLibrary.Total != 0 {
		t.Fatal("the library of another user is shown")
	}
	// Acting: roles come with the character.
	caine := personPage(t, account, 3895, "en")
	if caine.Filmography[0].Job != "Actor" || caine.Filmography[0].Items[0].Character == nil || len(caine.Filmography[0].Items[0].Jobs) != 0 {
		t.Fatalf("caine: %+v", caine.Filmography)
	}
}

func TestPersonPageFieldsAreNullWhenUnknownAndBiographyFallsBack(t *testing.T) {
	_, _, account := movieEnv(t)
	// Michael Caine has no Russian biography: the English one is shown.
	ru := rawJSON(t, account.do(t, http.MethodGet, "/api/people/"+personPid(3895)+"?lang=ru", nil))
	wantKeys(t, "person", ru, "id", "name", "originalName", "knownFor", "profilePath", "birthday", "deathday", "placeOfBirth",
		"biography", "tmdbId", "imdbId", "openLibraryUrl", "anilistUrl", "inLibrary", "filmography", "books", "manga")
	if ru["biography"] != "Michael Caine is a made-up biography for the tests." {
		t.Fatalf("biography: %v", ru["biography"])
	}
	// A person with only a name on TMDB: null, never missing.
	bare := rawJSON(t, account.do(t, http.MethodGet, "/api/people/"+personPid(1114)+"?lang=en", nil))
	for _, k := range []string{"birthday", "deathday", "placeOfBirth", "imdbId", "originalName"} {
		if v, ok := bare[k]; !ok || v != nil {
			t.Fatalf("%s = %v (present %v), want null", k, v, ok)
		}
	}
	// Someone who died.
	dead := personPage(t, account, 1129, "en")
	if dead.Deathday == nil || *dead.Deathday != "2018-02-09" || dead.Birthday == nil || *dead.Birthday != "1969-09-19" {
		t.Fatalf("dead: %+v", dead)
	}
}

func TestPersonPageErrors(t *testing.T) {
	env, _, account := movieEnv(t)
	for _, id := range []string{"nonsense", pidOf(525), personPid(1)} {
		expectError(t, account.do(t, http.MethodGet, "/api/people/"+id, nil), http.StatusNotFound, "person_not_found")
	}
	expectError(t, env.newClient().do(t, http.MethodGet, "/api/people/"+personPid(525), nil), http.StatusUnauthorized, "unauthenticated")
}

// The first open waits for TMDB, so TMDB's trouble is told as it is for a movie.
func TestPersonPageTMDBTrouble(t *testing.T) {
	for _, tc := range []struct {
		name, key, code string
		status          int
	}{
		{"key refused", tmdbfake.RejectedAPIKey, "tmdb_key_rejected", http.StatusBadGateway},
		{"TMDB down", tmdbfake.BrokenAPIKey, "tmdb_unavailable", http.StatusBadGateway},
		{"TMDB busy", tmdbfake.BusyAPIKey, "tmdb_rate_limited", http.StatusTooManyRequests},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env, _, account := movieEnv(t)
			storeKey(t, env, tc.key)
			expectError(t, account.do(t, http.MethodGet, "/api/people/"+personPid(525), nil), tc.status, tc.code)
		})
	}
	t.Run("a person already opened needs no TMDB", func(t *testing.T) {
		env, _, account := movieEnv(t)
		personPage(t, account, 525, "en")
		env.tmdb.Close()
		personPage(t, account, 525, "ru")
	})
	t.Run("unreachable", func(t *testing.T) {
		env, _, account := movieEnv(t)
		env.tmdb.Close()
		expectError(t, account.do(t, http.MethodGet, "/api/people/"+personPid(525), nil), http.StatusBadGateway, "tmdb_unavailable")
	})
}
