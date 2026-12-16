package server

import (
	"net/http"
	"slices"
	"testing"

	"framepage/internal/publicid"
)

// getMap GETs path and decodes the answer into a map.
func getMap(t *testing.T, c *client, path string) map[string]any {
	t.Helper()
	resp := c.do(t, http.MethodGet, path, nil)
	expectStatus(t, resp, http.StatusOK)
	var m map[string]any
	decode(t, resp, &m)
	return m
}

// German is an interface language: the account saves it and every answer
// without ?lang comes in German, the age rating and release of Germany.
func TestGermanAccountGetsGermanAnswers(t *testing.T) {
	_, _, account := movieEnv(t)
	resp := patchMe(t, account, map[string]string{"locale": "de"})
	expectStatus(t, resp, http.StatusOK)
	if me := getMe(t, account); me.Preferences.Locale != "de" {
		t.Fatalf("locale = %v, want de", me.Preferences.Locale)
	}

	// A movie opened first by a German user is imported in every language.
	spirited := getMap(t, account, "/api/movies/"+pidOf(129))
	if spirited["title"] != "Chihiros Reise ins Zauberland" || spirited["overview"] != "Ein Mädchen arbeitet in einem Badehaus der Geister, um seine Eltern zu retten." {
		t.Fatalf("Spirited Away in German: %v / %v", spirited["title"], spirited["overview"])
	}
	if g := spirited["genres"].([]any); len(g) != 3 || g[1] != "Familie" {
		t.Fatalf("genres = %v", g)
	}
	if ru := preview(t, account, "129", "ru"); ru.Title != "Унесённые призраками" {
		t.Fatalf("?lang=ru wins over the account's German: %q", ru.Title)
	}

	inter := getMap(t, account, "/api/movies/"+pidOf(157336))
	rel, _ := inter["release"].(map[string]any)
	if rel["country"] != "DE" || rel["certification"] != "12" || rel["date"] != "2014-11-06" {
		t.Fatalf("release = %v, want Germany's", inter["release"])
	}
	if inter["posterPath"] != "/interstellar-de.jpg" {
		t.Fatalf("poster = %v, want the German one", inter["posterPath"])
	}
	cast := inter["cast"].([]any)
	for _, c := range cast {
		c := c.(map[string]any)
		if c["character"] == "Junge Murph" {
			goto characterFound
		}
	}
	t.Fatalf("no German character in the cast: %v", cast)
characterFound:
	// The trailer is the German one; the videos list German first.
	if tr, _ := inter["trailer"].(map[string]any); tr["key"] != "deTrailer01" {
		t.Fatalf("trailer = %v, want the German one", inter["trailer"])
	}
	videos := getMap(t, account, "/api/movies/"+pidOf(157336)+"/videos")
	langs := videos["languages"].([]any)
	if first := langs[0].(map[string]any); first["lang"] != "de" || first["count"] != float64(1) {
		t.Fatalf("video languages = %v, want German first", langs)
	}

	// The franchise and a person's page.
	fr := inter["franchise"].(map[string]any)
	franchise := getMap(t, account, "/api/franchises/"+fr["id"].(string))
	if franchise["name"] != "Sterngucker – Filmreihe" {
		t.Fatalf("franchise name = %v", franchise["name"])
	}
	nolan := getMap(t, account, "/api/people/"+publicid.MustFor(publicid.TMDBPerson, 525))
	if nolan["name"] != "Christopher Nolan" || nolan["biography"] != "Christopher Nolan – eine erfundene Biografie für die Tests." {
		t.Fatalf("person in German: %v / %v", nolan["name"], nolan["biography"])
	}
}

// A series in German: its name, Germany's age rating, German seasons and
// episodes; an episode or a season with no German name of its own falls
// back to English or is named by its number.
func TestSeriesInGerman(t *testing.T) {
	_, _, account := movieEnv(t)
	s := getSeries(t, account, seriesPid(95396), "de")
	if s.Title != "Severance" || s.AgeRating == nil || s.AgeRating.Country != "DE" || s.AgeRating.Rating != "16" {
		t.Fatalf("series in German: %q %+v", s.Title, s.AgeRating)
	}
	if !slices.Equal(s.Genres, []string{"Drama", "Mystery"}) || s.PosterPath != "/severance-de.jpg" {
		t.Fatalf("genres %v, poster %q", s.Genres, s.PosterPath)
	}
	names := map[int]string{}
	for _, se := range s.Seasons {
		if se.Name != nil {
			names[se.Number] = *se.Name
		}
	}
	if names[0] != "Specials" || names[1] != "Staffel 1" || names[2] != "Staffel 2" {
		t.Fatalf("season names = %v", names)
	}
	s1 := getSeason(t, account, seriesPid(95396), "1", "de")
	if s1.Overview == nil || *s1.Overview != "Die erste Staffel." {
		t.Fatalf("season overview = %v", s1.Overview)
	}
	got := []string{}
	for _, e := range s1.Episodes {
		got = append(got, *e.Name)
	}
	// Episode 3 has only TMDB's "Folge 3": the English name is shown.
	if want := []string{"Gute Nachrichten über die Hölle", "Halbe Schleife", "In Perpetuity"}; !slices.Equal(got, want) {
		t.Fatalf("episodes = %v, want %v", got, want)
	}
	m := getMap(t, account, "/api/series/"+seriesPid(95396)+"?lang=de")
	if tr, _ := m["trailer"].(map[string]any); tr["key"] != "sevTrailrDe" {
		t.Fatalf("trailer = %v, want the German one", m["trailer"])
	}
}

// The search finds titles by their German names, in the catalog and on TMDB,
// and lists them in the language asked for.
func TestSearchInGerman(t *testing.T) {
	_, _, account := movieEnv(t)
	hits := searchLocal(t, account, "chihiros reise", "de")
	if len(hits) == 0 || hits[0].ID != pidOf(129) || hits[0].Title != "Chihiros Reise ins Zauberland" {
		t.Fatalf("TMDB search in German: %+v", hits)
	}
	preview(t, account, "129", "de") // into the catalog
	hits = searchLocal(t, account, "zauberland", "en")
	if len(hits) == 0 || hits[0].ID != pidOf(129) || hits[0].Title != "Spirited Away" {
		t.Fatalf("catalog search by the German name: %+v", hits)
	}
	hits = searchLocal(t, account, "die simpsons", "de")
	if len(hits) == 0 || hits[0].Title != "Die Simpsons" {
		t.Fatalf("series by the German name: %+v", hits)
	}
}
