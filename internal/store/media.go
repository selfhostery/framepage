package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// Media servers: the accounts users link (a plex.tv account), the servers
// those accounts can open and the libraries each account can open there
// (docs/media-servers.md). Tokens come in and go out only sealed
// (internal/secret); the store never sees one in the clear.

// ErrMediaAccountTaken: the media account is already linked to another
// Framepage user by their own sign-in.
var ErrMediaAccountTaken = errors.New("store: the media account belongs to another user")

const settingPlexClientID = "plex_client_id"

// PlexClientID is this Framepage server's client identifier for Plex
// (X-Plex-Client-Identifier), made once and kept: plex.tv lists every
// identifier as a device of the account.
func (s *Store) PlexClientID(ctx context.Context) (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	// The first caller's id wins; everyone reads it back.
	if _, err := s.db.ExecContext(ctx, `INSERT INTO app_settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO NOTHING`,
		settingPlexClientID, "framepage-"+hex.EncodeToString(b)); err != nil {
		return "", err
	}
	v, _, err := s.getSetting(ctx, settingPlexClientID)
	return v, err
}

// MediaLink is a user's own sign-in to a media account.
type MediaLink struct {
	UserID      int64
	Kind        string // "plex"
	ExternalID  string // the plex.tv user id
	Name        string
	TokenSealed string
	At          time.Time
}

// SaveMediaLink links the account to the user (a self link, accepted at
// once), or renews the sign-in of an account the user already linked: a new
// token and no error. An account another user linked by signing in is
// ErrMediaAccountTaken; one an administrator offered to someone becomes this
// user's own link. It answers the account's id.
func (s *Store) SaveMediaLink(ctx context.Context, l MediaLink) (int64, error) {
	at := formatTime(l.At)
	// One statement, so the write lock is taken at once: the WHERE keeps
	// another user's own link as it is (no row comes back then).
	var id int64
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO media_accounts (kind, external_id, name, user_id, link, link_state, decided_at, token_sealed, error, created_at, first_read)
		VALUES (?, ?, ?, ?, 'self', 'accepted', ?, ?, NULL, ?, 1)
		ON CONFLICT (kind, external_id) DO UPDATE SET
			-- A new sign-in of the same user's link keeps what was read; a
			-- link that becomes this user's starts with a first read.
			first_read = CASE WHEN media_accounts.user_id IS excluded.user_id AND media_accounts.link = 'self'
				THEN media_accounts.first_read ELSE 1 END,
			name = excluded.name, user_id = excluded.user_id, link = 'self', link_state = 'accepted',
			decided_at = CASE WHEN media_accounts.user_id = excluded.user_id AND media_accounts.link = 'self'
				THEN media_accounts.decided_at ELSE excluded.decided_at END,
			token_sealed = excluded.token_sealed, error = NULL
		WHERE media_accounts.user_id IS NULL OR media_accounts.user_id = excluded.user_id OR media_accounts.link <> 'self'
		RETURNING id`,
		l.Kind, l.ExternalID, l.Name, l.UserID, at, l.TokenSealed, at).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrMediaAccountTaken
	}
	return id, err
}

// MediaAccountToken is the sealed token of the user's own link.
// ErrNotFound when the user has no such account or no token for it.
func (s *Store) MediaAccountToken(ctx context.Context, userID, accountID int64) (string, error) {
	var tok sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT token_sealed FROM media_accounts WHERE id = ? AND user_id = ? AND link = 'self'`,
		accountID, userID).Scan(&tok)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !tok.Valid) {
		return "", ErrNotFound
	}
	return tok.String, err
}

// SetMediaAccountError marks an account (error "" clears the mark), but only
// while it still has the token that was used (tokenSealed): a check with an
// old token that ends after a new sign-in must not mark the new one.
func (s *Store) SetMediaAccountError(ctx context.Context, accountID int64, tokenSealed, code string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE media_accounts SET error = NULLIF(?, '') WHERE id = ? AND token_sealed = ?`,
		code, accountID, tokenSealed)
	return err
}

// MediaLibrary is one library of a server.
type MediaLibrary struct {
	Key, UUID, Title string
	Type             string // "movie" or "show"
	ScannedAt        time.Time
	// Read back only: when its items were last read (nil: never), and how
	// many movies or shows it has.
	SyncedAt *time.Time
	Items    int
	// Unmatched is how many of them are not matched (the administrator's
	// servers only).
	Unmatched int
}

// MediaServerSeen is a server as an account sees it now.
type MediaServerSeen struct {
	Kind, MachineID, Name string
	Owned                 bool   // the account owns it
	TokenSealed           string // the server's token for the account, sealed
	// Connection is the address that answered, "" when none did.
	Connection     string
	ConnectionType string // "local", "remote", "relay"; "" with no connection
	// Error says why the server can't be read ("" when it can).
	Error string
	// Libraries are the ones the account can open (only read when the server answered).
	Libraries []MediaLibrary
}

// SaveMediaServers stores what an account sees now: its servers, the
// address that answered and the libraries it can open. Servers and
// libraries it no longer sees lose its access; a server or a library that no
// account can open any more is deleted. A server that didn't answer keeps
// the libraries the account could open before (neither shown nor used until
// it answers again); one that refused the token loses them. The account's error is cleared.
// Nothing is stored when the account no longer has the token that was used
// (tokenSealed): a newer sign-in has read its servers, or will.
func (s *Store) SaveMediaServers(ctx context.Context, accountID int64, tokenSealed string, servers []MediaServerSeen, now time.Time) error {
	at := formatTime(now)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Write first, so the write lock is taken at once.
	res, err := tx.ExecContext(ctx, `UPDATE media_accounts SET checked_at = ?, error = NULL WHERE id = ? AND token_sealed = ?`,
		at, accountID, tokenSealed)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	keep := make([]any, 0, len(servers))
	for _, sv := range servers {
		var lastSeen any
		if sv.Error == "" {
			lastSeen = at
		}
		var serverID int64
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO media_servers (kind, machine_id, name, last_seen_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (kind, machine_id) DO UPDATE SET name = excluded.name,
				last_seen_at = COALESCE(excluded.last_seen_at, media_servers.last_seen_at)
			RETURNING id`, sv.Kind, sv.MachineID, sv.Name, lastSeen).Scan(&serverID); err != nil {
			return fmt.Errorf("media server: %w", err)
		}
		keep = append(keep, serverID)
		if sv.Owned {
			if _, err := tx.ExecContext(ctx, `UPDATE media_servers SET owner_account_id = ? WHERE id = ?`, accountID, serverID); err != nil {
				return err
			}
		} else if _, err := tx.ExecContext(ctx, `UPDATE media_servers SET owner_account_id = NULL WHERE id = ? AND owner_account_id = ?`, serverID, accountID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO media_server_access (server_id, account_id, token_sealed, connection, connection_type, checked_at, error, error_since)
			VALUES (?, ?, NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), ?, NULLIF(?, ''), CASE WHEN ? <> '' THEN ? END)
			ON CONFLICT (server_id, account_id) DO UPDATE SET token_sealed = excluded.token_sealed,
				connection = excluded.connection, connection_type = excluded.connection_type,
				checked_at = excluded.checked_at, error = excluded.error,
				error_since = CASE WHEN excluded.error IS NULL THEN NULL
					WHEN media_server_access.error IS excluded.error THEN COALESCE(media_server_access.error_since, excluded.checked_at)
					ELSE excluded.checked_at END`,
			serverID, accountID, sv.TokenSealed, sv.Connection, sv.ConnectionType, at, sv.Error, sv.Error, at); err != nil {
			return fmt.Errorf("media server access: %w", err)
		}
		// A refused token: what the account may open there is not known any
		// more, so its access goes. A server that didn't answer keeps it
		// (it is neither shown nor used while the server has a problem).
		if sv.Error == "" || sv.Error == "token_refused" {
			if _, err := tx.ExecContext(ctx, `DELETE FROM media_library_access WHERE server_id = ? AND account_id = ?`, serverID, accountID); err != nil {
				return err
			}
		}
		if sv.Error != "" {
			continue
		}
		for _, l := range sv.Libraries {
			var scanned any
			if !l.ScannedAt.IsZero() {
				scanned = formatTime(l.ScannedAt)
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO media_libraries (server_id, key, uuid, title, type, scanned_at) VALUES (?, ?, ?, ?, ?, ?)
				ON CONFLICT (server_id, key) DO UPDATE SET uuid = excluded.uuid, title = excluded.title,
					type = excluded.type, scanned_at = excluded.scanned_at`,
				serverID, l.Key, l.UUID, l.Title, l.Type, scanned); err != nil {
				return fmt.Errorf("media library: %w", err)
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO media_library_access (server_id, library_key, account_id) VALUES (?, ?, ?)`,
				serverID, l.Key, accountID); err != nil {
				return err
			}
		}
	}
	// The servers the account no longer sees.
	q := `DELETE FROM media_server_access WHERE account_id = ?`
	args := []any{accountID}
	if len(keep) > 0 {
		q += ` AND server_id NOT IN (` + placeholders(len(keep)) + `)`
		args = append(args, keep...)
	}
	if _, err := tx.ExecContext(ctx, q, args...); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE media_servers SET owner_account_id = NULL WHERE owner_account_id = ?
		AND id NOT IN (SELECT server_id FROM media_server_access WHERE account_id = ?)`, accountID, accountID); err != nil {
		return err
	}
	if err := deleteUnusedMedia(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// deleteUnusedMedia deletes the libraries and servers no account can open.
func deleteUnusedMedia(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM media_libraries WHERE NOT EXISTS (
		SELECT 1 FROM media_library_access a WHERE a.server_id = media_libraries.server_id AND a.library_key = media_libraries.key)`); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM media_servers WHERE NOT EXISTS (
		SELECT 1 FROM media_server_access a WHERE a.server_id = media_servers.id)`)
	return err
}

// DeleteMediaAccount disconnects the user's own link: the account goes with
// its tokens and its access to servers and libraries (the list, ratings and
// plays stay). Servers and libraries no account can open any more go too.
// ErrNotFound when the user has no such link.
func (s *Store) DeleteMediaAccount(ctx context.Context, userID, accountID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM media_accounts WHERE id = ? AND user_id = ? AND link = 'self'`, accountID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if err := deleteUnusedMedia(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// MediaAccount is a user's link to a media account, with what it sees.
type MediaAccount struct {
	ID        int64
	Kind      string
	Name      string
	Link      string // "self" or "admin"
	State     string // "offered", "accepted", "declined"
	DecidedAt *time.Time
	CheckedAt *time.Time
	SyncedAt  *time.Time // the end of the last sync; nil: never
	// FirstRead: the account is being read for the first time (its
	// suggestions wait until it is done; MediaFirstReading).
	FirstRead  bool
	Error      string
	Servers    []MediaServer
	ExternalID string
	// Paused: an accepted administrator's link that can't be read now, and
	// why (PausedOwnerDisconnected, PausedOwnerUnavailable); "" otherwise.
	Paused string
	// LinkedUsers: for the user's own link, how many other users read an
	// accepted administrator's link through a server it owns (they stop
	// when it is disconnected).
	LinkedUsers int
}

// Why an administrator's link is paused.
const (
	// PausedOwnerDisconnected: the server's owner disconnected their Plex in
	// Framepage; the link resumes when they connect the same account again.
	PausedOwnerDisconnected = "owner_disconnected"
	// PausedOwnerUnavailable: the owner's Plex can't be read now (plex.tv
	// refused its sign-in, or the owner is blocked).
	PausedOwnerUnavailable = "owner_unavailable"
)

// pausedSQL is why the administrator's link a is paused, empty when it isn't.
const pausedSQL = `CASE WHEN a.link <> 'admin' OR a.link_state <> 'accepted' THEN ''
	WHEN EXISTS (SELECT 1 FROM media_server_access px JOIN media_servers psv ON psv.id = px.server_id
		WHERE px.account_id = a.id AND psv.owner_account_id IS NULL) THEN '` + PausedOwnerDisconnected + `'
	WHEN EXISTS (SELECT 1 FROM media_server_access px JOIN media_servers psv ON psv.id = px.server_id
		JOIN media_accounts poa ON poa.id = psv.owner_account_id JOIN users pou ON pou.id = poa.user_id
		WHERE px.account_id = a.id AND NOT (poa.link = 'self' AND poa.link_state = 'accepted' AND poa.token_sealed IS NOT NULL
			AND poa.error IS NULL AND pou.blocked_at IS NULL)) THEN '` + PausedOwnerUnavailable + `'
	ELSE '' END`

// linkedUsersSQL counts the other users, not blocked, whose accepted
// administrator's links are on servers the account a owns.
const linkedUsersSQL = `(SELECT COUNT(DISTINCT l.user_id) FROM media_servers lsv
	JOIN media_server_access lx ON lx.server_id = lsv.id JOIN media_accounts l ON l.id = lx.account_id JOIN users lu ON lu.id = l.user_id
	WHERE lsv.owner_account_id = a.id AND l.link = 'admin' AND l.link_state = 'accepted' AND l.user_id IS NOT a.user_id AND lu.blocked_at IS NULL)`

// MediaServer is a server as one account sees it.
type MediaServer struct {
	ID             int64
	Kind           string
	Name           string
	Owned          bool
	Connection     string
	ConnectionType string
	CheckedAt      time.Time
	Error          string
	// SyncedAt is when every library listed was last read (the oldest of
	// them); nil when one never was or none is listed.
	SyncedAt  *time.Time
	Libraries []MediaLibrary
}

// MediaAccounts lists the user's links, each with the servers and libraries
// it can open, in a stable order (accounts as linked, servers and libraries
// by name). Nothing secret comes out.
func (s *Store) MediaAccounts(ctx context.Context, userID int64) ([]MediaAccount, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id, a.kind, a.external_id, a.name, a.link, a.link_state, a.decided_at, a.checked_at, a.synced_at, a.first_read = 1,
			COALESCE(a.error, ''), `+pausedSQL+`, `+linkedUsersSQL+`
		FROM media_accounts a WHERE a.user_id = ? ORDER BY a.id`, userID)
	if err != nil {
		return nil, err
	}
	var out []MediaAccount
	for rows.Next() {
		var a MediaAccount
		var decided, checked, synced sql.NullString
		if err := rows.Scan(&a.ID, &a.Kind, &a.ExternalID, &a.Name, &a.Link, &a.State, &decided, &checked, &synced, &a.FirstRead, &a.Error, &a.Paused, &a.LinkedUsers); err != nil {
			rows.Close()
			return nil, err
		}
		if a.DecidedAt, err = parseNullTime(decided); err != nil {
			rows.Close()
			return nil, err
		}
		if a.CheckedAt, err = parseNullTime(checked); err != nil {
			rows.Close()
			return nil, err
		}
		if a.SyncedAt, err = parseNullTime(synced); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Servers, err = s.mediaServersOf(ctx, out[i].ID); err != nil {
			return nil, err
		}
		// Another user's sync may have read all of this account's libraries
		// since its own sync: then its items are as fresh as those reads.
		if t := librariesSyncedAt(out[i].Servers); t != nil && (out[i].SyncedAt == nil || t.After(*out[i].SyncedAt)) {
			out[i].SyncedAt = t
		}
	}
	return out, nil
}

func (s *Store) mediaServersOf(ctx context.Context, accountID int64) ([]MediaServer, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT sv.id, sv.kind, sv.name, COALESCE(sv.owner_account_id = a.account_id, 0),
			COALESCE(a.connection, ''), COALESCE(a.connection_type, ''), a.checked_at, COALESCE(a.error, '')
		FROM media_server_access a JOIN media_servers sv ON sv.id = a.server_id
		WHERE a.account_id = ? ORDER BY sv.name COLLATE NOCASE, sv.id`, accountID)
	if err != nil {
		return nil, err
	}
	var out []MediaServer
	for rows.Next() {
		var m MediaServer
		var checked string
		if err := rows.Scan(&m.ID, &m.Kind, &m.Name, &m.Owned, &m.Connection, &m.ConnectionType, &checked, &m.Error); err != nil {
			rows.Close()
			return nil, err
		}
		if m.CheckedAt, err = parseTime(checked); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Error != "" {
			// What the account may open there can't be known now.
			continue
		}
		lrows, err := s.db.QueryContext(ctx, `
			SELECT l.key, l.uuid, l.title, l.type, l.scanned_at, l.synced_at,
				(SELECT COUNT(*) FROM media_items i WHERE i.server_id = l.server_id AND i.library_key = l.key AND i.type <> 'episode')
			FROM media_library_access la JOIN media_libraries l ON l.server_id = la.server_id AND l.key = la.library_key
			WHERE la.server_id = ? AND la.account_id = ? ORDER BY l.title COLLATE NOCASE, l.key`, out[i].ID, accountID)
		if err != nil {
			return nil, err
		}
		allSynced := true
		for lrows.Next() {
			var l MediaLibrary
			var scanned, synced sql.NullString
			if err := lrows.Scan(&l.Key, &l.UUID, &l.Title, &l.Type, &scanned, &synced, &l.Items); err != nil {
				lrows.Close()
				return nil, err
			}
			if t, err := parseNullTime(scanned); err != nil {
				lrows.Close()
				return nil, err
			} else if t != nil {
				l.ScannedAt = *t
			}
			if l.SyncedAt, err = parseNullTime(synced); err != nil {
				lrows.Close()
				return nil, err
			}
			switch {
			case l.SyncedAt == nil:
				allSynced = false
			case out[i].SyncedAt == nil || l.SyncedAt.Before(*out[i].SyncedAt):
				out[i].SyncedAt = l.SyncedAt
			}
			out[i].Libraries = append(out[i].Libraries, l)
		}
		lrows.Close()
		if err := lrows.Err(); err != nil {
			return nil, err
		}
		if !allSynced {
			out[i].SyncedAt = nil
		}
	}
	return out, nil
}

// librariesSyncedAt is when every library the account can read was last
// read (the oldest of them), nil when it has none or one was never read.
func librariesSyncedAt(servers []MediaServer) *time.Time {
	var oldest *time.Time
	for _, sv := range servers {
		if sv.Error != "" || len(sv.Libraries) == 0 {
			continue
		}
		if sv.SyncedAt == nil {
			return nil
		}
		if oldest == nil || sv.SyncedAt.Before(*oldest) {
			oldest = sv.SyncedAt
		}
	}
	return oldest
}

// placeholders is "?, ?, …" for n values.
func placeholders(n int) string {
	b := make([]byte, 0, 3*n)
	for i := 0; i < n; i++ {
		if i > 0 {
			b = append(b, ", "...)
		}
		b = append(b, '?')
	}
	return string(b)
}

func parseNullTime(s sql.NullString) (*time.Time, error) {
	if !s.Valid {
		return nil, nil
	}
	t, err := parseTime(s.String)
	if err != nil {
		return nil, err
	}
	return &t, nil
}
