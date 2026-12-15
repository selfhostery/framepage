package server

import (
	"net/http"
	"net/url"
	"slices"
	"testing"

	"framepage/internal/openlibrary/openlibraryfake"
	"framepage/internal/tmdb/tmdbfake"
)

// hitBody is a search result: a title or a person (type "person").
type hitBody struct {
	Type          string     `json:"type"`
	ID            string     `json:"id"`
	Title         string     `json:"title"`
	OriginalTitle string     `json:"originalTitle"`
	Year          *int       `json:"year"`
	PosterPath    string     `json:"posterPath"`
	Entry         *entryBody `json:"entry"`
	Authors       []string   `json:"authors"`
	Name          string     `json:"name"`
	OriginalName  *string    `json:"originalName"`
	PhotoPath     string     `json:"photoPath"`
	KnownFor      string     `json:"knownFor"`
	OnlyBooks     bool       `json:"onlyBooks"`
	OnlyManga     bool       `json:"onlyManga"`
	KnownWorks    []string   `json:"knownWorks"`
}

type sectionsBody struct {
	Top      *hitBody `json:"top"`
	Sections []struct {
		Type  string    `json:"type"`
		Items []hitBody `json:"items"`
	} `json:"sections"`
	TMDB *string `json:"tmdb"`
}

type booksBody struct {
	OpenLibrary string    `json:"openLibrary"`
	Books       []hitBody `json:"books"`
	Authors     []hitBody `json:"authors"`
}

func searchSections(t *testing.T, c *client, q, typ string) sectionsBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/search/sections?lang=en&type="+typ+"&q="+url.QueryEscape(q), nil)
	expectStatus(t, resp, http.StatusOK)
	var b sectionsBody
	decode(t, resp, &b)
	return b
}

func searchBooksAndAuthors(t *testing.T, c *client, q string) booksBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/search/books?lang=en&q="+url.QueryEscape(q), nil)
	expectStatus(t, resp, http.StatusOK)
	var b booksBody
	decode(t, resp, &b)
	return b
}

// order is the types of the sections, in their order.
func (b sectionsBody) order() []string {
	var out []string
	for _, s := range b.Sections {
		out = append(out, s.Type)
	}
	return out
}

// items is the section of the type, nil when there is none.
func (b sectionsBody) items(typ string) []hitBody {
	for _, s := range b.Sections {
		if s.Type == typ {
			return s.Items
		}
	}
	return nil
}

func hitIDs(hits []hitBody) []string {
	var out []string
	for _, h := range hits {
		out = append(out, h.ID)
	}
	return out
}

// A person's name finds the person, on top, and no title: Brad Pitt is only
// in TMDB's search, known by two movies.
func TestSearchAPersonByName(t *testing.T) {
	_, _, account := movieEnv(t)
	b := searchSections(t, account, "brad pitt", "all")
	if b.Top == nil || b.Top.Type != "person" || b.Top.ID != personPid(tmdbfake.Pitt.ID) || b.Top.Name != "Brad Pitt" ||
		b.Top.PhotoPath != "/pitt.jpg" || b.Top.KnownFor != "Acting" || b.Top.OnlyBooks ||
		!slices.Equal(b.Top.KnownWorks, []string{"Fight Club", "Se7en"}) {
		t.Fatalf("top: %+v", b.Top)
	}
	if len(b.Sections) != 0 || b.TMDB == nil || *b.TMDB != "ok" {
		t.Fatalf("sections: %+v", b)
	}
	// His page opens from the result (imported on the first open).
	if p := personPage(t, account, tmdbfake.Pitt.ID, "en"); p.Name != "Brad Pitt" {
		t.Fatalf("page: %+v", p)
	}
}

// Rebecca is a movie and a book: All shows the movie on top (equal matches go
// in the order movies, series, books, people) and the book comes from the
// books search.
func TestSearchRebeccaIsAMovieAndABook(t *testing.T) {
	_, _, account := movieEnv(t)
	withBooks(t, account)
	b := searchSections(t, account, "Rebecca", "all")
	if b.Top == nil || b.Top.Type != "movie" || b.Top.ID != pidOf(223) || b.Top.Title != "Rebecca" || b.Top.Year == nil || *b.Top.Year != 1940 {
		t.Fatalf("top: %+v", b.Top)
	}
	books := searchBooksAndAuthors(t, account, "rebecca")
	if books.OpenLibrary != "ok" || len(books.Books) != 1 || books.Books[0].ID != bookPid(openlibraryfake.RebeccaID) ||
		!slices.Equal(books.Books[0].Authors, []string{"Daphne du Maurier"}) || len(books.Authors) != 0 {
		t.Fatalf("books: %+v", books)
	}
	// Once the book is in the catalog, All has it in its section at once.
	addBook(t, account, openlibraryfake.RebeccaID, "planning", http.StatusCreated)
	b = searchSections(t, account, "rebecca", "all")
	// The book is in the library: of two exact matches it goes on top.
	if b.Top == nil || b.Top.Type != "book" || b.Top.Entry == nil || !slices.Equal(b.order(), []string{"movie"}) {
		t.Fatalf("with the book in the library: %+v", b)
	}
}

// A title is found by its names only: the director's and the creator's names
// find the people, not the movie or the series.
func TestSearchTitlesByNameOnly(t *testing.T) {
	_, _, account := movieEnv(t)
	preview(t, account, "157336", "en")
	getSeries(t, account, seriesPid(95396), "en")
	b := searchSections(t, account, "christopher nolan", "all")
	if b.Top == nil || b.Top.Type != "person" || b.Top.ID != personPid(525) || len(b.items("movie")) != 0 {
		t.Fatalf("nolan: %+v", b)
	}
	// One Nolan: the catalog's and TMDB's are one person.
	for _, h := range b.items("person") {
		if h.ID == personPid(525) {
			t.Fatalf("nolan twice: %+v", b)
		}
	}
	b = searchSections(t, account, "dan erickson", "all")
	if b.Top == nil || b.Top.Type != "person" || b.Top.ID != personPid(1910848) || len(b.items("series")) != 0 {
		t.Fatalf("erickson: %+v", b)
	}
	// In Russian too, and the catalog's people with no TMDB result are named by their titles.
	b = searchSections(t, account, "эриксон", "person")
	if len(b.Sections) != 1 || len(b.Sections[0].Items) != 1 || b.Sections[0].Items[0].ID != personPid(1910848) ||
		!slices.Equal(b.Sections[0].Items[0].KnownWorks, []string{"Severance"}) {
		t.Fatalf("эриксон: %+v", b)
	}
	if b := searchSections(t, account, "interstellar", "movie"); b.Top != nil || !slices.Equal(hitIDs(b.items("movie")), []string{pidOf(157336)}) {
		t.Fatalf("interstellar: %+v", b)
	}
}

// Within a section: the exact match first, then names starting with the
// query, then the ones with it inside; among equals the user's titles, then
// the most voted. The catalog's and TMDB's are one list without repeats.
func TestSearchRanking(t *testing.T) {
	_, _, account := movieEnv(t)
	// Both Solaris are exact matches (the 1972 one by its English title): more votes first.
	b := searchSections(t, account, "solaris", "movie")
	if !slices.Equal(hitIDs(b.items("movie")), []string{pidOf(593), pidOf(2103)}) {
		t.Fatalf("solaris: %+v", b)
	}
	// The original title counts: "Солярис" is the 1972 one's exactly, while
	// TMDB finds the 2002 one by a name the search doesn't have.
	b = searchSections(t, account, "Солярис", "movie")
	if !slices.Equal(hitIDs(b.items("movie")), []string{pidOf(593), pidOf(2103)}) {
		t.Fatalf("Солярис: %+v", b)
	}
	// Once in the catalog, the 2002 one has its Russian title too: both
	// match exactly, and the one in the library goes first, once (it is in
	// the catalog and on TMDB).
	addToLibrary(t, account, 2103, "planning", http.StatusCreated)
	b = searchSections(t, account, "Солярис", "movie")
	if got := hitIDs(b.items("movie")); !slices.Equal(got, []string{pidOf(2103), pidOf(593)}) || b.items("movie")[0].Entry == nil {
		t.Fatalf("solaris with one in the library: %+v", b)
	}
	// Two equal matches on All: the more voted on top, the other in the section.
	b = searchSections(t, account, "total recall", "all")
	if b.Top == nil || b.Top.ID != pidOf(861) || !slices.Equal(hitIDs(b.items("movie")), []string{pidOf(64635)}) {
		t.Fatalf("total recall: %+v", b)
	}
	// All has at most four results a section, the best one on top.
	b = searchSections(t, account, "s", "all")
	for _, s := range b.Sections {
		if len(s.Items) > 4 {
			t.Fatalf("%s: %d results", s.Type, len(s.Items))
		}
	}
}

// The sections of All are every type (whatever the library holds) and people; a type's tab
// searches that type only. People are TMDB's people search on their tab.
func TestSearchSectionsAndTabs(t *testing.T) {
	env, _, account := movieEnv(t)
	addBook(t, account, openlibraryfake.ShiningID, "planning", http.StatusUnprocessableEntity) // books are off
	withBooks(t, account)
	addBook(t, account, openlibraryfake.ShiningID, "planning", http.StatusCreated)
	if b := searchSections(t, account, "shining", "all"); b.Top == nil || b.Top.Type != "book" || b.Top.Entry == nil {
		t.Fatalf("with books: %+v", b)
	}
	if b := searchSections(t, account, "shining", "book"); b.Top != nil || len(b.items("book")) != 1 || b.TMDB != nil {
		t.Fatalf("books tab: %+v", b)
	}
	expectStatus(t, patchMe(t, account, map[string]any{"libraryTypes": []string{"movie"}}), http.StatusOK)
	if b := searchSections(t, account, "shining", "all"); b.Top == nil || b.Top.Type != "book" {
		t.Fatalf("books off, still found: %+v", b)
	}
	before := tmdbfake.SearchPeopleRequests.Load()
	b := searchSections(t, account, "nolan", "person")
	if tmdbfake.SearchPeopleRequests.Load() != before+1 || b.Top != nil || !slices.Equal(b.order(), []string{"person"}) {
		t.Fatalf("people tab: %+v", b)
	}
	if got := hitIDs(b.items("person")); !slices.Equal(got, []string{personPid(525), personPid(527)}) {
		t.Fatalf("people: %v", got)
	}
	// All asks TMDB once, people included.
	before = tmdbfake.SearchPeopleRequests.Load()
	searchSections(t, account, "nolan", "all")
	if tmdbfake.SearchPeopleRequests.Load() != before {
		t.Fatal("All must find people in TMDB's one search")
	}
	if e := expectValidation(t, account.do(t, http.MethodGet, "/api/search/sections?type=people&q=x", nil)); e["type"] != "invalid" {
		t.Fatalf("bad type: %v", e)
	}
	if b := searchSections(t, account, "  ", "all"); b.Top != nil || len(b.Sections) != 0 || b.TMDB != nil {
		t.Fatalf("empty query: %+v", b)
	}
	// Without a TMDB key: the catalog only, and the answer says so.
	_, err := env.db.Exec(`DELETE FROM app_settings WHERE key LIKE 'tmdb%'`)
	if err != nil {
		t.Fatal(err)
	}
	if b := searchSections(t, account, "solaris", "all"); b.TMDB == nil || *b.TMDB != "no_key" || b.Top != nil {
		t.Fatalf("no key: %+v", b)
	}
	for _, p := range []string{"/api/search/sections?q=x", "/api/search/books?q=x"} {
		expectError(t, env.newClient().do(t, http.MethodGet, p, nil), http.StatusUnauthorized, "unauthenticated")
	}
}

// Open Library's answer: the books by their title only, the authors whose
// name matched; a person TMDB and Open Library both know is one.
func TestSearchBooksAndAuthors(t *testing.T) {
	env, _, account := movieEnv(t)
	withBooks(t, account)
	b := searchBooksAndAuthors(t, account, "stephen king")
	if len(b.Books) != 0 || len(b.Authors) != 1 || b.Authors[0].ID != authorPid(openlibraryfake.KingID) || b.Authors[0].Name != "Stephen King" ||
		!b.Authors[0].OnlyBooks || b.Authors[0].KnownFor != "Writing" || !slices.Equal(b.Authors[0].KnownWorks, []string{"The Shining"}) {
		t.Fatalf("stephen king: %+v", b)
	}
	// Ted Chiang is TMDB's person 1126 and an author on Open Library: one person, by TMDB's id.
	personPage(t, account, 1126, "en")
	openBook(t, account, openlibraryfake.StoriesID)
	env.movies.WaitBackground()
	b = searchBooksAndAuthors(t, account, "ted chiang")
	if len(b.Authors) != 1 || b.Authors[0].ID != personPid(1126) || b.Authors[0].OnlyBooks {
		t.Fatalf("ted chiang: %+v", b)
	}
	s := searchSections(t, account, "ted chiang", "all")
	if s.Top == nil || s.Top.ID != personPid(1126) || len(s.items("person")) != 0 {
		t.Fatalf("ted chiang in All: %+v", s)
	}
	// The catalog's books and Open Library's in one list: the one in the library first.
	addBook(t, account, openlibraryfake.GoodOmensID, "watching", http.StatusCreated)
	b = searchBooksAndAuthors(t, account, "omens")
	if len(b.Books) != 1 || b.Books[0].Entry == nil || b.Books[0].Entry.Status != "watching" {
		t.Fatalf("omens: %+v", b)
	}
	// Open Library in trouble: the catalog's books, and the answer says so.
	if b := searchBooksAndAuthors(t, account, openlibraryfake.QueryBusy); b.OpenLibrary != "busy" || len(b.Books) != 0 {
		t.Fatalf("Open Library busy: %+v", b)
	}
	if b := searchBooksAndAuthors(t, account, openlibraryfake.QueryUnavailable); b.OpenLibrary != "failed" || len(b.Books) != 0 {
		t.Fatalf("unavailable: %+v", b)
	}
	if b := searchBooksAndAuthors(t, account, ""); b.OpenLibrary != "ok" || len(b.Books) != 0 || len(b.Authors) != 0 {
		t.Fatalf("empty: %+v", b)
	}
}
