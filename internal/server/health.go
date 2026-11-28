package server

import (
	"net/http"

	"framepage/internal/version"
)

type healthResponse struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

// handleHealth tells that the server is up and which version runs.
// GET /api/health → 200 {"status": "ok", "version": "…"}.
func (s *server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok", Version: version.Version})
}
