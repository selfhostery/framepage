package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// The administrator's offers (docs/media-servers.md, "Links"): the Plex
// accounts on the servers an administrator owns, offering one of them to a
// Framepage user, the user's answer, and reading an accepted link from the
// owner's history. An administrator's link has no token of its own: it is
// read with the server owner's, and only its finished plays (the history)
// are read.

// Errors of offers, checked with errors.Is.
var (
	// ErrOfferDeclined: the user declined this account's offer (or turned the
	// link off); it can't be offered again.
	ErrOfferDeclined = errors.New("store: the user declined this link")
	// ErrOfferDecided: the offer was answered meanwhile; it can't be withdrawn.
	ErrOfferDecided = errors.New("store: the offer was answered")
	// ErrOfferUser: the user can't be offered a link (no such user, or blocked).
	ErrOfferUser = errors.New("store: no such user to offer a link to")
	// ErrOfferUserBlocked: the user is blocked.
	ErrOfferUserBlocked = errors.New("store: the user is blocked")
	// ErrOfferOwner: the server's owner can't be offered (their own link is it).
	ErrOfferOwner = errors.New("store: the server's owner can't be offered")
	// ErrAdminLinkChanged: an administrator's link was declined, turned
	// off or accepted again while it was read; the read's work is dropped.
	ErrAdminLinkChanged = errors.New("store: the link changed meanwhile")
)

// Kinds of the accounts on a server.
const (
	ServerAccountOwner  = "owner"
	ServerAccountFriend = "friend"
	ServerAccountHome   = "home"
)

// MediaServerMember is a Plex account on a server, as its owner's sharing
// tells it.
type MediaServerMember struct {
	ExternalID     string // its plex.tv id
	Name           string
	Kind           string // ServerAccount…
	LocalAccountID string // its id in the server's history
	// Libraries are the keys of the libraries shared with it; nil when the
	// sharing doesn't say (the owner, a Home member).
	Libraries []string
}

// ownedServerSQL is the condition that server ? is owned by a usable own
// link of user ?.
const ownedServerSQL = `EXISTS (SELECT 1 FROM media_servers sv JOIN media_accounts a ON a.id = sv.owner_account_id
	JOIN users u ON u.id = a.user_id WHERE sv.id = ? AND a.user_id = ? AND ` + mediaAccountUsable + `)`

// SaveMediaServerAccounts stores the Plex accounts on a server the account
// owns (by its machine id), while it still owns it with the token that was
// used. An account no longer listed goes, unless a link points at it. The
// libraries of the accepted administrator's links on the server follow the
// sharing.
//
// homeKnown false: plex.tv didn't list the Plex Home this time, so the Home
// members stored before stay as they are.
func (s *Store) SaveMediaServerAccounts(ctx context.Context, ownerAccountID int64, tokenSealed, kind, machineID string, members []MediaServerMember, homeKnown bool, now time.Time) error {
	at := formatTime(now)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Write first, so the write lock is taken at once.
	var serverID int64
	err = tx.QueryRowContext(ctx, `UPDATE media_servers SET last_seen_at = last_seen_at
		WHERE kind = ? AND machine_id = ? AND owner_account_id = ?
			AND owner_account_id IN (SELECT id FROM media_accounts WHERE token_sealed = ?)
		RETURNING id`, kind, machineID, ownerAccountID, tokenSealed).Scan(&serverID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, m := range members {
		var libs any
		if m.Libraries != nil {
			b, err := json.Marshal(m.Libraries)
			if err != nil {
				return err
			}
			libs = string(b)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO media_server_accounts (server_id, external_id, name, kind, local_account_id, libraries, seen_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (server_id, external_id) DO UPDATE SET name = excluded.name, kind = excluded.kind,
				local_account_id = excluded.local_account_id, libraries = excluded.libraries, seen_at = excluded.seen_at`,
			serverID, m.ExternalID, m.Name, m.Kind, m.LocalAccountID, libs, at); err != nil {
			return fmt.Errorf("media server account: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM media_server_accounts WHERE server_id = ? AND seen_at < ? AND (? OR kind <> 'home')
		AND NOT EXISTS (SELECT 1 FROM media_accounts a WHERE a.kind = ? AND a.external_id = media_server_accounts.external_id)`,
		serverID, at, homeKnown, kind); err != nil {
		return err
	}
	// A member no longer listed that a link names stays for the link, but
	// opens no library any more (its sharing is gone).
	if _, err := tx.ExecContext(ctx, `UPDATE media_server_accounts SET libraries = '[]'
		WHERE server_id = ? AND seen_at < ? AND (? OR kind <> 'home')`, serverID, at, homeKnown); err != nil {
		return err
	}
	// The links point at the accounts' ids in the history as they are now.
	if _, err := tx.ExecContext(ctx, `UPDATE media_server_access SET local_account_id = (
			SELECT m.local_account_id FROM media_server_accounts m JOIN media_accounts a ON a.external_id = m.external_id
			WHERE m.server_id = media_server_access.server_id AND a.id = media_server_access.account_id)
		WHERE server_id = ? AND account_id IN (SELECT id FROM media_accounts WHERE link = 'admin')
			AND EXISTS (SELECT 1 FROM media_server_accounts m JOIN media_accounts a ON a.external_id = m.external_id
				WHERE m.server_id = media_server_access.server_id AND a.id = media_server_access.account_id)`, serverID); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT x.account_id FROM media_server_access x JOIN media_accounts a ON a.id = x.account_id
		WHERE x.server_id = ? AND a.link = 'admin' AND a.link_state = 'accepted'`, serverID)
	if err != nil {
		return err
	}
	var accepted []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		accepted = append(accepted, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range accepted {
		if err := grantSharedLibraries(ctx, tx, serverID, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// grantSharedLibraries gives an administrator's link the libraries the
// owner's sharing gives its account on the server (none when the sharing
// doesn't say: then "On your server" isn't shown for them).
func grantSharedLibraries(ctx context.Context, tx *sql.Tx, serverID, accountID int64) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM media_library_access WHERE server_id = ? AND account_id = ?`, serverID, accountID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO media_library_access (server_id, library_key, account_id)
		SELECT l.server_id, l.key, a.id FROM media_accounts a
		JOIN media_server_accounts m ON m.server_id = ? AND m.external_id = a.external_id
		JOIN json_each(m.libraries) k
		JOIN media_libraries l ON l.server_id = m.server_id AND l.key = k.value
		WHERE a.id = ? AND m.libraries IS NOT NULL`, serverID, accountID)
	return err
}

// AdminMediaAccount is a Plex account on an administrator's server, with its
// link.
type AdminMediaAccount struct {
	ExternalID string
	Name       string
	Kind       string // ServerAccount…
	// The link: "" (none), "self" or "admin"; its state, its Framepage user
	// and when it was offered or answered.
	Link        string
	State       string
	UserID      int64
	UserName    string
	UserBlocked bool
	ChangedAt   *time.Time
}

// AdminMediaServer is a server an administrator's own link owns.
type AdminMediaServer struct {
	MediaServer
	Unmatched int // movies and shows not matched, in every library
	Accounts  []AdminMediaAccount
}

// AdminMediaServers lists the servers the user's own usable links own, by
// name, with all their libraries (each with its count of movies or shows and
// of those not matched), the owner's access to them and the Plex accounts on
// them with their links. Nothing secret comes out.
func (s *Store) AdminMediaServers(ctx context.Context, userID int64) ([]AdminMediaServer, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT sv.id, sv.kind, sv.name, COALESCE(x.connection, ''), COALESCE(x.connection_type, ''), x.checked_at, COALESCE(x.error, '')
		FROM media_servers sv JOIN media_accounts a ON a.id = sv.owner_account_id JOIN users u ON u.id = a.user_id
		JOIN media_server_access x ON x.server_id = sv.id AND x.account_id = a.id
		WHERE a.user_id = ? AND `+mediaAccountUsable+`
		ORDER BY sv.name COLLATE NOCASE, sv.id`, userID)
	if err != nil {
		return nil, err
	}
	var out []AdminMediaServer
	for rows.Next() {
		var m AdminMediaServer
		var checked string
		if err := rows.Scan(&m.ID, &m.Kind, &m.Name, &m.Connection, &m.ConnectionType, &checked, &m.Error); err != nil {
			rows.Close()
			return nil, err
		}
		if m.CheckedAt, err = parseTime(checked); err != nil {
			rows.Close()
			return nil, err
		}
		m.Owned = true
		out = append(out, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		sv := &out[i]
		if err := s.adminLibraries(ctx, sv); err != nil {
			return nil, err
		}
		if sv.Accounts, err = s.adminServerAccounts(ctx, sv.ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Store) adminLibraries(ctx context.Context, sv *AdminMediaServer) error {
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.key, l.uuid, l.title, l.type, l.scanned_at, l.synced_at,
			(SELECT COUNT(*) FROM media_items i WHERE i.server_id = l.server_id AND i.library_key = l.key AND i.type <> 'episode'),
			(SELECT COUNT(*) FROM media_items i WHERE i.server_id = l.server_id AND i.library_key = l.key AND i.match = 'none')
		FROM media_libraries l WHERE l.server_id = ? ORDER BY l.title COLLATE NOCASE, l.key`, sv.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	allSynced := true
	for rows.Next() {
		var l MediaLibrary
		var scanned, synced sql.NullString
		if err := rows.Scan(&l.Key, &l.UUID, &l.Title, &l.Type, &scanned, &synced, &l.Items, &l.Unmatched); err != nil {
			return err
		}
		if t, err := parseNullTime(scanned); err != nil {
			return err
		} else if t != nil {
			l.ScannedAt = *t
		}
		if l.SyncedAt, err = parseNullTime(synced); err != nil {
			return err
		}
		switch {
		case l.SyncedAt == nil:
			allSynced = false
		case sv.SyncedAt == nil || l.SyncedAt.Before(*sv.SyncedAt):
			sv.SyncedAt = l.SyncedAt
		}
		sv.Unmatched += l.Unmatched
		sv.Libraries = append(sv.Libraries, l)
	}
	if !allSynced || len(sv.Libraries) == 0 {
		sv.SyncedAt = nil
	}
	return rows.Err()
}

func (s *Store) adminServerAccounts(ctx context.Context, serverID int64) ([]AdminMediaAccount, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.external_id, m.name, m.kind, COALESCE(a.link, ''), COALESCE(a.link_state, ''), COALESCE(a.user_id, 0),
			COALESCE(NULLIF(u.display_name, ''), u.email, ''), u.blocked_at IS NOT NULL,
			CASE WHEN a.link = 'admin' AND a.link_state = 'offered' THEN a.offered_at ELSE a.decided_at END
		FROM media_server_accounts m
		LEFT JOIN media_accounts a ON a.kind = 'plex' AND a.external_id = m.external_id
		LEFT JOIN users u ON u.id = a.user_id
		WHERE m.server_id = ?
		ORDER BY m.kind <> 'owner', m.kind, m.name COLLATE NOCASE, m.external_id`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AdminMediaAccount{}
	for rows.Next() {
		var m AdminMediaAccount
		var changed sql.NullString
		if err := rows.Scan(&m.ExternalID, &m.Name, &m.Kind, &m.Link, &m.State, &m.UserID, &m.UserName, &m.UserBlocked, &changed); err != nil {
			return nil, err
		}
		if m.ChangedAt, err = parseNullTime(changed); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// AdminOwnsMediaServer tells whether the user's own usable link owns the server.
func (s *Store) AdminOwnsMediaServer(ctx context.Context, userID, serverID int64) (bool, error) {
	var ok bool
	err := s.db.QueryRowContext(ctx, `SELECT `+ownedServerSQL, serverID, userID).Scan(&ok)
	return ok, err
}

// AdminUnmatchedMediaItems lists the movies and shows not matched in every
// library of the servers the user's own usable links own (as
// UnmatchedMediaItems), and how many there still wait to be matched.
func (s *Store) AdminUnmatchedMediaItems(ctx context.Context, userID int64) ([]UnmatchedMediaItem, int, error) {
	return s.unmatchedIn(ctx, `
		SELECT l.server_id, l.key AS library_key FROM media_libraries l
		JOIN media_servers sv ON sv.id = l.server_id JOIN media_accounts a ON a.id = sv.owner_account_id
		JOIN users u ON u.id = a.user_id
		WHERE a.user_id = ? AND `+mediaAccountUsable, userID)
}

// OfferMediaLink offers the Plex account (its plex.tv id) on a server the
// administrator's own link owns to a Framepage user: an administrator's link
// that waits in the user's bell. Nothing is read for it until it is
// accepted. ErrNotFound: not the administrator's server, or no such account
// on it (or it is the owner's); ErrOfferUser / ErrOfferUserBlocked: the user;
// ErrOfferDeclined: the user declined this account before;
// ErrMediaAccountTaken: the account is linked or offered already.
func (s *Store) OfferMediaLink(ctx context.Context, adminID, serverID int64, externalID string, userID int64, now time.Time) (int64, error) {
	at := formatTime(now)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// Write first, so the write lock is taken at once (and checks see a
	// state no one changes meanwhile).
	var name, local, kind string
	err = tx.QueryRowContext(ctx, `UPDATE media_server_accounts SET seen_at = seen_at
		WHERE server_id = ? AND external_id = ? AND `+ownedServerSQL+`
		RETURNING name, local_account_id, kind`, serverID, externalID, serverID, adminID).Scan(&name, &local, &kind)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if kind == ServerAccountOwner {
		return 0, ErrOfferOwner
	}
	if userID == adminID {
		return 0, ErrOfferUser // the administrator has their own link
	}
	var blocked sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT blocked_at FROM users WHERE id = ?`, userID).Scan(&blocked)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrOfferUser
	}
	if err != nil {
		return 0, err
	}
	if blocked.Valid {
		return 0, ErrOfferUserBlocked
	}
	var link, state string
	err = tx.QueryRowContext(ctx, `SELECT link, link_state FROM media_accounts WHERE kind = 'plex' AND external_id = ?`, externalID).
		Scan(&link, &state)
	switch {
	case err == nil && link == "admin" && state == "declined":
		return 0, ErrOfferDeclined
	case err == nil:
		return 0, ErrMediaAccountTaken
	case !errors.Is(err, sql.ErrNoRows):
		return 0, err
	}
	var id int64
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO media_accounts (kind, external_id, name, user_id, link, link_state, offered_by, offered_at, created_at)
		VALUES ('plex', ?, ?, ?, 'admin', 'offered', ?, ?, ?) RETURNING id`,
		externalID, name, userID, adminID, at, at).Scan(&id); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO media_server_access (server_id, account_id, checked_at, local_account_id)
		VALUES (?, ?, ?, ?)`, serverID, id, at, local); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO notifications (user_id, kind, ref_id, created_at) VALUES (?, 'link_offer', ?, ?)`,
		userID, id, at); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// WithdrawMediaOffer takes back an offer the user hasn't answered yet: the
// link goes, with its notification. ErrNotFound: not the administrator's
// server or no offer for that account on it; ErrOfferDecided: the user
// answered it already.
func (s *Store) WithdrawMediaOffer(ctx context.Context, adminID, serverID int64, externalID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRowContext(ctx, `DELETE FROM media_accounts
		WHERE kind = 'plex' AND external_id = ? AND link = 'admin' AND link_state = 'offered'
			AND id IN (SELECT account_id FROM media_server_access WHERE server_id = ?) AND `+ownedServerSQL+`
		RETURNING id`, externalID, serverID, serverID, adminID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		var decided bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM media_accounts a
			JOIN media_server_access x ON x.account_id = a.id AND x.server_id = ?
			WHERE a.kind = 'plex' AND a.external_id = ? AND a.link = 'admin') AND `+ownedServerSQL,
			serverID, externalID, serverID, adminID).Scan(&decided); err != nil {
			return err
		}
		if decided {
			return ErrOfferDecided
		}
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM notifications WHERE kind = 'link_offer' AND ref_id = ?`, id); err != nil {
		return err
	}
	if err := deleteUnusedMedia(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// AnswerMediaOffer is the user's answer to an administrator's link: accept
// (an offer, or a link declined or turned off before) or decline (an offer,
// or an accepted link: turned off). Accepting starts a first read (the
// whole history of the account, its suggestions all at once on the sync
// screen) and gives the link the libraries the owner shares with the
// account; declining stops the reading, and the administrator can't offer
// it again. The offer's notification is done either way. ErrNotFound: the
// user has no such administrator's link. It answers whether the state
// changed.
func (s *Store) AnswerMediaOffer(ctx context.Context, userID, accountID int64, accept bool, now time.Time) (bool, error) {
	at := formatTime(now)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	to := "declined"
	if accept {
		to = "accepted"
	}
	res, err := tx.ExecContext(ctx, `UPDATE media_accounts SET link_state = ?, decided_at = ?, first_read = ?, synced_at = NULL
		WHERE id = ? AND user_id = ? AND link = 'admin' AND link_state <> ?`, to, at, boolInt(accept), accountID, userID, to)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if n == 0 {
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM media_accounts WHERE id = ? AND user_id = ? AND link = 'admin')`,
			accountID, userID).Scan(&ok); err != nil {
			return false, err
		}
		if !ok {
			return false, ErrNotFound
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE notifications SET done_at = ? WHERE user_id = ? AND kind = 'link_offer' AND ref_id = ? AND done_at IS NULL`,
		at, userID, accountID); err != nil {
		return false, err
	}
	if n > 0 {
		// The history is read again from its start: what is stored already
		// is recognised, what happened while the link was off comes in.
		if _, err := tx.ExecContext(ctx, `UPDATE media_server_access SET history_cursor = NULL, polled_at = NULL WHERE account_id = ?`,
			accountID); err != nil {
			return false, err
		}
		if accept {
			rows, err := tx.QueryContext(ctx, `SELECT server_id FROM media_server_access WHERE account_id = ?`, accountID)
			if err != nil {
				return false, err
			}
			var servers []int64
			for rows.Next() {
				var id int64
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					return false, err
				}
				servers = append(servers, id)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return false, err
			}
			for _, sv := range servers {
				if err := grantSharedLibraries(ctx, tx, sv, accountID); err != nil {
					return false, err
				}
			}
		} else {
			if _, err := tx.ExecContext(ctx, `DELETE FROM media_library_access WHERE account_id = ?`, accountID); err != nil {
				return false, err
			}
			// What waited to become suggestions doesn't any more.
			if _, err := tx.ExecContext(ctx, `UPDATE media_item_states SET list_event_at = NULL, rating_event_at = NULL WHERE account_id = ?`,
				accountID); err != nil {
				return false, err
			}
		}
	}
	return n > 0, tx.Commit()
}

// MediaOffer is what the user sees of an administrator's link: who offered
// it, when, and the server it is on.
type MediaOffer struct {
	AccountName string // the Plex account's name
	State       string // "offered", "accepted", "declined"
	OfferedBy   string // the administrator's display name; "" when none (or deleted)
	OfferedAt   *time.Time
	ServerName  string
}

// MediaOffers reads the offers behind the user's administrator's links, by
// the links' ids.
func (s *Store) MediaOffers(ctx context.Context, userID int64) (map[int64]MediaOffer, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id, a.name, a.link_state, COALESCE(ob.display_name, ''), a.offered_at,
			COALESCE((SELECT sv.name FROM media_server_access x JOIN media_servers sv ON sv.id = x.server_id
				WHERE x.account_id = a.id ORDER BY sv.id LIMIT 1), '')
		FROM media_accounts a LEFT JOIN users ob ON ob.id = a.offered_by
		WHERE a.user_id = ? AND a.link = 'admin'`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]MediaOffer{}
	for rows.Next() {
		var id int64
		var o MediaOffer
		var at sql.NullString
		if err := rows.Scan(&id, &o.AccountName, &o.State, &o.OfferedBy, &at, &o.ServerName); err != nil {
			return nil, err
		}
		if o.OfferedAt, err = parseNullTime(at); err != nil {
			return nil, err
		}
		out[id] = o
	}
	return out, rows.Err()
}

// MediaAdminTarget is an accepted administrator's link on a server, as its
// poll reads it: the owner's access (address and server token) and the
// link's own history cursor.
type MediaAdminTarget struct {
	MediaPollTarget
	// OwnerAccountID is the account whose token reads it.
	OwnerAccountID int64
	LocalAccountID string // the account's id in the server's history
	FirstRead      bool
	// DecidedAt is when the link was accepted: the poll's writes need it
	// unchanged (declined and accepted again, it is another read).
	DecidedAt string
	// Readable: the owner's access can be read now (an address answered, a
	// token); a first read of a link that isn't readable ends empty.
	Readable bool
}

// MediaAdminTargets lists the accepted administrator's links of users who
// are not blocked (userID other than 0: of that user), each on its server,
// that are read for the first time or weren't polled since polledBefore.
// Only those the owner's usable access can read are Readable.
func (s *Store) MediaAdminTargets(ctx context.Context, userID int64, polledBefore time.Time) ([]MediaAdminTarget, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id, a.user_id, sv.id, sv.machine_id, sv.name, COALESCE(x.local_account_id, a.external_id),
			COALESCE(x.history_cursor, ''), COALESCE(x.full_checked_at, ''), a.first_read = 1, COALESCE(a.decided_at, ''), COALESCE(oa.id, 0), COALESCE(o.connection, ''), COALESCE(o.token_sealed, ''),
			oa.id IS NOT NULL AND oa.link = 'self' AND oa.link_state = 'accepted' AND oa.token_sealed IS NOT NULL AND oa.error IS NULL
				AND ou.blocked_at IS NULL AND o.error IS NULL AND o.connection IS NOT NULL AND o.token_sealed IS NOT NULL
		FROM media_accounts a JOIN users u ON u.id = a.user_id
		JOIN media_server_access x ON x.account_id = a.id
		JOIN media_servers sv ON sv.id = x.server_id
		LEFT JOIN media_accounts oa ON oa.id = sv.owner_account_id LEFT JOIN users ou ON ou.id = oa.user_id
		LEFT JOIN media_server_access o ON o.server_id = sv.id AND o.account_id = oa.id
		WHERE a.link = 'admin' AND a.link_state = 'accepted' AND u.blocked_at IS NULL AND (? = 0 OR a.user_id = ?)
			AND (a.first_read = 1 OR x.polled_at IS NULL OR x.polled_at < ?)
		ORDER BY a.id, sv.id`, userID, userID, formatTime(polledBefore))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MediaAdminTarget
	for rows.Next() {
		t := MediaAdminTarget{MediaPollTarget: MediaPollTarget{Cursors: MediaPollCursors{}}}
		var cursor, full string
		if err := rows.Scan(&t.AccountID, &t.UserID, &t.ServerID, &t.MachineID, &t.ServerName, &t.LocalAccountID, &cursor, &full,
			&t.FirstRead, &t.DecidedAt, &t.OwnerAccountID, &t.Connection, &t.TokenSealed, &t.Readable); err != nil {
			return nil, err
		}
		if cursor != "" {
			at, err := parseTime(cursor)
			if err != nil {
				return nil, fmt.Errorf("media poll cursor: %w", err)
			}
			t.Cursors[CursorHistory] = at
		}
		if full != "" {
			if t.FullCheckedAt, err = parseTime(full); err != nil {
				return nil, fmt.Errorf("media daily check: %w", err)
			}
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// adminWriteOK is the condition on a media_server_access row that a write
// of an administrator's link's poll needs: the link is still accepted (by
// the same acceptance), its user not blocked, and the server's owner still
// reads it with the token the poll used. Its arguments: server id, account
// id, decided_at, sealed token.
const adminWriteOK = `server_id = ? AND account_id = ?
	AND account_id IN (SELECT a.id FROM media_accounts a JOIN users u ON u.id = a.user_id
		WHERE a.link = 'admin' AND a.link_state = 'accepted' AND u.blocked_at IS NULL AND COALESCE(a.decided_at, '') = ?)
	AND EXISTS (SELECT 1 FROM media_servers sv JOIN media_server_access o ON o.server_id = sv.id AND o.account_id = sv.owner_account_id
		WHERE sv.id = media_server_access.server_id AND o.token_sealed = ?)`

// MediaAdminPolled records how far a poll of an administrator's link got
// (see adminWriteOK): the history cursor moves on (never back), and when
// at is not zero the poll ended at at.
func (s *Store) MediaAdminPolled(ctx context.Context, t MediaAdminTarget, cursor, at time.Time) error {
	res, err := s.db.ExecContext(ctx, `UPDATE media_server_access SET polled_at = COALESCE(?, polled_at),
		history_cursor = COALESCE(max(history_cursor, ?), history_cursor, ?)
		WHERE `+adminWriteOK, optTime(at), optTime(cursor), optTime(cursor), t.ServerID, t.AccountID, t.DecidedAt, t.TokenSealed)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrAdminLinkChanged // the link, or the owner's token, changed: the next poll reads on from the old cursor
	}
	return nil
}

// MediaAdminFullChecked marks the end of the daily check of an
// administrator's link on its server (see adminWriteOK).
func (s *Store) MediaAdminFullChecked(ctx context.Context, t MediaAdminTarget, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE media_server_access SET full_checked_at = ? WHERE `+adminWriteOK,
		formatTime(at), t.ServerID, t.AccountID, t.DecidedAt, t.TokenSealed)
	return err
}

// SaveMediaAdminPlays stores one batch of an administrator's link's plays,
// read from the owner's history of that account, in one transaction (see
// adminWriteOK). Each new play goes to the user's history, and counts in the
// link's state of the item as a play the suggestions are made from (a play
// is a finished one: the history lists nothing else). It answers the keys
// of the items that are not stored (the library scan hasn't seen them yet);
// their plays are left out.
func (s *Store) SaveMediaAdminPlays(ctx context.Context, t MediaAdminTarget, plays []MediaPlaySeen, now time.Time) ([]string, error) {
	if len(plays) == 0 {
		return nil, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE media_server_access SET polled_at = polled_at WHERE `+adminWriteOK,
		t.ServerID, t.AccountID, t.DecidedAt, t.TokenSealed)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return nil, err
	} else if n == 0 {
		return nil, ErrAdminLinkChanged
	}
	var unknown []string
	unknownSeen := map[string]bool{}
	for _, p := range plays {
		if p.ItemKey == "" || p.ViewedAt.IsZero() || p.AccountID != t.LocalAccountID {
			continue
		}
		ref, ok, err := itemRef(ctx, tx, t.ServerID, p.ItemKey)
		if err != nil {
			return nil, err
		}
		if !ok {
			if !unknownSeen[p.ItemKey] {
				unknownSeen[p.ItemKey] = true
				unknown = append(unknown, p.ItemKey)
			}
			continue
		}
		if ref.show {
			continue
		}
		key := "h:" + p.ID
		res, err := tx.ExecContext(ctx, `
			INSERT INTO watch_events (user_id, title_type, tmdb_id, episode_tmdb_id, season, number, watched_at, source,
				server_id, server_machine_id, server_name, item_key, play_number, external_key)
			VALUES (?, ?, NULLIF(?, 0), NULLIF(?, 0), ?, ?, ?, 'plex', ?, ?, ?, ?, NULL, ?)
			ON CONFLICT (user_id, server_machine_id, external_key) DO NOTHING`,
			t.UserID, ref.titleType, ref.tmdb, ref.episode, ref.season, ref.number, formatTime(p.ViewedAt),
			t.ServerID, t.MachineID, t.ServerName, p.ItemKey, key)
		if err != nil {
			return nil, fmt.Errorf("watch event: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil {
			return nil, err
		} else if n == 0 {
			continue // stored before
		}
		viewed := formatTime(p.ViewedAt)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO media_item_states (account_id, item_id, view_count, last_viewed_at, checked_at, list_event_at)
			VALUES (?, ?, 1, ?, ?, ?)
			ON CONFLICT (account_id, item_id) DO UPDATE SET view_count = view_count + 1,
				last_viewed_at = max(COALESCE(last_viewed_at, ''), excluded.last_viewed_at),
				checked_at = excluded.checked_at,
				list_event_at = max(COALESCE(list_event_at, ''), excluded.list_event_at)`,
			t.AccountID, ref.id, viewed, formatTime(now), viewed); err != nil {
			return nil, fmt.Errorf("media item state: %w", err)
		}
	}
	return unknown, tx.Commit()
}

// MediaAdminSynced marks the end of an administrator's link's sync, if it
// is still the acceptance the sync read (decidedAt).
func (s *Store) MediaAdminSynced(ctx context.Context, accountID int64, decidedAt string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE media_accounts SET synced_at = ?
		WHERE id = ? AND link = 'admin' AND link_state = 'accepted' AND COALESCE(decided_at, '') = ?`,
		formatTime(at), accountID, decidedAt)
	return err
}

// MediaAdminSameAcceptance says whether the administrator's link is still
// accepted by the acceptance decidedAt (not declined or accepted again).
func (s *Store) MediaAdminSameAcceptance(ctx context.Context, accountID int64, decidedAt string) (bool, error) {
	var same bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM media_accounts
		WHERE id = ? AND link = 'admin' AND link_state = 'accepted' AND COALESCE(decided_at, '') = ?)`, accountID, decidedAt).Scan(&same)
	return same, err
}

// MediaAccountExternal is the account's id on its service (the plex.tv id)
// and its name.
func (s *Store) MediaAccountExternal(ctx context.Context, accountID int64) (string, string, error) {
	var id, name string
	err := s.db.QueryRowContext(ctx, `SELECT external_id, name FROM media_accounts WHERE id = ?`, accountID).Scan(&id, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrNotFound
	}
	return id, name, err
}

// OfferableUser is a Framepage user an administrator may offer a link to.
type OfferableUser struct {
	ID   int64
	Name string // the display name, or the e-mail when there is none
}

// OfferableUsers lists the users who are not blocked, by name.
func (s *Store) OfferableUsers(ctx context.Context) ([]OfferableUser, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, COALESCE(NULLIF(display_name, ''), email) AS name FROM users
		WHERE blocked_at IS NULL ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OfferableUser{}
	for rows.Next() {
		var u OfferableUser
		if err := rows.Scan(&u.ID, &u.Name); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
