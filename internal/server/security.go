package server

import (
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
	u, _ := currentUser(r)
	s.Logger.Info("sign-in protection changed", "max_login_attempts", n, "by_user_id", u.ID)
	writeJSON(w, http.StatusOK, securityJSON{MaxLoginAttempts: n})
}
