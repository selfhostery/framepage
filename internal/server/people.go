package server

import (
	"errors"
	"net/http"

	"framepage/internal/catalog"
)

// personPageJSON is a person's page (GET /api/people/{id}), texts in one
// language. Every field is always there; what is not known is null (or []).
type personPageJSON struct {
	ID   string `json:"id"` // public id
	Name string `json:"name"`
	// OriginalName is the English spelling when the shown name differs.
	OriginalName *string `json:"originalName"`
	// KnownFor is TMDB's department: Acting, Directing, …
	KnownFor     *string `json:"knownFor"`
	ProfilePath  *string `json:"profilePath"`
	Birthday     *string `json:"birthday"`
	Deathday     *string `json:"deathday"`
	PlaceOfBirth *string `json:"placeOfBirth"`
	Biography    *string `json:"biography"`
	// TMDBID and IMDbID are for the links to those sites, not ids of this API.
	TMDBID int     `json:"tmdbId"`
	IMDbID *string `json:"imdbId"`
	// InLibrary: how many of the person's movies and series are in the user's
	// library, and how many of those are completed.
	InLibrary   inLibraryCountsJSON `json:"inLibrary"`
	Filmography []filmGroupJSON     `json:"filmography"`
}

type inLibraryCountsJSON struct {
	Total     int `json:"total"`
	Completed int `json:"completed"`
}

type filmGroupJSON struct {
	Job        string         `json:"job"`
	Department string         `json:"department"`
	Items      []filmItemJSON `json:"items"`
}

type filmItemJSON struct {
	Title     searchItemJSON `json:"title"`     // a movie or a series
	Character *string        `json:"character"` // acting only, null when unknown
	Jobs      []string       `json:"jobs"`      // crew only, [] for acting
	// Episodes is how many episodes of a series the person is in (TMDB's
	// count); Seasons, for an actor of a series in the catalog, in how many
	// of its seasons. Both null for a movie or when unknown.
	Episodes *int `json:"episodes"`
	Seasons  *int `json:"seasons"`
}

func toPersonPageJSON(p catalog.PersonPage) personPageJSON {
	out := personPageJSON{
		ID: p.Person.PublicID, Name: p.Name, OriginalName: strPtr(p.OriginalName),
		KnownFor: strPtr(p.Person.KnownFor), ProfilePath: strPtr(p.Person.ProfilePath),
		Birthday: strPtr(p.Person.Birthday), Deathday: strPtr(p.Person.Deathday),
		PlaceOfBirth: strPtr(p.Person.PlaceOfBirth), Biography: strPtr(p.Biography),
		TMDBID: p.Person.TMDBID, IMDbID: strPtr(p.Person.IMDbID),
		InLibrary:   inLibraryCountsJSON{Total: p.MyTotal, Completed: p.MyCompleted},
		Filmography: make([]filmGroupJSON, 0, len(p.Groups)),
	}
	for _, g := range p.Groups {
		fg := filmGroupJSON{Job: g.Job, Department: g.Department, Items: make([]filmItemJSON, 0, len(g.Items))}
		for _, it := range g.Items {
			m := it.Title
			fg.Items = append(fg.Items, filmItemJSON{
				Title: searchItemJSON{movieSummaryJSON: movieSummaryJSON{
					ID: m.PublicID, Title: m.Title, OriginalTitle: m.OriginalTitle, Year: m.Year,
					PosterPath: m.PosterPath, Entry: optEntryJSON(m.Entry),
				}, Type: m.Type},
				Character: strPtr(it.Character), Jobs: nonNil(it.Jobs), Episodes: it.Episodes, Seasons: it.Seasons,
			})
		}
		out.Filmography = append(out.Filmography, fg)
	}
	return out
}

// GET /api/people/{id}?lang=… → a person's page. The first time anyone opens a
// person whose details the catalog lacks, they are imported from TMDB (the
// only time it waits on TMDB); after that it is read from the database.
func (s *server) handlePerson(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	p, err := s.movies.Person(r.Context(), u.ID, r.PathValue("id"), langOf(r))
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		writeError(w, http.StatusNotFound, "person_not_found", "no such person")
		return
	case err != nil:
		if !s.writeTMDBError(w, err) {
			s.internalError(w, r, err)
		}
		return
	}
	writeJSON(w, http.StatusOK, toPersonPageJSON(p))
}
