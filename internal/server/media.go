package server

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"framepage/internal/media"
	"framepage/internal/store"
)

// The user's media servers (Settings → Media servers): linking a Plex account
// with a plex.tv PIN, the servers and libraries it can open, disconnecting.
// Tokens never appear in an answer; GET reads only the database.

// mediaLibraryJSON is a library the account sees on a server: read or not
// (the user's choice), supported or not (music and photos are only shown),
// its size on the server, and what Framepage stored of it.
type mediaLibraryJSON struct {
	Key       string     `json:"key"`
	Title     string     `json:"title"`
	Type      string     `json:"type"`
	Read      bool       `json:"read"`
	Supported bool       `json:"supported"`
	Size      int        `json:"size"`
	Episodes  *int       `json:"episodes"`
	Items     int        `json:"items"`
	SyncedAt  *time.Time `json:"syncedAt"`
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

type mediaServerAccountJSON struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Phase: choose (the libraries to read aren't chosen yet), reading
	// (the first read, or a library turned on, is read) or ready.
	Phase     string     `json:"phase"`
	LinkedAt  time.Time  `json:"linkedAt"`
	CheckedAt *time.Time `json:"checkedAt"`
	SyncedAt  *time.Time `json:"syncedAt"`
	// FirstRead is how far the account's first read got; null when it was
	// read already.
	FirstRead *firstReadJSON    `json:"firstRead"`
	Error     *string           `json:"error"`
	Servers   []mediaServerJSON `json:"servers"`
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

func (s *server) toMediaServerAccountsJSON(accounts []store.MediaServerAccount) []mediaServerAccountJSON {
	out := make([]mediaServerAccountJSON, 0, len(accounts))
	for _, a := range accounts {
		j := mediaServerAccountJSON{ID: a.ID, Kind: a.Kind, Name: a.Name, LinkedAt: a.LinkedAt.UTC(), CheckedAt: a.CheckedAt,
			SyncedAt: a.SyncedAt, Error: nullString(a.Error), Servers: []mediaServerJSON{}, Phase: "ready"}
		switch {
		case !a.LibrariesChosen:
			j.Phase = "choose"
		case a.FirstRead:
			j.Phase = "reading"
		}
		if a.FirstRead {
			// Before the libraries are chosen, only the read of the servers
			// shows (and the wait for it): then the user chooses.
			if p, ok := s.media.FirstRead(a.ID); ok {
				j.FirstRead = &firstReadJSON{Step: p.Step, Done: p.Done, Total: p.Total}
			} else if a.LibrariesChosen || a.CheckedAt == nil {
				j.FirstRead = &firstReadJSON{Step: media.FirstReadWaiting}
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
				lj := mediaLibraryJSON{Key: l.Key, Title: l.Title, Type: l.Type, Read: l.Read, Supported: l.Supported(),
					Size: l.Size, Items: l.Items, SyncedAt: l.SyncedAt}
				if l.Type == "show" {
					n := l.Episodes
					lj.Episodes = &n
				}
				sj.Libraries = append(sj.Libraries, lj)
			}
			j.Servers = append(j.Servers, sj)
		}
		out = append(out, j)
	}
	return out
}

func (s *server) writeMediaServerAccounts(w http.ResponseWriter, r *http.Request, accountID int64) {
	s.writeMediaServerAccountsStatus(w, r, accountID, http.StatusOK)
}

func (s *server) writeMediaServerAccountsStatus(w http.ResponseWriter, r *http.Request, accountID int64, status int) {
	// Asked before the data is read: a sync that ends meanwhile still says
	// "syncing" here, so the web app reads once more and gets its result.
	syncing := s.media.Syncing(accountID)
	accounts, err := s.media.Accounts(r.Context(), accountID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	unmatched, err := s.media.UnmatchedCount(r.Context(), accountID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	// A first read waiting for its turn or running counts as a sync, so the
	// settings follow it.
	for _, a := range accounts {
		if a.FirstRead && a.LibrariesChosen && a.Error == "" {
			syncing = true
		}
	}
	writeJSON(w, status, map[string]any{"accounts": s.toMediaServerAccountsJSON(accounts),
		"syncing": syncing, "unmatched": unmatched})
}

// GET /api/me/media → {accounts: [...], syncing, unmatched}: the user's
// Plex accounts with the servers and libraries each can open, whether a sync the user asked
// for waits or runs, and how many items of their libraries are not matched;
// from the database only.
func (s *server) handleMedia(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	s.writeMediaServerAccounts(w, r, u.ID)
}

// mediaError answers the errors of plex.tv and of a sign-in.
func (s *server) mediaError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, media.ErrPINNotFound):
		writeError(w, http.StatusNotFound, "pin_not_found", "no such Plex sign-in")
	case errors.Is(err, media.ErrPINExpired):
		writeError(w, http.StatusGone, "pin_expired", "the Plex sign-in expired; start again")
	case errors.Is(err, media.ErrAccountTaken):
		writeError(w, http.StatusConflict, "plex_account_taken", "this Plex profile is already connected to another account")
	case errors.Is(err, media.ErrBusy):
		writeError(w, http.StatusConflict, "pin_busy", "this Plex sign-in is being checked right now; try again")
	case errors.Is(err, media.ErrProfileNotFound):
		writeError(w, http.StatusNotFound, "plex_profile_not_found", "no such Plex Home profile in this sign-in")
	case errors.Is(err, media.ErrProfilePINRequired):
		writeValidation(w, map[string]string{"pin": "required"})
	case errors.Is(err, media.ErrProfilePIN):
		writeValidation(w, map[string]string{"pin": "invalid"})
	case errors.Is(err, media.ErrNotFound):
		writeError(w, http.StatusNotFound, "media_server_account_not_found", "no such media server account")
	case errors.Is(err, media.ErrUnavailable), errors.Is(err, media.ErrTokenInvalid), errors.Is(err, context.DeadlineExceeded):
		s.Logger.Warn("plex.tv request failed", "err", err) // errors never carry a token
		writeError(w, http.StatusBadGateway, "plex_unavailable", "plex.tv is not reachable right now")
	default:
		s.internalError(w, r, err)
	}
}

// POST /api/me/media/plex/pin → 201 {id, code, linkUrl, expiresAt,
// expiresIn}: starts a sign-in to Plex. Whoever is signed in to the right
// Plex account (the user, or the owner of their Plex Home) enters code on
// linkUrl (plex.tv/link); the web app then checks the sign-in by its id.
// expiresIn (whole seconds, at most 900) lets the web app count down
// without trusting the browser's clock.
func (s *server) handleStartPlexPIN(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	p, err := s.media.StartPIN(r.Context(), u.ID)
	if err != nil {
		s.mediaError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": p.ID, "code": p.Code, "linkUrl": p.LinkURL, "expiresAt": p.ExpiresAt.UTC(),
		"expiresIn": int((p.ExpiresIn + time.Second - 1) / time.Second)})
}

type plexProfileJSON struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Admin     bool   `json:"admin"`
	Managed   bool   `json:"managed"`
	Protected bool   `json:"protected"`
}

// writeSignIn answers how far a sign-in got.
func writeSignIn(w http.ResponseWriter, si media.SignIn) {
	out := map[string]any{"state": si.State, "accountId": nil, "profiles": nil}
	if si.MediaServerAccountID != 0 {
		out["accountId"] = si.MediaServerAccountID
	}
	if si.State == media.SignInChooseProfile {
		profiles := make([]plexProfileJSON, 0, len(si.Profiles))
		for _, p := range si.Profiles {
			profiles = append(profiles, plexProfileJSON{ID: p.ID, Name: p.Name, Admin: p.Admin, Managed: p.Managed, Protected: p.Protected})
		}
		out["profiles"] = profiles
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /api/me/media/plex/pin/{id} → {state, accountId, profiles}: "waiting"
// until the code was entered on plex.tv/link; then, for an account whose
// Plex Home has other profiles, "choose_profile" with the profiles (the
// user picks theirs with POST …/profile); otherwise the account is
// connected and the answer is "linked" with its accountId: its servers and
// libraries are read by its first sync, in the background. Each call asks
// plex.tv at most once (an explicit action of the open dialog).
func (s *server) handleCheckPlexPIN(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	si, err := s.media.CheckPIN(r.Context(), u.ID, r.PathValue("id"))
	if err != nil {
		s.mediaError(w, r, err)
		return
	}
	if si.MediaServerAccountID != 0 {
		s.linked(u.ID, si.MediaServerAccountID)
	}
	writeSignIn(w, si)
}

// linked logs a new connection.
func (s *server) linked(accountID, mediaServerAccountID int64) {
	s.Logger.Info("plex account connected", "account_id", accountID, "media_server_account_id", mediaServerAccountID)
}

// POST /api/me/media/plex/pin/{id}/profile {profileId, pin} → {state:
// "linked", accountId}: connects the Plex Home profile the user picked
// (pin: its PIN, for a profile that has one). Framepage switches to the
// profile on plex.tv and keeps only the profile's own token; the token of
// the account that entered the code is forgotten. It answers once the
// profile is connected: the servers are read by the first sync, in the
// background.
func (s *server) handleChoosePlexProfile(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	var in struct {
		ProfileID *int    `json:"profileId"`
		PIN       *string `json:"pin"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.ProfileID == nil {
		writeValidation(w, map[string]string{"profileId": "required"})
		return
	}
	pin := ""
	if in.PIN != nil {
		pin = strings.TrimSpace(*in.PIN)
	}
	if len(pin) > 16 {
		writeValidation(w, map[string]string{"pin": "too_long"})
		return
	}
	mediaServerAccountID, err := s.media.ChooseProfile(r.Context(), u.ID, r.PathValue("id"), *in.ProfileID, pin)
	if err != nil {
		s.mediaError(w, r, err)
		return
	}
	s.linked(u.ID, mediaServerAccountID)
	writeSignIn(w, media.SignIn{State: media.SignInLinked, MediaServerAccountID: mediaServerAccountID})
}

func mediaServerAccountID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "media_server_account_not_found", "no such media server account")
		return 0, false
	}
	return id, true
}

// POST /api/me/media/server-accounts/{id}/refresh → 202 {accounts, syncing,
// unmatched}: "Check again". It asks the background sync to read the
// servers and libraries of the user's accounts again (from plex.tv and the
// servers) and answers at once, as "Sync now" does: checking the addresses
// can take longer than a request may wait. The web app reads GET
// /api/me/media until syncing is false.
func (s *server) handleRefreshMediaServerAccount(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	id, ok := mediaServerAccountID(w, r)
	if !ok {
		return
	}
	if err := s.media.CheckAgain(r.Context(), u.ID, id); err != nil {
		s.mediaError(w, r, err)
		return
	}
	s.writeMediaServerAccountsStatus(w, r, u.ID, http.StatusAccepted)
}

// DELETE /api/me/media/server-accounts/{id} → 204: disconnects the user's account;
// its tokens are deleted, the library, ratings and plays stay.
func (s *server) handleDeleteMediaServerAccount(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	id, ok := mediaServerAccountID(w, r)
	if !ok {
		return
	}
	if err := s.media.Disconnect(r.Context(), u.ID, id); err != nil {
		s.mediaError(w, r, err)
		return
	}
	s.Logger.Info("media server account disconnected", "account_id", u.ID, "media_server_account_id", id)
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/me/media/sync → 202 {accounts, syncing, unmatched}: "Sync now".
// It only nudges the background sync, which reads the user's servers and
// libraries again and matches what is new; asking while it waits or runs
// changes nothing. The web app reads GET /api/me/media until syncing is false.
func (s *server) handleSyncMedia(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	s.media.SyncNow(u.ID)
	s.writeMediaServerAccountsStatus(w, r, u.ID, http.StatusAccepted)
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

// GET /api/me/media/unmatched → {items, pending}: the movies and series of the
// libraries the user can open that are not matched to TMDB, with the reason
// and TMDB's candidates, by server, library and title; pending is how many
// still wait to be matched. From the database only.
func (s *server) handleUnmatchedMedia(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	list, pending, err := s.media.Unmatched(r.Context(), u.ID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": unmatchedItemsJSON(list), "pending": pending})
}

func unmatchedItemsJSON(list []store.UnmatchedMediaServerItem) []unmatchedItemJSON {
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
