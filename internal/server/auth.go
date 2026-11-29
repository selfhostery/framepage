package server

import (
	"errors"
	"net/http"

	"framepage/internal/auth"
	"framepage/internal/store"
)

// userJSON is how an account is shown to clients.
type userJSON struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	// DisplayName is "" until the user sets a name.
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
	// Preferences follow the account to every device.
	Preferences preferencesJSON `json:"preferences"`
}

// preferencesJSON: Locale is nil until the user chooses a language (clients
// then use the browser's).
type preferencesJSON struct {
	Locale *string `json:"locale"`
	Theme  string  `json:"theme"`
}

func toUserJSON(u store.User) userJSON {
	return userJSON{
		ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Role: string(u.Role),
		Preferences: preferencesJSON{Locale: u.Locale, Theme: u.Theme},
	}
}

// GET /api/setup → {"needsSetup": true} while no administrator exists.
func (s *server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	has, err := s.Store.HasUsers(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"needsSetup": !has})
}

// credentialsRequest is the body of setup and sign-in.
type credentialsRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// POST /api/setup {email, password} → 201 + signed in.
// Works exactly once: afterwards 409 already_set_up.
func (s *server) handleSetup(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	// Answer "already set up" before validating or hashing: after the first
	// run this endpoint must cost nothing. CreateFirstAdmin below still
	// guards the race between two setups.
	has, err := s.Store.HasUsers(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if has {
		writeError(w, http.StatusConflict, "already_set_up", "the administrator already exists")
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
	u, err := s.Store.CreateFirstAdmin(r.Context(), email, hash)
	if errors.Is(err, store.ErrAlreadySetUp) {
		writeError(w, http.StatusConflict, "already_set_up", "the administrator already exists")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if err := s.startSession(w, r, u); err != nil {
		s.internalError(w, r, err)
		return
	}
	s.Logger.Info("administrator created", "user_id", u.ID)
	writeJSON(w, http.StatusCreated, toUserJSON(u))
}

// POST /api/auth/login {email, password} → 200 user + session cookie, or
// 401 invalid_credentials: the same answer, and about the same time, for an
// unknown e-mail and a wrong password; or 429 too_many_attempts + Retry-After
// while the e-mail or the client address is locked after too many failures
// (see security.go). The e-mail is not format-checked here.
func (s *server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	email := normalizeEmail(req.Email)
	if email == "" || req.Password == "" {
		p := problems{}
		if email == "" {
			p.add("email", problemRequired)
		}
		if req.Password == "" {
			p.add("password", problemRequired)
		}
		writeValidation(w, p)
		return
	}
	ctx := r.Context()
	now := s.Now()
	emailKey, ipKey := loginKeys(r, email)
	// Locked: refuse before any lookup or password work, even if the password is right.
	wait, err := s.Store.LoginLockRemaining(ctx, now, emailKey, ipKey)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if wait > 0 {
		writeTooManyAttempts(w, wait)
		return
	}
	u, err := s.Store.UserByEmail(ctx, email)
	known := err == nil
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.internalError(w, r, err)
		return
	}
	ok := false
	if known {
		ok, err = auth.VerifyPassword(ctx, req.Password, u.PasswordHash)
	} else {
		err = auth.BurnTime(ctx, req.Password)
	}
	if ctx.Err() != nil {
		return // the client went away while waiting for a derivation slot
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if !ok {
		// Unknown e-mails are counted like known ones.
		limit, err := s.Store.LoginMaxAttempts(ctx)
		if err == nil {
			err = s.Store.RecordLoginFailure(ctx, emailKey, limit, now)
		}
		if err == nil {
			err = s.Store.RecordLoginFailure(ctx, ipKey, limit*ipLimitFactor, now)
		}
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "wrong e-mail or password")
		return
	}
	// The e-mail counter starts over; the address counter does not (someone
	// else may be guessing from the same place).
	if err := s.Store.ClearLoginAttempts(ctx, emailKey); err != nil {
		s.internalError(w, r, err)
		return
	}
	if err := s.startSession(w, r, u); err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserJSON(u))
}

// POST /api/auth/logout → 204. Always succeeds, signed in or not. Ends only
// this browser's session; other sessions of the account stay.
func (s *server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		if err := s.Store.DeleteSession(r.Context(), auth.HashToken(c.Value)); err != nil {
			s.internalError(w, r, err)
			return
		}
	}
	clearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

// GET /api/auth/me → the signed-in user, or 401 unauthenticated.
func (s *server) handleMe(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	writeJSON(w, http.StatusOK, toUserJSON(u))
}
