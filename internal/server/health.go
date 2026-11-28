package server

import (
	"context"
	"net/http"
	"time"

	"framepage/internal/version"
)

type healthResponse struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

// handleHealth reports whether the server and its database are usable.
// GET /api/health → 200 {"status": "ok", "version": "…"}, or 503 db_unavailable
// when the database does not answer.
func (s *server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.Store.Ping(ctx); err != nil {
		s.Logger.Error("health: database ping failed", "err", err)
		writeError(w, http.StatusServiceUnavailable, "db_unavailable", "database is not available")
		return
	}
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok", Version: version.Version})
}
