package server

import (
	"errors"
	"net/http"

	"framepage/internal/anilist"
	"framepage/internal/catalog"
	"framepage/internal/openlibrary"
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
	// TMDBID, IMDbID, OpenLibraryURL and AniListURL are for the links to
	// those sites, not ids of this API; TMDBID is null for an author TMDB
	// doesn't know, OpenLibraryURL null for a person who is no author on Open
	// Library, AniListURL null for a person who is not on AniList.
	TMDBID         *int    `json:"tmdbId"`
	IMDbID         *string `json:"imdbId"`
	OpenLibraryURL *string `json:"openLibraryUrl"`
	AniListURL     *string `json:"anilistUrl"`
	// InLibrary: how many of the person's movies, series, books and manga are in
	// the user's library, and how many of those are completed.
	InLibrary   inLibraryCountsJSON `json:"inLibrary"`
	Filmography []filmGroupJSON     `json:"filmography"`
	// Books are an author's books, newest first ([] for a person who wrote
	// none); a book may not be in the catalog yet, its page imports it.
	Books []personBookJSON `json:"books"`
	// Manga are the manga the person made, newest first ([] for a person who
	// made none), with their role; a manga may not be in the catalog yet.
	Manga []personMangaJSON `json:"manga"`
}

type inLibraryCountsJSON struct {
	Total           int          `json:"total"`
	Completed       int          `json:"completed"`
	MoviesAndSeries libCountJSON `json:"moviesAndSeries"`
	Books           libCountJSON `json:"books"`
	Manga           libCountJSON `json:"manga"`
}

type libCountJSON struct {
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

// idPtr is an id from a source, nil when the source doesn't know the thing (0).
func idPtr(id int) *int {
	if id == 0 {
		return nil
	}
	return &id
}

func toPersonPageJSON(p catalog.PersonPage) personPageJSON {
	out := personPageJSON{
		ID: p.Person.PublicID, Name: p.Name, OriginalName: strPtr(p.OriginalName),
		KnownFor: strPtr(p.Person.KnownFor), ProfilePath: strPtr(p.Person.ProfilePath),
		Birthday: strPtr(p.Person.Birthday), Deathday: strPtr(p.Person.Deathday),
		PlaceOfBirth: strPtr(p.Person.PlaceOfBirth), Biography: strPtr(p.Biography),
		TMDBID: idPtr(p.Person.TMDBID), IMDbID: strPtr(p.Person.IMDbID),
		InLibrary: inLibraryCountsJSON{Total: p.MyTotal, Completed: p.MyCompleted,
			MoviesAndSeries: libCountJSON{Total: p.MyTotal - p.MyBooks - p.MyManga, Completed: p.MyCompleted - p.MyBooksDone - p.MyMangaDone},
			Books:           libCountJSON{Total: p.MyBooks, Completed: p.MyBooksDone},
			Manga:           libCountJSON{Total: p.MyManga, Completed: p.MyMangaDone}},
		Filmography: make([]filmGroupJSON, 0, len(p.Groups)),
		Books:       toPersonBooksJSON(p.Books),
		Manga:       toPersonMangaJSON(p.Manga),
	}
	if p.Person.OpenLibraryID != 0 {
		u := openlibrary.AuthorURL(p.Person.OpenLibraryID)
		out.OpenLibraryURL = &u
	}
	if p.Person.AniListID != 0 {
		u := anilist.StaffURL(p.Person.AniListID)
		out.AniListURL = &u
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
// person whose details the catalog lacks, they are imported from TMDB and,
// for an author, Open Library (the only time it waits on them); after that it
// is read from the database.
func (s *server) handlePerson(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	p, err := s.movies.Person(r.Context(), u.ID, r.PathValue("id"), langOf(r))
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		writeError(w, http.StatusNotFound, "person_not_found", "no such person")
		return
	case err != nil:
		s.writeSourceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toPersonPageJSON(p))
}
