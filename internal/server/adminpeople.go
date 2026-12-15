package server

import (
	"net/http"
	"strings"
	"time"
)

// adminPersonJSON is a person as the administrator's people list shows them.
type adminPersonJSON struct {
	ID           string  `json:"id"` // public id
	Name         string  `json:"name"`
	OriginalName *string `json:"originalName"`
	KnownFor     *string `json:"knownFor"`
	ProfilePath  *string `json:"profilePath"`
	// Movies is how many catalog movies and series have a credit of
	// theirs; Books how many catalog books they wrote; Manga how many catalog
	// manga they made.
	Movies int `json:"movies"`
	Books  int `json:"books"`
	Manga  int `json:"manga"`
	// PageLoaded: someone opened the person's page, so TMDB's details are here.
	PageLoaded bool      `json:"pageLoaded"`
	AddedAt    time.Time `json:"addedAt"`
}

// GET /api/admin/people?q=…&lang=…&offset=0&limit=50 →
// {"total": N, "pagesLoaded": M, "people": [...]}: the whole shared people
// catalog, newest first, optionally narrowed by a name in any language.
func (s *server) handleAdminPeople(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, limit, ok := pageParams(w, q.Get("offset"), q.Get("limit"))
	if !ok {
		return
	}
	people, total, loaded, err := s.movies.PeoplePage(r.Context(), strings.TrimSpace(q.Get("q")), langOf(r), offset, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := make([]adminPersonJSON, 0, len(people))
	for _, p := range people {
		out = append(out, adminPersonJSON{
			ID: p.PublicID, Name: p.Name, OriginalName: strPtr(p.OriginalName), KnownFor: strPtr(p.KnownFor),
			ProfilePath: strPtr(p.ProfilePath), Movies: p.Movies, Books: p.Books, Manga: p.Manga, PageLoaded: p.PageLoaded, AddedAt: p.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": total, "pagesLoaded": loaded, "people": out})
}
