package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"framepage/internal/auth"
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

// optBool is a true or false that may be left out; an explicit null is told
// from "not sent" (refused, like optString).
type optBool struct {
	set, null bool
	value     bool
}

func (o *optBool) UnmarshalJSON(b []byte) error {
	o.set = true
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		o.null = true
		return nil
	}
	return json.Unmarshal(b, &o.value)
}

// optStrings is a list of strings that may be left out; an explicit null is
// told from "not sent" (refused, like optString).
type optStrings struct {
	set, null bool
	value     []string
}

func (o *optStrings) UnmarshalJSON(b []byte) error {
	o.set = true
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		o.null = true
		return nil
	}
	return json.Unmarshal(b, &o.value)
}

// comingTypes are the types of titles that are planned but a library can't hold
// yet: asking for one is not_allowed rather than invalid.
var comingTypes = []string{"manga", "book"}

// checkLibraryTypes validates the library types sent: at least one, each a
// type a library can hold today. It answers them once each, in
// store.TitleTypes' order, and the problem ("" when none).
func checkLibraryTypes(o optStrings) ([]string, string) {
	if o.null {
		return nil, problemInvalid
	}
	if len(o.value) == 0 {
		return nil, problemRequired // the last type can't be turned off
	}
	problem := ""
	for _, typ := range o.value {
		switch {
		case slices.Contains(store.TitleTypes, typ):
		case slices.Contains(comingTypes, typ):
			if problem == "" {
				problem = problemNotAllowed
			}
		default:
			problem = problemInvalid
		}
	}
	if problem != "" {
		return nil, problem
	}
	var types []string
	for _, typ := range store.TitleTypes {
		if slices.Contains(o.value, typ) {
			types = append(types, typ)
		}
	}
	return types, ""
}

type updateMeRequest struct {
	// DisplayName: "" clears it (the UI then shows the e-mail).
	DisplayName optString `json:"displayName"`
	Locale      optString `json:"locale"`
	Theme       optString `json:"theme"`
	// AdminView: whether an administrator's clients show the administration;
	// only for administrators.
	AdminView optBool `json:"adminView"`
	// LibraryTypes replace the user's library types and mark the choice made.
	LibraryTypes optStrings `json:"libraryTypes"`
}

// PATCH /api/me {displayName?, locale?, theme?, adminView?, libraryTypes?} → 200 user.
// Only the fields sent are changed.
func (s *server) handleUpdateMe(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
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
	var adminView *bool
	switch {
	case !req.AdminView.set:
	case req.AdminView.null:
		p.add("adminView", problemInvalid)
	case u.Role != store.RoleAdmin:
		// Only an administrator has an administration to show or hide.
		p.add("adminView", problemNotAllowed)
	default:
		adminView = &req.AdminView.value
	}
	var types []string
	if req.LibraryTypes.set {
		var problem string
		types, problem = checkLibraryTypes(req.LibraryTypes)
		p.add("libraryTypes", problem)
	}
	if !req.DisplayName.set && !req.Locale.set && !req.Theme.set && !req.AdminView.set && !req.LibraryTypes.set {
		p.add("body", problemRequired)
	}
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	updated, err := s.Store.UpdateProfile(r.Context(), u.ID, store.Profile{
		DisplayName: name, Locale: req.Locale.ptr(), Theme: req.Theme.ptr(), AdminView: adminView, LibraryTypes: types,
	})
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAccountJSON(updated))
}

// POST /api/me/password {currentPassword, newPassword} → 204: the password is
// replaced, the session that asked (a browser's or an app's) stays, every
// other session of the account ends, and access tokens are kept. 422
// validation_failed with fields.newPassword for a password that breaks the
// rules (not counted as an attempt), and with fields.currentPassword
// "invalid" for a wrong current password. The check of
// the current password is protected like a sign-in (the same counters and
// limit, by the account's e-mail and the client address): 429
// too_many_attempts while locked, even when the password is right.
func (s *server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	var req struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	p := problems{}
	if req.CurrentPassword == "" {
		p.add("currentPassword", problemRequired)
	}
	p.add("newPassword", checkPassword(req.NewPassword))
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	// The session to keep: the one requireAccount let the request in by (this
	// browser's cookie or the app's Bearer key).
	keep, ok := currentSession(r)
	if !ok {
		s.internalError(w, r, errors.New("password change without a session"))
		return
	}
	ctx := r.Context()
	var err error
	attempt, ok := s.reserveSignInAttempt(w, r, u.Email)
	if !ok {
		return
	}
	right := false
	if utf8.RuneCountInString(req.CurrentPassword) <= passwordMax {
		right, err = auth.VerifyPassword(ctx, req.CurrentPassword, u.PasswordHash)
	} // longer than any password can be: wrong, without hashing it
	if ctx.Err() != nil {
		attempt.giveBack()
		return // the client went away while waiting for a derivation slot
	}
	if err != nil {
		attempt.giveBack()
		s.internalError(w, r, err)
		return
	}
	if !right {
		writeValidation(w, problems{"currentPassword": problemInvalid}) // already counted
		return
	}
	if err := attempt.succeeded(); err != nil {
		s.internalError(w, r, err)
		return
	}
	hash, err := auth.HashPassword(ctx, req.NewPassword)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	switch err := s.Store.ChangePassword(ctx, u.ID, u.PasswordHash, hash, keep, s.Now()); {
	case err == nil:
		s.Logger.Info("password changed", "account_id", u.ID)
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, store.ErrNotFound):
		// The session that asked ended meanwhile (signed out, blocked). A
		// cookie is left alone: this browser may hold a newer session by now.
		writeError(w, http.StatusUnauthorized, "unauthenticated", "sign in first")
	case errors.Is(err, store.ErrPasswordChanged):
		// Changed (or reset) meanwhile: the password checked is no longer the current one.
		writeValidation(w, problems{"currentPassword": problemInvalid})
	default:
		s.internalError(w, r, err)
	}
}
