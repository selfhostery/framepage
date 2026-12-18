package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Media servers: the accounts users link (a plex.tv account), the servers
// those accounts can open and the libraries each account can open there
// (docs/media-servers.md). Tokens come in and go out only sealed
// (internal/secret); the store never sees one in the clear.

// ErrMediaServerAccountTaken: the media server account (a Plex account or Plex Home
// profile) is already connected to another Framepage user.
var ErrMediaServerAccountTaken = errors.New("store: the media server account belongs to another account")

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

// MediaLink is a user's sign-in to a media server account.
type MediaLink struct {
	AccountID   int64
	Kind        string // "plex"
	ExternalID  string // the plex.tv user id
	Name        string
	TokenSealed string
	At          time.Time
}

// SaveMediaLink connects the account to the user, or renews the sign-in of
// an account the user already connected: a new token and no error. An
// account another user connected is ErrMediaServerAccountTaken. It answers the
// account's id.
func (s *Store) SaveMediaLink(ctx context.Context, l MediaLink) (int64, error) {
	at := formatTime(l.At)
	// One statement, so the write lock is taken at once: the WHERE keeps
	// another user's account as it is (no row comes back then). A new
	// sign-in of the same user's account keeps what was read.
	var id int64
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO media_server_accounts (kind, external_id, name, account_id, linked_at, token_sealed, error, created_at, first_read)
		VALUES (?, ?, ?, ?, ?, ?, NULL, ?, 1)
		ON CONFLICT (kind, external_id) DO UPDATE SET
			name = excluded.name, token_sealed = excluded.token_sealed, error = NULL
		WHERE media_server_accounts.account_id = excluded.account_id
		RETURNING id`,
		l.Kind, l.ExternalID, l.Name, l.AccountID, at, l.TokenSealed, at).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrMediaServerAccountTaken
	}
	return id, err
}

// MediaServerAccountToken is the sealed token of the user's account.
// ErrNotFound when the user has no such account.
func (s *Store) MediaServerAccountToken(ctx context.Context, accountID, mediaServerAccountID int64) (string, error) {
	var tok string
	err := s.db.QueryRowContext(ctx, `SELECT token_sealed FROM media_server_accounts WHERE id = ? AND account_id = ?`,
		mediaServerAccountID, accountID).Scan(&tok)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return tok, err
}

// SetMediaServerAccountError marks an account (error "" clears the mark), but only
// while it still has the token that was used (tokenSealed): a check with an
// old token that ends after a new sign-in must not mark the new one.
func (s *Store) SetMediaServerAccountError(ctx context.Context, mediaServerAccountID int64, tokenSealed, code string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE media_server_accounts SET error = NULLIF(?, '') WHERE id = ? AND token_sealed = ?`,
		code, mediaServerAccountID, tokenSealed)
	return err
}

// MediaLibrary is one library of a server.
type MediaLibrary struct {
	Key, UUID, Title string
	// Type is "movie" or "show" for the libraries Framepage can read; any
	// other (Plex's "artist", "photo") is only shown.
	Type      string
	ScannedAt time.Time
	// Size is how many movies, series, tracks or photos the server says it
	// has, and Episodes how many episodes a library of series has (asked
	// when the servers are read, before anything is read).
	Size, Episodes int
	// Read back only: whether the user chose to read it, when its items were
	// last read (nil: never), and how many movies or series of it are stored.
	Read     bool
	SyncedAt *time.Time
	Items    int
}

// Supported tells whether Framepage can read the library (movies or series).
func (l MediaLibrary) Supported() bool { return supportedLibraryType(l.Type) }

func supportedLibraryType(t string) bool { return t == "movie" || t == "show" }

// LibraryTitleType is the type of titles a library of movies or series
// holds: "movie" or "series".
func LibraryTitleType(libraryType string) string {
	if libraryType == "show" {
		return TitleTypeSeries
	}
	return TitleTypeMovie
}

// TypeOff tells whether the library holds a type of titles that isn't one
// of the user's library types (types; nil: every type is on). A library
// Framepage can't read holds none.
func (l MediaLibrary) TypeOff(types []string) bool {
	return l.Supported() && types != nil && !slices.Contains(types, LibraryTitleType(l.Type))
}

// mediaLibraryJSON is a library in media_server_access.libraries.
type mediaLibraryJSON struct {
	Key       string `json:"key"`
	UUID      string `json:"uuid"`
	Title     string `json:"title"`
	Type      string `json:"type"`
	ScannedAt string `json:"scannedAt,omitempty"`
	Size      int    `json:"size"`
	Episodes  int    `json:"episodes"`
}

func librariesJSON(libs []MediaLibrary) (string, error) {
	out := make([]mediaLibraryJSON, 0, len(libs))
	for _, l := range libs {
		j := mediaLibraryJSON{Key: l.Key, UUID: l.UUID, Title: l.Title, Type: l.Type, Size: l.Size, Episodes: l.Episodes}
		if !l.ScannedAt.IsZero() {
			j.ScannedAt = formatTime(l.ScannedAt)
		}
		out = append(out, j)
	}
	b, err := json.Marshal(out)
	return string(b), err
}

func parseLibrariesJSON(s sql.NullString) ([]MediaLibrary, error) {
	if !s.Valid {
		return nil, nil
	}
	var in []mediaLibraryJSON
	if err := json.Unmarshal([]byte(s.String), &in); err != nil {
		return nil, err
	}
	out := make([]MediaLibrary, 0, len(in))
	for _, j := range in {
		l := MediaLibrary{Key: j.Key, UUID: j.UUID, Title: j.Title, Type: j.Type, Size: j.Size, Episodes: j.Episodes}
		if j.ScannedAt != "" {
			t, err := parseTime(j.ScannedAt)
			if err != nil {
				return nil, err
			}
			l.ScannedAt = t
		}
		out = append(out, l)
	}
	return out, nil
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
func (s *Store) SaveMediaServers(ctx context.Context, mediaServerAccountID int64, tokenSealed string, servers []MediaServerSeen, now time.Time) error {
	at := formatTime(now)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Write first, so the write lock is taken at once.
	res, err := tx.ExecContext(ctx, `UPDATE media_server_accounts SET checked_at = ?, error = NULL WHERE id = ? AND token_sealed = ?`,
		at, mediaServerAccountID, tokenSealed)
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
			if _, err := tx.ExecContext(ctx, `UPDATE media_servers SET owner_media_server_account_id = ? WHERE id = ?`, mediaServerAccountID, serverID); err != nil {
				return err
			}
		} else if _, err := tx.ExecContext(ctx, `UPDATE media_servers SET owner_media_server_account_id = NULL WHERE id = ? AND owner_media_server_account_id = ?`, serverID, mediaServerAccountID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO media_server_access (server_id, media_server_account_id, token_sealed, connection, connection_type, checked_at, error, error_since)
			VALUES (?, ?, NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), ?, NULLIF(?, ''), CASE WHEN ? <> '' THEN ? END)
			ON CONFLICT (server_id, media_server_account_id) DO UPDATE SET token_sealed = excluded.token_sealed,
				connection = excluded.connection, connection_type = excluded.connection_type,
				checked_at = excluded.checked_at, error = excluded.error,
				error_since = CASE WHEN excluded.error IS NULL THEN NULL
					WHEN media_server_access.error IS excluded.error THEN COALESCE(media_server_access.error_since, excluded.checked_at)
					ELSE excluded.checked_at END`,
			serverID, mediaServerAccountID, sv.TokenSealed, sv.Connection, sv.ConnectionType, at, sv.Error, sv.Error, at); err != nil {
			return fmt.Errorf("media server access: %w", err)
		}
		// A refused token: what the account may open there is not known any
		// more, so its access goes. A server that didn't answer keeps it
		// (it is neither shown nor used while the server has a problem).
		if sv.Error == "" || sv.Error == "token_refused" {
			if _, err := tx.ExecContext(ctx, `DELETE FROM media_library_access WHERE server_id = ? AND media_server_account_id = ?`, serverID, mediaServerAccountID); err != nil {
				return err
			}
		}
		if sv.Error != "" {
			continue
		}
		libs, err := librariesJSON(sv.Libraries)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE media_server_access SET libraries = ? WHERE server_id = ? AND media_server_account_id = ?`,
			libs, serverID, mediaServerAccountID); err != nil {
			return err
		}
		if err := grantChosenLibraries(ctx, tx, serverID, mediaServerAccountID, sv.Libraries); err != nil {
			return err
		}
	}
	// The servers the account no longer sees.
	q := `DELETE FROM media_server_access WHERE media_server_account_id = ?`
	args := []any{mediaServerAccountID}
	if len(keep) > 0 {
		q += ` AND server_id NOT IN (` + placeholders(len(keep)) + `)`
		args = append(args, keep...)
	}
	if _, err := tx.ExecContext(ctx, q, args...); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE media_servers SET owner_media_server_account_id = NULL WHERE owner_media_server_account_id = ?
		AND id NOT IN (SELECT server_id FROM media_server_access WHERE media_server_account_id = ?)`, mediaServerAccountID, mediaServerAccountID); err != nil {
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

// DeleteMediaServerAccount disconnects the user's account: the account goes with
// its tokens and its access to servers and libraries (the library, ratings and
// plays stay). Servers and libraries no account can open any more go too. When
// the user has no account left, their open suggestions go as well; the
// accepted and declined stay, so a declined one is not offered again after
// connecting anew.
// ErrNotFound when the user has no such link.
func (s *Store) DeleteMediaServerAccount(ctx context.Context, accountID, mediaServerAccountID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM media_server_accounts WHERE id = ? AND account_id = ?`, mediaServerAccountID, accountID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if err := deleteUnusedMedia(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM media_suggestions WHERE account_id = ? AND state = 'open'
		AND NOT EXISTS (SELECT 1 FROM media_server_accounts WHERE account_id = ?)`, accountID, accountID); err != nil {
		return err
	}
	return tx.Commit()
}

// MediaServerAccount is a user's media server account, with what it sees.
type MediaServerAccount struct {
	ID       int64
	Kind     string
	Name     string
	LinkedAt time.Time
	// CheckedAt: when its servers were last read; nil: never.
	CheckedAt *time.Time
	SyncedAt  *time.Time // the end of the last sync; nil: never
	// FirstRead: the account is being read for the first time, or a
	// library just turned on is (its suggestions wait until it is done;
	// MediaFirstReading).
	FirstRead bool
	// LibrariesChosen: the user chose the libraries to read; until then
	// only the servers and their libraries are read.
	LibrariesChosen bool
	Error           string
	Servers         []MediaServer
	ExternalID      string
}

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

// MediaServerAccounts lists the user's accounts, each with the servers and libraries
// it can open, in a stable order (accounts as linked, servers and libraries
// by name). Nothing secret comes out.
func (s *Store) MediaServerAccounts(ctx context.Context, accountID int64) ([]MediaServerAccount, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id, a.kind, a.external_id, a.name, a.linked_at, a.checked_at, a.synced_at, a.first_read = 1,
			a.libraries_chosen_at IS NOT NULL, COALESCE(a.error, '')
		FROM media_server_accounts a WHERE a.account_id = ? ORDER BY a.id`, accountID)
	if err != nil {
		return nil, err
	}
	var out []MediaServerAccount
	for rows.Next() {
		var a MediaServerAccount
		var linked string
		var checked, synced sql.NullString
		if err := rows.Scan(&a.ID, &a.Kind, &a.ExternalID, &a.Name, &linked, &checked, &synced, &a.FirstRead, &a.LibrariesChosen, &a.Error); err != nil {
			rows.Close()
			return nil, err
		}
		if a.LinkedAt, err = parseTime(linked); err != nil {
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

func (s *Store) mediaServersOf(ctx context.Context, mediaServerAccountID int64) ([]MediaServer, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT sv.id, sv.kind, sv.name, COALESCE(sv.owner_media_server_account_id = a.media_server_account_id, 0),
			COALESCE(a.connection, ''), COALESCE(a.connection_type, ''), a.checked_at, COALESCE(a.error, ''), a.libraries
		FROM media_server_access a JOIN media_servers sv ON sv.id = a.server_id
		WHERE a.media_server_account_id = ? ORDER BY sv.name COLLATE NOCASE, sv.id`, mediaServerAccountID)
	if err != nil {
		return nil, err
	}
	var out []MediaServer
	var seen [][]MediaLibrary // every library each server listed, read or not
	for rows.Next() {
		var m MediaServer
		var checked string
		var libs sql.NullString
		if err := rows.Scan(&m.ID, &m.Kind, &m.Name, &m.Owned, &m.Connection, &m.ConnectionType, &checked, &m.Error, &libs); err != nil {
			rows.Close()
			return nil, err
		}
		if m.CheckedAt, err = parseTime(checked); err != nil {
			rows.Close()
			return nil, err
		}
		all, err := parseLibrariesJSON(libs)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, m)
		seen = append(seen, all)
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
				(SELECT COUNT(*) FROM media_server_items i WHERE i.server_id = l.server_id AND i.library_key = l.key AND i.type <> 'episode')
			FROM media_library_access la JOIN media_libraries l ON l.server_id = la.server_id AND l.key = la.library_key
			WHERE la.server_id = ? AND la.media_server_account_id = ? ORDER BY l.title COLLATE NOCASE, l.key`, out[i].ID, mediaServerAccountID)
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
			l.Read = true
			out[i].Libraries = append(out[i].Libraries, l)
		}
		lrows.Close()
		if err := lrows.Err(); err != nil {
			return nil, err
		}
		if !allSynced {
			out[i].SyncedAt = nil
		}
		out[i].Libraries = withUnread(out[i].Libraries, seen[i])
	}
	return out, nil
}

// withUnread is every library the server listed (all, by title), the ones
// read as read lists them; without a list (not read since the libraries were
// chosen), the ones read.
func withUnread(read, all []MediaLibrary) []MediaLibrary {
	if all == nil {
		return read
	}
	byKey := make(map[string]MediaLibrary, len(read))
	for _, l := range read {
		byKey[l.Key] = l
	}
	out := make([]MediaLibrary, 0, len(all))
	for _, l := range all {
		if r, ok := byKey[l.Key]; ok {
			r.Size, r.Episodes = l.Size, l.Episodes
			out = append(out, r)
			delete(byKey, l.Key)
			continue
		}
		out = append(out, l)
	}
	for _, l := range read { // read, though the server didn't list it last time
		if _, ok := byKey[l.Key]; ok {
			out = append(out, l)
		}
	}
	slices.SortStableFunc(out, func(a, b MediaLibrary) int {
		if c := strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)); c != 0 {
			return c
		}
		return strings.Compare(a.Key, b.Key)
	})
	return out
}

// librariesSyncedAt is when every library the account can read was last
// read (the oldest of them), nil when it has none or one was never read.
func librariesSyncedAt(servers []MediaServer) *time.Time {
	var oldest *time.Time
	for _, sv := range servers {
		if sv.Error != "" || !slices.ContainsFunc(sv.Libraries, func(l MediaLibrary) bool { return l.Read }) {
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
