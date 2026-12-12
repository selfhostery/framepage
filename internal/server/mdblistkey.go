package server

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"framepage/internal/mdblist"
	"framepage/internal/store"
)

// mdblistKeyJSON describes the server's MDBList key without revealing it.
type mdblistKeyJSON struct {
	Configured bool       `json:"configured"`
	Last4      *string    `json:"last4"`
	CheckedAt  *time.Time `json:"checkedAt"`
}

func toMDBListKeyJSON(k store.MDBListKey, ok bool) mdblistKeyJSON {
	if !ok {
		return mdblistKeyJSON{}
	}
	at := k.CheckedAt
	return mdblistKeyJSON{Configured: true, Last4: &k.Last4, CheckedAt: &at}
}

// GET /api/admin/mdblist → {configured, last4, checkedAt}. The key itself
// never leaves the server, and nothing here calls MDBList.
func (s *server) handleGetMDBListKey(w http.ResponseWriter, r *http.Request) {
	k, ok, err := s.Store.GetMDBListKey(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toMDBListKeyJSON(k, ok))
}

// PUT /api/admin/mdblist {"key": "..."} checks the key with MDBList and only
// then stores it, encrypted; a key that fails the check changes nothing. The
// ratings job is woken to fetch the ratings of the movies already in the
// catalog. Errors:
//   - 422 fields.key = required | invalid (not the shape of a key) | rejected (MDBList said no)
//   - 429 mdblist_rate_limited, 502 mdblist_unavailable.
func (s *server) handleSetMDBListKey(w http.ResponseWriter, r *http.Request) {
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
	err := s.MDBList.CheckKey(r.Context(), key)
	switch {
	case errors.Is(err, mdblist.ErrBadFormat):
		writeValidation(w, problems{"key": problemInvalid})
		return
	case errors.Is(err, mdblist.ErrRejected):
		writeValidation(w, problems{"key": problemRejected})
		return
	case errors.Is(err, mdblist.ErrRateLimited):
		writeError(w, http.StatusTooManyRequests, "mdblist_rate_limited", "MDBList asks to slow down; try again in a minute")
		return
	case err != nil:
		s.Logger.Warn("mdblist: key check failed", "err", err) // err never contains the key
		writeError(w, http.StatusBadGateway, "mdblist_unavailable", "MDBList is not reachable right now")
		return
	}
	sealed, err := s.Secrets.Seal(key)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	stored := store.MDBListKey{Sealed: sealed, Last4: key[len(key)-4:], CheckedAt: s.Now().UTC()}
	if err := s.Store.SetMDBListKey(r.Context(), stored); err != nil {
		s.internalError(w, r, err)
		return
	}
	s.movies.RatingsNudge()
	u, _ := currentAccount(r)
	s.Logger.Info("mdblist key saved", "by_user_id", u.ID)
	writeJSON(w, http.StatusOK, toMDBListKeyJSON(stored, true))
}

// DELETE /api/admin/mdblist → 204, also when there was no key. Ratings already
// fetched stay; no new ones are fetched until a key is set again.
func (s *server) handleDeleteMDBListKey(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteMDBListKey(r.Context()); err != nil {
		s.internalError(w, r, err)
		return
	}
	u, _ := currentAccount(r)
	s.Logger.Info("mdblist key deleted", "by_user_id", u.ID)
	w.WriteHeader(http.StatusNoContent)
}
