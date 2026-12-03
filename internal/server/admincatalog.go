package server

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"framepage/internal/catalog"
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
	Kinds         []string  `json:"kinds"`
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

// GET /api/admin/catalog?type=…&kind=…&q=…&lang=…&offset=0&limit=50 → {"total": N, "items": [...]}:
// the whole shared catalog of one type (movie when type is missing), newest
// first, optionally narrowed to one kind and by a title search.
func (s *server) handleAdminCatalog(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	typ := q.Get("type")
	if typ == "" {
		typ = store.TitleTypeMovie
	}
	p := problems{}
	if typ != store.TitleTypeMovie && typ != store.TitleTypeSeries {
		p.add("type", problemInvalid)
	}
	kind := q.Get("kind")
	if !kindFilterOK(kind) {
		p.add("kind", problemInvalid)
	}
	if kind == catalog.StatusAll {
		kind = ""
	}
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	offset, limit, ok := pageParams(w, q.Get("offset"), q.Get("limit"))
	if !ok {
		return
	}
	titles, total, err := s.movies.CatalogPage(r.Context(), typ, kind, strings.TrimSpace(q.Get("q")), offset, limit)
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
			PosterPath: tx.PosterPath, Kinds: nonNil(t.Kinds), AddedAt: t.CreatedAt, RefreshedAt: t.RefreshedAt,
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

// kindFilterOK reports whether ?kind is empty, "all" or a known kind.
func kindFilterOK(kind string) bool {
	return kind == "" || kind == catalog.StatusAll || slices.Contains(store.Kinds, kind)
}

// kindsJSON answers a change of a title's kinds.
type kindsJSON struct {
	Kinds       []string `json:"kinds"`
	KindsManual bool     `json:"kindsManual"`
}

// PUT /api/admin/catalog/{id}/kinds {"kinds": ["live_action", "animation"]} → 200 {"kinds", "kindsManual": true}:
// an administrator sets the kinds of a movie or a series in the catalog by
// hand, and imports keep them from now on. DELETE puts them back under the
// automatic rule. Nothing is asked of TMDB.
func (s *server) handleSetKinds(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Kinds []string `json:"kinds"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.Kinds == nil {
		writeValidation(w, problems{"kinds": problemRequired})
		return
	}
	if !catalog.ValidKinds(body.Kinds) {
		writeValidation(w, problems{"kinds": problemInvalid})
		return
	}
	t, err := s.movies.SetKinds(r.Context(), r.PathValue("id"), body.Kinds)
	s.writeKinds(w, r, t, err)
}

// DELETE /api/admin/catalog/{id}/kinds → 200 {"kinds", "kindsManual": false}.
func (s *server) handleResetKinds(w http.ResponseWriter, r *http.Request) {
	t, err := s.movies.ResetKinds(r.Context(), r.PathValue("id"))
	s.writeKinds(w, r, t, err)
}

func (s *server) writeKinds(w http.ResponseWriter, r *http.Request, t store.Title, err error) {
	if errors.Is(err, catalog.ErrNotFound) {
		writeError(w, http.StatusNotFound, "title_not_found", "no such movie or series in the catalog")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, kindsJSON{Kinds: nonNil(t.Kinds), KindsManual: t.KindsManual})
}
