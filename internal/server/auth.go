package server

import (
	"context"
	"errors"
	"net/http"
	"time"
	"unicode/utf8"

	"framepage/internal/auth"
	"framepage/internal/store"
	"framepage/internal/version"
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

// setupStatusJSON is what every screen needs to know about the server before
// anything else; the web app asks for it once, when it starts.
type setupStatusJSON struct {
	NeedsSetup bool `json:"needsSetup"`
	// TMDB is true once the administrator has added a TMDB key: the footer then
	// shows the attribution TMDB's terms ask for. It says only whether a key is
	// set, never anything about the key.
	TMDB bool `json:"tmdb"`
	// Version is null unless the caller is signed in, as in /api/health.
	Version *string `json:"version"`
}

// GET /api/setup → {"needsSetup": true while no administrator exists,
// "tmdb": whether a TMDB key is set, "version": the build for a signed-in
// user, else null}. Public: the sign-in screens need it too.
func (s *server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	has, err := s.Store.HasUsers(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	// The footer's attribution must never keep the app from starting (and the
	// administrator from reaching the settings that can fix a damaged key):
	// if the key can't be read, TMDB isn't used either, so there is nothing to attribute.
	hasKey, err := s.movies.HasKey(r.Context())
	if err != nil {
		s.Logger.Error("setup status: reading the TMDB key failed", "err", err)
		hasKey = false
	}
	res := setupStatusJSON{NeedsSetup: !has, TMDB: hasKey}
	if _, ok := currentUser(r); ok {
		v := version.Version
		res.Version = &v
	}
	writeJSON(w, http.StatusOK, res)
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
	limit, err := s.Store.LoginMaxAttempts(ctx)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	// Count the attempt BEFORE checking the password, so that concurrent
	// requests can't all pass the lock check: at most N attempts per e-mail
	// (and 4×N per address) are ever checked. Locked: refused before any
	// lookup or password work, even if the password is right.
	if ok, err := s.Store.ReserveLoginAttempt(ctx, ipKey, limit*ipLimitFactor, now); err != nil || !ok {
		s.refuseLogin(w, r, err, now, ipKey)
		return
	}
	if ok, err := s.Store.ReserveLoginAttempt(ctx, emailKey, limit, now); err != nil || !ok {
		// Not checked, so not a failure from this address.
		if rerr := s.Store.ReleaseLoginAttempt(ctx, ipKey, limit*ipLimitFactor); rerr != nil && err == nil {
			err = rerr
		}
		s.refuseLogin(w, r, err, now, emailKey, ipKey)
		return
	}
	// An attempt that ends without an answer about the password (database
	// error, the client went away) was not a failure: give both back, also
	// when the request's context is already cancelled.
	release := func() {
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = s.Store.ReleaseLoginAttempt(cctx, emailKey, limit)
		_ = s.Store.ReleaseLoginAttempt(cctx, ipKey, limit*ipLimitFactor)
	}
	u, err := s.Store.UserByEmail(ctx, email)
	known := err == nil
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		release()
		s.internalError(w, r, err)
		return
	}
	ok := false
	switch {
	case utf8.RuneCountInString(req.Password) > passwordMax:
		// Longer than any password can be set: refuse without hashing it.
		// Counted and answered like a wrong password, so it reveals nothing.
		err = nil // (an unknown e-mail's "not found" is not a failure here)
	case known:
		ok, err = auth.VerifyPassword(ctx, req.Password, u.PasswordHash)
	default:
		err = auth.BurnTime(ctx, req.Password)
	}
	if ctx.Err() != nil {
		release()
		return // the client went away while waiting for a derivation slot
	}
	if err != nil {
		release()
		s.internalError(w, r, err)
		return
	}
	if !ok {
		// Already counted (unknown e-mails like known ones).
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "wrong e-mail or password")
		return
	}
	// Signed in: the e-mail counter starts over, and this attempt is given back
	// to the address (its other failures stay: someone else may be guessing
	// from the same place).
	if err := s.Store.ClearLoginAttempts(ctx, emailKey); err != nil {
		s.internalError(w, r, err)
		return
	}
	if err := s.Store.ReleaseLoginAttempt(ctx, ipKey, limit*ipLimitFactor); err != nil {
		s.internalError(w, r, err)
		return
	}
	if err := s.startSession(w, r, u); err != nil {
		if errors.Is(err, store.ErrPasswordChanged) {
			// The password was reset while this one was being checked.
			writeError(w, http.StatusUnauthorized, "invalid_credentials", "wrong e-mail or password")
			return
		}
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

// GET /api/me → the signed-in user, or 401 unauthenticated.
func (s *server) handleMe(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	writeJSON(w, http.StatusOK, toUserJSON(u))
}

// refuseLogin answers a sign-in that was not let through: 500 on a database
// error, otherwise 429 with the time left on the longest lock of keys.
func (s *server) refuseLogin(w http.ResponseWriter, r *http.Request, err error, now time.Time, keys ...string) {
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	wait, err := s.Store.LoginLockRemaining(r.Context(), now, keys...)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeTooManyAttempts(w, wait)
}
