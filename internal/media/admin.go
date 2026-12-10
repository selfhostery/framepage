package media

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"framepage/internal/mediaserver"
	"framepage/internal/mediaserver/plex"
	"framepage/internal/plextv"
	"framepage/internal/store"
)

// The administrator's offers (docs/media-servers.md, "Links"): an
// administrator whose own Plex account owns a server offers to link a Plex
// account on it to a Framepage user; the user accepts or declines in the
// bell or in the settings. An accepted link has no token of its own: the
// owner's history of that account is read with the owner's token (finished
// plays only), and its plays become suggestions as any link's do. Nothing is
// read for an offer, a declined link or a blocked user.

// readMembers reads, for the servers the account owns that answered, the
// Plex accounts on them from plex.tv: the friends each one is shared with
// (and their libraries) and the members of the owner's Plex Home. When
// plex.tv doesn't answer, what was stored stays.
func (s *Service) readMembers(ctx context.Context, tv *plextv.Client, accountID int64, token, sealed string, servers []plextv.Server, seen []store.MediaServerSeen) error {
	var owned []plextv.Server
	for i, sv := range servers {
		if sv.Owned && seen[i].Error == "" {
			owned = append(owned, sv)
		}
	}
	if len(owned) == 0 {
		return nil
	}
	ownerID, ownerName, err := s.Store.MediaAccountExternal(ctx, accountID)
	if errors.Is(err, store.ErrNotFound) {
		return nil // disconnected meanwhile
	}
	if err != nil {
		return err
	}
	// When Plex Home doesn't answer, the friends are still read; the Home
	// members stored before stay as they are.
	home, err := tv.HomeUsers(ctx, token)
	homeKnown := err == nil
	if err != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	for _, sv := range owned {
		shares, err := tv.SharedServers(ctx, token, sv.MachineID)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			continue
		}
		members := []store.MediaServerMember{{ExternalID: ownerID, Name: ownerName, Kind: store.ServerAccountOwner, LocalAccountID: "1"}}
		listed := map[string]bool{ownerID: true}
		for _, sh := range shares {
			id := strconv.Itoa(sh.UserID)
			if sh.UserID <= 0 || listed[id] {
				continue
			}
			listed[id] = true
			libs := sh.LibraryKeys
			if libs == nil {
				libs = []string{}
			}
			members = append(members, store.MediaServerMember{ExternalID: id, Name: nameOr(sh.Username, id), Kind: store.ServerAccountFriend,
				LocalAccountID: id, Libraries: libs})
		}
		for _, h := range home {
			id := strconv.Itoa(h.ID)
			if h.ID <= 0 || listed[id] {
				continue
			}
			listed[id] = true
			members = append(members, store.MediaServerMember{ExternalID: id, Name: nameOr(h.Title, id), Kind: store.ServerAccountHome, LocalAccountID: id})
		}
		if err := s.Store.SaveMediaServerAccounts(ctx, accountID, sealed, string(mediaserver.KindPlex), sv.MachineID, members, homeKnown, s.now()); err != nil {
			return err
		}
	}
	return nil
}

func nameOr(name, id string) string {
	if name == "" {
		return "Plex " + id
	}
	return name
}

// AdminServers lists the servers the administrator's own links own, with
// their libraries and the Plex accounts on them; from the database only.
func (s *Service) AdminServers(ctx context.Context, adminID int64) ([]store.AdminMediaServer, error) {
	return s.Store.AdminMediaServers(ctx, adminID)
}

// AdminUnmatched lists the movies and shows not matched in every library of
// the administrator's servers; from the database only.
func (s *Service) AdminUnmatched(ctx context.Context, adminID int64) ([]store.UnmatchedMediaItem, int, error) {
	return s.Store.AdminUnmatchedMediaItems(ctx, adminID)
}

// AdminSyncNow nudges the sync of the administrator's own links, which read
// the server; ErrNotFound when the server isn't theirs.
func (s *Service) AdminSyncNow(ctx context.Context, adminID, serverID int64) error {
	ok, err := s.Store.AdminOwnsMediaServer(ctx, adminID, serverID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	s.SyncNow(adminID)
	return nil
}

// Offer offers the Plex account on the administrator's server to a user
// (store.OfferMediaLink has the rules and errors).
func (s *Service) Offer(ctx context.Context, adminID, serverID int64, externalID string, userID int64) (int64, error) {
	return s.Store.OfferMediaLink(ctx, adminID, serverID, externalID, userID, s.now())
}

// Withdraw takes back an offer not answered yet.
func (s *Service) Withdraw(ctx context.Context, adminID, serverID int64, externalID string) error {
	return s.Store.WithdrawMediaOffer(ctx, adminID, serverID, externalID)
}

// AnswerOffer accepts or declines the user's administrator's link (also
// turning an accepted one off, or accepting a declined one). Accepting
// wakes the sync for its first read. ErrNotFound: no such link of the user.
func (s *Service) AnswerOffer(ctx context.Context, userID, accountID int64, accept bool) error {
	changed, err := s.Store.AnswerMediaOffer(ctx, userID, accountID, accept, s.now())
	if errors.Is(err, store.ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if changed {
		s.syncProblems(ctx) // a paused link turned off is no problem any more
	}
	if changed && accept {
		s.SyncNow(userID)
	}
	return nil
}

// Offers reads who offered the user's administrator's links, and where.
func (s *Service) Offers(ctx context.Context, userID int64) (map[int64]store.MediaOffer, error) {
	return s.Store.MediaOffers(ctx, userID)
}

// pollAdminLinks reads the plays of the accepted administrator's links
// (userID other than 0: that user's) not polled since polledBefore from the
// owners' histories, then makes the suggestions of their users. A link read
// for the first time ends its first read: its suggestions are all made at
// once and the bell says they are ready; one whose server's owner can't read
// it now ends it with nothing read, as an own link whose server doesn't
// answer does.
func (s *Service) pollAdminLinks(ctx context.Context, log *slog.Logger, userID int64, polledBefore time.Time) {
	targets, err := s.Store.MediaAdminTargets(ctx, userID, polledBefore)
	if err != nil {
		if ctx.Err() == nil {
			log.Error("media poll: the administrator's links", "err", err)
		}
		return
	}
	if len(targets) == 0 {
		return
	}
	info, err := s.info(ctx)
	if err != nil {
		log.Error("media poll", "err", err)
		return
	}
	type link struct {
		userID    int64
		first     bool
		decidedAt string
		failed    bool // the database failed, or the read stopped part way: the first read waits, the last sync stays
		changed   bool // declined or accepted again meanwhile: this poll's work is dropped
	}
	links := map[int64]*link{}
	var order []int64
	for _, t := range targets {
		if ctx.Err() != nil {
			return
		}
		l := links[t.AccountID]
		if l == nil {
			l = &link{userID: t.UserID, first: t.FirstRead, decidedAt: t.DecidedAt}
			links[t.AccountID] = l
			order = append(order, t.AccountID)
			if l.first {
				s.setFirstRead(t.AccountID, &FirstReadProgress{Step: FirstReadWatched})
			}
		}
		if !t.Readable {
			continue
		}
		code, progressed, err := s.pollAdminLink(ctx, info, t)
		if ctx.Err() != nil {
			return
		}
		switch {
		case errors.Is(err, store.ErrAdminLinkChanged):
			l.changed = true
		case errors.Is(err, errPlaysHeld):
			l.failed = true
			log.Info("media poll: plays of an administrator's link wait for their library", "server_id", t.ServerID, "account_id", t.AccountID)
		case err != nil:
			l.failed = true
			log.Error("media poll: storing an administrator's link's plays", "server_id", t.ServerID, "account_id", t.AccountID, "err", err)
		case code != "":
			// A server that can't be read from the start ends a first read
			// empty, as for a self link; one that stopped part way is read
			// on from its cursor first.
			l.failed = l.failed || progressed
			log.Info("media poll: a server can't be read for an administrator's link", "server_id", t.ServerID, "account_id", t.AccountID, "problem", code)
		}
	}
	done := map[int64]bool{}
	for _, id := range order {
		l := links[id]
		if ctx.Err() != nil {
			return
		}
		if !l.changed {
			// The link may have been declined or accepted again since the
			// targets were read: then its new first read isn't this one's.
			same, err := s.Store.MediaAdminSameAcceptance(ctx, id, l.decidedAt)
			if err != nil {
				if ctx.Err() == nil {
					log.Error("media poll: checking an administrator's link", "account_id", id, "err", err)
				}
				l.failed = true
			}
			l.changed = err == nil && !same
		}
		if l.first {
			if !l.failed && !l.changed {
				s.finishFirstRead(ctx, log, store.MediaSyncAccount{ID: id, UserID: l.userID, FirstRead: true, Acceptance: &l.decidedAt})
			}
			s.setFirstRead(id, nil)
		}
		if l.changed {
			continue
		}
		if !l.failed {
			if err := s.Store.MediaAdminSynced(ctx, id, l.decidedAt, s.now()); err != nil && ctx.Err() == nil {
				log.Error("media poll: marking an administrator's link synced", "account_id", id, "err", err)
			}
		}
		if !l.first && !done[l.userID] && s.Suggester != nil {
			done[l.userID] = true
			s.Suggester.SuggestPending(ctx, log, l.userID)
		}
	}
}

// pollAdminLink reads one administrator's link's plays from its server's
// history (the owner's token, filtered by the account) since its cursor,
// page by page; the cursor moves on with every page. A problem of the
// server comes back as its code, with whether a page was stored before it;
// err is for the database (store.ErrAdminLinkChanged: the link was declined
// or accepted again meanwhile, nothing more is stored).
//
// When the daily check is due, the account's whole history is read again
// (what is stored is recognised: a play is never stored twice).
func (s *Service) pollAdminLink(ctx context.Context, info plex.ClientInfo, t store.MediaAdminTarget) (code string, progressed bool, err error) {
	full := s.fullCheckDue(t.FullCheckedAt)
	timeout := pollTimeout
	if full {
		timeout = s.fullCheckTimeout()
	}
	parent := ctx
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	started := s.now()
	// Out of time: done, as for an own link (pollServer); the history cursor
	// kept what was stored, and the next poll reads on from it.
	defer func() {
		if full && errors.Is(ctx.Err(), context.DeadlineExceeded) && parent.Err() == nil {
			_ = s.Store.MediaAdminFullChecked(parent, t, started)
		}
	}()
	token, err := s.Secrets.Open(t.TokenSealed)
	if err != nil {
		return "", false, err
	}
	cl, err := plex.New(t.Connection, token, plex.Options{Info: info, MachineID: t.MachineID, AppURL: s.PlexAppURL})
	if err != nil {
		return "address_not_allowed", false, nil
	}
	since := t.Cursors[store.CursorHistory]
	if full {
		since = time.Time{}
	}
	k := newKeyset(since)
	// Accepting clears the cursor: one set means an earlier attempt of this
	// acceptance stored pages already, so the read is partial whatever this
	// attempt does.
	progressed = !t.Cursors[store.CursorHistory].IsZero()
	var hold time.Time // the earliest play whose item could not be stored
	for {
		start := k.start()
		plays, total, err := cl.PlaysSince(ctx, k.since, t.LocalAccountID, mediaserver.Page{Start: start, Size: scanPageSize})
		if err != nil {
			return serverProblem(err), progressed, nil
		}
		if len(plays) > 0 {
			// A batch may be stored before reading the rest of the page fails.
			progressed = true
		}
		seen := make([]store.MediaPlaySeen, 0, len(plays))
		keys, times := make([]string, 0, len(plays)), make([]time.Time, 0, len(plays))
		for _, p := range plays {
			keys, times = append(keys, p.ID), append(times, p.ViewedAt)
			if p.Type != mediaserver.TypeMovie && p.Type != mediaserver.TypeEpisode {
				continue
			}
			seen = append(seen, store.MediaPlaySeen{ID: p.ID, ItemKey: p.ItemKey, ViewedAt: p.ViewedAt, AccountID: p.AccountID})
		}
		missed, err := s.savePlaysWith(ctx, cl, t.ServerID, seen, func(p []store.MediaPlaySeen) ([]string, error) {
			return s.Store.SaveMediaAdminPlays(ctx, t, p, s.now())
		})
		if err != nil {
			code, err := pollProblem(err)
			return code, progressed, err
		}
		for _, p := range missed {
			hold = earliest(hold, p.ViewedAt)
		}
		k.next(keys, times)
		cursor := k.since
		if !hold.IsZero() && hold.Before(cursor) {
			cursor = hold // read again from there next time
		}
		if err := s.Store.MediaAdminPolled(ctx, t, cursor, time.Time{}); err != nil {
			return "", progressed, err
		}
		progressed = true
		if len(plays) == 0 || start+len(plays) >= total {
			break
		}
	}
	if err := s.Store.MediaAdminPolled(ctx, t, time.Time{}, s.now()); err != nil {
		return "", progressed, err
	}
	// While plays wait for their library the check stays due: the cursor
	// never moves back to what it found older.
	if full && hold.IsZero() {
		if err := s.Store.MediaAdminFullChecked(ctx, t, started); err != nil {
			return "", progressed, err
		}
	}
	if !hold.IsZero() {
		return "", progressed, errPlaysHeld
	}
	return "", progressed, nil
}

// errPlaysHeld: some plays of an administrator's link couldn't be stored yet
// (their library isn't read yet); the cursor waits at the earliest, and a
// first read isn't over until they are.
var errPlaysHeld = errors.New("media: plays wait for their library to be read")
