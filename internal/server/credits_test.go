package server

import (
	"net/http"
	"testing"

	"framepage/internal/publicid"
	"framepage/internal/tmdb/tmdbfake"
)

type personBody struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	ProfilePath *string `json:"profilePath"`
}

type castBody struct {
	Person    personBody `json:"person"`
	Character *string    `json:"character"`
}

type makerBody struct {
	Person personBody `json:"person"`
	Jobs   []string   `json:"jobs"`
}

type creditsBody struct {
	Cast        []castBody `json:"cast"`
	Departments []struct {
		Department string      `json:"department"`
		People     []makerBody `json:"people"`
	} `json:"departments"`
}

// directorsOf is the names of a movie's directors: the makers who direct.
func directorsOf(m movieBody) []string {
	var out []string
	for _, mk := range m.Makers {
		for _, j := range mk.Jobs {
			if j == "Director" {
				out = append(out, mk.Person.Name)
			}
		}
	}
	return out
}

func credits(t *testing.T, c *client, tmdbID int, lang string) creditsBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/movies/"+pidOf(tmdbID)+"/credits?lang="+lang, nil)
	expectStatus(t, resp, http.StatusOK)
	var out creditsBody
	decode(t, resp, &out)
	return out
}

func jobsEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestMovieHasTheFirstCastAndTheMakers(t *testing.T) {
	_, _, account := movieEnv(t)
	en := preview(t, account, "157336", "en")
	// 14 actors on the movie, 12 in the answer, in billing order.
	if len(en.Cast) != 12 || en.CastCount != 14 || en.CrewCount != 12 {
		t.Fatalf("cast %d, counts %d/%d", len(en.Cast), en.CastCount, en.CrewCount)
	}
	if c := en.Cast[0]; c.Person.Name != "Matthew McConaughey" || c.Character == nil || *c.Character != "Cooper" ||
		c.Person.ProfilePath == nil || *c.Person.ProfilePath != "/mcconaughey.jpg" || c.Person.ID != publicid.MustFor(publicid.TMDBPerson, 10297) {
		t.Fatalf("first actor: %+v", c)
	}
	if en.Cast[1].Person.Name != "Anne Hathaway" || en.Cast[11].Person.Name != "Ellen Burstyn" {
		t.Fatalf("billing order: %+v", en.Cast)
	}
	// Nolan directs, writes and produces: one entry with the three jobs, first.
	// Then the writer, the composer, the cinematographer and the other producers.
	// Executive producers and the rest are only in the full list.
	want := []struct {
		name string
		jobs []string
	}{
		{"Christopher Nolan", []string{"Director", "Screenplay", "Producer"}},
		{"Jonathan Nolan", []string{"Screenplay"}},
		{"Hans Zimmer", []string{"Original Music Composer"}},
		{"Hoyte van Hoytema", []string{"Director of Photography"}},
		{"Emma Thomas", []string{"Producer"}},
		{"Lynda Obst", []string{"Producer"}},
	}
	if len(en.Makers) != len(want) {
		t.Fatalf("makers: %+v", en.Makers)
	}
	for i, w := range want {
		if en.Makers[i].Person.Name != w.name || !jobsEqual(en.Makers[i].Jobs, w.jobs) {
			t.Errorf("maker %d = %+v, want %v", i, en.Makers[i], w)
		}
	}

	// Names and characters follow the language; job names stay TMDB's.
	ru := preview(t, account, "157336", "ru")
	if ru.Cast[0].Person.Name != "Мэттью МакКонахи" || ru.Cast[0].Character == nil || *ru.Cast[0].Character != "Купер" ||
		ru.Makers[0].Person.Name != "Кристофер Нолан" || !jobsEqual(ru.Makers[0].Jobs, want[0].jobs) {
		t.Fatalf("ru: %+v / %+v", ru.Cast[0], ru.Makers[0])
	}
	// Someone on two movies is one person, with one id.
	if inc := preview(t, account, "27205", "en"); inc.Makers[0].Person.ID != en.Makers[0].Person.ID {
		t.Fatalf("Nolan has two ids: %q / %q", inc.Makers[0].Person.ID, en.Makers[0].Person.ID)
	}
	if directorsOf(en)[0] != "Christopher Nolan" {
		t.Fatalf("directors: %v", directorsOf(en))
	}
}

func TestFullCredits(t *testing.T) {
	_, _, account := movieEnv(t)
	preview(t, account, "157336", "en") // the movie page imports the movie first
	before := tmdbfake.Requests.Load()
	en := credits(t, account, 157336, "en")
	if tmdbfake.Requests.Load() != before {
		t.Fatal("the credits come from the catalog, not from TMDB")
	}
	if len(en.Cast) != 14 || en.Cast[13].Person.Name != "Timothée Chalamet" || *en.Cast[3].Character != "Young Murph" {
		t.Fatalf("cast: %+v", en.Cast)
	}
	var depts []string
	for _, d := range en.Departments {
		depts = append(depts, d.Department)
	}
	if !jobsEqual(depts, []string{"Directing", "Writing", "Production", "Sound", "Camera", "Editing", "Art", "Costume & Make-Up", "Visual Effects"}) {
		t.Fatalf("departments: %v", depts)
	}
	production := en.Departments[2].People
	if len(production) != 5 || production[0].Person.Name != "Emma Thomas" || production[4].Person.Name != "Christopher Nolan" ||
		!jobsEqual(production[2].Jobs, []string{"Executive Producer"}) {
		t.Fatalf("production: %+v", production)
	}
	// Nolan is in three departments with one job each; a person without a photo has null.
	if w := en.Departments[1].People; len(w) != 2 || w[0].Person.Name != "Christopher Nolan" || !jobsEqual(w[0].Jobs, []string{"Screenplay"}) {
		t.Fatalf("writing: %+v", w)
	}
	vfx := en.Departments[8].People
	if len(vfx) != 1 || vfx[0].Person.Name != "Paul Franklin" || vfx[0].Person.ProfilePath != nil {
		t.Fatalf("visual effects: %+v", vfx)
	}
	ru := credits(t, account, 157336, "ru")
	if ru.Cast[0].Person.Name != "Мэттью МакКонахи" || *ru.Cast[0].Character != "Купер" || ru.Departments[0].People[0].Person.Name != "Кристофер Нолан" {
		t.Fatalf("ru: %+v", ru.Cast[0])
	}
}

func TestCreditsNeverImport(t *testing.T) {
	env, _, account := movieEnv(t)
	before := tmdbfake.Requests.Load()
	// A movie only TMDB has, a malformed id and a person's id (not a movie's).
	for _, id := range []string{pidOf(129), "nonsense", publicid.MustFor(publicid.TMDBPerson, 129)} {
		expectError(t, account.do(t, http.MethodGet, "/api/movies/"+id+"/credits", nil), http.StatusNotFound, "movie_not_found")
	}
	if tmdbfake.Requests.Load() != before {
		t.Fatal("the credits endpoint must not call TMDB")
	}
	// Needs an account.
	expectError(t, env.newClient().do(t, http.MethodGet, "/api/movies/"+pidOf(157336)+"/credits", nil), http.StatusUnauthorized, "unauthenticated")
}

func TestProfileImageSizes(t *testing.T) {
	_, _, account := movieEnv(t)
	for _, size := range []string{"w185", "h632"} {
		resp := account.do(t, http.MethodGet, "/api/images/"+size+"/nolan.jpg", nil)
		expectStatus(t, resp, http.StatusOK)
	}
	expectError(t, account.do(t, http.MethodGet, "/api/images/h633/nolan.jpg", nil), http.StatusNotFound, "image_not_found")
}
