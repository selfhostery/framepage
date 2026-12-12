package server

import (
	"context"
	"math"
	"net"
	"net/http"
	"strconv"
	"time"

	"framepage/internal/store"
)

// Sign-in protection. After the administrator's limit of failed attempts for
// one e-mail within store.LoginWindow, sign-in for that e-mail is locked for
// store.LoginLockDuration. One client address gets ipLimitFactor times as many
// failures, which stops trying many e-mails from one place without bothering
// a family behind one router much.
const ipLimitFactor = 4

// loginKeys are the counters of one sign-in attempt. The e-mail key is used
// for unknown e-mails too, so the answer never reveals whether an account exists.
func loginKeys(r *http.Request, email string) (emailKey, ipKey string) {
	if len(email) > emailMax {
		email = email[:emailMax] // the counter key stays short whatever is sent
	}
	// X-Forwarded-For is deliberately ignored: anyone can send it.
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return "email:" + email, "ip:" + host
}

// writeTooManyAttempts answers 429 too_many_attempts with the wait in seconds,
// rounded up, in the body (retryAfter) and in the Retry-After header.
func writeTooManyAttempts(w http.ResponseWriter, wait time.Duration) {
	secs := int(math.Ceil(wait.Seconds()))
	if secs < 1 {
		secs = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	writeJSON(w, http.StatusTooManyRequests, apiError{Error: errorBody{
		Code: "too_many_attempts", Message: "too many failed attempts; try again later", RetryAfter: secs,
	}})
}

type securityJSON struct {
	MaxLoginAttempts int `json:"maxLoginAttempts"`
}

// GET /api/admin/security → {"maxLoginAttempts": N}.
func (s *server) handleGetSecurity(w http.ResponseWriter, r *http.Request) {
	n, err := s.Store.LoginMaxAttempts(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, securityJSON{MaxLoginAttempts: n})
}

// PUT /api/admin/security {"maxLoginAttempts": N} → 200 {"maxLoginAttempts": N}.
// N is an integer from 3 to 20; anything else is 422 on fields.maxLoginAttempts
// (required when missing, invalid otherwise). It applies from the next attempt.
func (s *server) handleSetSecurity(w http.ResponseWriter, r *http.Request) {
	var req struct {
		// any, so that "5" and 5.5 reach our check (422) instead of failing as bad JSON.
		MaxLoginAttempts any `json:"maxLoginAttempts"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.MaxLoginAttempts == nil {
		writeValidation(w, problems{"maxLoginAttempts": problemRequired})
		return
	}
	f, isNumber := req.MaxLoginAttempts.(float64)
	if !isNumber || f != math.Trunc(f) || f < store.MinLoginMaxAttempts || f > store.MaxLoginMaxAttempts {
		writeValidation(w, problems{"maxLoginAttempts": problemInvalid})
		return
	}
	n := int(f)
	if err := s.Store.SetLoginMaxAttempts(r.Context(), n); err != nil {
		s.internalError(w, r, err)
		return
	}
	u, _ := currentAccount(r)
	s.Logger.Info("sign-in protection changed", "max_login_attempts", n, "by_user_id", u.ID)
	writeJSON(w, http.StatusOK, securityJSON{MaxLoginAttempts: n})
}

// signInAttempt is one password check counted by sign-in protection: the
// sign-in itself and the check of the current password when it is changed.
type signInAttempt struct {
	s               *server
	ctx             context.Context
	emailKey, ipKey string
	limit           int
}

// reserveSignInAttempt counts an attempt for email and the client address
// BEFORE its password is checked, so that concurrent requests can't all pass
// the lock check: at most N attempts per e-mail (and 4×N per address) are ever
// checked. Locked: the answer (429, or 500) is written and ok is false; the
// password must then not be looked at, even if it is right.
func (s *server) reserveSignInAttempt(w http.ResponseWriter, r *http.Request, email string) (a *signInAttempt, ok bool) {
	ctx := r.Context()
	now := s.Now()
	emailKey, ipKey := loginKeys(r, email)
	limit, err := s.Store.LoginMaxAttempts(ctx)
	if err != nil {
		s.internalError(w, r, err)
		return nil, false
	}
	if ok, err := s.Store.ReserveLoginAttempt(ctx, ipKey, limit*ipLimitFactor, now); err != nil || !ok {
		s.refuseLogin(w, r, err, now, ipKey)
		return nil, false
	}
	if ok, err := s.Store.ReserveLoginAttempt(ctx, emailKey, limit, now); err != nil || !ok {
		// Not checked, so not a failure from this address: given back also
		// when the request's context is already cancelled.
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		rerr := s.Store.ReleaseLoginAttempt(cctx, ipKey, limit*ipLimitFactor)
		cancel()
		if rerr != nil && err == nil {
			err = rerr
		}
		s.refuseLogin(w, r, err, now, emailKey, ipKey)
		return nil, false
	}
	return &signInAttempt{s: s, ctx: ctx, emailKey: emailKey, ipKey: ipKey, limit: limit}, true
}

// giveBack: the attempt ended without an answer about the password (database
// error, the client went away), so it was not a failure. Also works when the
// request's context is already cancelled.
func (a *signInAttempt) giveBack() {
	cctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 5*time.Second)
	defer cancel()
	_ = a.s.Store.ReleaseLoginAttempt(cctx, a.emailKey, a.limit)
	_ = a.s.Store.ReleaseLoginAttempt(cctx, a.ipKey, a.limit*ipLimitFactor)
}

// succeeded: the password was right. The e-mail counter starts over, and this
// attempt is given back to the address (its other failures stay: someone else
// may be guessing from the same place). A wrong password needs nothing: it is
// already counted.
// Also done when the request's context is cancelled by now: the right
// password must not leave the e-mail locked.
func (a *signInAttempt) succeeded() error {
	cctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 5*time.Second)
	defer cancel()
	if err := a.s.Store.ClearLoginAttempts(cctx, a.emailKey); err != nil {
		return err
	}
	return a.s.Store.ReleaseLoginAttempt(cctx, a.ipKey, a.limit*ipLimitFactor)
}
