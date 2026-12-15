package server

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"framepage/internal/anilist"
	"framepage/internal/anilist/anilistfake"
	"framepage/internal/openlibrary/openlibraryfake"
	"framepage/internal/publicid"
	"framepage/internal/store"
)

type mangaBody struct {
	ID            string     `json:"id"`
	Title         string     `json:"title"`
	OriginalTitle string     `json:"originalTitle"`
	Year          *int       `json:"year"`
	PosterPath    string     `json:"posterPath"`
	Entry         *entryBody `json:"entry"`
	AniListID     int        `json:"anilistId"`
	AniListURL    string     `json:"anilistUrl"`
	English       *string    `json:"titleEnglish"`
	Romaji        *string    `json:"titleRomaji"`
	Native        *string    `json:"titleNative"`
	Creators      []struct {
		Person personRef `json:"person"`
		Job    string    `json:"job"`
	} `json:"creators"`
	Format           string   `json:"format"`
	Publication      *string  `json:"publication"`
	StartDate        *string  `json:"startDate"`
	EndYear          *int     `json:"endYear"`
	Chapters         *int     `json:"chapters"`
	Volumes          *int     `json:"volumes"`
	Country          *string  `json:"country"`
	Genres           []string `json:"genres"`
	Tags             []string `json:"tags"`
	Overview         *string  `json:"overview"`
	Categories       []string `json:"categories"`
	CategoriesManual bool     `json:"categoriesManual"`
}

type mangakaPageBody struct {
	personPageBody
	AniListURL *string `json:"anilistUrl"`
	Manga      []struct {
		bookItemBody
		OriginalTitle string `json:"originalTitle"`
		Role          string `json:"role"`
	} `json:"manga"`
}

type mangaSearchBody struct {
	AniList string    `json:"anilist"`
	Manga   []hitBody `json:"manga"`
	People  []hitBody `json:"people"`
}

func mangaPid(alID int) string { return publicid.MustFor(publicid.AniListManga, alID) }
func staffPid(alID int) string { return publicid.MustFor(publicid.AniListStaff, alID) }

func openManga(t *testing.T, c *client, alID int) mangaBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/manga/"+mangaPid(alID)+"?lang=en", nil)
	expectStatus(t, resp, http.StatusOK)
	var b mangaBody
	decode(t, resp, &b)
	return b
}

func mangakaPage(t *testing.T, c *client, publicID string) mangakaPageBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/people/"+publicID+"?lang=en", nil)
	expectStatus(t, resp, http.StatusOK)
	var p mangakaPageBody
	decode(t, resp, &p)
	return p
}

func searchManga(t *testing.T, c *client, q string) mangaSearchBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/search/manga?lang=en&q="+url.QueryEscape(q), nil)
	expectStatus(t, resp, http.StatusOK)
	var b mangaSearchBody
	decode(t, resp, &b)
	return b
}

func addManga(t *testing.T, c *client, alID int, status string, want int) {
	t.Helper()
	expectStatus(t, c.do(t, http.MethodPost, "/api/library?lang=en", map[string]any{"id": mangaPid(alID), "status": status}), want)
}

// alDown makes the fake AniList answer every request with status.
func alDown(env *testEnv, status int) {
	env.mu.Lock()
	defer env.mu.Unlock()
	env.alHook = func(w http.ResponseWriter, r *http.Request) bool {
		w.WriteHeader(status)
		return true
	}
}

func alUp(env *testEnv) {
	env.mu.Lock()
	defer env.mu.Unlock()
	env.alHook = nil
}

func strOf(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func TestMangaPageIsImportedOnceThenLocal(t *testing.T) {
	_, _, account := movieEnv(t)
	before := anilistfake.Requests.Load()
	m := openManga(t, account, anilistfake.VagabondID)
	if n := anilistfake.Requests.Load() - before; n != 1 {
		t.Fatalf("the first open asks AniList once: %d requests", n)
	}
	after := anilistfake.Requests.Load()
	again := openManga(t, account, anilistfake.VagabondID)
	if anilistfake.Requests.Load() != after {
		t.Fatal("the second open must not call AniList")
	}
	if m.ID != mangaPid(anilistfake.VagabondID) || m.Title != "Vagabond Tide" || m.OriginalTitle != "流れの潮" ||
		strOf(m.English) != "Vagabond Tide" || strOf(m.Romaji) != "Nagare no Shio" || strOf(m.Native) != "流れの潮" ||
		m.Year == nil || *m.Year != 1999 || strOf(m.StartDate) != "1999-04-02" || m.EndYear != nil ||
		m.PosterPath != "/alcover-bx910001-AbCdEf.jpg" || m.Entry != nil || m.AniListID != anilistfake.VagabondID ||
		m.AniListURL != anilist.MangaURL(anilistfake.VagabondID) || m.Format != "manga" || strOf(m.Publication) != "releasing" ||
		m.Chapters != nil || m.Volumes != nil || strOf(m.Country) != "JP" || !slices.Equal(m.Genres, []string{"Action", "Adventure"}) ||
		!slices.Equal(m.Categories, []string{"manga"}) || m.CategoriesManual {
		t.Fatalf("manga: %+v", m)
	}
	// Tags without spoilers; the description as plain text.
	if !slices.Equal(m.Tags, []string{"Swordplay", "Seinen"}) {
		t.Fatalf("tags: %v", m.Tags)
	}
	if strOf(m.Overview) != "A wandering swordsman follows the tide.\n\nA story of the sea. (Source: Fake)" {
		t.Fatalf("overview: %q", strOf(m.Overview))
	}
	if len(m.Creators) != 1 || m.Creators[0].Person.ID != staffPid(anilistfake.KanzakiID) || m.Creators[0].Person.Name != "Rei Kanzaki" ||
		m.Creators[0].Job != "Story & Art" || m.Creators[0].Person.ProfilePath == nil || *m.Creators[0].Person.ProfilePath != "/alstaff-n920001-StUvWx.png" {
		t.Fatalf("creators: %+v", m.Creators)
	}
	if again.Title != m.Title {
		t.Fatalf("again: %+v", again)
	}
	// The cover and the photo come through our image cache.
	expectStatus(t, account.do(t, http.MethodGet, "/api/images/w185/alcover-bx910001-AbCdEf.jpg", nil), http.StatusOK)
	expectStatus(t, account.do(t, http.MethodGet, "/api/images/w500/alcover-bx910001-AbCdEf.jpg", nil), http.StatusOK)
	expectStatus(t, account.do(t, http.MethodGet, "/api/images/h632/alstaff-n920001-StUvWx.png", nil), http.StatusOK)
}

func TestMangaMakersFactsAndCategories(t *testing.T) {
	_, _, account := movieEnv(t)
	m := openManga(t, account, anilistfake.IronLotusID)
	// Original Story is Story; an assistant is no maker.
	if len(m.Creators) != 2 || m.Creators[0].Person.Name != "Min Seo-jun" || m.Creators[0].Job != "Story" ||
		m.Creators[0].Person.ProfilePath != nil || m.Creators[1].Person.Name != "Park Ha-eun" || m.Creators[1].Job != "Art" {
		t.Fatalf("creators: %+v", m.Creators)
	}
	if m.Chapters == nil || *m.Chapters != 201 || m.Volumes == nil || *m.Volumes != 14 || m.EndYear == nil || *m.EndYear != 2023 ||
		strOf(m.Publication) != "finished" || !slices.Equal(m.Categories, []string{"manhwa"}) || m.PosterPath != "/alcover-bx910002-GhIjKl.png" {
		t.Fatalf("iron lotus: %+v", m)
	}
	// Only a year, no English or original title, no description, cover or tags.
	r := rawJSON(t, account.do(t, http.MethodGet, "/api/manga/"+mangaPid(anilistfake.RivageID)+"?lang=en", nil))
	if r["title"] != "Le Rivage" || r["originalTitle"] != "Le Rivage" || r["titleEnglish"] != nil || r["titleNative"] != nil ||
		r["year"] != float64(2016) || r["startDate"] != nil || r["posterPath"] != "" || r["overview"] != nil ||
		len(r["tags"].([]any)) != 0 || len(r["genres"].([]any)) != 0 {
		t.Fatalf("rivage: %v", r)
	}
	for id, want := range map[int]string{anilistfake.RivageID: "manfra", anilistfake.JadeID: "manhua", anilistfake.LanternID: "manhua",
		anilistfake.NorthernID: "oel_manga", anilistfake.LastLetterID: "manga"} {
		if m := openManga(t, account, id); !slices.Equal(m.Categories, []string{want}) {
			t.Fatalf("%s: %v, want %s", m.Title, m.Categories, want)
		}
	}
	if m := openManga(t, account, anilistfake.LastLetterID); m.Format != "one_shot" || m.Chapters == nil || *m.Chapters != 1 {
		t.Fatalf("one-shot: %+v", m)
	}
}

func TestMangaErrors(t *testing.T) {
	_, _, account := movieEnv(t)
	for _, c := range []struct {
		id     string
		status int
		code   string
	}{
		{mangaPid(123456789), http.StatusNotFound, "manga_not_found"},
		{mangaPid(anilistfake.StarfallID), http.StatusNotFound, "manga_not_found"}, // a light novel is a book
		{pidOf(157336), http.StatusNotFound, "manga_not_found"},                    // a movie's id
		{bookPid(1), http.StatusNotFound, "manga_not_found"},
		{"not-an-id", http.StatusNotFound, "manga_not_found"},
		{mangaPid(anilistfake.MangaUnavailable), http.StatusBadGateway, "anilist_unavailable"},
		{mangaPid(anilistfake.MangaBusy), http.StatusTooManyRequests, "anilist_rate_limited"},
	} {
		expectError(t, account.do(t, http.MethodGet, "/api/manga/"+c.id, nil), c.status, c.code)
	}
	// Nothing was saved by the failures.
	if r := searchBookTitles(t, account, "manga", "starfall"); len(r) != 0 {
		t.Fatalf("catalog: %+v", r)
	}
}

func TestSearchMangaInTheCatalogAndAniList(t *testing.T) {
	_, _, account := movieEnv(t)
	setLibraryTypes(t, account, "movie", "manga")
	addManga(t, account, anilistfake.VagabondID, "watching", http.StatusCreated)
	// AniList's matches, by any of the titles: one not in the catalog yet has
	// no entry, the one in the library has.
	b := searchManga(t, account, "tide")
	if b.AniList != "ok" || len(b.Manga) != 1 || b.Manga[0].ID != mangaPid(anilistfake.VagabondID) || b.Manga[0].Type != "manga" ||
		b.Manga[0].Entry == nil || b.Manga[0].Entry.Status != "watching" || !slices.Equal(b.Manga[0].Authors, []string{"Rei Kanzaki"}) {
		t.Fatalf("tide: %+v", b)
	}
	if b := searchManga(t, account, "철 연꽃"); len(b.Manga) != 1 || b.Manga[0].Title != "Iron Lotus" || b.Manga[0].Entry != nil ||
		!slices.Equal(b.Manga[0].Authors, []string{"Min Seo-jun", "Park Ha-eun"}) {
		t.Fatalf("by the original title: %+v", b)
	}
	// A light novel is no manga.
	if b := searchManga(t, account, "starfall"); len(b.Manga) != 0 {
		t.Fatalf("starfall: %+v", b)
	}
	// A maker is found by their name, a person known from manga only.
	b = searchManga(t, account, "kanzaki")
	if len(b.Manga) != 0 || len(b.People) != 1 || b.People[0].ID != staffPid(anilistfake.KanzakiID) || !b.People[0].OnlyManga ||
		b.People[0].OnlyBooks || b.People[0].KnownFor != "Writing" || b.People[0].PhotoPath != "/alstaff-n920001-StUvWx.png" ||
		len(b.People[0].KnownWorks) == 0 {
		t.Fatalf("kanzaki: %+v", b)
	}
	// The catalog's search: by the title, never by the maker's name.
	if r := searchBookTitles(t, account, "manga", "nagare"); len(r) != 1 || r[0].Type != "manga" || r[0].ID != mangaPid(anilistfake.VagabondID) ||
		r[0].Title != "Vagabond Tide" || r[0].Entry == nil || !slices.Equal(r[0].Authors, []string{"Rei Kanzaki"}) {
		t.Fatalf("catalog search: %+v", r)
	}
	if r := searchBookTitles(t, account, "manga", "kanzaki"); len(r) != 0 {
		t.Fatalf("catalog search by the maker: %+v", r)
	}
	if r := searchBookTitles(t, account, "all", "vagabond"); len(r) != 1 || r[0].Type != "manga" {
		t.Fatalf("catalog search of all types: %+v", r)
	}
	// The maker, in the catalog now, is in the people section.
	if p := searchSections(t, account, "kanzaki", "person").items("person"); len(p) != 1 || p[0].ID != staffPid(anilistfake.KanzakiID) || !p[0].OnlyManga {
		t.Fatalf("people: %+v", p)
	}
	// AniList's trouble leaves the catalog's manga.
	if b := searchManga(t, account, anilistfake.QueryUnavailable); b.AniList != "failed" {
		t.Fatalf("down: %+v", b)
	}
	if b := searchManga(t, account, anilistfake.QueryBusy); b.AniList != "busy" {
		t.Fatalf("busy: %+v", b)
	}
	if b := searchManga(t, account, ""); len(b.Manga) != 0 || len(b.People) != 0 {
		t.Fatalf("empty: %+v", b)
	}
}

func TestMangaInTheLibrary(t *testing.T) {
	_, _, account := movieEnv(t)
	// Manga are off for a new account.
	if e := expectValidation(t, account.do(t, http.MethodPost, "/api/library", map[string]any{"id": mangaPid(anilistfake.VagabondID), "status": "planning"})); e["type"] != "not_allowed" {
		t.Fatalf("manga off: %v", e)
	}
	setLibraryTypes(t, account, "movie", "manga")
	addManga(t, account, anilistfake.VagabondID, "watching", http.StatusCreated)
	addManga(t, account, anilistfake.VagabondID, "planning", http.StatusOK)
	addManga(t, account, anilistfake.IronLotusID, "paused", http.StatusCreated)
	addManga(t, account, anilistfake.LastLetterID, "completed", http.StatusCreated)
	expectError(t, account.do(t, http.MethodPost, "/api/library", map[string]any{"id": mangaPid(123456789), "status": "planning"}), http.StatusNotFound, "manga_not_found")
	expectStatus(t, account.do(t, http.MethodPatch, "/api/library/"+mangaPid(anilistfake.LastLetterID), map[string]any{"rating": 9}), http.StatusOK)
	resp := account.do(t, http.MethodGet, "/api/library?type=manga&sort=title&lang=en", nil)
	expectStatus(t, resp, http.StatusOK)
	var lib struct {
		Items          []bookItemBody `json:"items"`
		Counts         map[string]int `json:"counts"`
		CategoryCounts map[string]int `json:"categoryCounts"`
		Total          int            `json:"total"`
	}
	decode(t, resp, &lib)
	if lib.Total != 3 || len(lib.Items) != 3 || lib.Items[0].Title != "Iron Lotus" || !slices.Equal(lib.Items[0].Authors, []string{"Min Seo-jun", "Park Ha-eun"}) ||
		lib.Items[1].Title != "Last Letter" || lib.Items[1].Entry.Rating == nil || *lib.Items[1].Entry.Rating != 9 ||
		lib.Items[2].Title != "Vagabond Tide" || lib.Items[2].Entry.Status != "watching" {
		t.Fatalf("library: %+v", lib.Items)
	}
	if lib.Counts["watching"] != 1 || lib.Counts["paused"] != 1 || lib.Counts["completed"] != 1 || lib.Counts["all"] != 3 {
		t.Fatalf("counts: %v", lib.Counts)
	}
	if lib.CategoryCounts["manga"] != 2 || lib.CategoryCounts["manhwa"] != 1 || lib.CategoryCounts["oel_manga"] != 0 {
		t.Fatalf("category counts: %v", lib.CategoryCounts)
	}
	resp = account.do(t, http.MethodGet, "/api/library?type=manga&category=manhwa", nil)
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &lib)
	if len(lib.Items) != 1 || lib.Items[0].Title != "Iron Lotus" {
		t.Fatalf("manhwa: %+v", lib.Items)
	}
	if e := expectValidation(t, account.do(t, http.MethodGet, "/api/library?type=manga&category=fiction", nil)); e["category"] != "invalid" {
		t.Fatalf("a book category for manga: %v", e)
	}
	// Movies and books are not mixed in.
	resp = account.do(t, http.MethodGet, "/api/library?type=movie", nil)
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &lib)
	if lib.Total != 0 {
		t.Fatalf("movies: %+v", lib)
	}
	if m := openManga(t, account, anilistfake.VagabondID); m.Entry == nil || m.Entry.Status != "watching" {
		t.Fatalf("manga page entry: %+v", m.Entry)
	}
	expectStatus(t, account.do(t, http.MethodDelete, "/api/library/"+mangaPid(anilistfake.VagabondID), nil), http.StatusOK)
	if m := openManga(t, account, anilistfake.VagabondID); m.Entry != nil {
		t.Fatalf("after removal: %+v", m.Entry)
	}
}

func TestMangakaPage(t *testing.T) {
	_, admin, account := movieEnv(t)
	setLibraryTypes(t, account, "manga")
	addManga(t, account, anilistfake.VagabondID, "completed", http.StatusCreated)
	before := anilistfake.Requests.Load()
	p := mangakaPage(t, account, staffPid(anilistfake.KanzakiID))
	if anilistfake.Requests.Load() == before {
		t.Fatal("the first open must import the person")
	}
	after := anilistfake.Requests.Load()
	mangakaPage(t, account, staffPid(anilistfake.KanzakiID))
	if anilistfake.Requests.Load() != after {
		t.Fatal("the second open must not call AniList")
	}
	if p.ID != staffPid(anilistfake.KanzakiID) || p.Name != "Rei Kanzaki" || p.TMDBID != nil || strOf(p.Birthday) != "1960-11-03" ||
		strOf(p.Biography) != "A mangaka of the sea.\nBorn in a port town." || strOf(p.KnownFor) != "Writing" ||
		strOf(p.AniListURL) != anilist.StaffURL(anilistfake.KanzakiID) || strOf(p.ProfilePath) != "/alstaff-n920001-StUvWx.png" ||
		len(p.Filmography) != 0 {
		t.Fatalf("kanzaki: %+v", p)
	}
	if len(p.Manga) != 2 || p.Manga[0].Title != "Last Letter" || p.Manga[0].Entry != nil || p.Manga[0].Role != "Story & Art" ||
		p.Manga[1].Title != "Vagabond Tide" || p.Manga[1].Entry == nil || p.Manga[1].Type != "manga" ||
		p.Manga[1].PosterPath != "/alcover-bx910001-AbCdEf.jpg" || p.Manga[0].ID != mangaPid(anilistfake.LastLetterID) {
		t.Fatalf("manga: %+v", p.Manga)
	}
	// The original title, as on the manga's page: one in the catalog and one only in AniList's list.
	if p.Manga[0].OriginalTitle != "最後の手紙" || p.Manga[1].OriginalTitle != "流れの潮" {
		t.Fatalf("original titles: %q, %q", p.Manga[0].OriginalTitle, p.Manga[1].OriginalTitle)
	}
	if p.InLibrary.Total != 1 || p.InLibrary.Completed != 1 || p.InLibrary.Manga.Total != 1 || p.InLibrary.Manga.Completed != 1 ||
		p.InLibrary.MoviesAndSeries.Total != 0 || p.InLibrary.Books.Total != 0 {
		t.Fatalf("in library: %+v", p.InLibrary)
	}
	// A manga on the person's page opens (and is imported) by its id.
	openManga(t, account, anilistfake.LastLetterID)
	// An impossible date on AniList is no date.
	if h := mangakaPage(t, account, staffPid(anilistfake.HaleID)); h.Deathday != nil || h.Birthday != nil || len(h.Manga) != 1 {
		t.Fatalf("hale: %+v", h)
	}
	// The roles of a story writer and an artist.
	if m := mangakaPage(t, account, staffPid(anilistfake.ParkID)); len(m.Manga) != 1 || m.Manga[0].Role != "Art" {
		t.Fatalf("park: %+v", m.Manga)
	}
	// A person of TMDB has no manga.
	if n := mangakaPage(t, account, personPid(525)); len(n.Manga) != 0 || n.AniListURL != nil {
		t.Fatalf("nolan: %+v", n)
	}
	expectError(t, account.do(t, http.MethodGet, "/api/people/"+staffPid(123456789), nil), http.StatusNotFound, "person_not_found")
	// The administrator's people list counts manga apart.
	if b := adminPeople(t, admin, "?q=Kanzaki"); b.Total != 1 || b.People[0].Movies != 0 || b.People[0].Books != 0 || b.People[0].Manga != 2 {
		t.Fatalf("admin people: %+v", b)
	}
}

func TestMangakaPageWhileAniListIsDown(t *testing.T) {
	env, _, account := movieEnv(t)
	openManga(t, account, anilistfake.VagabondID)
	alDown(env, http.StatusServiceUnavailable)
	expectError(t, account.do(t, http.MethodGet, "/api/people/"+staffPid(anilistfake.KanzakiID), nil), http.StatusBadGateway, "anilist_unavailable")
	// The manga in the catalog still opens.
	if m := openManga(t, account, anilistfake.VagabondID); m.Title != "Vagabond Tide" {
		t.Fatalf("manga: %+v", m)
	}
	alUp(env)
	if p := mangakaPage(t, account, staffPid(anilistfake.KanzakiID)); len(p.Manga) != 2 {
		t.Fatalf("back: %+v", p)
	}
}

func TestAdminCatalogOfManga(t *testing.T) {
	_, admin, _ := movieEnv(t)
	openManga(t, admin, anilistfake.VagabondID)
	openManga(t, admin, anilistfake.IronLotusID)
	resp := admin.do(t, http.MethodGet, "/api/admin/catalog?type=manga&category=manhwa", nil)
	expectStatus(t, resp, http.StatusOK)
	var page struct {
		Total int `json:"total"`
		Items []struct {
			ID     string `json:"id"`
			TMDBID int    `json:"tmdbId"`
			Title  string `json:"title"`
		} `json:"items"`
	}
	decode(t, resp, &page)
	if page.Total != 1 || page.Items[0].Title != "Iron Lotus" || page.Items[0].TMDBID != 0 {
		t.Fatalf("catalog: %+v", page)
	}
	id := mangaPid(anilistfake.VagabondID)
	if e := expectValidation(t, admin.do(t, http.MethodPut, "/api/admin/catalog/"+id+"/categories", map[string]any{"categories": []string{"fiction"}})); e["categories"] != "invalid" {
		t.Fatalf("a book category: %v", e)
	}
	expectStatus(t, admin.do(t, http.MethodPut, "/api/admin/catalog/"+id+"/categories", map[string]any{"categories": []string{"manhwa", "manga"}}), http.StatusOK)
	if m := openManga(t, admin, anilistfake.VagabondID); !m.CategoriesManual || !slices.Equal(m.Categories, []string{"manga", "manhwa"}) {
		t.Fatalf("manual: %+v", m)
	}
	expectStatus(t, admin.do(t, http.MethodDelete, "/api/admin/catalog/"+id+"/categories", nil), http.StatusOK)
	if m := openManga(t, admin, anilistfake.VagabondID); m.CategoriesManual || !slices.Equal(m.Categories, []string{"manga"}) {
		t.Fatalf("reset: %+v", m)
	}
}

// dueManga saves a manga in the catalog as if it was imported long ago: old
// data, due for a refresh at once.
func dueManga(t *testing.T, env *testEnv, alID int) store.Title {
	t.Helper()
	saved, err := env.store.SaveManga(context.Background(), store.Title{Type: store.TitleTypeManga, AniListID: alID, OriginalTitle: "Old",
		Countries: []string{"JP"}, Texts: map[string]store.TitleText{"en": {Title: "Old"}},
		Manga: &store.MangaInput{MangaInfo: store.MangaInfo{Format: "manga"}}, RefreshDueAt: env.now().Add(-time.Hour)}, env.now())
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func TestAdminRefreshesAMangaNow(t *testing.T) {
	env := newTestEnv(t) // no TMDB key: a manga needs none
	admin := env.setupAdmin(t)
	releasing := dueManga(t, env, anilistfake.VagabondID)
	got := refreshTitle(t, admin, releasing.PublicID)
	if got.ID != releasing.PublicID || got.Title != "Vagabond Tide" || got.RefreshError != nil || got.TMDBID != 0 {
		t.Fatalf("manga: %+v", got)
	}
	interval := func(r refreshRowBody) time.Duration {
		refreshed, _ := time.Parse(time.RFC3339, r.RefreshedAt)
		next, _ := time.Parse(time.RFC3339, r.NextRefreshAt)
		return next.Sub(refreshed)
	}
	if d := interval(got); d < 6*24*time.Hour || d > 8*24*time.Hour {
		t.Fatalf("a manga still coming out is refreshed weekly: %s", d)
	}
	finished := dueManga(t, env, anilistfake.IronLotusID)
	if d := interval(refreshTitle(t, admin, finished.PublicID)); d < 29*24*time.Hour || d > 31*24*time.Hour {
		t.Fatalf("a finished manga is refreshed monthly: %s", d)
	}
	if m := openManga(t, admin, anilistfake.IronLotusID); len(m.Creators) != 2 || m.Chapters == nil {
		t.Fatalf("after the refresh: %+v", m)
	}
	// A manga AniList no longer has keeps its data.
	lost := dueManga(t, env, 123456789)
	if got := refreshTitle(t, admin, lost.PublicID); got.Title != "Old" || got.RefreshError == nil || got.RefreshError.Code != "not_found" {
		t.Fatalf("lost: %+v", got)
	}
	alDown(env, http.StatusServiceUnavailable)
	expectError(t, admin.do(t, http.MethodPost, "/api/admin/catalog/"+releasing.PublicID+"/refresh", nil), http.StatusBadGateway, "anilist_unavailable")
}

// AniList's trouble stops its manga only: the books go on.
func TestRefreshRoundKeepsAniListApart(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	manga := dueManga(t, env, anilistfake.VagabondID)
	dueBook(t, env, openlibraryfake.ShiningID)
	alDown(env, http.StatusServiceUnavailable)
	refreshRound(env)
	st := refreshStatus(t, admin)
	if st.DueNow != 1 || st.LastRound == nil || st.LastRound.Refreshed != 1 || st.LastRound.Failed != 0 ||
		st.LastRound.StoppedBy == nil || *st.LastRound.StoppedBy != "anilist_unavailable" {
		t.Fatalf("AniList down: %+v %+v", st, st.LastRound)
	}
	alUp(env)
	refreshRound(env)
	if st := refreshStatus(t, admin); st.DueNow != 0 || st.LastRound.Refreshed != 1 || st.LastRound.StoppedBy != nil {
		t.Fatalf("AniList back: %+v %+v", st, st.LastRound)
	}
	got, err := env.store.TitleByID(context.Background(), manga.ID)
	if err != nil || got.OriginalTitle != "流れの潮" {
		t.Fatalf("manga: %+v %v", got, err)
	}
}

// ---- MCP ----

type mcpMangaSearch struct {
	Results []struct {
		ID, Title string
		Creators  []string
		Year      *int
		MyStatus  *string `json:"my_status"`
	}
}

func TestMCPMangaTools(t *testing.T) {
	env, _, anna := movieEnv(t)
	rw := connectMCP(t, env, newMCPToken(t, anna, "read", "write"))
	if got := toolNames(t, rw); slices.Contains(got, "search_manga") {
		t.Fatalf("manga off: %v", got)
	}
	setLibraryTypes(t, anna, "manga")
	if got := strings.Join(toolNames(t, rw), ","); got != "add_to_library,get_manga,list_my_manga,remove_from_library,search_manga,update_my_manga" {
		t.Fatalf("manga only: %s", got)
	}
	ro := connectMCP(t, env, newMCPToken(t, anna, "read"))
	if got := strings.Join(toolNames(t, ro), ","); got != "get_manga,list_my_manga,search_manga" {
		t.Fatalf("read-only: %s", got)
	}
	mustFail(t, call(t, rw, "add_to_library", map[string]any{"id": pidOf(interstellar)}, nil), "doesn't hold movies")
	setLibraryTypes(t, anna, "movie", "book", "manga")
	if got := toolNames(t, rw); len(got) != 14 {
		t.Fatalf("all three: %v", got)
	}

	var found mcpMangaSearch
	res := call(t, rw, "search_manga", map[string]any{"query": "lotus"}, &found)
	if res.IsError || len(found.Results) != 1 || found.Results[0].ID != mangaPid(anilistfake.IronLotusID) ||
		!slices.Equal(found.Results[0].Creators, []string{"Min Seo-jun", "Park Ha-eun"}) || found.Results[0].MyStatus != nil {
		t.Fatalf("search: %+v %s", found, resultText(res))
	}
	var got struct {
		Title, Format, Publication string
		Creators                   []struct{ Name, Job string }
		Chapters                   *int
		Categories                 []string
		PageURL                    string    `json:"page_url"`
		MyEntry                    *struct{} `json:"my_entry"`
	}
	res = call(t, rw, "get_manga", map[string]any{"id": mangaPid(anilistfake.IronLotusID)}, &got)
	if res.IsError || got.Title != "Iron Lotus" || got.Publication != "finished" || got.Chapters == nil || *got.Chapters != 201 ||
		len(got.Creators) != 2 || got.Creators[1].Job != "Art" || !slices.Equal(got.Categories, []string{"manhwa"}) ||
		!strings.HasSuffix(got.PageURL, "/manga/"+mangaPid(anilistfake.IronLotusID)) || got.MyEntry != nil {
		t.Fatalf("get: %+v %s", got, resultText(res))
	}
	mustFail(t, call(t, rw, "get_manga", map[string]any{"id": mangaPid(anilistfake.StarfallID)}, nil), "Unknown manga id")

	if e, added := mcpAdd(t, rw, mangaPid(anilistfake.IronLotusID), "paused"); !added || e.Status != "paused" {
		t.Fatalf("add: %+v", e)
	}
	if e, added := mcpAdd(t, rw, mangaPid(anilistfake.VagabondID), ""); !added || e.Status != "planning" {
		t.Fatalf("add: %+v", e)
	}
	mustFail(t, call(t, rw, "update_my_manga", map[string]any{"id": mangaPid(anilistfake.VagabondID), "rating": 8}, nil), "plan to read")
	if res := call(t, rw, "update_my_manga", map[string]any{"id": mangaPid(anilistfake.IronLotusID), "status": "completed", "rating": 8.5}, nil); res.IsError {
		t.Fatalf("update: %s", resultText(res))
	}
	mustFail(t, call(t, rw, "update_my_manga", map[string]any{"id": mangaPid(anilistfake.LastLetterID), "status": "completed"}, nil), "not in the user's library")
	var list struct {
		Items []struct {
			ID, Status string
			Creators   []string
			Rating     *float64
		}
		Total  int
		Counts map[string]int
	}
	res = call(t, rw, "list_my_manga", map[string]any{"sort": "title"}, &list)
	if res.IsError || list.Total != 2 || list.Items[0].ID != mangaPid(anilistfake.IronLotusID) || list.Items[0].Rating == nil ||
		*list.Items[0].Rating != 8.5 || list.Counts["completed"] != 1 || list.Counts["planning"] != 1 || len(list.Items[1].Creators) != 1 {
		t.Fatalf("list: %+v %s", list, resultText(res))
	}
	if res := call(t, rw, "remove_from_library", map[string]any{"id": mangaPid(anilistfake.VagabondID)}, nil); res.IsError {
		t.Fatalf("remove: %s", resultText(res))
	}
	// Turning manga off hides the tools and refuses manga ids.
	setLibraryTypes(t, anna, "movie")
	mustFail(t, call(t, rw, "add_to_library", map[string]any{"id": mangaPid(anilistfake.VagabondID)}, nil), "doesn't hold manga")
}

// AniList down: the catalog still answers, the rest says why.
func TestMCPMangaWhenAniListFails(t *testing.T) {
	env, _, anna := movieEnv(t)
	setLibraryTypes(t, anna, "manga")
	s := connectMCP(t, env, newMCPToken(t, anna, "read", "write"))
	mcpAdd(t, s, mangaPid(anilistfake.VagabondID), "")
	alDown(env, http.StatusServiceUnavailable)
	var found mcpMangaSearch
	res := call(t, s, "search_manga", map[string]any{"query": "vagabond"}, &found)
	if res.IsError || len(found.Results) != 1 || !strings.Contains(resultText(res), "AniList could not be searched") {
		t.Fatalf("search: %+v %s", found, resultText(res))
	}
	mustFail(t, call(t, s, "get_manga", map[string]any{"id": mangaPid(anilistfake.IronLotusID)}, nil), "AniList is not reachable")
	if res := call(t, s, "get_manga", map[string]any{"id": mangaPid(anilistfake.VagabondID)}, nil); res.IsError {
		t.Fatalf("a manga in the catalog: %s", resultText(res))
	}
}
