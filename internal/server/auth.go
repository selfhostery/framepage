package server

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"framepage/internal/auth"
	"framepage/internal/store"
	"framepage/internal/version"
)

// accountJSON is how an account is shown to clients.
type accountJSON struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	// DisplayName is "" until the user sets a name.
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
	// Preferences follow the account to every device.
	Preferences preferencesJSON `json:"preferences"`
	// LibraryTypes are the types of titles the user's library holds (never
	// empty); clients hide the user's own lists and suggestions of the others.
	LibraryTypes []string `json:"libraryTypes"`
	// LibraryTypesChosen is false until the user has answered "What will your
	// library hold?" (clients ask it before anything else).
	LibraryTypesChosen bool `json:"libraryTypesChosen"`
}

// preferencesJSON: Locale is nil until the user chooses a language (clients
// then use the browser's). AdminView is true while an administrator sees the
// administration in clients; always false for an ordinary user.
type preferencesJSON struct {
	Locale    *string `json:"locale"`
	Theme     string  `json:"theme"`
	AdminView bool    `json:"adminView"`
}

func toAccountJSON(u store.Account) accountJSON {
	return accountJSON{
		ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Role: string(u.Role),
		Preferences:  preferencesJSON{Locale: u.Locale, Theme: u.Theme, AdminView: u.Role == store.RoleAdmin && u.AdminView},
		LibraryTypes: nonNil(u.LibraryTypes), LibraryTypesChosen: u.LibraryTypesChosen,
	}
}

// setupStatusJSON is what every screen needs to know about the server before
// anything else; the web app asks for it once, when it starts.
type setupStatusJSON struct {
	NeedsSetup bool `json:"needsSetup"`
	// Version is null unless the caller is signed in, as in /api/health.
	Version *string `json:"version"`
}

// GET /api/setup → {"needsSetup": true while no administrator exists,
// "version": the build for a signed-in user, else null}. Public: the sign-in
// screens need it too.
func (s *server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	has, err := s.Store.HasAccounts(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	res := setupStatusJSON{NeedsSetup: !has}
	if _, ok := currentAccount(r); ok {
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
	has, err := s.Store.HasAccounts(r.Context())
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
	s.Logger.Info("administrator created", "account_id", u.ID)
	writeJSON(w, http.StatusCreated, toAccountJSON(u))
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
	p := problems{}
	email := checkSignInFields(p, req)
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	u, ok := s.checkSignIn(w, r, email, req.Password)
	if !ok {
		return
	}
	if err := s.startSession(w, r, u); err != nil {
		s.sessionRefused(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAccountJSON(u))
}

// deviceLoginRequest is the body of an app's sign-in.
type deviceLoginRequest struct {
	Email      string `json:"email"`
	Password   string `json:"password"`
	DeviceName string `json:"deviceName"`
}

// deviceSessionJSON answers an app's sign-in: the session's key, which the
// app sends as "Authorization: Bearer <token>", is shown only here.
type deviceSessionJSON struct {
	Token     string      `json:"token"`
	ExpiresAt time.Time   `json:"expiresAt"`
	Account   accountJSON `json:"account"`
}

// POST /api/auth/sessions {email, password, deviceName} → 201 {token,
// expiresAt, user}: the sign-in of an app (Android). It is the sign-in of
// POST /api/auth/login (the same checks, answers and sign-in protection) and
// creates the same session, but returns its key instead of setting a cookie.
// The device's name is checked before the attempt is counted.
func (s *server) handleDeviceLogin(w http.ResponseWriter, r *http.Request) {
	var req deviceLoginRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	p := problems{}
	email := checkSignInFields(p, credentialsRequest{Email: req.Email, Password: req.Password})
	device := strings.TrimSpace(req.DeviceName)
	p.add("deviceName", checkDeviceName(device))
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	u, ok := s.checkSignIn(w, r, email, req.Password)
	if !ok {
		return
	}
	token, expires, err := s.startDeviceSession(r, u, device)
	if err != nil {
		s.sessionRefused(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, deviceSessionJSON{Token: token, ExpiresAt: expires.UTC(), Account: toAccountJSON(u)})
}

// checkSignInFields adds "required" for a missing e-mail or password and
// returns the e-mail normalized. The e-mail is not format-checked on sign-in.
func checkSignInFields(p problems, req credentialsRequest) string {
	email := normalizeEmail(req.Email)
	if email == "" {
		p.add("email", problemRequired)
	}
	if req.Password == "" {
		p.add("password", problemRequired)
	}
	return email
}

// sessionRefused answers a sign-in whose session could not be created.
func (s *server) sessionRefused(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrBlocked):
		writeAccountBlocked(w) // blocked while this sign-in was under way
	case errors.Is(err, store.ErrPasswordChanged):
		// The password was reset while this one was being checked.
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "wrong e-mail or password")
	default:
		s.internalError(w, r, err)
	}
}

// checkSignIn checks the e-mail and password of a sign-in under the sign-in
// protection and returns the account, or answers the request itself and
// returns false: 401 invalid_credentials, 403 account_blocked (only after the
// right password), 429 too_many_attempts or an error.
func (s *server) checkSignIn(w http.ResponseWriter, r *http.Request, email, password string) (store.Account, bool) {
	ctx := r.Context()
	// Counted before the password is checked; refused at once while locked.
	attempt, ok := s.reserveSignInAttempt(w, r, email)
	if !ok {
		return store.Account{}, false
	}
	u, err := s.Store.AccountByEmail(ctx, email)
	known := err == nil
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		attempt.giveBack()
		s.internalError(w, r, err)
		return store.Account{}, false
	}
	ok = false
	switch {
	case utf8.RuneCountInString(password) > passwordMax:
		// Longer than any password can be set: refuse without hashing it.
		// Counted and answered like a wrong password, so it reveals nothing.
		err = nil // (an unknown e-mail's "not found" is not a failure here)
	case known:
		ok, err = auth.VerifyPassword(ctx, password, u.PasswordHash)
	default:
		err = auth.BurnTime(ctx, password)
	}
	if ctx.Err() != nil {
		attempt.giveBack()
		return store.Account{}, false // the client went away while waiting for a derivation slot
	}
	if err != nil {
		attempt.giveBack()
		s.internalError(w, r, err)
		return store.Account{}, false
	}
	if !ok {
		// Already counted (unknown e-mails like known ones).
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "wrong e-mail or password")
		return store.Account{}, false
	}
	// The password was right, so now (and only now) the account may say it is
	// blocked: a wrong password gets the usual answer and reveals nothing about
	// the account. The attempt counts as a success, like a sign-in.
	if err := attempt.succeeded(); err != nil {
		s.internalError(w, r, err)
		return store.Account{}, false
	}
	if u.BlockedAt != nil {
		writeAccountBlocked(w)
		return store.Account{}, false
	}
	return u, true
}

func writeAccountBlocked(w http.ResponseWriter) {
	writeError(w, http.StatusForbidden, "account_blocked", "this account is blocked; contact the administrator")
}

// POST /api/auth/logout → 204. Always succeeds, signed in or not. Ends only
// this browser's session, or with an "Authorization: Bearer" key only that
// app's session (the cookie is then left alone); other sessions of the
// account stay.
func (s *server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if token, ok := bearerToken(r); ok {
		if err := s.Store.DeleteSession(r.Context(), auth.HashToken(token)); err != nil {
			s.internalError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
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
	u, _ := currentAccount(r)
	writeJSON(w, http.StatusOK, toAccountJSON(u))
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
