package server

import (
	"errors"
	"net/http"
	"strings"

	"framepage/internal/catalog"
	"framepage/internal/images"
)

// validPosterPath: a TMDB image path is "/" and one file name the image cache
// accepts, so a saved choice can always be served.
func validPosterPath(p string) bool {
	return strings.HasPrefix(p, "/") && images.ValidFileName(p[1:])
}

func (s *server) writePosterError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, catalog.ErrBadLang):
		writeValidation(w, problems{"lang": problemInvalid})
	case s.writeTMDBError(w, err):
	default:
		s.writeLibraryEntryError(w, r, err)
	}
}

// GET /api/library/{id}/posters?lang=ru|en|de (see langOf) → the posters TMDB has in that
// language for a movie in my library: {"posters": [{path, width, height}],
// "defaultPath", "currentPath", "imageBaseUrl"}. Asks TMDB, so the web UI
// calls it only when the picker opens.
func (s *server) handlePosters(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	titleID, ok := s.titleIDParam(w, r)
	if !ok {
		return
	}
	res, err := s.movies.Posters(r.Context(), u.ID, titleID, langOf(r))
	if err != nil {
		s.writePosterError(w, r, err)
		return
	}
	type posterJSON struct {
		Path   string `json:"path"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	}
	posters := make([]posterJSON, 0, len(res.Posters))
	for _, p := range res.Posters {
		posters = append(posters, posterJSON{Path: p.Path, Width: p.Width, Height: p.Height})
	}
	// The picker shows these straight from TMDB's image server (no key needed),
	// so only the poster the user picks ends up in our image cache.
	writeJSON(w, http.StatusOK, map[string]any{"posters": posters, "defaultPath": res.Default, "currentPath": res.Current,
		"imageBaseUrl": s.Config.TMDBImageURL})
}

// PUT /api/library/{id}/poster?lang=ru|en|de (see langOf) {"path": "/x.jpg" | null} →
// {"posterPath", "posterCustom", "previous"}. My own poster for that language; null (or
// the default poster) goes back to the default. "path" must be sent: leaving it
// out is 422 `required`, not a silent clear. "previous" is the own poster this
// write replaced (null: the default was shown), read in the same transaction.
// No TMDB call.
func (s *server) handleSetPoster(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	if !libraryTypeOr422(w, u, r.PathValue("id")) {
		return
	}
	titleID, ok := s.titleIDParam(w, r)
	if !ok {
		return
	}
	var req struct {
		Path optString `json:"path"` // null clears; leaving it out is an error
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	p := problems{}
	switch {
	case !req.Path.set:
		p.add("path", problemRequired)
	case !req.Path.null && !validPosterPath(req.Path.value):
		p.add("path", problemInvalid)
	}
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	path, custom, prev, err := s.movies.SetPoster(r.Context(), u.ID, titleID, langOf(r), req.Path.ptr())
	if err != nil {
		s.writePosterError(w, r, err)
		return
	}
	var previous *string
	if prev != "" {
		previous = &prev
	}
	writeJSON(w, http.StatusOK, map[string]any{"posterPath": path, "posterCustom": custom, "previous": previous})
}
