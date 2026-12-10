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
	Key      string     `json:"key"`
	Title    string     `json:"title"`
	Type     string     `json:"type"`
	Items    int        `json:"items"`
	SyncedAt *time.Time `json:"syncedAt"`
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
	SyncedAt   *time.Time           `json:"syncedAt"`
	Error      *string              `json:"error"`
	Libraries  []mediaLibraryJSON   `json:"libraries"`
}

type mediaAccountJSON struct {
	ID        int64      `json:"id"`
	Kind      string     `json:"kind"`
	Name      string     `json:"name"`
	Link      string     `json:"link"`
	State     string     `json:"state"`
	LinkedAt  *time.Time `json:"linkedAt"`
	CheckedAt *time.Time `json:"checkedAt"`
	SyncedAt  *time.Time `json:"syncedAt"`
	// FirstRead is how far the account's first read got; null when it was
	// read already.
	FirstRead *firstReadJSON    `json:"firstRead"`
	Error     *string           `json:"error"`
	Servers   []mediaServerJSON `json:"servers"`
	// Offer is who offered an administrator's link, when and on which
	// server; null for the user's own link.
	Offer *mediaOfferJSON `json:"offer"`
	// Paused: why an accepted administrator's link can't be read now
	// (owner_disconnected, owner_unavailable); null otherwise.
	Paused *string `json:"paused"`
	// LinkedUsers: for the user's own link, how many other users read an
	// administrator's link through a server it owns (their reading stops
	// when it is disconnected); 0 otherwise.
	LinkedUsers int `json:"linkedUsers"`
}

type mediaOfferJSON struct {
	By     *string    `json:"by"`
	At     *time.Time `json:"at"`
	Server string     `json:"server"`
}

// firstReadJSON is how far a first read got: its step (waiting, libraries,
// matching, watched, suggestions) and, for libraries and suggestions, the
// items or titles done of how many (0 of 0 otherwise).
type firstReadJSON struct {
	Step  string `json:"step"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

func nullString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (s *server) toMediaAccountsJSON(accounts []store.MediaAccount, offers map[int64]store.MediaOffer) []mediaAccountJSON {
	out := make([]mediaAccountJSON, 0, len(accounts))
	for _, a := range accounts {
		j := mediaAccountJSON{ID: a.ID, Kind: a.Kind, Name: a.Name, Link: a.Link, State: a.State,
			LinkedAt: a.DecidedAt, CheckedAt: a.CheckedAt, SyncedAt: a.SyncedAt, Error: nullString(a.Error), Servers: []mediaServerJSON{},
			Paused: nullString(a.Paused), LinkedUsers: a.LinkedUsers}
		if o, ok := offers[a.ID]; ok && a.Link == "admin" {
			j.Offer = &mediaOfferJSON{By: nullString(o.OfferedBy), At: o.OfferedAt, Server: o.ServerName}
		}
		if a.FirstRead {
			j.FirstRead = &firstReadJSON{Step: media.FirstReadWaiting}
			if p, ok := s.media.FirstRead(a.ID); ok {
				j.FirstRead = &firstReadJSON{Step: p.Step, Done: p.Done, Total: p.Total}
			}
		}
		for _, sv := range a.Servers {
			sj := mediaServerJSON{ID: sv.ID, Kind: sv.Kind, Name: sv.Name, Owned: sv.Owned, CheckedAt: sv.CheckedAt,
				SyncedAt: sv.SyncedAt, Error: nullString(sv.Error), Libraries: []mediaLibraryJSON{}}
			if sv.Connection != "" {
				// Only whether it is https and where it is: the address itself stays on the server.
				u, _ := url.Parse(sv.Connection)
				sj.Connection = &mediaConnectionJSON{Secure: u != nil && u.Scheme == "https", Type: sv.ConnectionType}
			}
			for _, l := range sv.Libraries {
				sj.Libraries = append(sj.Libraries, mediaLibraryJSON{Key: l.Key, Title: l.Title, Type: l.Type, Items: l.Items, SyncedAt: l.SyncedAt})
			}
			j.Servers = append(j.Servers, sj)
		}
		out = append(out, j)
	}
	return out
}

func (s *server) writeMediaAccounts(w http.ResponseWriter, r *http.Request, userID int64) {
	s.writeMediaAccountsStatus(w, r, userID, http.StatusOK)
}

func (s *server) writeMediaAccountsStatus(w http.ResponseWriter, r *http.Request, userID int64, status int) {
	// Asked before the data is read: a sync that ends meanwhile still says
	// "syncing" here, so the web app reads once more and gets its result.
	syncing := s.media.Syncing(userID)
	accounts, err := s.media.Accounts(r.Context(), userID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	unmatched, err := s.media.UnmatchedCount(r.Context(), userID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	offers, err := s.media.Offers(r.Context(), userID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	// A first read waiting for its turn or running counts as a sync, so the
	// settings follow it.
	for _, a := range accounts {
		if a.FirstRead && a.Error == "" {
			syncing = true
		}
	}
	writeJSON(w, status, map[string]any{"accounts": s.toMediaAccountsJSON(accounts, offers),
		"syncing": syncing, "unmatched": unmatched})
}

// GET /api/me/media → {accounts: [...], syncing, unmatched}: the user's links
// with the servers and libraries each can open, whether a sync the user asked
// for waits or runs, and how many items of their libraries are not matched;
// from the database only.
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

// POST /api/me/media/sync → 202 {accounts, syncing, unmatched}: "Sync now".
// It only nudges the background sync, which reads the user's servers and
// libraries again and matches what is new; asking while it waits or runs
// changes nothing. The web app reads GET /api/me/media until syncing is false.
func (s *server) handleSyncMedia(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	s.media.SyncNow(u.ID)
	s.writeMediaAccountsStatus(w, r, u.ID, http.StatusAccepted)
}

type mediaCandidateJSON struct {
	Title string `json:"title"`
	Year  *int   `json:"year"`
}

type unmatchedServerJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type unmatchedLibraryJSON struct {
	Key   string `json:"key"`
	Title string `json:"title"`
}

type unmatchedItemJSON struct {
	ID         int64                `json:"id"`
	Server     unmatchedServerJSON  `json:"server"`
	Library    unmatchedLibraryJSON `json:"library"`
	Type       string               `json:"type"`
	Title      string               `json:"title"`
	Year       *int                 `json:"year"`
	File       *string              `json:"file"`
	IMDbID     *string              `json:"imdbId"`
	TVDBID     *int                 `json:"tvdbId"`
	Reason     string               `json:"reason"`
	Candidates []mediaCandidateJSON `json:"candidates"`
}

func nullInt(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}

// GET /api/me/media/unmatched → {items, pending}: the movies and shows of the
// libraries the user can open that are not matched to TMDB, with the reason
// and TMDB's candidates, by server, library and title; pending is how many
// still wait to be matched. From the database only.
func (s *server) handleUnmatchedMedia(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	list, pending, err := s.media.Unmatched(r.Context(), u.ID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": unmatchedItemsJSON(list), "pending": pending})
}

func unmatchedItemsJSON(list []store.UnmatchedMediaItem) []unmatchedItemJSON {
	items := make([]unmatchedItemJSON, 0, len(list))
	for _, it := range list {
		j := unmatchedItemJSON{ID: it.ID,
			Server:  unmatchedServerJSON{ID: it.ServerID, Name: it.ServerName},
			Library: unmatchedLibraryJSON{Key: it.LibraryKey, Title: it.LibraryTitle},
			Type:    it.Type, Title: it.Title, Year: nullInt(it.Year), File: nullString(it.File),
			IMDbID: nullString(it.IMDb), TVDBID: nullInt(it.TVDB), Reason: it.Reason, Candidates: []mediaCandidateJSON{}}
		for _, c := range it.Candidates {
			j.Candidates = append(j.Candidates, mediaCandidateJSON{Title: c.Title, Year: nullInt(c.Year)})
		}
		items = append(items, j)
	}
	return items
}
