package server

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"framepage/internal/media"
	"framepage/internal/store"
)

// The administrator's offers (docs/media-servers.md, "Links"): Administration
// → Media servers lists the servers the administrator's own Plex account
// owns, their libraries and the Plex accounts on them; the administrator
// offers a link to a user, who accepts or declines it (POST
// /api/me/media/accounts/{id}/accept and decline). Only the database is
// read; tokens and addresses never appear in an answer.

type adminMediaLibraryJSON struct {
	mediaLibraryJSON
	Unmatched int `json:"unmatched"`
}

type adminMediaUserJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// adminMediaLinkUserJSON is the user of a link on the administrator's page.
type adminMediaLinkUserJSON struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Blocked bool   `json:"blocked"`
}

type adminMediaAccountJSON struct {
	// ID is the account's plex.tv id: the {accountId} of an offer.
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"` // owner, friend, home
	// Link: none, self (linked by the user), offered, accepted, declined.
	Link string                  `json:"link"`
	User *adminMediaLinkUserJSON `json:"user"`
	// ChangedAt is when it was offered (offered) or answered or linked.
	ChangedAt *time.Time `json:"changedAt"`
}

type adminMediaServerJSON struct {
	ID         int64                   `json:"id"`
	Kind       string                  `json:"kind"`
	Name       string                  `json:"name"`
	Connection *mediaConnectionJSON    `json:"connection"`
	CheckedAt  time.Time               `json:"checkedAt"`
	SyncedAt   *time.Time              `json:"syncedAt"`
	Error      *string                 `json:"error"`
	Unmatched  int                     `json:"unmatched"`
	Libraries  []adminMediaLibraryJSON `json:"libraries"`
	Accounts   []adminMediaAccountJSON `json:"accounts"`
}

func (s *server) writeAdminMediaServers(w http.ResponseWriter, r *http.Request, status int) {
	u, _ := currentUser(r)
	syncing := s.media.Syncing(u.ID)
	servers, err := s.media.AdminServers(r.Context(), u.ID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	users, err := s.Store.OfferableUsers(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := make([]adminMediaServerJSON, 0, len(servers))
	for _, sv := range servers {
		j := adminMediaServerJSON{ID: sv.ID, Kind: sv.Kind, Name: sv.Name, CheckedAt: sv.CheckedAt, SyncedAt: sv.SyncedAt,
			Error: nullString(sv.Error), Unmatched: sv.Unmatched, Libraries: []adminMediaLibraryJSON{}, Accounts: []adminMediaAccountJSON{}}
		if sv.Connection != "" {
			cu, _ := url.Parse(sv.Connection)
			j.Connection = &mediaConnectionJSON{Secure: cu != nil && cu.Scheme == "https", Type: sv.ConnectionType}
		}
		for _, l := range sv.Libraries {
			j.Libraries = append(j.Libraries, adminMediaLibraryJSON{
				mediaLibraryJSON: mediaLibraryJSON{Key: l.Key, Title: l.Title, Type: l.Type, Items: l.Items, SyncedAt: l.SyncedAt},
				Unmatched:        l.Unmatched})
		}
		for _, a := range sv.Accounts {
			aj := adminMediaAccountJSON{ID: a.ExternalID, Name: a.Name, Kind: a.Kind, Link: "none", ChangedAt: a.ChangedAt}
			switch {
			case a.Link == "self":
				aj.Link = "self"
			case a.Link == "admin":
				aj.Link = a.State
			}
			if a.UserID != 0 {
				aj.User = &adminMediaLinkUserJSON{ID: a.UserID, Name: a.UserName, Blocked: a.UserBlocked}
			}
			j.Accounts = append(j.Accounts, aj)
		}
		out = append(out, j)
	}
	ulist := make([]adminMediaUserJSON, 0, len(users))
	for _, x := range users {
		if x.ID == u.ID {
			continue // the administrator has their own link
		}
		ulist = append(ulist, adminMediaUserJSON{ID: x.ID, Name: x.Name})
	}
	writeJSON(w, status, map[string]any{"servers": out, "users": ulist, "syncing": syncing})
}

// GET /api/admin/media/servers → {servers, users, syncing}: the servers the
// administrator's own Plex account owns, with every library (its count and
// how many are not matched), the Plex accounts on it with their links, the
// users a link may be offered to (not blocked), and whether the
// administrator's sync waits or runs. From the database only.
func (s *server) handleAdminMediaServers(w http.ResponseWriter, r *http.Request) {
	s.writeAdminMediaServers(w, r, http.StatusOK)
}

func adminMediaServerID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "media_server_not_found", "no such media server")
		return 0, false
	}
	return id, true
}

// POST /api/admin/media/servers/{id}/sync → 202 {servers, users, syncing}:
// "Sync now" for a server of the administrator; it only nudges the
// background sync of the administrator's own links.
func (s *server) handleAdminMediaSync(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	id, ok := adminMediaServerID(w, r)
	if !ok {
		return
	}
	if err := s.media.AdminSyncNow(r.Context(), u.ID, id); err != nil {
		if errors.Is(err, media.ErrNotFound) {
			writeError(w, http.StatusNotFound, "media_server_not_found", "no such media server")
			return
		}
		s.internalError(w, r, err)
		return
	}
	s.writeAdminMediaServers(w, r, http.StatusAccepted)
}

// offerError answers the errors of offering and withdrawing.
func (s *server) offerError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "media_account_not_found", "no such Plex account on the administrator's server")
	case errors.Is(err, store.ErrOfferUser):
		writeValidation(w, map[string]string{"userId": "invalid"})
	case errors.Is(err, store.ErrOfferUserBlocked):
		writeValidation(w, map[string]string{"userId": "not_allowed"})
	case errors.Is(err, store.ErrOfferDeclined):
		writeError(w, http.StatusConflict, "offer_declined", "the user declined this link; it can't be offered again")
	case errors.Is(err, store.ErrMediaAccountTaken):
		writeError(w, http.StatusConflict, "plex_account_taken", "this Plex account is linked or offered already")
	case errors.Is(err, store.ErrOfferOwner):
		writeError(w, http.StatusConflict, "offer_owner", "the server's owner can't be offered a link: their own link is it")
	case errors.Is(err, store.ErrOfferDecided):
		writeError(w, http.StatusConflict, "offer_decided", "the user answered this offer already")
	default:
		s.internalError(w, r, err)
	}
}

// PUT /api/admin/media/servers/{id}/accounts/{accountId} {userId} → 201
// {servers, users, syncing}: offers to link the Plex account (its plex.tv
// id) on the administrator's server to the user. It waits in the user's
// bell; nothing is read until they accept.
func (s *server) handleOfferMediaLink(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	id, ok := adminMediaServerID(w, r)
	if !ok {
		return
	}
	var req struct {
		UserID *int64 `json:"userId"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.UserID == nil {
		writeValidation(w, map[string]string{"userId": "required"})
		return
	}
	accountID, err := s.media.Offer(r.Context(), u.ID, id, r.PathValue("accountId"), *req.UserID)
	if err != nil {
		s.offerError(w, r, err)
		return
	}
	s.Logger.Info("plex link offered", "admin_id", u.ID, "server_id", id, "user_id", *req.UserID, "account_id", accountID)
	s.writeAdminMediaServers(w, r, http.StatusCreated)
}

// DELETE /api/admin/media/servers/{id}/accounts/{accountId} → 204: takes
// back an offer the user hasn't answered.
func (s *server) handleWithdrawMediaOffer(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	id, ok := adminMediaServerID(w, r)
	if !ok {
		return
	}
	if err := s.media.Withdraw(r.Context(), u.ID, id, r.PathValue("accountId")); err != nil {
		s.offerError(w, r, err)
		return
	}
	s.Logger.Info("plex link offer withdrawn", "admin_id", u.ID, "server_id", id)
	w.WriteHeader(http.StatusNoContent)
}

// GET /api/admin/media/unmatched → {items, pending}: the movies and shows
// not matched in every library of the administrator's servers (as GET
// /api/me/media/unmatched). From the database only.
func (s *server) handleAdminUnmatchedMedia(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	list, pending, err := s.media.AdminUnmatched(r.Context(), u.ID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": unmatchedItemsJSON(list), "pending": pending})
}

func (s *server) answerMediaOffer(w http.ResponseWriter, r *http.Request, accept bool) {
	u, _ := currentUser(r)
	id, ok := mediaAccountID(w, r)
	if !ok {
		return
	}
	if err := s.media.AnswerOffer(r.Context(), u.ID, id, accept); err != nil {
		s.mediaError(w, r, err)
		return
	}
	s.Logger.Info("plex link answered", "user_id", u.ID, "account_id", id, "accepted", accept)
	s.writeMediaAccounts(w, r, u.ID)
}

// POST /api/me/media/accounts/{id}/accept → {accounts, syncing, unmatched}:
// accepts an administrator's link (an offer, or one declined or turned off
// before). Its first read starts: the plays of the account come to the sync
// screen as suggestions.
func (s *server) handleAcceptMediaOffer(w http.ResponseWriter, r *http.Request) {
	s.answerMediaOffer(w, r, true)
}

// POST /api/me/media/accounts/{id}/decline → {accounts, syncing, unmatched}:
// declines an administrator's offer, or turns an accepted link off. Nothing
// is read for it any more; the administrator can't offer it again, the
// user can still accept it.
func (s *server) handleDeclineMediaOffer(w http.ResponseWriter, r *http.Request) {
	s.answerMediaOffer(w, r, false)
}
