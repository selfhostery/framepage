package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"
)

// The libraries a user chooses to read with a media server account, and the
// items that aren't matched they ignore (docs/media-servers.md, "Import
// from Plex"). media_library_access holds only the libraries chosen: a
// library that is off isn't read, matched, suggested or shown as "On your
// server", and its items go once no account reads it.

// ErrLibraryNotAllowed: the library isn't one the account sees on the
// server, or Framepage can't read it (music, photos).
var ErrLibraryNotAllowed = errors.New("store: the library can't be chosen")

// ErrLibraryTypeOff: the library holds a type of titles the user turned
// off (movies, series) and isn't read already.
var ErrLibraryTypeOff = errors.New("store: the library's type of titles is turned off")

// MediaLibraryRef names a library of a server.
type MediaLibraryRef struct {
	ServerID int64
	Key      string
}

// grantChosenLibraries gives the account access to the libraries of the
// server the user chose to read, of those it sees now (libs).
func grantChosenLibraries(ctx context.Context, tx *sql.Tx, serverID, mediaServerAccountID int64, libs []MediaLibrary) error {
	chosen, err := chosenLibraries(ctx, tx, serverID, mediaServerAccountID)
	if err != nil {
		return err
	}
	for _, l := range libs {
		if !l.Supported() || !chosen[l.Key] {
			continue
		}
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
		if _, err := tx.ExecContext(ctx, `INSERT INTO media_library_access (server_id, library_key, media_server_account_id) VALUES (?, ?, ?)
			ON CONFLICT DO NOTHING`, serverID, l.Key, mediaServerAccountID); err != nil {
			return err
		}
	}
	return nil
}

// chosenLibraries are the keys of the libraries the user chose to read on a
// server with the account.
func chosenLibraries(ctx context.Context, tx *sql.Tx, serverID, mediaServerAccountID int64) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT library_key FROM media_library_choices WHERE server_id = ? AND media_server_account_id = ?`,
		serverID, mediaServerAccountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out[k] = true
	}
	return out, rows.Err()
}

// SetMediaLibraryChoices makes libs the libraries the user reads with their
// account: the others are off at once (their items go when no account reads
// them). The first choice starts the account's first read; a library turned
// on later is read like one (first_read again, and the poll reads every
// state of its server again from the beginning, since its cursors went past
// what was watched there). It answers whether something is to be read now.
// ErrNotFound: not the user's account; ErrLibraryNotAllowed: a library the
// account doesn't see on that server, or one Framepage can't read;
// ErrLibraryTypeOff: a library turned on whose type of titles isn't one of
// the user's library types (types; nil: every type). A library read already
// stays allowed when its type is turned off later: nothing is taken away.
func (s *Store) SetMediaLibraryChoices(ctx context.Context, accountID, mediaServerAccountID int64, libs []MediaLibraryRef, types []string, now time.Time) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	// Write first, so the write lock is taken at once.
	var chosenAt sql.NullString
	err = tx.QueryRowContext(ctx, `UPDATE media_server_accounts SET libraries_chosen_at = libraries_chosen_at
		WHERE id = ? AND account_id = ? RETURNING libraries_chosen_at`, mediaServerAccountID, accountID).Scan(&chosenAt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, err
	}
	type access struct {
		err  string
		libs []MediaLibrary
	}
	servers := map[int64]access{}
	rows, err := tx.QueryContext(ctx, `SELECT server_id, COALESCE(error, ''), libraries FROM media_server_access WHERE media_server_account_id = ?`, mediaServerAccountID)
	if err != nil {
		return false, err
	}
	for rows.Next() {
		var id int64
		var a access
		var raw sql.NullString
		if err := rows.Scan(&id, &a.err, &raw); err != nil {
			rows.Close()
			return false, err
		}
		if a.libs, err = parseLibrariesJSON(raw); err != nil {
			rows.Close()
			return false, err
		}
		servers[id] = a
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}
	hadBy := map[int64]map[string]bool{}
	for id := range servers {
		if hadBy[id], err = chosenLibraries(ctx, tx, id, mediaServerAccountID); err != nil {
			return false, err
		}
	}
	want := map[MediaLibraryRef]bool{}
	for _, ref := range libs {
		a, ok := servers[ref.ServerID]
		i := slices.IndexFunc(a.libs, func(l MediaLibrary) bool { return l.Key == ref.Key && l.Supported() })
		if !ok || i < 0 {
			return false, ErrLibraryNotAllowed
		}
		if !hadBy[ref.ServerID][ref.Key] && a.libs[i].TypeOff(types) {
			return false, ErrLibraryTypeOff
		}
		want[ref] = true
	}
	turnedOn := map[int64]bool{}
	for id, a := range servers {
		had := hadBy[id]
		for k := range had {
			// A server that didn't answer lists no libraries to choose from:
			// its choice is kept as it was, not taken for turned off.
			if want[MediaLibraryRef{id, k}] || a.err != "" {
				continue
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM media_library_choices WHERE server_id = ? AND media_server_account_id = ? AND library_key = ?`,
				id, mediaServerAccountID, k); err != nil {
				return false, err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM media_library_access WHERE server_id = ? AND media_server_account_id = ? AND library_key = ?`,
				id, mediaServerAccountID, k); err != nil {
				return false, err
			}
		}
		for ref := range want {
			if ref.ServerID != id || had[ref.Key] {
				continue
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO media_library_choices (server_id, media_server_account_id, library_key) VALUES (?, ?, ?)`,
				id, mediaServerAccountID, ref.Key); err != nil {
				return false, err
			}
			turnedOn[id] = true
		}
		// A refused token keeps no access; it comes back with the next read.
		if a.err != "token_refused" {
			if err := grantChosenLibraries(ctx, tx, id, mediaServerAccountID, a.libs); err != nil {
				return false, err
			}
		}
	}
	read := false
	switch {
	case !chosenAt.Valid:
		read = true
		if _, err := tx.ExecContext(ctx, `UPDATE media_server_accounts SET libraries_chosen_at = ?, first_read = 1 WHERE id = ?`,
			formatTime(now), mediaServerAccountID); err != nil {
			return false, err
		}
	case len(turnedOn) > 0:
		read = true
		if _, err := tx.ExecContext(ctx, `UPDATE media_server_accounts SET first_read = 1 WHERE id = ?`, mediaServerAccountID); err != nil {
			return false, err
		}
		for id := range turnedOn {
			if _, err := tx.ExecContext(ctx, `UPDATE media_server_access SET full_checked_at = NULL WHERE server_id = ? AND media_server_account_id = ?`,
				id, mediaServerAccountID); err != nil {
				return false, err
			}
		}
	}
	if err := deleteUnusedMedia(ctx, tx); err != nil {
		return false, err
	}
	return read, tx.Commit()
}

// SetMediaItemIgnored ignores, or shows again, an item that isn't matched
// on the import page, for the user. ErrNotFound: not a movie or series that
// isn't matched in a library the user reads.
func (s *Store) SetMediaItemIgnored(ctx context.Context, accountID, itemID int64, ignored bool, now time.Time) error {
	var ok bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM media_server_items i
		JOIN media_library_access la ON la.server_id = i.server_id AND la.library_key = i.library_key
		JOIN media_server_accounts a ON a.id = la.media_server_account_id
		WHERE i.id = ? AND i.type <> 'episode' AND i.match = 'none' AND a.account_id = ?)`, itemID, accountID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	var err error
	if ignored {
		_, err = s.db.ExecContext(ctx, `INSERT INTO media_item_ignores (account_id, item_id, ignored_at) VALUES (?, ?, ?)
			ON CONFLICT DO NOTHING`, accountID, itemID, formatTime(now))
	} else {
		_, err = s.db.ExecContext(ctx, `DELETE FROM media_item_ignores WHERE account_id = ? AND item_id = ?`, accountID, itemID)
	}
	return err
}
