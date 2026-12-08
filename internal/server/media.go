package server

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"framepage/internal/media"
	"framepage/internal/store"
)

// The user's media servers (Settings → Media servers): linking a Plex account
// with a plex.tv PIN, the servers and libraries it can open, disconnecting.
// Tokens never appear in an answer; GET reads only the database.

type mediaLibraryJSON struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Type  string `json:"type"`
}

type mediaConnectionJSON struct {
	Secure bool   `json:"secure"`
	Type   string `json:"type"`
}

type mediaServerJSON struct {
	ID         int64                `json:"id"`
	Kind       string               `json:"kind"`
	Name       string               `json:"name"`
	Owned      bool                 `json:"owned"`
	Connection *mediaConnectionJSON `json:"connection"`
	CheckedAt  time.Time            `json:"checkedAt"`
	Error      *string              `json:"error"`
	Libraries  []mediaLibraryJSON   `json:"libraries"`
}

type mediaAccountJSON struct {
	ID        int64             `json:"id"`
	Kind      string            `json:"kind"`
	Name      string            `json:"name"`
	Link      string            `json:"link"`
	State     string            `json:"state"`
	LinkedAt  *time.Time        `json:"linkedAt"`
	CheckedAt *time.Time        `json:"checkedAt"`
	Error     *string           `json:"error"`
	Servers   []mediaServerJSON `json:"servers"`
}

func nullString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func toMediaAccountsJSON(accounts []store.MediaAccount) []mediaAccountJSON {
	out := make([]mediaAccountJSON, 0, len(accounts))
	for _, a := range accounts {
		j := mediaAccountJSON{ID: a.ID, Kind: a.Kind, Name: a.Name, Link: a.Link, State: a.State,
			LinkedAt: a.DecidedAt, CheckedAt: a.CheckedAt, Error: nullString(a.Error), Servers: []mediaServerJSON{}}
		for _, sv := range a.Servers {
			sj := mediaServerJSON{ID: sv.ID, Kind: sv.Kind, Name: sv.Name, Owned: sv.Owned, CheckedAt: sv.CheckedAt,
				Error: nullString(sv.Error), Libraries: []mediaLibraryJSON{}}
			if sv.Connection != "" {
				// Only whether it is https and where it is: the address itself stays on the server.
				u, _ := url.Parse(sv.Connection)
				sj.Connection = &mediaConnectionJSON{Secure: u != nil && u.Scheme == "https", Type: sv.ConnectionType}
			}
			for _, l := range sv.Libraries {
				sj.Libraries = append(sj.Libraries, mediaLibraryJSON{Key: l.Key, Title: l.Title, Type: l.Type})
			}
			j.Servers = append(j.Servers, sj)
		}
		out = append(out, j)
	}
	return out
}

func (s *server) writeMediaAccounts(w http.ResponseWriter, r *http.Request, userID int64) {
	accounts, err := s.media.Accounts(r.Context(), userID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": toMediaAccountsJSON(accounts)})
}

// GET /api/me/media → {accounts: [...]}: the user's links with the servers and
// libraries each can open, from the database only.
func (s *server) handleMedia(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	s.writeMediaAccounts(w, r, u.ID)
}

// mediaError answers the errors of plex.tv and of a sign-in.
func (s *server) mediaError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, media.ErrPINNotFound):
		writeError(w, http.StatusNotFound, "pin_not_found", "no such Plex sign-in")
	case errors.Is(err, media.ErrPINExpired):
		writeError(w, http.StatusGone, "pin_expired", "the Plex sign-in expired; start again")
	case errors.Is(err, media.ErrAccountTaken):
		writeError(w, http.StatusConflict, "plex_account_taken", "this Plex account is linked to another user")
	case errors.Is(err, media.ErrNotFound):
		writeError(w, http.StatusNotFound, "media_account_not_found", "no such media account")
	case errors.Is(err, media.ErrUnavailable), errors.Is(err, media.ErrTokenInvalid), errors.Is(err, context.DeadlineExceeded):
		s.Logger.Warn("plex.tv request failed", "err", err) // errors never carry a token
		writeError(w, http.StatusBadGateway, "plex_unavailable", "plex.tv is not reachable right now")
	default:
		s.internalError(w, r, err)
	}
}

// POST /api/me/media/plex/pin → 201 {id, authUrl, expiresAt}: starts a
// sign-in to Plex. The user opens authUrl (plex.tv) and allows Framepage;
// the web app then checks the sign-in by its id.
func (s *server) handleStartPlexPIN(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	p, err := s.media.StartPIN(r.Context(), u.ID)
	if err != nil {
		s.mediaError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": p.ID, "authUrl": p.AuthURL, "expiresAt": p.ExpiresAt.UTC()})
}

// POST /api/me/media/plex/pin/{id} → {state: "waiting"} until the user
// allowed Framepage on plex.tv; then the Plex account is linked, its servers
// and libraries are read, and the answer is {state: "linked", accountId}.
// Each call asks plex.tv once (an explicit action of the open dialog).
func (s *server) handleCheckPlexPIN(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	accountID, err := s.media.CheckPIN(r.Context(), u.ID, r.PathValue("id"))
	if accountID != 0 {
		if err != nil {
			// Linked; only reading its servers failed. The settings show it
			// with "Check again".
			s.Logger.Warn("plex: reading the servers of a new link failed", "user_id", u.ID, "account_id", accountID, "err", err)
		}
		s.Logger.Info("plex account linked", "user_id", u.ID, "account_id", accountID)
		writeJSON(w, http.StatusOK, map[string]any{"state": "linked", "accountId": accountID})
		return
	}
	if err != nil {
		s.mediaError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"state": "waiting", "accountId": nil})
}

func mediaAccountID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "media_account_not_found", "no such media account")
		return 0, false
	}
	return id, true
}

// POST /api/me/media/accounts/{id}/refresh → {accounts}: reads the servers
// and libraries of the user's own link again (from plex.tv and the servers).
// A sign-in plex.tv refuses is marked on the account (error token_invalid)
// and answered like any other state.
func (s *server) handleRefreshMediaAccount(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	id, ok := mediaAccountID(w, r)
	if !ok {
		return
	}
	if err := s.media.Refresh(r.Context(), u.ID, id); err != nil && !errors.Is(err, media.ErrTokenInvalid) {
		s.mediaError(w, r, err)
		return
	}
	s.writeMediaAccounts(w, r, u.ID)
}

// DELETE /api/me/media/accounts/{id} → 204: disconnects the user's own link;
// its tokens are deleted, the list, ratings and plays stay.
func (s *server) handleDeleteMediaAccount(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	id, ok := mediaAccountID(w, r)
	if !ok {
		return
	}
	if err := s.media.Disconnect(r.Context(), u.ID, id); err != nil {
		s.mediaError(w, r, err)
		return
	}
	s.Logger.Info("media account disconnected", "user_id", u.ID, "account_id", id)
	w.WriteHeader(http.StatusNoContent)
}
