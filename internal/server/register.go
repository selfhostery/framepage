package server

import (
	"errors"
	"net/http"

	"framepage/internal/auth"
	"framepage/internal/store"
)

type registrationJSON struct {
	Open bool `json:"open"`
}

// GET /api/registration → {"open": bool}. Public: the sign-in page uses it
// to decide whether to show the sign-up link.
func (s *server) handleRegistrationStatus(w http.ResponseWriter, r *http.Request) {
	open, err := s.Store.RegistrationOpen(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, registrationJSON{Open: open})
}

// PUT /api/admin/registration {"open": bool} → 200 {"open": bool}. Administrators only.
func (s *server) handleSetRegistration(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Open *bool `json:"open"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Open == nil {
		writeValidation(w, problems{"open": problemRequired})
		return
	}
	if err := s.Store.SetRegistrationOpen(r.Context(), *req.Open); err != nil {
		s.internalError(w, r, err)
		return
	}
	u, _ := currentAccount(r)
	s.Logger.Info("registration changed", "open", *req.Open, "by_user_id", u.ID)
	writeJSON(w, http.StatusOK, registrationJSON{Open: *req.Open})
}

// POST /api/register {email, password} → 201 user + signed in. The new
// account is always a regular user. 403 registration_closed while the
// administrator keeps sign-up closed; 422 with fields.email = "taken" when
// the e-mail is in use.
func (s *server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	// Refuse before validating or hashing: while closed this costs nothing.
	open, err := s.Store.RegistrationOpen(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if !open {
		writeError(w, http.StatusForbidden, "registration_closed", "registration is closed")
		return
	}
	email := normalizeEmail(req.Email)
	p := problems{}
	p.add("email", checkEmail(email))
	p.add("password", checkPassword(req.Password))
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	hash, err := auth.HashPassword(r.Context(), req.Password)
	if r.Context().Err() != nil {
		return // the client went away while waiting for a derivation slot
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	// RegisterAccount checks the switch again in the same statement: closing
	// registration also stops sign-ups that passed the check above.
	u, err := s.Store.RegisterAccount(r.Context(), email, hash)
	if errors.Is(err, store.ErrRegistrationClosed) {
		writeError(w, http.StatusForbidden, "registration_closed", "registration is closed")
		return
	}
	if errors.Is(err, store.ErrEmailTaken) {
		writeValidation(w, problems{"email": problemTaken})
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if err := s.startSession(w, r, u); err != nil {
		if errors.Is(err, store.ErrBlocked) {
			writeAccountBlocked(w) // blocked between the sign-up and its first session
			return
		}
		s.internalError(w, r, err)
		return
	}
	s.Logger.Info("account registered", "account_id", u.ID)
	writeJSON(w, http.StatusCreated, toAccountJSON(u))
}
