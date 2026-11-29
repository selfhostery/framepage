package server

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// catalogPageSize is how many movies GET /api/admin/catalog returns by default.
const catalogPageSize = 50

// catalogItemJSON is a movie as the administrator's catalog lists it: what it
// is and when its data came from TMDB, never who has it in their list.
type catalogItemJSON struct {
	ID            string    `json:"id"`
	TitleID       int64     `json:"titleId"`
	TMDBID        int       `json:"tmdbId"`
	Title         string    `json:"title"`
	OriginalTitle string    `json:"originalTitle"`
	Year          *int      `json:"year"`
	PosterPath    string    `json:"posterPath"`
	AddedAt       time.Time `json:"addedAt"`
	RefreshedAt   time.Time `json:"refreshedAt"`
}

// GET /api/admin/catalog?q=…&lang=…&offset=0&limit=50 → {"total": N, "items": [...]}:
// the whole shared catalog, newest first, optionally narrowed by a title search.
func (s *server) handleAdminCatalog(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p := problems{}
	offset, limit := 0, catalogPageSize
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			p.add("offset", problemInvalid)
		}
		offset = n
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			p.add("limit", problemInvalid)
		}
		limit = n
	}
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	titles, total, err := s.movies.CatalogPage(r.Context(), strings.TrimSpace(q.Get("q")), offset, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	l := lang(r)
	items := make([]catalogItemJSON, 0, len(titles))
	for _, t := range titles {
		tx := t.Text(l)
		items = append(items, catalogItemJSON{
			ID: t.PublicID, TitleID: t.ID, TMDBID: t.TMDBID, Title: tx.Title, OriginalTitle: t.OriginalTitle, Year: t.Year,
			PosterPath: tx.PosterPath, AddedAt: t.CreatedAt, RefreshedAt: t.RefreshedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": total, "items": items})
}
