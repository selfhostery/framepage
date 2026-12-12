package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"framepage/internal/auth"
	"framepage/internal/store"
)

// passwordResetLifetime is how long a reset link the administrator makes works.
const passwordResetLifetime = 24 * time.Hour

// adminUserJSON is an account as the administrator's list of users shows it.
type adminAccountJSON struct {
	ID          int64     `json:"id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"displayName"`
	Role        string    `json:"role"`
	CreatedAt   time.Time `json:"createdAt"`
	// LastSignInAt is null when the account hasn't signed in since the server
	// started recording it.
	LastSignInAt *time.Time `json:"lastSignInAt"`
	// Titles is how many titles are in the user's library.
	Titles int `json:"titles"`
	// BlockedAt is when the account was blocked; null = not blocked.
	BlockedAt *time.Time `json:"blockedAt"`
}

// GET /api/admin/accounts?q=…&offset=0&limit=50 → {"total": N, "accounts": [...]}:
// every account, newest first, optionally narrowed by a part of the e-mail or
// the name.
func (s *server) handleAdminAccounts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, limit, ok := pageParams(w, q.Get("offset"), q.Get("limit"))
	if !ok {
		return
	}
	accounts, total, err := s.Store.AccountsPage(r.Context(), strings.TrimSpace(q.Get("q")), offset, limit)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := make([]adminAccountJSON, 0, len(accounts))
	for _, u := range accounts {
		out = append(out, adminAccountJSON{
			ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Role: string(u.Role),
			CreatedAt: u.CreatedAt, LastSignInAt: u.LastSignInAt, Titles: u.Titles, BlockedAt: u.BlockedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": total, "accounts": out})
}

// accountIDParam reads {id}; on a bad one it answers 404 account_not_found.
func accountIDParam(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "account_not_found", "no such account")
		return 0, false
	}
	return id, true
}

// DELETE /api/admin/accounts/{id} → 204: the account and everything only it has
// (library, ratings, posters, progress, sessions, tokens) are deleted; the
// shared catalog stays. 422 cannot_delete_self for the administrator's own
// account and last_admin for the only administrator.
func (s *server) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	me, _ := currentAccount(r)
	id, ok := accountIDParam(w, r)
	if !ok {
		return
	}
	if id == me.ID {
		writeError(w, http.StatusUnprocessableEntity, "cannot_delete_self", "you can't delete your own account")
		return
	}
	switch err := s.Store.DeleteAccount(r.Context(), id); {
	case err == nil:
		s.Logger.Info("account deleted", "account_id", id, "by", me.ID)
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "account_not_found", "no such account")
	case errors.Is(err, store.ErrLastAdmin):
		writeError(w, http.StatusUnprocessableEntity, "last_admin", "the only administrator can't be deleted")
	default:
		s.internalError(w, r, err)
	}
}

// POST /api/admin/accounts/{id}/block → 204: the account can't sign in and its
// access tokens are refused until it is unblocked; every session of the
// account is deleted at once. Its data stays. Blocking a blocked account
// changes nothing. 403 cannot_block_admin for an administrator (the
// administrator's own account included), 404 account_not_found.
func (s *server) handleBlockAccount(w http.ResponseWriter, r *http.Request) {
	me, _ := currentAccount(r)
	id, ok := accountIDParam(w, r)
	if !ok {
		return
	}
	if id == me.ID {
		writeError(w, http.StatusForbidden, "cannot_block_admin", "administrators can't be blocked")
		return
	}
	switch err := s.Store.BlockAccount(r.Context(), id, s.Now()); {
	case err == nil:
		s.Logger.Info("account blocked", "account_id", id, "by", me.ID)
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "account_not_found", "no such account")
	case errors.Is(err, store.ErrAdminProtected):
		writeError(w, http.StatusForbidden, "cannot_block_admin", "administrators can't be blocked")
	default:
		s.internalError(w, r, err)
	}
}

// POST /api/admin/accounts/{id}/unblock → 204: the account can sign in again and
// its access tokens work again. Unblocking an account that isn't blocked
// changes nothing. 404 account_not_found.
func (s *server) handleUnblockAccount(w http.ResponseWriter, r *http.Request) {
	me, _ := currentAccount(r)
	id, ok := accountIDParam(w, r)
	if !ok {
		return
	}
	switch err := s.Store.UnblockAccount(r.Context(), id); {
	case err == nil:
		s.Logger.Info("account unblocked", "account_id", id, "by", me.ID)
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "account_not_found", "no such account")
	default:
		s.internalError(w, r, err)
	}
}

// POST /api/admin/accounts/{id}/password-reset → 201 {"token", "expiresAt"}: a
// one-time link for the user to set a new password, valid for 24 hours. The
// token is in this answer only (the database keeps its SHA-256); a new link
// replaces the user's earlier one.
func (s *server) handleCreatePasswordReset(w http.ResponseWriter, r *http.Request) {
	me, _ := currentAccount(r)
	id, ok := accountIDParam(w, r)
	if !ok {
		return
	}
	token, hash, err := auth.NewSessionToken()
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	now := s.Now()
	expires := now.Add(passwordResetLifetime)
	switch err := s.Store.CreatePasswordReset(r.Context(), id, hash, now, expires); {
	case err == nil:
		s.Logger.Info("password reset link created", "account_id", id, "by", me.ID)
		writeJSON(w, http.StatusCreated, map[string]any{"token": token, "expiresAt": expires.UTC()})
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "account_not_found", "no such account")
	default:
		s.internalError(w, r, err)
	}
}

// resetGate counts a use of a reset link against the client address, like a
// failed sign-in (the same counter and limit): a link that doesn't work stays
// counted, one that works is given back with release. ok is false when the
// answer (429 or 500) has been written.
func (s *server) resetGate(w http.ResponseWriter, r *http.Request) (release func(), ok bool) {
	ctx := r.Context()
	now := s.Now()
	_, ipKey := loginKeys(r, "")
	limit, err := s.Store.LoginMaxAttempts(ctx)
	if err != nil {
		s.internalError(w, r, err)
		return nil, false
	}
	if ok, err := s.Store.ReserveLoginAttempt(ctx, ipKey, limit*ipLimitFactor, now); err != nil || !ok {
		s.refuseLogin(w, r, err, now, ipKey)
		return nil, false
	}
	return func() {
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = s.Store.ReleaseLoginAttempt(cctx, ipKey, limit*ipLimitFactor)
	}, true
}

func writeResetLinkInvalid(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "reset_link_invalid", "the link is wrong, expired or already used")
}

// POST /api/password-reset/check {"token"} → 200 {"email"} for a link that
// works, so the page can say whose password is set; 404 reset_link_invalid
// otherwise. Public: the token is the proof. The token travels in the body,
// not the address, so it stays out of logs.
func (s *server) handleCheckPasswordReset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	release, ok := s.resetGate(w, r)
	if !ok {
		return
	}
	if req.Token == "" || len(req.Token) > 100 {
		writeResetLinkInvalid(w) // counted, like any link that doesn't work
		return
	}
	u, err := s.Store.AccountByPasswordReset(r.Context(), auth.HashToken(req.Token), s.Now())
	switch {
	case err == nil:
		release()
		writeJSON(w, http.StatusOK, map[string]string{"email": u.Email})
	case errors.Is(err, store.ErrNotFound):
		writeResetLinkInvalid(w)
	default:
		release()
		s.internalError(w, r, err)
	}
}

// POST /api/password-reset {"token", "password"} → 204: the new password is
// set, the link stops working, and every session and access token of the
// account is revoked (the user signs in again with the new password).
// 422 for a password that breaks the rules, 404 reset_link_invalid for a
// wrong, expired, replaced or used link. Public: the token is the proof.
func (s *server) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if p := checkPassword(req.Password); p != "" {
		writeValidation(w, problems{"password": p})
		return
	}
	release, ok := s.resetGate(w, r)
	if !ok {
		return
	}
	if req.Token == "" || len(req.Token) > 100 {
		writeResetLinkInvalid(w) // counted, like any link that doesn't work
		return
	}
	ctx := r.Context()
	hash := auth.HashToken(req.Token)
	// Check the link before hashing the password: a wrong link costs nothing.
	if _, err := s.Store.AccountByPasswordReset(ctx, hash, s.Now()); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeResetLinkInvalid(w)
			return
		}
		release()
		s.internalError(w, r, err)
		return
	}
	release()
	pw, err := auth.HashPassword(ctx, req.Password)
	if ctx.Err() != nil {
		return // the client went away while waiting for a derivation slot
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	// The link is used up here, in the same transaction that sets the
	// password: of two requests with one link only one succeeds.
	u, err := s.Store.ResetPassword(ctx, hash, pw, s.Now())
	switch {
	case err == nil:
		s.Logger.Info("password reset", "account_id", u.ID)
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, store.ErrNotFound):
		writeResetLinkInvalid(w)
	default:
		s.internalError(w, r, err)
	}
}
