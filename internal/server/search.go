package server

import (
	"net/http"
	"strings"

	"framepage/internal/catalog"
	"framepage/internal/store"
)

// The search: GET /api/search/sections (the catalog and TMDB, every type and
// people, ranked) and GET /api/search/books (the books with Open Library's,
// which answers later) and GET /api/search/manga (the manga with AniList's,
// the same way). docs/development.md, "The search".

// personHitJSON is a person in the search results.
type personHitJSON struct {
	Type         string   `json:"type"` // always "person"
	ID           string   `json:"id"`   // the person's public id
	Name         string   `json:"name"`
	OriginalName *string  `json:"originalName"` // the English name when name is another; null otherwise
	PhotoPath    string   `json:"photoPath"`    // "" when there is none
	KnownFor     string   `json:"knownFor"`     // TMDB's department ("Acting", "Directing", …); "" when unknown
	OnlyBooks    bool     `json:"onlyBooks"`    // known only from books: an author ("Writing" reads "Author")
	OnlyManga    bool     `json:"onlyManga"`    // known only from manga (AniList): a manga's author or artist
	KnownWorks   []string `json:"knownWorks"`   // one or two titles they are known by, in the answer's language
}

// hitJSON is a search result as the API gives it: a title (searchItemJSON)
// or a person (personHitJSON).
func hitJSON(h catalog.Hit) any {
	if h.Type == catalog.SearchPeople {
		p := personHitJSON{Type: h.Type, ID: h.PublicID, Name: h.Title, PhotoPath: h.ImagePath, KnownFor: h.KnownFor,
			OnlyBooks: h.OnlyBooks, OnlyManga: h.OnlyManga, KnownWorks: nonNil(h.KnownWorks)}
		if h.OriginalTitle != "" {
			p.OriginalName = &h.OriginalTitle
		}
		return p
	}
	item := searchItemJSON{movieSummaryJSON: movieSummaryJSON{ID: h.PublicID, Title: h.Title, OriginalTitle: h.OriginalTitle,
		Year: h.Year, PosterPath: h.ImagePath, Entry: optEntryJSON(h.Entry)}, Type: h.Type}
	if h.Type == store.TitleTypeBook || h.Type == store.TitleTypeManga {
		// A book always has authors, [] when Open Library names none, and a
		// manga its makers (searchItemJSON leaves an empty list out).
		return bookHitJSON{searchItemJSON: item, Authors: nonNil(h.Authors)}
	}
	return item
}

func hitsJSON(hits []catalog.Hit) []any {
	out := make([]any, 0, len(hits))
	for _, h := range hits {
		out = append(out, hitJSON(h))
	}
	return out
}

type sectionJSON struct {
	Type  string `json:"type"` // movie, series, book, manga or person
	Items []any  `json:"items"`
	More  bool   `json:"more"` // more were found than items shows (All's "All movies →")
}

// GET /api/search/sections?q=…&lang=…&type=all|movie|series|book|manga|person →
// {"top", "sections", "tmdb"}: titles of every type of the user's library and
// people (all, the default), or of one type, from the catalog and TMDB as one
// ranked list per type. tmdb is null when TMDB wasn't asked (books, manga), "ok",
// "no_key" or "failed" (then only the catalog was searched).
func (s *server) handleSearchSections(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	typ := r.URL.Query().Get("type")
	switch typ {
	case "", "all":
		typ = catalog.SearchAll
	case catalog.SearchMovies, catalog.SearchSeries, catalog.SearchBooks, catalog.SearchManga, catalog.SearchPeople:
	default:
		writeValidation(w, problems{"type": problemInvalid})
		return
	}
	res, err := s.movies.Search(r.Context(), u.ID, strings.TrimSpace(r.URL.Query().Get("q")), langOf(r), typ)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	body := map[string]any{"top": nil, "sections": []sectionJSON{}, "tmdb": nil}
	if res.Top != nil {
		body["top"] = hitJSON(*res.Top)
	}
	sections := []sectionJSON{}
	for _, sec := range res.Sections {
		sections = append(sections, sectionJSON{Type: sec.Type, Items: hitsJSON(sec.Hits), More: sec.More})
	}
	body["sections"] = sections
	if res.TMDB != "" {
		body["tmdb"] = res.TMDB
	}
	writeJSON(w, http.StatusOK, body)
}

// GET /api/search/books?q=…&lang=… → {"openLibrary", "books", "authors"}: the
// catalog's books and Open Library's as one ranked list, and the authors whose
// name Open Library's answer matched. The same for every tab, so a phrase asks
// Open Library once.
func (s *server) handleSearchBooks(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	res, err := s.movies.SearchBooks(r.Context(), u.ID, r.URL.Query().Get("q"), langOf(r))
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"openLibrary": res.OpenLibrary, "books": hitsJSON(res.Books), "authors": hitsJSON(res.Authors)})
}
