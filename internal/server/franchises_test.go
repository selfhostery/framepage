package server

import (
	"net/http"
	"testing"

	"framepage/internal/publicid"
	"framepage/internal/tmdb/tmdbfake"
)

type franchisePartBody struct {
	ID            string     `json:"id"`
	Title         string     `json:"title"`
	OriginalTitle string     `json:"originalTitle"`
	Year          *int       `json:"year"`
	ReleaseDate   *string    `json:"releaseDate"`
	PosterPath    *string    `json:"posterPath"`
	InCatalog     bool       `json:"inCatalog"`
	Entry         *entryBody `json:"entry"`
}

type franchiseBody struct {
	ID           string              `json:"id"`
	TMDBID       int                 `json:"tmdbId"`
	Name         string              `json:"name"`
	Overview     *string             `json:"overview"`
	PosterPath   *string             `json:"posterPath"`
	BackdropPath *string             `json:"backdropPath"`
	Parts        []franchisePartBody `json:"parts"`
	Counts       struct {
		Parts     int `json:"parts"`
		InLibrary int `json:"inLibrary"`
		Completed int `json:"completed"`
	} `json:"counts"`
}

type movieFranchiseBody struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	PartsCount int    `json:"partsCount"`
	Parts      []struct {
		ID         string     `json:"id"`
		Title      string     `json:"title"`
		Year       *int       `json:"year"`
		PosterPath *string    `json:"posterPath"`
		Entry      *entryBody `json:"entry"`
	} `json:"parts"`
}

func franchisePid() string { return publicid.MustFor(publicid.TMDBCollection, tmdbfake.CollectionID) }

func franchisePage(t *testing.T, c *client, lang string) franchiseBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/franchises/"+franchisePid()+"?lang="+lang, nil)
	expectStatus(t, resp, http.StatusOK)
	var out franchiseBody
	decode(t, resp, &out)
	return out
}

func movieFranchise(t *testing.T, c *client, tmdbID int, lang string) map[string]any {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/movies/"+pidOf(tmdbID)+"?lang="+lang, nil)
	expectStatus(t, resp, http.StatusOK)
	return rawJSON(t, resp)
}

func TestMovieAnswerHasItsFranchise(t *testing.T) {
	_, _, account := movieEnv(t)
	addToLibrary(t, account, 157336, "completed", http.StatusCreated)
	var m struct {
		Franchise *movieFranchiseBody `json:"franchise"`
	}
	resp := account.do(t, http.MethodGet, "/api/movies/"+pidOf(27205)+"?lang=en", nil)
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &m)
	f := m.Franchise
	if f == nil || f.ID != franchisePid() || f.Name != "Stargazers Collection" || f.PartsCount != 5 || len(f.Parts) != 5 {
		t.Fatalf("franchise: %+v", f)
	}
	if p := f.Parts[0]; p.ID != pidOf(27205) || p.Title != "Inception" || p.Year == nil || *p.Year != 2010 || p.PosterPath == nil || p.Entry != nil {
		t.Fatalf("first part: %+v", p)
	}
	if p := f.Parts[1]; p.Title != "Interstellar" || p.Entry == nil || p.Entry.Status != "completed" {
		t.Fatalf("my part: %+v", p)
	}
	if p := f.Parts[4]; p.Year != nil || p.PosterPath != nil {
		t.Fatalf("undated part: %+v", p)
	}
	// Texts follow the language; the answer carries exactly these keys.
	ru := movieFranchise(t, account, 27205, "ru")
	fr, _ := ru["franchise"].(map[string]any)
	wantKeys(t, "franchise", fr, "id", "name", "partsCount", "parts")
	if fr["name"] != "Звездочёты: Коллекция" {
		t.Fatalf("ru name: %v", fr["name"])
	}
	wantKeys(t, "franchise part", fr["parts"].([]any)[0].(map[string]any), "id", "title", "year", "posterPath", "entry")

	// A movie with no collection: null, present.
	alone := movieFranchise(t, account, 129, "en")
	if v, ok := alone["franchise"]; !ok || v != nil {
		t.Fatalf("franchise = %v (present %v), want null", v, ok)
	}
}

func TestFranchisePage(t *testing.T) {
	env, _, account := movieEnv(t)
	// The franchise is in the catalog because a movie of it was opened.
	expectError(t, account.do(t, http.MethodGet, "/api/franchises/"+franchisePid(), nil), http.StatusNotFound, "franchise_not_found")
	addToLibrary(t, account, 157336, "completed", http.StatusCreated)
	addToLibrary(t, account, 27205, "planning", http.StatusCreated)

	before := tmdbfake.Requests.Load()
	en := franchisePage(t, account, "en")
	ru := franchisePage(t, account, "ru")
	if tmdbfake.Requests.Load() != before {
		t.Fatal("the franchise page called TMDB")
	}
	if en.ID != franchisePid() || en.TMDBID != tmdbfake.CollectionID || en.Name != "Stargazers Collection" || en.Overview == nil ||
		en.PosterPath == nil || *en.PosterPath != "/stargazers.jpg" || en.BackdropPath == nil || *en.BackdropPath != "/stargazers-bg.jpg" {
		t.Fatalf("en: %+v", en)
	}
	if ru.Name != "Звездочёты: Коллекция" || ru.Parts[0].Title != "Начало" || ru.Parts[0].OriginalTitle != "Inception" {
		t.Fatalf("ru: %+v", ru)
	}
	titles := []string{"Inception", "Interstellar", "Arrival", "Stargazers: Beyond", "Stargazers: Untitled"}
	if len(en.Parts) != len(titles) {
		t.Fatalf("parts: %+v", en.Parts)
	}
	for i, p := range en.Parts {
		if p.Title != titles[i] {
			t.Fatalf("part %d = %q, want %q", i, p.Title, titles[i])
		}
	}
	if en.Counts.Parts != 5 || en.Counts.InLibrary != 2 || en.Counts.Completed != 1 {
		t.Fatalf("counts: %+v", en.Counts)
	}
	in, inter, arrival, beyond, undated := en.Parts[0], en.Parts[1], en.Parts[2], en.Parts[3], en.Parts[4]
	if !in.InCatalog || in.Entry == nil || in.Entry.Status != "planning" || in.ID != pidOf(27205) || in.Year == nil || *in.Year != 2010 ||
		in.ReleaseDate == nil || *in.ReleaseDate != "2010-07-15" || in.PosterPath == nil {
		t.Fatalf("Inception: %+v", in)
	}
	if !inter.InCatalog || inter.Entry == nil || inter.Entry.Status != "completed" {
		t.Fatalf("Interstellar: %+v", inter)
	}
	// A part the catalog doesn't have: listed with its public id, to be imported when opened.
	if arrival.InCatalog || arrival.Entry != nil || beyond.InCatalog || beyond.ID != pidOf(tmdbfake.BeyondID) {
		t.Fatalf("outside the catalog: %+v %+v", arrival, beyond)
	}
	if undated.Year != nil || undated.ReleaseDate != nil || undated.PosterPath != nil {
		t.Fatalf("undated: %+v", undated)
	}
	// Opening a part imports it and the page now knows it.
	expectStatus(t, account.do(t, http.MethodGet, "/api/movies/"+beyond.ID+"?lang=en", nil), http.StatusOK)
	if got := franchisePage(t, account, "en").Parts[3]; !got.InCatalog || got.Entry != nil {
		t.Fatalf("after opening: %+v", got)
	}
	// Someone else's library is theirs.
	bob := env.registerAccount(t, "bob@example.com", newPassword())
	if c := franchisePage(t, bob, "en").Counts; c.InLibrary != 0 || c.Completed != 0 || c.Parts != 5 {
		t.Fatalf("bob: %+v", c)
	}
	raw := rawJSON(t, account.do(t, http.MethodGet, "/api/franchises/"+franchisePid(), nil))
	wantKeys(t, "franchise", raw, "id", "tmdbId", "name", "overview", "posterPath", "backdropPath", "parts", "counts")
}

func TestFranchisePageErrors(t *testing.T) {
	env, _, account := movieEnv(t)
	expectStatus(t, account.do(t, http.MethodGet, "/api/movies/"+pidOf(27205), nil), http.StatusOK)
	other := publicid.MustFor(publicid.TMDBCollection, 1)
	for _, id := range []string{"nonsense", pidOf(27205), personPid(tmdbfake.CollectionID), other} {
		expectError(t, account.do(t, http.MethodGet, "/api/franchises/"+id, nil), http.StatusNotFound, "franchise_not_found")
	}
	expectError(t, env.newClient().do(t, http.MethodGet, "/api/franchises/"+franchisePid(), nil), http.StatusUnauthorized, "unauthenticated")
}
