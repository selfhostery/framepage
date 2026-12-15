package server

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"framepage/internal/openlibrary"
	"framepage/internal/openlibrary/openlibraryfake"
	"framepage/internal/publicid"
	"framepage/internal/tmdb/tmdbfake"
)

type bookBody struct {
	ID               string      `json:"id"`
	Title            string      `json:"title"`
	OriginalTitle    string      `json:"originalTitle"`
	Year             *int        `json:"year"`
	PosterPath       string      `json:"posterPath"`
	Entry            *entryBody  `json:"entry"`
	OpenLibraryID    int         `json:"openLibraryId"`
	OpenLibraryURL   string      `json:"openLibraryUrl"`
	Authors          []personRef `json:"authors"`
	Overview         *string     `json:"overview"`
	Subjects         []string    `json:"subjects"`
	Categories       []string    `json:"categories"`
	CategoriesManual bool        `json:"categoriesManual"`
}

type personRef struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	ProfilePath *string `json:"profilePath"`
}

type bookItemBody struct {
	ID         string     `json:"id"`
	Type       string     `json:"type"`
	Title      string     `json:"title"`
	Year       *int       `json:"year"`
	PosterPath string     `json:"posterPath"`
	Entry      *entryBody `json:"entry"`
	Authors    []string   `json:"authors"`
	Categories []string   `json:"categories"`
}

type authorPageBody struct {
	personPageBody
	OpenLibraryURL *string        `json:"openLibraryUrl"`
	Books          []bookItemBody `json:"books"`
}

func bookPid(olID int) string   { return publicid.MustFor(publicid.OpenLibraryWork, olID) }
func authorPid(olID int) string { return publicid.MustFor(publicid.OpenLibraryAuthor, olID) }

func openBook(t *testing.T, c *client, olID int) bookBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/books/"+bookPid(olID)+"?lang=en", nil)
	expectStatus(t, resp, http.StatusOK)
	var b bookBody
	decode(t, resp, &b)
	return b
}

func authorPage(t *testing.T, c *client, publicID string) authorPageBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/people/"+publicID+"?lang=en", nil)
	expectStatus(t, resp, http.StatusOK)
	var p authorPageBody
	decode(t, resp, &p)
	return p
}

// withBooks turns books on in the user's library.
func withBooks(t *testing.T, c *client) {
	t.Helper()
	expectStatus(t, patchMe(t, c, map[string]any{"libraryTypes": []string{"movie", "series", "book"}}), http.StatusOK)
}

func addBook(t *testing.T, c *client, olID int, status string, want int) {
	t.Helper()
	expectStatus(t, c.do(t, http.MethodPost, "/api/library?lang=en", map[string]any{"id": bookPid(olID), "status": status}), want)
}

func TestBookPageIsImportedOnceThenLocal(t *testing.T) {
	env, _, account := movieEnv(t)
	// The authors' records are held back until the book is open: the first
	// open doesn't wait for them.
	release := make(chan struct{})
	var once sync.Once
	free := func() { once.Do(func() { close(release) }) }
	t.Cleanup(free) // a failing check must not leave the handler blocked
	env.olHook = func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasPrefix(r.URL.Path, "/authors/") {
			select {
			case <-release:
			case <-r.Context().Done():
			case <-time.After(10 * time.Second):
			}
		}
		return false
	}
	before, authorsBefore := openlibraryfake.Requests.Load(), openlibraryfake.AuthorRequests.Load()
	b := openBook(t, account, openlibraryfake.ShiningID)
	if n := openlibraryfake.Requests.Load() - before; n != 2 || openlibraryfake.AuthorRequests.Load() != authorsBefore {
		t.Fatalf("the first open asks for the work and its search entry only: %d requests", n)
	}
	// The author by the name the search index gives; the photo comes after.
	if len(b.Authors) != 1 || b.Authors[0].ID != authorPid(openlibraryfake.KingID) || b.Authors[0].Name != "Stephen King" || b.Authors[0].ProfilePath != nil {
		t.Fatalf("authors at first: %+v", b.Authors)
	}
	free()
	env.movies.WaitBackground()
	if openlibraryfake.AuthorRequests.Load() != authorsBefore+1 {
		t.Fatal("the author's record must come in the background")
	}
	b = openBook(t, account, openlibraryfake.ShiningID)
	after := openlibraryfake.Requests.Load()
	again := openBook(t, account, openlibraryfake.ShiningID)
	if openlibraryfake.Requests.Load() != after {
		t.Fatal("the second open must not call Open Library")
	}
	if b.ID != bookPid(openlibraryfake.ShiningID) || b.Title != "The Shining" || b.Year == nil || *b.Year != 1977 ||
		b.PosterPath != "/olcover-12376585.jpg" || b.Entry != nil || b.OpenLibraryID != openlibraryfake.ShiningID ||
		b.OpenLibraryURL != openlibrary.WorkURL(openlibraryfake.ShiningID) || b.CategoriesManual ||
		!slices.Equal(b.Categories, []string{"fiction"}) {
		t.Fatalf("book: %+v", b)
	}
	// The description without the editors' tail of links.
	if b.Overview == nil || *b.Overview != "Jack Torrance becomes the winter caretaker of the Overlook Hotel." {
		t.Fatalf("overview: %v", b.Overview)
	}
	// Subjects without the marks of records and lists, at most ten.
	want := []string{"Fiction", "Horror tales", "Haunted hotels", "Ghost stories", "Alcoholism", "Families", "Hotels", "Psychics", "Telepathy", "Winter"}
	if !slices.Equal(b.Subjects, want) {
		t.Fatalf("subjects: %v", b.Subjects)
	}
	if len(b.Authors) != 1 || b.Authors[0].ID != authorPid(openlibraryfake.KingID) || b.Authors[0].Name != "Stephen King" ||
		b.Authors[0].ProfilePath == nil || *b.Authors[0].ProfilePath != "/olphoto-14853840.jpg" {
		t.Fatalf("authors: %+v", b.Authors)
	}
	if again.Title != b.Title {
		t.Fatalf("again: %+v", again)
	}
	// The cover comes through our image cache.
	expectStatus(t, account.do(t, http.MethodGet, "/api/images/w185/olcover-12376585.jpg", nil), http.StatusOK)
	expectStatus(t, account.do(t, http.MethodGet, "/api/images/h632/olphoto-14853840.jpg", nil), http.StatusOK)
}

func TestBookOfSeveralAuthorsAndWithoutAnything(t *testing.T) {
	_, _, account := movieEnv(t)
	b := openBook(t, account, openlibraryfake.GoodOmensID)
	if len(b.Authors) != 2 || b.Authors[0].Name != "Terry Pratchett" || b.Authors[1].Name != "Neil Gaiman" || b.Authors[1].ProfilePath != nil {
		t.Fatalf("authors: %+v", b.Authors)
	}
	c := rawJSON(t, account.do(t, http.MethodGet, "/api/books/"+bookPid(openlibraryfake.ChronicleID), nil))
	if c["year"] != nil || c["posterPath"] != "" || c["overview"] != nil || len(c["authors"].([]any)) != 0 || len(c["subjects"].([]any)) != 0 {
		t.Fatalf("chronicle: %v", c)
	}
}

func TestBookMergedOnOpenLibraryOpensAsTheOtherOne(t *testing.T) {
	_, _, account := movieEnv(t)
	b := openBook(t, account, openlibraryfake.MergedID)
	if b.ID != bookPid(openlibraryfake.ShiningID) || b.Title != "The Shining" {
		t.Fatalf("merged: %+v", b)
	}
}

func TestBookCategoriesFollowSubjects(t *testing.T) {
	_, _, account := movieEnv(t)
	for id, want := range map[int]string{openlibraryfake.SapiensID: "non_fiction", openlibraryfake.SAOID: "light_novel",
		openlibraryfake.StoriesID: "fiction"} {
		if b := openBook(t, account, id); !slices.Equal(b.Categories, []string{want}) {
			t.Fatalf("%s: %v, want %s", b.Title, b.Categories, want)
		}
	}
}

func TestBookErrors(t *testing.T) {
	_, _, account := movieEnv(t)
	for _, c := range []struct {
		id     string
		status int
		code   string
	}{
		{bookPid(123456789), http.StatusNotFound, "book_not_found"},
		{pidOf(157336), http.StatusNotFound, "book_not_found"}, // a movie's id
		{"not-an-id", http.StatusNotFound, "book_not_found"},
		{bookPid(openlibraryfake.WorkUnavailable), http.StatusBadGateway, "openlibrary_unavailable"},
		{bookPid(openlibraryfake.WorkBusy), http.StatusTooManyRequests, "openlibrary_rate_limited"},
	} {
		expectError(t, account.do(t, http.MethodGet, "/api/books/"+c.id, nil), c.status, c.code)
	}
	// Nothing was saved by the failures.
	if r := searchBooks(t, account, "/api/search?type=book&q=shining"); len(r) != 0 {
		t.Fatalf("catalog: %+v", r)
	}
}

func searchBooks(t *testing.T, c *client, path string) []bookItemBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, path, nil)
	expectStatus(t, resp, http.StatusOK)
	var body struct {
		Available *bool          `json:"available"`
		Results   []bookItemBody `json:"results"`
	}
	decode(t, resp, &body)
	return body.Results
}

func TestSearchOpenLibrary(t *testing.T) {
	_, _, account := movieEnv(t)
	withBooks(t, account)
	addBook(t, account, openlibraryfake.ShiningID, "watching", http.StatusCreated)
	r := searchBooks(t, account, "/api/search/openlibrary?q="+url.QueryEscape("stephen king"))
	if len(r) != 1 || r[0].ID != bookPid(openlibraryfake.ShiningID) || r[0].Type != "book" || r[0].Title != "The Shining" ||
		r[0].Year == nil || *r[0].Year != 1977 || r[0].PosterPath != "/olcover-12376585.jpg" ||
		!slices.Equal(r[0].Authors, []string{"Stephen King"}) || r[0].Entry == nil || r[0].Entry.Status != "watching" {
		t.Fatalf("results: %+v", r)
	}
	if r := searchBooks(t, account, "/api/search/openlibrary?q=omens"); len(r) != 1 || r[0].Entry != nil || len(r[0].Authors) != 2 {
		t.Fatalf("omens: %+v", r)
	}
	if r := searchBooks(t, account, "/api/search/openlibrary?q="); len(r) != 0 {
		t.Fatalf("empty query: %+v", r)
	}
	expectError(t, account.do(t, http.MethodGet, "/api/search/openlibrary?q="+openlibraryfake.QueryBusy, nil), http.StatusTooManyRequests, "openlibrary_rate_limited")
	expectError(t, account.do(t, http.MethodGet, "/api/search/openlibrary?q="+openlibraryfake.QueryUnavailable, nil), http.StatusBadGateway, "openlibrary_unavailable")
	// The catalog's search finds the book by its title, never by its
	// author's name (that finds the person); TMDB's has no books.
	if r := searchBooks(t, account, "/api/search?type=book&q=shin"); len(r) != 1 || r[0].Type != "book" || r[0].Entry == nil ||
		!slices.Equal(r[0].Authors, []string{"Stephen King"}) {
		t.Fatalf("catalog search: %+v", r)
	}
	if r := searchBooks(t, account, "/api/search?type=book&q=king"); len(r) != 0 {
		t.Fatalf("catalog search by the author: %+v", r)
	}
	if r := searchBooks(t, account, "/api/search?q=shining"); len(r) != 1 || r[0].Type != "book" {
		t.Fatalf("catalog search of all types: %+v", r)
	}
	if e := expectValidation(t, account.do(t, http.MethodGet, "/api/search/tmdb?type=book&q=shining", nil)); e["type"] != "invalid" {
		t.Fatalf("tmdb search of books: %v", e)
	}
}

func TestBooksInTheLibrary(t *testing.T) {
	_, _, account := movieEnv(t)
	// Books are off for a new account.
	if e := expectValidation(t, account.do(t, http.MethodPost, "/api/library", map[string]any{"id": bookPid(openlibraryfake.ShiningID), "status": "planning"})); e["type"] != "not_allowed" {
		t.Fatalf("books off: %v", e)
	}
	withBooks(t, account)
	addBook(t, account, openlibraryfake.ShiningID, "watching", http.StatusCreated)
	addBook(t, account, openlibraryfake.ShiningID, "planning", http.StatusOK)
	addBook(t, account, openlibraryfake.SapiensID, "paused", http.StatusCreated)
	addBook(t, account, openlibraryfake.GoodOmensID, "completed", http.StatusCreated)
	expectError(t, account.do(t, http.MethodPost, "/api/library", map[string]any{"id": bookPid(123456789), "status": "planning"}), http.StatusNotFound, "book_not_found")
	// Rate it with half stars.
	expectStatus(t, account.do(t, http.MethodPatch, "/api/library/"+bookPid(openlibraryfake.GoodOmensID), map[string]any{"rating": 9}), http.StatusOK)
	resp := account.do(t, http.MethodGet, "/api/library?type=book&sort=title&lang=en", nil)
	expectStatus(t, resp, http.StatusOK)
	var lib struct {
		Items          []bookItemBody `json:"items"`
		Counts         map[string]int `json:"counts"`
		CategoryCounts map[string]int `json:"categoryCounts"`
		Total          int            `json:"total"`
	}
	decode(t, resp, &lib)
	if lib.Total != 3 || len(lib.Items) != 3 || lib.Items[0].Title != "Good Omens" || !slices.Equal(lib.Items[0].Authors, []string{"Terry Pratchett", "Neil Gaiman"}) ||
		lib.Items[0].Entry.Rating == nil || *lib.Items[0].Entry.Rating != 9 || lib.Items[2].Title != "The Shining" || lib.Items[2].Entry.Status != "watching" {
		t.Fatalf("library: %+v", lib.Items)
	}
	if lib.Counts["watching"] != 1 || lib.Counts["paused"] != 1 || lib.Counts["completed"] != 1 || lib.Counts["all"] != 3 {
		t.Fatalf("counts: %v", lib.Counts)
	}
	if lib.CategoryCounts["fiction"] != 2 || lib.CategoryCounts["non_fiction"] != 1 || lib.CategoryCounts["light_novel"] != 0 {
		t.Fatalf("category counts: %v", lib.CategoryCounts)
	}
	resp = account.do(t, http.MethodGet, "/api/library?type=book&category=non_fiction", nil)
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &lib)
	if len(lib.Items) != 1 || lib.Items[0].Title != "Sapiens" {
		t.Fatalf("non-fiction: %+v", lib.Items)
	}
	if e := expectValidation(t, account.do(t, http.MethodGet, "/api/library?type=book&category=anime", nil)); e["category"] != "invalid" {
		t.Fatalf("a movie category for books: %v", e)
	}
	// The book page carries the entry; removing it keeps the book in the catalog.
	if b := openBook(t, account, openlibraryfake.ShiningID); b.Entry == nil || b.Entry.Status != "watching" {
		t.Fatalf("book page entry: %+v", b.Entry)
	}
	expectStatus(t, account.do(t, http.MethodDelete, "/api/library/"+bookPid(openlibraryfake.ShiningID), nil), http.StatusOK)
	if b := openBook(t, account, openlibraryfake.ShiningID); b.Entry != nil {
		t.Fatalf("after removal: %+v", b.Entry)
	}
}

func TestAuthorPage(t *testing.T) {
	env, _, account := movieEnv(t)
	withBooks(t, account)
	addBook(t, account, openlibraryfake.ShiningID, "completed", http.StatusCreated)
	env.movies.WaitBackground() // the author's record, fetched after the book
	before := openlibraryfake.Requests.Load()
	p := authorPage(t, account, authorPid(openlibraryfake.KingID))
	if openlibraryfake.Requests.Load() == before {
		t.Fatal("the first open must import the author")
	}
	after := openlibraryfake.Requests.Load()
	authorPage(t, account, authorPid(openlibraryfake.KingID))
	if openlibraryfake.Requests.Load() != after {
		t.Fatal("the second open must not call Open Library")
	}
	if p.ID != authorPid(openlibraryfake.KingID) || p.Name != "Stephen King" || p.TMDBID != nil || p.Birthday == nil || *p.Birthday != "1947-09-21" ||
		p.Biography == nil || *p.Biography != "Stephen Edwin King is an American author of horror." || p.KnownFor == nil || *p.KnownFor != "Writing" ||
		p.OpenLibraryURL == nil || *p.OpenLibraryURL != openlibrary.AuthorURL(openlibraryfake.KingID) || len(p.Filmography) != 0 {
		t.Fatalf("author: %+v", p)
	}
	var titles []string
	for _, b := range p.Books {
		titles = append(titles, b.Title)
	}
	if !slices.Equal(titles, []string{"Misery", "The Shining", "Carrie"}) || p.Books[1].Entry == nil || p.Books[0].Entry != nil ||
		p.Books[0].PosterPath != "" || p.Books[2].PosterPath != "/olcover-9256043.jpg" {
		t.Fatalf("books: %+v", p.Books)
	}
	if p.InLibrary.Total != 1 || p.InLibrary.Completed != 1 || p.InLibrary.Books.Total != 1 || p.InLibrary.Books.Completed != 1 ||
		p.InLibrary.MoviesAndSeries.Total != 0 {
		t.Fatalf("in library: %+v", p.InLibrary)
	}
	// A person of TMDB has no books.
	if p := authorPage(t, account, personPid(525)); len(p.Books) != 0 || p.OpenLibraryURL != nil {
		t.Fatalf("nolan: %+v", p)
	}
}

func TestAuthorIsTiedToTMDBPersonByWikidata(t *testing.T) {
	_, _, account := movieEnv(t)
	b := openBook(t, account, openlibraryfake.StoriesID)
	// Ted Chiang is not in the catalog from TMDB yet: the author is Open Library's.
	if b.Authors[0].ID != authorPid(openlibraryfake.ChiangID) {
		t.Fatalf("author: %+v", b.Authors)
	}
	// Opening the author finds them on TMDB by Wikidata: one person (keeping
	// the id they had), both ids open them.
	p := authorPage(t, account, authorPid(openlibraryfake.ChiangID))
	if p.TMDBID == nil || *p.TMDBID != 1126 || p.ID != authorPid(openlibraryfake.ChiangID) || len(p.Books) != 2 || len(p.Filmography) == 0 || p.OpenLibraryURL == nil {
		t.Fatalf("chiang: %+v", p)
	}
	viaTMDB := authorPage(t, account, personPid(1126))
	if viaTMDB.ID != p.ID || len(viaTMDB.Books) != 2 {
		t.Fatalf("via TMDB: %+v", viaTMDB)
	}
	// Arrival's credits name the same person.
	preview(t, account, "329865", "en")
	resp := account.do(t, http.MethodGet, "/api/movies/"+pidOf(329865)+"/credits?lang=en", nil)
	expectStatus(t, resp, http.StatusOK)
	var credits struct {
		Departments []struct {
			People []struct {
				Person personRef `json:"person"`
			} `json:"people"`
		} `json:"departments"`
	}
	decode(t, resp, &credits)
	found := false
	for _, d := range credits.Departments {
		for _, m := range d.People {
			found = found || (m.Person.Name == "Ted Chiang" && m.Person.ID == p.ID)
		}
	}
	if !found {
		t.Fatalf("Arrival's credits: %+v", credits)
	}
}

func TestAuthorOfABookIsAPersonFromTMDBByIMDb(t *testing.T) {
	// Hayao Miyazaki is in the catalog from TMDB first, with his IMDb id.
	env, _, account := movieEnv(t)
	personPage(t, account, 608, "en")
	openBook(t, account, openlibraryfake.ShunaID)
	// The author's record, fetched after the book was saved, has the IMDb id.
	env.movies.WaitBackground()
	b := openBook(t, account, openlibraryfake.ShunaID)
	if len(b.Authors) != 1 || b.Authors[0].ID != personPid(608) {
		t.Fatalf("author: %+v", b.Authors)
	}
	// His page now brings his books from Open Library too.
	p := authorPage(t, account, personPid(608))
	if len(p.Books) != 1 || p.Books[0].Title != "Shuna's Journey" || len(p.Filmography) == 0 || p.TMDBID == nil || *p.TMDBID != 608 {
		t.Fatalf("miyazaki: %+v", p)
	}
	if again := authorPage(t, account, authorPid(openlibraryfake.MiyazakiID)); again.ID != personPid(608) {
		t.Fatalf("by the Open Library id: %+v", again)
	}
}

// An author TMDB knows by the IMDb id of their record becomes that person in
// the background after the book's import, before anyone opens a page: the
// search shows one person, known for a movie and a book.
func TestAuthorIsTiedToTMDBInTheBackground(t *testing.T) {
	env, _, account := movieEnv(t)
	// Miyazaki is in the catalog only as Spirited Away's director (no IMDb id yet).
	expectStatus(t, account.do(t, http.MethodGet, "/api/movies/"+pidOf(129)+"?lang=en", nil), http.StatusOK)
	openBook(t, account, openlibraryfake.ShunaID)
	env.movies.WaitBackground()
	b := searchSections(t, account, "miyazaki", "person")
	people := b.items("person")
	if len(people) != 1 || people[0].ID != personPid(608) || !slices.Equal(people[0].KnownWorks, []string{"Spirited Away", "Shuna's Journey"}) {
		t.Fatalf("people: %+v", people)
	}
	if bk := openBook(t, account, openlibraryfake.ShunaID); len(bk.Authors) != 1 || bk.Authors[0].ID != personPid(608) {
		t.Fatalf("the book's author: %+v", bk.Authors)
	}
	// The books search names him by one movie and one book too, without repeats.
	bb := searchBooksAndAuthors(t, account, "miyazaki")
	if len(bb.Authors) != 1 || bb.Authors[0].ID != personPid(608) || !slices.Equal(bb.Authors[0].KnownWorks, []string{"Spirited Away", "Shuna's Journey"}) {
		t.Fatalf("books search authors: %+v", bb.Authors)
	}
}

func TestAuthorPageWithoutTMDBKey(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	tmdbBefore := tmdbfake.Requests.Load()
	openBook(t, admin, openlibraryfake.StoriesID)
	p := authorPage(t, admin, authorPid(openlibraryfake.ChiangID))
	if p.TMDBID != nil || p.ID != authorPid(openlibraryfake.ChiangID) || len(p.Books) != 2 || p.Birthday != nil {
		t.Fatalf("chiang: %+v", p)
	}
	if tmdbfake.Requests.Load() != tmdbBefore {
		t.Fatal("no TMDB key: TMDB must not be asked")
	}
}

func TestAdminCatalogOfBooks(t *testing.T) {
	_, admin, _ := movieEnv(t)
	openBook(t, admin, openlibraryfake.ShiningID)
	openBook(t, admin, openlibraryfake.SapiensID)
	resp := admin.do(t, http.MethodGet, "/api/admin/catalog?type=book&category=fiction", nil)
	expectStatus(t, resp, http.StatusOK)
	var page struct {
		Total int `json:"total"`
		Items []struct {
			ID         string   `json:"id"`
			TMDBID     int      `json:"tmdbId"`
			Title      string   `json:"title"`
			Categories []string `json:"categories"`
		} `json:"items"`
	}
	decode(t, resp, &page)
	if page.Total != 1 || page.Items[0].Title != "The Shining" || page.Items[0].TMDBID != 0 {
		t.Fatalf("catalog: %+v", page)
	}
	id := bookPid(openlibraryfake.ShiningID)
	if e := expectValidation(t, admin.do(t, http.MethodPut, "/api/admin/catalog/"+id+"/categories", map[string]any{"categories": []string{"anime"}})); e["categories"] != "invalid" {
		t.Fatalf("a movie category: %v", e)
	}
	expectStatus(t, admin.do(t, http.MethodPut, "/api/admin/catalog/"+id+"/categories", map[string]any{"categories": []string{"light_novel"}}), http.StatusOK)
	if b := openBook(t, admin, openlibraryfake.ShiningID); !b.CategoriesManual || !slices.Equal(b.Categories, []string{"light_novel"}) {
		t.Fatalf("manual: %+v", b)
	}
	expectStatus(t, admin.do(t, http.MethodDelete, "/api/admin/catalog/"+id+"/categories", nil), http.StatusOK)
	if b := openBook(t, admin, openlibraryfake.ShiningID); b.CategoriesManual || !slices.Equal(b.Categories, []string{"fiction"}) {
		t.Fatalf("reset: %+v", b)
	}
}

func TestAuthorFromABookMergesIntoTheTMDBPersonOpenedLater(t *testing.T) {
	_, _, account := movieEnv(t)
	withBooks(t, account)
	addBook(t, account, openlibraryfake.StoriesID, "completed", http.StatusCreated)
	// Ted Chiang's page from TMDB: TMDB gives his Wikidata id, the book's
	// author has the same, so they become one person: TMDB's.
	p := authorPage(t, account, personPid(1126))
	if p.ID != personPid(1126) || len(p.Books) != 2 || p.InLibrary.Total != 1 || p.OpenLibraryURL == nil {
		t.Fatalf("chiang: %+v", p)
	}
	if b := openBook(t, account, openlibraryfake.StoriesID); b.Authors[0].ID != personPid(1126) {
		t.Fatalf("book's author: %+v", b.Authors)
	}
	if again := authorPage(t, account, authorPid(openlibraryfake.ChiangID)); again.ID != personPid(1126) {
		t.Fatalf("by the Open Library id: %+v", again)
	}
}

func TestPersonPageWithoutOpenLibraryKeepsTheMovies(t *testing.T) {
	env, _, account := movieEnv(t)
	personPage(t, account, 608, "en")
	openBook(t, account, openlibraryfake.ShunaID) // ties the author to Hayao Miyazaki
	openBook(t, account, openlibraryfake.ShiningID)
	env.mu.Lock()
	env.olHook = func(w http.ResponseWriter, r *http.Request) bool {
		w.WriteHeader(http.StatusServiceUnavailable)
		return true
	}
	env.mu.Unlock()
	p := authorPage(t, account, personPid(608))
	if len(p.Filmography) == 0 || len(p.Books) != 1 { // the catalog's book is still listed
		t.Fatalf("miyazaki: %+v", p)
	}
	// An author known only from Open Library has no page while it is down.
	expectError(t, account.do(t, http.MethodGet, "/api/people/"+authorPid(openlibraryfake.KingID), nil), http.StatusBadGateway, "openlibrary_unavailable")
}

func TestAuthorMergedOnOpenLibraryOpensAsTheOtherOne(t *testing.T) {
	_, _, account := movieEnv(t)
	p := authorPage(t, account, authorPid(openlibraryfake.MergedAuthorID))
	if p.ID != authorPid(openlibraryfake.KingID) || p.Name != "Stephen King" || len(p.Books) == 0 {
		t.Fatalf("merged author: %+v", p)
	}
}

// QA on the first books pull request: an author's books are counted apart
// from their movies, and the library's errors don't call a book a movie.
func TestAuthorsBooksCountApartAndNeutralErrors(t *testing.T) {
	_, admin, account := movieEnv(t)
	setLibraryTypes(t, account, "movie", "book")
	openBook(t, account, openlibraryfake.ShiningID)
	if b := adminPeople(t, admin, "?q=Stephen+King"); b.Total != 1 || b.People[0].Movies != 0 || b.People[0].Books != 1 {
		t.Fatalf("King: %+v", b)
	}
	resp := account.do(t, http.MethodDelete, "/api/library/"+bookPid(openlibraryfake.ShiningID), nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("delete: status %d", resp.StatusCode)
	}
	var e struct {
		Error struct{ Code, Message string }
	}
	decode(t, resp, &e)
	if e.Error.Code != "not_in_library" || strings.Contains(e.Error.Message, "movie") {
		t.Fatalf("delete: %+v", e)
	}
}
