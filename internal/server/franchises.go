package server

import (
	"errors"
	"net/http"

	"framepage/internal/catalog"
)

// movieFranchiseJSON is a movie's franchise on its page: the name and the
// movies in release order, short.
type movieFranchiseJSON struct {
	ID         string                   `json:"id"` // public id
	Name       string                   `json:"name"`
	PartsCount int                      `json:"partsCount"`
	Parts      []movieFranchisePartJSON `json:"parts"`
}

type movieFranchisePartJSON struct {
	ID         string     `json:"id"` // the movie's public id
	Title      string     `json:"title"`
	Year       *int       `json:"year"`
	PosterPath *string    `json:"posterPath"`
	Entry      *entryJSON `json:"entry"`
}

func toMovieFranchiseJSON(v *catalog.FranchiseView) *movieFranchiseJSON {
	if v == nil {
		return nil
	}
	out := &movieFranchiseJSON{
		ID: v.Franchise.PublicID, Name: v.Name, PartsCount: len(v.Parts), Parts: make([]movieFranchisePartJSON, 0, len(v.Parts)),
	}
	for _, p := range v.Parts {
		out.Parts = append(out.Parts, movieFranchisePartJSON{
			ID: p.PublicID, Title: p.Title, Year: p.Year, PosterPath: strPtr(p.PosterPath), Entry: optEntryJSON(p.Entry),
		})
	}
	return out
}

// franchiseJSON is a franchise's page (GET /api/franchises/{id}), texts in one
// language. Every field is always there; what is not known is null.
type franchiseJSON struct {
	ID           string  `json:"id"` // public id
	TMDBID       int     `json:"tmdbId"`
	Name         string  `json:"name"`
	Overview     *string `json:"overview"`
	PosterPath   *string `json:"posterPath"`
	BackdropPath *string `json:"backdropPath"`
	// Parts are in release order, movies without a date last.
	Parts  []franchisePartJSON `json:"parts"`
	Counts franchiseCountsJSON `json:"counts"`
}

type franchisePartJSON struct {
	ID            string  `json:"id"` // the movie's public id
	Title         string  `json:"title"`
	OriginalTitle string  `json:"originalTitle"`
	Year          *int    `json:"year"`
	ReleaseDate   *string `json:"releaseDate"`
	PosterPath    *string `json:"posterPath"`
	// InCatalog: the movie is in the shared catalog (opening one that is not
	// imports it).
	InCatalog bool       `json:"inCatalog"`
	Entry     *entryJSON `json:"entry"`
}

type franchiseCountsJSON struct {
	Parts     int `json:"parts"`
	InLibrary int `json:"inLibrary"`
	Completed int `json:"completed"`
}

func toFranchiseJSON(v catalog.FranchiseView) franchiseJSON {
	out := franchiseJSON{
		ID: v.Franchise.PublicID, TMDBID: v.Franchise.TMDBID, Name: v.Name, Overview: strPtr(v.Overview),
		PosterPath: strPtr(v.Franchise.PosterPath), BackdropPath: strPtr(v.Franchise.BackdropPath),
		Parts:  make([]franchisePartJSON, 0, len(v.Parts)),
		Counts: franchiseCountsJSON{Parts: len(v.Parts), InLibrary: v.InLibrary, Completed: v.Completed},
	}
	for _, p := range v.Parts {
		out.Parts = append(out.Parts, franchisePartJSON{
			ID: p.PublicID, Title: p.Title, OriginalTitle: p.OriginalTitle, Year: p.Year, ReleaseDate: strPtr(p.ReleaseDate),
			PosterPath: strPtr(p.PosterPath), InCatalog: p.InCatalog, Entry: optEntryJSON(p.Entry),
		})
	}
	return out
}

// GET /api/franchises/{id}?lang=… → a franchise's page. It is read from the
// database only and never imports: a franchise is in the catalog because one
// of its movies was imported.
func (s *server) handleFranchise(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	v, err := s.movies.Franchise(r.Context(), u.ID, r.PathValue("id"), langOf(r))
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		writeError(w, http.StatusNotFound, "franchise_not_found", "no such franchise")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toFranchiseJSON(v))
}
