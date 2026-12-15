package server

import (
	"errors"
	"net/http"
	"strings"

	"framepage/internal/catalog"
	"framepage/internal/openlibrary"
	"framepage/internal/publicid"
	"framepage/internal/store"
)

// bookJSON is a book with its details (GET /api/books/{id}), texts in one
// language. Every field is always there; what is not known is null (or []).
type bookJSON struct {
	movieSummaryJSON
	// OpenLibraryID and OpenLibraryURL are for the link to the work on Open
	// Library; the number is not an id to use with this API.
	OpenLibraryID  int          `json:"openLibraryId"`
	OpenLibraryURL string       `json:"openLibraryUrl"`
	Authors        []personJSON `json:"authors"`
	Overview       *string      `json:"overview"`
	// Subjects are Open Library's genres and themes worth showing, at most ten.
	Subjects []string `json:"subjects"`
	// Categories: fiction, non_fiction or light_novel (docs/title-categories.md).
	Categories       []string `json:"categories"`
	CategoriesManual bool     `json:"categoriesManual"`
}

func toBookJSON(p catalog.BookPage, lang string) bookJSON {
	t := p.Title
	authors := make([]personJSON, 0, len(p.Authors))
	for _, a := range p.AuthorsIn(lang) {
		authors = append(authors, toPersonJSON(a))
	}
	return bookJSON{
		movieSummaryJSON: toSummaryJSON(t, lang, p.Entry),
		OpenLibraryID:    t.OpenLibraryID, OpenLibraryURL: openlibrary.WorkURL(t.OpenLibraryID),
		Authors: authors, Overview: strPtr(t.Text(lang).Overview), Subjects: nonNil(p.Subjects),
		Categories: nonNil(t.Categories), CategoriesManual: t.CategoriesManual,
	}
}

// writeOpenLibraryError answers for Open Library failures; false if err is something else.
func (s *server) writeOpenLibraryError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, openlibrary.ErrRateLimited):
		writeError(w, http.StatusTooManyRequests, "openlibrary_rate_limited", "Open Library asks to slow down; try again in a minute")
	case errors.Is(err, openlibrary.ErrUnavailable):
		s.Logger.Warn("open library unavailable", "err", err)
		writeError(w, http.StatusBadGateway, "openlibrary_unavailable", "Open Library is not reachable right now")
	default:
		return false
	}
	return true
}

// writeSourceError answers for a failure of TMDB or Open Library, else 500.
func (s *server) writeSourceError(w http.ResponseWriter, r *http.Request, err error) {
	if !s.writeOpenLibraryError(w, err) && !s.writeTMDBError(w, err) {
		s.internalError(w, r, err)
	}
}

// GET /api/books/{id}?lang=… → the book for its page, always from the
// catalog: the first time anyone opens a book the catalog lacks, it is
// imported from Open Library (the only time it waits on Open Library).
func (s *server) handleBook(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	p, err := s.movies.Book(r.Context(), u.ID, r.PathValue("id"))
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		writeError(w, http.StatusNotFound, "book_not_found", "no such book")
		return
	case err != nil:
		s.writeSourceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toBookJSON(p, langOf(r)))
}

// bookHitJSON is a book of Open Library's search: the summary and its authors.
type bookHitJSON struct {
	searchItemJSON
	Authors []string `json:"authors"`
}

// GET /api/search/openlibrary?q=… → {"available": bool, "results": [...]}:
// Open Library's search for books, best matches first. Every result carries
// its public id, in the catalog or not (and its entry if in the library).
// available=false when the server has no Open Library to ask.
func (s *server) handleSearchOpenLibrary(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	available := s.movies.OpenLibrary != nil
	out := []bookHitJSON{}
	if !available || q == "" {
		writeJSON(w, http.StatusOK, map[string]any{"available": available, "results": out})
		return
	}
	hits, err := s.movies.SearchOpenLibrary(r.Context(), u.ID, q)
	if err != nil {
		s.writeSourceError(w, r, err)
		return
	}
	for _, h := range hits {
		out = append(out, bookHitJSON{searchItemJSON: searchItemJSON{movieSummaryJSON: movieSummaryJSON{
			ID: h.PublicID, Title: h.Title, OriginalTitle: h.Title, Year: h.Year, PosterPath: h.CoverPath, Entry: optEntryJSON(h.Entry),
		}, Type: store.TitleTypeBook}, Authors: nonNil(h.Authors)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"available": true, "results": out})
}

// bookLibraryItemJSON is a book of the library: with its authors' names.
type bookLibraryItemJSON struct {
	libraryItemJSON
	Authors []string `json:"authors"`
}

// titleTypeOfID is the title type a public id names ("" for a person, a
// franchise or a malformed id).
func titleTypeOfID(publicID string) string {
	k, _, ok := publicid.Parse(publicID)
	switch {
	case !ok:
		return ""
	case k == publicid.TMDBMovie:
		return store.TitleTypeMovie
	case k == publicid.TMDBSeries:
		return store.TitleTypeSeries
	case k == publicid.OpenLibraryWork:
		return store.TitleTypeBook
	}
	return ""
}

// personBooksJSON is an author's book on their page.
type personBookJSON struct {
	searchItemJSON
}

func toPersonBooksJSON(items []catalog.BookItem) []personBookJSON {
	out := make([]personBookJSON, 0, len(items))
	for _, b := range items {
		out = append(out, personBookJSON{searchItemJSON{movieSummaryJSON: movieSummaryJSON{
			ID: b.PublicID, Title: b.Title, OriginalTitle: b.Title, Year: b.Year, PosterPath: b.CoverPath, Entry: optEntryJSON(b.Entry),
		}, Type: store.TitleTypeBook}})
	}
	return out
}
