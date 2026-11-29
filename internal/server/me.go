package server

import (
	"bytes"
	"encoding/json"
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

// optString is a field that may be left out. Unlike *string it tells
// "not sent" (keep the value) from an explicit null (refused: none of these
// fields can be null).
type optString struct {
	set, null bool
	value     string
}

func (o *optString) UnmarshalJSON(b []byte) error {
	o.set = true
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		o.null = true
		return nil
	}
	return json.Unmarshal(b, &o.value)
}

// ptr is the value to save: nil when the field was not sent.
func (o optString) ptr() *string {
	if !o.set || o.null {
		return nil
	}
	v := o.value
	return &v
}

type updateMeRequest struct {
	// DisplayName: "" clears it (the UI then shows the e-mail).
	DisplayName optString `json:"displayName"`
	Locale      optString `json:"locale"`
	Theme       optString `json:"theme"`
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
	for field, o := range map[string]optString{"displayName": req.DisplayName, "locale": req.Locale, "theme": req.Theme} {
		if o.null {
			p.add(field, problemInvalid)
		}
	}
	name := req.DisplayName.ptr()
	if name != nil {
		trimmed := strings.TrimSpace(*name)
		name = &trimmed
		p.add("displayName", checkDisplayName(trimmed))
	}
	if l := req.Locale.ptr(); l != nil && !slices.Contains(supportedLocales, *l) {
		p.add("locale", problemInvalid)
	}
	if th := req.Theme.ptr(); th != nil && !slices.Contains(supportedThemes, *th) {
		p.add("theme", problemInvalid)
	}
	if !req.DisplayName.set && !req.Locale.set && !req.Theme.set {
		p.add("body", problemRequired)
	}
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	updated, err := s.Store.UpdateProfile(r.Context(), u.ID, store.Profile{
		DisplayName: name, Locale: req.Locale.ptr(), Theme: req.Theme.ptr(),
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserJSON(updated))
}
