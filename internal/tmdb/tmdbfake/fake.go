// Package tmdbfake is a fake TMDB API for tests. It answers like the real
// TMDB v3 API for the endpoints Framepage uses, so API and UI tests never call
// the real service. Grow it together with the TMDB client.
package tmdbfake

import (
	"encoding/json"
	"net/http"
	"strings"
)

// ValidKey is accepted both as a v4 Read Access Token (Authorization: Bearer)
// and as a v3 API key (?api_key=). Anything else gets TMDB's 401 answer.
const ValidKey = "fake-valid-tmdb-key-0123456789"

// Handler returns the fake API. Paths match the real API under /3.
func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /3/authentication", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r) {
			unauthorized(w)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "status_code": 1, "status_message": "Success."})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"success": false, "status_code": 34, "status_message": "The resource you requested could not be found.",
		})
	})
	return mux
}

func authorized(r *http.Request) bool {
	if bearer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		return bearer == ValidKey
	}
	return r.URL.Query().Get("api_key") == ValidKey
}

func unauthorized(w http.ResponseWriter) {
	writeJSON(w, http.StatusUnauthorized, map[string]any{
		"success": false, "status_code": 7, "status_message": "Invalid API key: You must be granted a valid key.",
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json;charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
