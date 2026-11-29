package server

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"framepage/internal/store"
	"framepage/internal/tmdb"
)

// Field problem code for a key TMDB itself refused (the shape was right).
const problemRejected = "rejected"

// tmdbKeyJSON describes the server's key without revealing it.
type tmdbKeyJSON struct {
	Configured bool       `json:"configured"`
	Format     string     `json:"format,omitempty"` // "token" | "api_key"
	Last4      string     `json:"last4,omitempty"`
	CheckedAt  *time.Time `json:"checkedAt,omitempty"`
}

func toTMDBKeyJSON(k store.TMDBKey, ok bool) tmdbKeyJSON {
	if !ok {
		return tmdbKeyJSON{}
	}
	at := k.CheckedAt
	return tmdbKeyJSON{Configured: true, Format: k.Format, Last4: k.Last4, CheckedAt: &at}
}

// GET /api/admin/tmdb → {configured, format, last4, checkedAt}. The key
// itself never leaves the server, and nothing here calls TMDB.
func (s *server) handleGetTMDBKey(w http.ResponseWriter, r *http.Request) {
	k, ok, err := s.Store.GetTMDBKey(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toTMDBKeyJSON(k, ok))
}

// PUT /api/admin/tmdb {"key": "..."} checks the key with TMDB and only then
// stores it, encrypted; a key that fails the check changes nothing, so a
// working key is never lost to a bad replacement. Errors:
//   - 422 fields.key = required | invalid (not the shape of a TMDB key) | rejected (TMDB said no)
//   - 429 tmdb_rate_limited, 502 tmdb_unavailable.
func (s *server) handleSetTMDBKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key string `json:"key"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	key := strings.TrimSpace(req.Key)
	if key == "" {
		writeValidation(w, problems{"key": problemRequired})
		return
	}
	format, err := s.TMDB.CheckKey(r.Context(), key)
	switch {
	case errors.Is(err, tmdb.ErrBadFormat):
		writeValidation(w, problems{"key": problemInvalid})
		return
	case errors.Is(err, tmdb.ErrRejected):
		writeValidation(w, problems{"key": problemRejected})
		return
	case errors.Is(err, tmdb.ErrRateLimited):
		writeError(w, http.StatusTooManyRequests, "tmdb_rate_limited", "TMDB asks to slow down; try again in a minute")
		return
	case err != nil:
		s.Logger.Warn("tmdb: key check failed", "err", err) // err never contains the key
		writeError(w, http.StatusBadGateway, "tmdb_unavailable", "TMDB is not reachable right now")
		return
	}
	sealed, err := s.Secrets.Seal(key)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	stored := store.TMDBKey{Sealed: sealed, Format: string(format), Last4: key[len(key)-4:], CheckedAt: s.Now().UTC()}
	if err := s.Store.SetTMDBKey(r.Context(), stored); err != nil {
		s.internalError(w, r, err)
		return
	}
	u, _ := currentUser(r)
	s.Logger.Info("tmdb key saved", "format", format, "by_user_id", u.ID)
	writeJSON(w, http.StatusOK, toTMDBKeyJSON(stored, true))
}

// DELETE /api/admin/tmdb → 204, also when there was no key. Features that
// need TMDB stop until a new key is set.
func (s *server) handleDeleteTMDBKey(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteTMDBKey(r.Context()); err != nil {
		s.internalError(w, r, err)
		return
	}
	u, _ := currentUser(r)
	s.Logger.Info("tmdb key deleted", "by_user_id", u.ID)
	w.WriteHeader(http.StatusNoContent)
}
