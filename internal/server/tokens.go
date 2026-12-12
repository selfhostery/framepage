package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"framepage/internal/auth"
	"framepage/internal/store"
)

const tokenNameMax = 100

// defaultTokenDays is the expiry when a request leaves expiresInDays out.
const defaultTokenDays = 90

var tokenDays = []int{30, 90, 365}

// optionalDays tells "expiresInDays missing" (the default) from null (never
// expires) and a number.
type optionalDays struct {
	set, null, bad bool
	value          int
}

func (o *optionalDays) UnmarshalJSON(b []byte) error {
	// A fresh start for every value: with a repeated key the last one wins
	// whole, never mixed with what an earlier one set.
	*o = optionalDays{set: true}
	if string(b) == "null" {
		o.null = true
		return nil
	}
	if err := json.Unmarshal(b, &o.value); err != nil {
		o.bad = true // reported as a field problem, not a broken body
	}
	return nil
}

// accessTokenJSON is a token as the API lists it: never the token or its hash.
type accessTokenJSON struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Scopes     []string   `json:"scopes"`
	CreatedAt  time.Time  `json:"createdAt"`
	ExpiresAt  *time.Time `json:"expiresAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	Expired    bool       `json:"expired"`
}

func (s *server) tokenJSON(t store.AccessToken) accessTokenJSON {
	return accessTokenJSON{
		ID: t.ID, Name: t.Name, Scopes: t.Scopes, CreatedAt: t.CreatedAt, ExpiresAt: t.ExpiresAt, LastUsedAt: t.LastUsedAt,
		Expired: t.ExpiresAt != nil && !t.ExpiresAt.After(s.Now()),
	}
}

// GET /api/me/tokens → {"tokens": [...]}, newest first.
func (s *server) handleListTokens(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	list, err := s.Store.AccessTokens(r.Context(), u.ID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := make([]accessTokenJSON, 0, len(list))
	for _, t := range list {
		out = append(out, s.tokenJSON(t))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": out})
}

type createTokenRequest struct {
	Name          string       `json:"name"`
	Scopes        []string     `json:"scopes"`
	ExpiresInDays optionalDays `json:"expiresInDays"`
}

// POST /api/me/tokens {name, scopes, expiresInDays?} → 201 with the token,
// shown only in this answer.
func (s *server) handleCreateToken(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	var req createTokenRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	p := problems{}
	name := strings.TrimSpace(req.Name)
	switch {
	case name == "":
		p.add("name", problemRequired)
	case utf8.RuneCountInString(name) > tokenNameMax:
		p.add("name", problemTooLong)
	}
	scopes := slices.Clone(req.Scopes)
	slices.Sort(scopes)
	switch {
	case slices.Equal(scopes, []string{"read"}), slices.Equal(scopes, []string{"read", "write"}):
	default:
		p.add("scopes", problemInvalid)
	}
	days := defaultTokenDays
	switch d := req.ExpiresInDays; {
	case !d.set:
	case d.null:
		days = 0
	case d.bad || !slices.Contains(tokenDays, d.value):
		p.add("expiresInDays", problemInvalid)
	default:
		days = d.value
	}
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}

	now := s.Now()
	t := store.AccessToken{AccountID: u.ID, Name: name, Scopes: scopes, CreatedAt: now}
	if days > 0 {
		exp := now.AddDate(0, 0, days)
		t.ExpiresAt = &exp
	}
	token, hash, err := auth.NewAccessToken()
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	t, err = s.Store.CreateAccessToken(r.Context(), t, hash)
	if errors.Is(err, store.ErrTooManyTokens) {
		writeError(w, http.StatusConflict, "too_many_tokens", "you have "+strconv.Itoa(store.MaxAccessTokens)+" access tokens already; delete one first")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.Logger.Info("access token created", "account_id", u.ID, "token_id", t.ID)
	writeJSON(w, http.StatusCreated, struct {
		Token string `json:"token"`
		accessTokenJSON
	}{token, s.tokenJSON(t)})
}

// DELETE /api/me/tokens/{id} → 204.
func (s *server) handleDeleteToken(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "token_not_found", "no such access token")
		return
	}
	switch err = s.Store.DeleteAccessToken(r.Context(), u.ID, id); {
	case err == nil:
		s.Logger.Info("access token deleted", "account_id", u.ID, "token_id", id)
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "token_not_found", "no such access token")
	default:
		s.internalError(w, r, err)
	}
}

// accountByAccessToken is what the MCP endpoint uses to sign a request in: the
// account and the record (with its scopes) of a live token. An unknown,
// deleted or expired token is store.ErrNotFound, a token of a blocked account
// store.ErrBlocked. Using a token records the
// time (at most once an hour); a failure to record it never refuses the
// request.
func (s *server) accountByAccessToken(ctx context.Context, token string) (store.Account, store.AccessToken, error) {
	if !strings.HasPrefix(token, auth.AccessTokenPrefix) {
		return store.Account{}, store.AccessToken{}, store.ErrNotFound
	}
	now := s.Now()
	u, t, err := s.Store.AccountByAccessToken(ctx, auth.HashToken(token), now)
	if err != nil {
		return store.Account{}, store.AccessToken{}, err
	}
	if u.BlockedAt != nil {
		return store.Account{}, store.AccessToken{}, store.ErrBlocked // the token stays, it just doesn't work
	}
	if err := s.Store.TouchAccessToken(ctx, t.ID, now); err != nil {
		s.Logger.Warn("access token last-used not saved", "token_id", t.ID, "err", err)
	}
	return u, t, nil
}
