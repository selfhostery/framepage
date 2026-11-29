package server

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"framepage/internal/catalog"
	"framepage/internal/images"
	"framepage/internal/publicid"
	"framepage/internal/store"
	"framepage/internal/tmdb"
)

// lang reads ?lang=ru|en (texts language); English by default.
func lang(r *http.Request) string {
	if l := r.URL.Query().Get("lang"); slices.Contains(catalog.Languages, l) {
		return l
	}
	return "en"
}

// titleJSON is a movie as clients see it, texts in one language.
type titleJSON struct {
	ID            string   `json:"id,omitempty"`      // public id (addresses); "" = not in the catalog yet
	TitleID       int64    `json:"titleId,omitempty"` // 0 = not in the catalog yet
	TMDBID        int      `json:"tmdbId"`
	Title         string   `json:"title"`
	OriginalTitle string   `json:"originalTitle"`
	Year          *int     `json:"year"`
	ReleaseDate   string   `json:"releaseDate,omitempty"`
	Runtime       *int     `json:"runtime,omitempty"`
	Directors     []string `json:"directors,omitempty"`
	Genres        []string `json:"genres,omitempty"`
	Countries     []string `json:"countries,omitempty"`
	Overview      string   `json:"overview,omitempty"`
	PosterPath    string   `json:"posterPath"`
	// PosterCustom: posterPath is the user's own choice (detail responses only).
	PosterCustom *bool    `json:"posterCustom,omitempty"`
	BackdropPath string   `json:"backdropPath,omitempty"`
	VoteAverage  *float64 `json:"voteAverage,omitempty"`
	VoteCount    *int     `json:"voteCount,omitempty"`
	// Status is the signed-in user's status, null if not in their list.
	Status *string `json:"status"`
	// Entry is the user's own data (detail responses only), null if not in their list.
	Entry *entryJSON `json:"entry,omitempty"`
}

// entryJSON is the user's own data about a movie.
type entryJSON struct {
	TitleID   int64     `json:"titleId"`
	Status    string    `json:"status"`
	Rating    *float64  `json:"rating"` // 0.5 … 10, step 0.5
	Note      string    `json:"note"`
	AddedAt   time.Time `json:"addedAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func toEntryJSON(e store.Entry) *entryJSON {
	return &entryJSON{TitleID: e.TitleID, Status: e.Status, Rating: ratingFromHalves(e.Rating), Note: e.Note, AddedAt: e.AddedAt, UpdatedAt: e.UpdatedAt}
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// toTitleJSON builds the full form; short=true leaves out the details
// (search rows and list cards don't need them).
func toTitleJSON(t store.Title, lang, status string, short bool) titleJSON {
	tx := t.Text(lang)
	j := titleJSON{
		ID: t.PublicID, TitleID: t.ID, TMDBID: t.TMDBID, Title: tx.Title, OriginalTitle: t.OriginalTitle, Year: t.Year,
		PosterPath: tx.PosterPath, Status: strPtr(status),
	}
	if !short {
		j.ReleaseDate, j.Runtime, j.Directors, j.Genres, j.Countries = t.ReleaseDate, t.Runtime, tx.Directors, tx.Genres, t.Countries
		j.Overview, j.BackdropPath, j.VoteAverage, j.VoteCount = tx.Overview, tx.BackdropPath, t.VoteAverage, t.VoteCount
	}
	return j
}

// writeTMDBError answers for TMDB-related failures; returns false if err is something else.
func (s *server) writeTMDBError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, catalog.ErrNoKey):
		writeError(w, http.StatusConflict, "tmdb_key_missing", "no TMDB key is set; the administrator adds it in server settings")
	case errors.Is(err, tmdb.ErrRejected):
		writeError(w, http.StatusBadGateway, "tmdb_key_rejected", "TMDB no longer accepts the server's key")
	case errors.Is(err, tmdb.ErrRateLimited):
		writeError(w, http.StatusTooManyRequests, "tmdb_rate_limited", "TMDB asks to slow down; try again in a minute")
	case errors.Is(err, tmdb.ErrUnavailable):
		s.Logger.Warn("tmdb unavailable", "err", err)
		writeError(w, http.StatusBadGateway, "tmdb_unavailable", "TMDB is not reachable right now")
	default:
		return false
	}
	return true
}

// GET /api/search?q=…&lang=ru|en → {"results": [...]} from the shared catalog;
// the user's own movies come first and carry their status.
func (s *server) handleSearchLocal(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	out := []titleJSON{}
	if q != "" {
		hits, err := s.movies.SearchLocal(r.Context(), u.ID, q)
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		for _, h := range hits {
			out = append(out, toTitleJSON(h.Title, lang(r), h.Status, true))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": out})
}

// GET /api/search/tmdb?q=…&lang=ru|en → {"available": bool, "results": [...]}.
// available=false when no TMDB key is set (search the catalog only).
// Results already in the catalog carry titleId (and status if in the list).
func (s *server) handleSearchTMDB(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	hasKey, err := s.movies.HasKey(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := []map[string]any{}
	if !hasKey || q == "" {
		writeJSON(w, http.StatusOK, map[string]any{"available": hasKey, "results": out})
		return
	}
	hits, err := s.movies.SearchTMDB(r.Context(), u.ID, q, lang(r))
	if err != nil {
		if !s.writeTMDBError(w, err) {
			s.internalError(w, r, err)
		}
		return
	}
	for _, h := range hits {
		row := map[string]any{
			"tmdbId": h.ID, "title": h.Title, "originalTitle": h.OriginalTitle, "year": catalog.YearOf(h.ReleaseDate),
			"posterPath": h.PosterPath, "status": strPtr(h.Status),
		}
		if h.VoteCount > 0 {
			row["voteAverage"] = h.VoteAverage
		}
		if h.TitleID != 0 {
			row["titleId"] = h.TitleID
			row["id"] = h.PublicID
		}
		out = append(out, row)
	}
	writeJSON(w, http.StatusOK, map[string]any{"available": true, "results": out})
}

func tmdbIDParam(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("tmdbId"))
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "movie_not_found", "no such movie")
		return 0, false
	}
	return id, true
}

// GET /api/movies/tmdb/{tmdbId}?lang=… → the movie for the preview and the
// movie page, always from the catalog: the first time anyone opens a movie
// the catalog lacks, it is imported from TMDB (the only time it waits on TMDB).
func (s *server) handlePreview(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	id, ok := tmdbIDParam(w, r)
	if !ok {
		return
	}
	p, err := s.movies.Preview(r.Context(), u.ID, id)
	s.writeMovie(w, r, p, err)
}

// GET /api/movies/{id}?lang=… → a movie of the catalog by its public id (the
// movie page). Never calls TMDB.
func (s *server) handleMovie(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	id := r.PathValue("id")
	if !publicid.Valid(id) {
		writeError(w, http.StatusNotFound, "movie_not_found", "no such movie")
		return
	}
	p, err := s.movies.Movie(r.Context(), u.ID, id)
	s.writeMovie(w, r, p, err)
}

// writeMovie answers with a movie and the user's own data, or the error.
func (s *server) writeMovie(w http.ResponseWriter, r *http.Request, p catalog.Preview, err error) {
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		writeError(w, http.StatusNotFound, "movie_not_found", "no such movie")
		return
	case err != nil:
		if !s.writeTMDBError(w, err) {
			s.internalError(w, r, err)
		}
		return
	}
	j := toTitleJSON(p.Title, lang(r), p.Status, false)
	custom := p.Title.PosterChoices[lang(r)] != ""
	j.PosterCustom = &custom
	if p.Entry != nil {
		j.Entry = toEntryJSON(*p.Entry)
	}
	writeJSON(w, http.StatusOK, j)
}

// POST /api/list {"tmdbId": 157336, "status": "planning"} → 201 (added) or
// 200 (already in the list, unchanged) with the movie and its status.
func (s *server) handleAddToList(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	var req struct {
		TMDBID int    `json:"tmdbId"`
		Status string `json:"status"`
		Lang   string `json:"lang"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	p := problems{}
	if req.TMDBID <= 0 {
		p.add("tmdbId", problemRequired)
	}
	if !slices.Contains(catalog.Statuses, req.Status) {
		p.add("status", problemInvalid)
	}
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	e, t, created, err := s.movies.Add(r.Context(), u.ID, req.TMDBID, req.Status)
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		writeError(w, http.StatusNotFound, "movie_not_found", "TMDB has no such movie")
		return
	case err != nil:
		if !s.writeTMDBError(w, err) {
			s.internalError(w, r, err)
		}
		return
	}
	l := req.Lang
	if !slices.Contains(catalog.Languages, l) {
		l = "en"
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, listItemJSON{titleJSON: toTitleJSON(t, l, e.Status, true), AddedAt: e.AddedAt})
}

type listItemJSON struct {
	titleJSON
	Rating  *float64  `json:"rating"`
	AddedAt time.Time `json:"addedAt"`
}

// GET /api/list?lang=…&status=all|planning|…&sort=added|title|year|rating →
// {"items": [...], "counts": {"all": N, "planning": n, …}}. Counts cover the
// whole list, whatever the filter. Defaults: every status, newest added first.
func (s *server) handleList(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	q := r.URL.Query()
	opts := catalog.ListOptions{Status: q.Get("status"), Sort: q.Get("sort"), Lang: lang(r)}
	p := problems{}
	if opts.Status != "" && opts.Status != catalog.StatusAll && !slices.Contains(catalog.Statuses, opts.Status) {
		p.add("status", problemInvalid)
	}
	if opts.Sort != "" && !slices.Contains(catalog.Sorts, opts.Sort) {
		p.add("sort", problemInvalid)
	}
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	res, err := s.movies.List(r.Context(), u.ID, opts)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := make([]listItemJSON, 0, len(res.Items))
	for _, it := range res.Items {
		out = append(out, listItemJSON{titleJSON: toTitleJSON(it.Title, opts.Lang, it.Status, true), Rating: ratingFromHalves(it.Rating), AddedAt: it.AddedAt})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "counts": res.Counts})
}

// GET /api/images/{size}/{file} → a TMDB poster/backdrop served from our disk
// (downloaded on first use). Signed-in users only, so it isn't an open proxy.
func (s *server) handleImage(w http.ResponseWriter, r *http.Request) {
	path, err := s.Images.Path(r.Context(), r.PathValue("size"), r.PathValue("file"))
	switch {
	case errors.Is(err, images.ErrBadRequest):
		writeError(w, http.StatusNotFound, "image_not_found", "no such image")
		return
	case errors.Is(err, images.ErrUnavailable):
		s.Logger.Warn("image unavailable", "err", err)
		writeError(w, http.StatusBadGateway, "image_unavailable", "the image is not available right now")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	// File names are TMDB's content ids: they never change, cache for a year.
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeFile(w, r, path)
}
