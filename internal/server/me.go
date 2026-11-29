package server

import (
	"net/http"
	"slices"
	"strings"

	"framepage/internal/store"
)

// Supported values; the web UI offers the same lists.
var (
	supportedLocales = []string{"ru", "en"}
	supportedThemes  = []string{"system", "light", "dark"}
)

type updateMeRequest struct {
	// DisplayName: "" clears it (the UI then shows the e-mail).
	DisplayName *string `json:"displayName"`
	Locale      *string `json:"locale"`
	Theme       *string `json:"theme"`
}

// PATCH /api/me {displayName?, locale?, theme?} → 200 user.
// Only the fields sent are changed.
func (s *server) handleUpdateMe(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	var req updateMeRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	p := problems{}
	if req.DisplayName != nil {
		trimmed := strings.TrimSpace(*req.DisplayName)
		req.DisplayName = &trimmed
		p.add("displayName", checkDisplayName(trimmed))
	}
	if req.Locale != nil && !slices.Contains(supportedLocales, *req.Locale) {
		p.add("locale", problemInvalid)
	}
	if req.Theme != nil && !slices.Contains(supportedThemes, *req.Theme) {
		p.add("theme", problemInvalid)
	}
	if req.DisplayName == nil && req.Locale == nil && req.Theme == nil {
		p.add("body", problemRequired)
	}
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	updated, err := s.Store.UpdateProfile(r.Context(), u.ID, store.Profile{
		DisplayName: req.DisplayName, Locale: req.Locale, Theme: req.Theme,
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserJSON(updated))
}
