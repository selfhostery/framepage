package server

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"framepage/internal/store"
)

// catalogPageSize is how many movies GET /api/admin/catalog returns by default.
const catalogPageSize = 50

// catalogItemJSON is a movie as the administrator's catalog lists it: what it
// is and when its data came from TMDB, never who has it in their list.
type catalogItemJSON struct {
	ID            string    `json:"id"`
	TMDBID        int       `json:"tmdbId"`
	Title         string    `json:"title"`
	OriginalTitle string    `json:"originalTitle"`
	Year          *int      `json:"year"`
	PosterPath    string    `json:"posterPath"`
	AddedAt       time.Time `json:"addedAt"`
	RefreshedAt   time.Time `json:"refreshedAt"`
}

// catalogSeriesItemJSON is a series as the administrator's catalog lists it:
// the movie row's fields with the years it aired and its size in place of a
// release year alone.
type catalogSeriesItemJSON struct {
	catalogItemJSON
	FirstAirDate *string `json:"firstAirDate"`
	LastAirDate  *string `json:"lastAirDate"`
	Status       *string `json:"status"`
	SeasonCount  int     `json:"seasonCount"`
	EpisodeCount int     `json:"episodeCount"`
}

// GET /api/admin/catalog?type=…&q=…&lang=…&offset=0&limit=50 → {"total": N, "items": [...]}:
// the whole shared catalog of one type (movie when type is missing), newest
// first, optionally narrowed by a title search.
func (s *server) handleAdminCatalog(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	typ := q.Get("type")
	if typ == "" {
		typ = store.TitleTypeMovie
	}
	if typ != store.TitleTypeMovie && typ != store.TitleTypeSeries {
		writeValidation(w, problems{"type": problemInvalid})
		return
	}
	offset, limit, ok := pageParams(w, q.Get("offset"), q.Get("limit"))
	if !ok {
		return
	}
	titles, total, err := s.movies.CatalogPage(r.Context(), typ, strings.TrimSpace(q.Get("q")), offset, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	l := langOf(r)
	items := make([]any, 0, len(titles))
	for _, t := range titles {
		tx := t.Text(l)
		item := catalogItemJSON{
			ID: t.PublicID, TMDBID: t.TMDBID, Title: tx.Title, OriginalTitle: t.OriginalTitle, Year: t.Year,
			PosterPath: tx.PosterPath, AddedAt: t.CreatedAt, RefreshedAt: t.RefreshedAt,
		}
		if t.Info == nil {
			items = append(items, item)
			continue
		}
		items = append(items, catalogSeriesItemJSON{
			catalogItemJSON: item, FirstAirDate: strPtr(t.ReleaseDate), LastAirDate: strPtr(t.Info.LastAirDate),
			Status: strPtr(t.Info.Status), SeasonCount: t.Info.SeasonCount, EpisodeCount: t.Info.EpisodeCount,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": total, "items": items})
}

// pageParams reads ?offset and ?limit of the administrator's lists (defaults 0
// and catalogPageSize, limit 1 to 100). When one is invalid it has already
// written the 422 and ok is false.
func pageParams(w http.ResponseWriter, offsetStr, limitStr string) (offset, limit int, ok bool) {
	p := problems{}
	offset, limit = 0, catalogPageSize
	if offsetStr != "" {
		n, err := strconv.Atoi(offsetStr)
		if err != nil || n < 0 {
			p.add("offset", problemInvalid)
		}
		offset = n
	}
	if limitStr != "" {
		n, err := strconv.Atoi(limitStr)
		if err != nil || n < 1 || n > 100 {
			p.add("limit", problemInvalid)
		}
		limit = n
	}
	if len(p) > 0 {
		writeValidation(w, p)
		return 0, 0, false
	}
	return offset, limit, true
}
