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
// is and when its data came from TMDB, never who has it in their library.
type catalogItemJSON struct {
	ID            string    `json:"id"`
	TMDBID        int       `json:"tmdbId"`
	Title         string    `json:"title"`
	OriginalTitle string    `json:"originalTitle"`
	Year          *int      `json:"year"`
	PosterPath    string    `json:"posterPath"`
	Categories    []string  `json:"categories"`
	AddedAt       time.Time `json:"addedAt"`
	RefreshedAt   time.Time `json:"refreshedAt"`
	// When the catalog refresh brings it up to date next, and why its last
	// refresh failed (null when it worked).
	NextRefreshAt time.Time         `json:"nextRefreshAt"`
	RefreshError  *refreshErrorJSON `json:"refreshError"`
}

// refreshErrorJSON is a problem of one title in the catalog refresh.
type refreshErrorJSON struct {
	Code string    `json:"code"` // not_found, wrong_answer
	At   time.Time `json:"at"`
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

// GET /api/admin/catalog?type=…&category=…&q=…&lang=…&offset=0&limit=50 → {"total": N, "items": [...]}:
// the whole shared catalog of one type (movie when type is missing), newest
// first, optionally narrowed to one category and by a title search.
func (s *server) handleAdminCatalog(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	typ := q.Get("type")
	if typ == "" {
		typ = store.TitleTypeMovie
	}
	p := problems{}
	if !slices.Contains(store.TitleTypes, typ) {
		p.add("type", problemInvalid)
	}
	category := q.Get("category")
	if !categoryFilterOK(typ, category) {
		p.add("category", problemInvalid)
	}
	if category == catalog.StatusAll {
		category = ""
	}
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	offset, limit, ok := pageParams(w, q.Get("offset"), q.Get("limit"))
	if !ok {
		return
	}
	titles, total, err := s.movies.CatalogPage(r.Context(), typ, category, strings.TrimSpace(q.Get("q")), offset, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	l := langOf(r)
	items := make([]any, 0, len(titles))
	for _, t := range titles {
		items = append(items, toCatalogItemJSON(t, l))
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": total, "items": items})
}

// toCatalogItemJSON is a row of the administrator's catalog: a movie, or a
// series with its own facts.
func toCatalogItemJSON(t catalog.CatalogTitle, lang string) any {
	tx := t.Text(lang)
	item := catalogItemJSON{
		ID: t.PublicID, TMDBID: t.TMDBID, Title: tx.Title, OriginalTitle: t.OriginalTitle, Year: t.Year,
		PosterPath: tx.PosterPath, Categories: nonNil(t.Categories), AddedAt: t.CreatedAt, RefreshedAt: t.RefreshedAt,
		NextRefreshAt: t.RefreshDueAt,
	}
	if t.RefreshError != "" && t.RefreshFailedAt != nil {
		item.RefreshError = &refreshErrorJSON{Code: t.RefreshError, At: *t.RefreshFailedAt}
	}
	if t.Info == nil {
		return item
	}
	return catalogSeriesItemJSON{
		catalogItemJSON: item, FirstAirDate: strPtr(t.ReleaseDate), LastAirDate: strPtr(t.Info.LastAirDate),
		Status: strPtr(t.Info.Status), SeasonCount: t.Info.SeasonCount, EpisodeCount: t.Info.EpisodeCount,
	}
}

// refreshStatusJSON is the administrator's view of the catalog refresh.
type refreshStatusJSON struct {
	KeySet       bool              `json:"keySet"`
	Running      bool              `json:"running"`
	DueNow       int               `json:"dueNow"`
	DueIn24Hours int               `json:"dueIn24Hours"`
	DueIn7Days   int               `json:"dueIn7Days"`
	Failed       int               `json:"failed"`
	LastRound    *refreshRoundJSON `json:"lastRound"`
}

type refreshRoundJSON struct {
	StartedAt  time.Time  `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
	Refreshed  int        `json:"refreshed"`
	Failed     int        `json:"failed"`
	StoppedBy  *string    `json:"stoppedBy"`
}

// GET /api/admin/refresh → 200 refreshStatusJSON: how many titles are due,
// how many failed, and what the last round of the refresh did.
func (s *server) handleRefreshStatus(w http.ResponseWriter, r *http.Request) {
	s.writeRefreshStatus(w, r, http.StatusOK)
}

// POST /api/admin/refresh/run → 202 refreshStatusJSON: starts a round of the
// refresh now (one already running goes on); the answer is the status as the
// request found it.
func (s *server) handleRunRefresh(w http.ResponseWriter, r *http.Request) {
	s.movies.RunRefresh()
	s.writeRefreshStatus(w, r, http.StatusAccepted)
}

func (s *server) writeRefreshStatus(w http.ResponseWriter, r *http.Request, status int) {
	st, err := s.movies.RefreshStatus(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := refreshStatusJSON{KeySet: st.KeySet, Running: st.Running, DueNow: st.DueNow, DueIn24Hours: st.DueIn24Hours,
		DueIn7Days: st.DueIn7Days, Failed: st.Failed}
	if l := st.LastRound; l != nil {
		out.LastRound = &refreshRoundJSON{StartedAt: l.StartedAt, FinishedAt: l.FinishedAt, Refreshed: l.Refreshed,
			Failed: l.Failed, StoppedBy: strPtr(l.StoppedBy)}
	}
	writeJSON(w, status, out)
}

// POST /api/admin/catalog/{id}/refresh → 200 the catalog row: refreshes one
// title from TMDB at once (the request waits for it). A problem of that title
// (TMDB no longer has it) is in the row's refreshError; TMDB-wide trouble is
// an error answer, and the title stays as it was.
func (s *server) handleRefreshTitle(w http.ResponseWriter, r *http.Request) {
	t, err := s.movies.RefreshNow(r.Context(), r.PathValue("id"))
	if errors.Is(err, catalog.ErrNotFound) {
		writeError(w, http.StatusNotFound, "title_not_found", "no such movie, series or book in the catalog")
		return
	}
	if errors.Is(err, catalog.ErrBadType) {
		writeValidation(w, problems{"id": problemNotAllowed})
		return
	}
	if s.writeTMDBError(w, err) {
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toCatalogItemJSON(t, langOf(r)))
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

// categoryFilterOK reports whether ?category is empty, "all" or a category of the type typ.
func categoryFilterOK(typ, category string) bool {
	return category == "" || category == catalog.StatusAll || slices.Contains(store.CategoriesOf(typ), category)
}

// categoriesJSON answers a change of a title's categories.
type categoriesJSON struct {
	Categories       []string `json:"categories"`
	CategoriesManual bool     `json:"categoriesManual"`
}

// PUT /api/admin/catalog/{id}/categories {"categories": ["live_action", "animation"]} → 200 {"categories", "categoriesManual": true}:
// an administrator sets the categories of a movie, a series or a book in the catalog by
// hand, and imports keep them from now on. DELETE puts them back under the
// automatic rule. Nothing is asked of TMDB.
func (s *server) handleSetCategories(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Categories []string `json:"categories"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.Categories == nil {
		writeValidation(w, problems{"categories": problemRequired})
		return
	}
	// The title's type decides which codes are valid (store.CategoriesOf).
	t, err := s.movies.SetCategories(r.Context(), r.PathValue("id"), body.Categories)
	if errors.Is(err, catalog.ErrBadCategory) {
		writeValidation(w, problems{"categories": problemInvalid})
		return
	}
	s.writeCategories(w, r, t, err)
}

// DELETE /api/admin/catalog/{id}/categories → 200 {"categories", "categoriesManual": false}.
func (s *server) handleResetCategories(w http.ResponseWriter, r *http.Request) {
	t, err := s.movies.ResetCategories(r.Context(), r.PathValue("id"))
	s.writeCategories(w, r, t, err)
}

func (s *server) writeCategories(w http.ResponseWriter, r *http.Request, t store.Title, err error) {
	if errors.Is(err, catalog.ErrNotFound) {
		writeError(w, http.StatusNotFound, "title_not_found", "no such movie, series or book in the catalog")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, categoriesJSON{Categories: nonNil(t.Categories), CategoriesManual: t.CategoriesManual})
}
