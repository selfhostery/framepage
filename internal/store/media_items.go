package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// What is on the media servers (media_items) and the sync that reads it
// (docs/media-servers.md, "Background jobs"): the accounts due for a sync,
// the libraries an account scans, the items of a scan saved in batches, the
// matching to TMDB and the items that are not matched.

// mediaAccountUsable is the condition on an account (a) and its user (u)
// under which its servers are read and its access counts: the user's own
// link, accepted, with a token plex.tv still takes, and a user who is not
// blocked.
const mediaAccountUsable = `a.link = 'self' AND a.link_state = 'accepted' AND a.token_sealed IS NOT NULL
	AND a.error IS NULL AND u.blocked_at IS NULL`

// mediaAccountCounts is the condition on an account (a) and its user (u)
// under which what it did counts for the user (suggestions, the libraries
// they can open): a usable own link, or an administrator's link the user
// accepted (it has no token: it is read with the server owner's).
const mediaAccountCounts = `a.link_state = 'accepted' AND u.blocked_at IS NULL
	AND (a.link = 'admin' OR (a.token_sealed IS NOT NULL AND a.error IS NULL))`

// MediaSyncAccount is an account the sync reads: its id and its sealed
// plex.tv token.
type MediaSyncAccount struct {
	ID, UserID  int64
	TokenSealed string
	// FirstRead: this sync is the account's first read (docs/media-servers.md,
	// "the first connection").
	FirstRead bool
	// Acceptance: for an administrator's link, the acceptance (decided_at)
	// the read belongs to; its first read is ended only while it holds.
	// nil for the user's own link.
	Acceptance *string
}

// MediaAccountsToSync lists the accounts whose last sync ended before
// syncedBefore (or that never synced), oldest first; userID other than 0
// limits it to that user's accounts.
func (s *Store) MediaAccountsToSync(ctx context.Context, userID int64, syncedBefore time.Time) ([]MediaSyncAccount, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id, a.user_id, a.token_sealed, a.first_read = 1 FROM media_accounts a JOIN users u ON u.id = a.user_id
		WHERE `+mediaAccountUsable+` AND (? = 0 OR a.user_id = ?) AND (a.synced_at IS NULL OR a.synced_at < ?)
		ORDER BY a.synced_at IS NOT NULL, a.synced_at, a.id`, userID, userID, formatTime(syncedBefore))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MediaSyncAccount
	for rows.Next() {
		var a MediaSyncAccount
		if err := rows.Scan(&a.ID, &a.UserID, &a.TokenSealed, &a.FirstRead); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// MediaAccountSyncable tells whether the account may still be synced with
// this token: checked again when its turn comes, as its user may have been
// blocked (or it disconnected) since the round began.
func (s *Store) MediaAccountSyncable(ctx context.Context, accountID int64, tokenSealed string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `
		SELECT count(*) FROM media_accounts a JOIN users u ON u.id = a.user_id
		WHERE a.id = ? AND a.token_sealed = ? AND `+mediaAccountUsable, accountID, tokenSealed).Scan(&n)
	return n > 0, err
}

// MediaSyncedAccount marks the end of an account's sync, while it still has
// the token the sync used.
func (s *Store) MediaSyncedAccount(ctx context.Context, accountID int64, tokenSealed string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE media_accounts SET synced_at = ? WHERE id = ? AND token_sealed = ?`,
		formatTime(at), accountID, tokenSealed)
	return err
}

// MediaScanTarget is a library an account can open on a server that
// answered it: what a scan needs to read it with that account's token.
type MediaScanTarget struct {
	ServerID    int64
	MachineID   string
	ServerName  string
	Connection  string
	TokenSealed string // the server's token for the account, sealed
	LibraryKey  string
	LibraryType string // "movie" or "show"
}

// MediaScanTargets lists the libraries the account can open on the servers
// that answered it with its token, in a stable order.
func (s *Store) MediaScanTargets(ctx context.Context, accountID int64) ([]MediaScanTarget, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT sv.id, sv.machine_id, sv.name, x.connection, x.token_sealed, l.key, l.type
		FROM media_library_access la
		JOIN media_server_access x ON x.server_id = la.server_id AND x.account_id = la.account_id
		JOIN media_servers sv ON sv.id = la.server_id
		JOIN media_libraries l ON l.server_id = la.server_id AND l.key = la.library_key
		JOIN media_accounts a ON a.id = la.account_id JOIN users u ON u.id = a.user_id
		WHERE la.account_id = ? AND x.error IS NULL AND x.connection IS NOT NULL AND x.token_sealed IS NOT NULL
			AND `+mediaAccountUsable+`
		ORDER BY sv.id, l.type = 'show', l.key`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MediaScanTarget
	for rows.Next() {
		var t MediaScanTarget
		if err := rows.Scan(&t.ServerID, &t.MachineID, &t.ServerName, &t.Connection, &t.TokenSealed, &t.LibraryKey, &t.LibraryType); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SetMediaAccessError marks what a scan found about an account on a server
// (token_refused, unreachable, …), while the access still has the server
// token the scan used. A refused token takes the account's access to the
// server's libraries away: Framepage no longer knows what it may open (the
// libraries no account can open go, with their items).
func (s *Store) SetMediaAccessError(ctx context.Context, serverID, accountID int64, tokenSealed, code string, at time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE media_server_access SET error = ?1, checked_at = ?2,
			error_since = CASE WHEN error IS ?1 THEN COALESCE(error_since, ?2) ELSE ?2 END
		WHERE server_id = ?3 AND account_id = ?4 AND token_sealed = ?5`, code, formatTime(at), serverID, accountID, tokenSealed)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	if code == "token_refused" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM media_library_access WHERE server_id = ? AND account_id = ?`, serverID, accountID); err != nil {
			return err
		}
		if err := deleteUnusedMedia(ctx, tx); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MediaItemSeen is an item as a scan reads it.
type MediaItemSeen struct {
	Key     string // the server's id (Plex ratingKey)
	Type    string // "movie", "show", "episode"
	GUID    string
	TMDB    int // 0 when the server gave none
	IMDb    string
	TVDB    int
	Title   string
	Year    int
	File    string
	ShowKey string // an episode's show
	Season  int
	Number  int
	AddedAt time.Time
}

// SaveMediaItems stores one batch of a library's items in one transaction:
// new ones are added, the others updated and marked seen at seenAt. A movie
// or a show that came with a TMDB id is matched by it; when what the server
// says it is changed (its guid, ids, title or year), an earlier match is
// dropped and done again. An episode whose show isn't stored is left out.
func (s *Store) SaveMediaItems(ctx context.Context, serverID int64, libraryKey string, items []MediaItemSeen, seenAt time.Time) error {
	if len(items) == 0 {
		return nil
	}
	at := formatTime(seenAt)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Write first, so the write lock is taken at once; a library that is gone
	// meanwhile (its last account disconnected) takes nothing.
	res, err := tx.ExecContext(ctx, `UPDATE media_libraries SET synced_at = synced_at WHERE server_id = ? AND key = ?`,
		serverID, libraryKey)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	type stored struct {
		guid, imdb, title string
		tmdb, tvdb, year  int
		match             string
	}
	keys := make([]any, 0, len(items))
	for _, it := range items {
		keys = append(keys, it.Key)
	}
	old := map[string]stored{}
	rows, err := tx.QueryContext(ctx, `SELECT external_key, guid, COALESCE(tmdb_id, 0), COALESCE(imdb_id, ''), COALESCE(tvdb_id, 0),
		title, COALESCE(year, 0), COALESCE(match, '') FROM media_items WHERE server_id = ? AND external_key IN (`+placeholders(len(keys))+`)`,
		append([]any{serverID}, keys...)...)
	if err != nil {
		return err
	}
	for rows.Next() {
		var k string
		var o stored
		if err := rows.Scan(&k, &o.guid, &o.tmdb, &o.imdb, &o.tvdb, &o.title, &o.year, &o.match); err != nil {
			rows.Close()
			return err
		}
		old[k] = o
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	shows := map[string]int64{}
	showID := func(key string) (int64, error) {
		if id, ok := shows[key]; ok {
			return id, nil
		}
		var id int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM media_items WHERE server_id = ? AND external_key = ? AND type = 'show'`,
			serverID, key).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		shows[key] = id
		return id, err
	}
	for _, it := range items {
		var show, season, number any
		if it.Type == "episode" {
			id, err := showID(it.ShowKey)
			if err != nil {
				return err
			}
			if id == 0 {
				continue
			}
			show, season, number = id, it.Season, it.Number
		}
		var added any
		if !it.AddedAt.IsZero() {
			added = formatTime(it.AddedAt)
		}
		o, known := old[it.Key]
		// The server's own TMDB id: an earlier match by it, or none.
		oldServerTMDB := 0
		if o.match == "ids" || o.match == "" {
			oldServerTMDB = o.tmdb
		}
		same := known && o.guid == it.GUID && o.imdb == it.IMDb && o.tvdb == it.TVDB && o.title == it.Title &&
			o.year == it.Year && oldServerTMDB == it.TMDB
		if same {
			if _, err := tx.ExecContext(ctx, `UPDATE media_items SET library_key = ?, file = NULLIF(?, ''), show_item_id = ?,
				season = ?, number = ?, added_at = ?, seen_at = ? WHERE server_id = ? AND external_key = ?`,
				libraryKey, it.File, show, season, number, added, at, serverID, it.Key); err != nil {
				return fmt.Errorf("media item: %w", err)
			}
			continue
		}
		// New, or the server says it is something else now: match it again.
		var match any
		if it.Type != "episode" && it.TMDB != 0 {
			match = "ids"
		}
		var matchedAt any
		if match != nil {
			matchedAt = at
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO media_items (server_id, library_key, external_key, type, guid, tmdb_id, imdb_id, tvdb_id, title, year, file,
				show_item_id, season, number, match, match_reason, match_hint, matched_at, added_at, seen_at)
			VALUES (?, ?, ?, ?, ?, NULLIF(?, 0), NULLIF(?, ''), NULLIF(?, 0), ?, NULLIF(?, 0), NULLIF(?, ''), ?, ?, ?, ?, NULL, NULL, ?, ?, ?)
			ON CONFLICT (server_id, external_key) DO UPDATE SET library_key = excluded.library_key, type = excluded.type,
				guid = excluded.guid, tmdb_id = excluded.tmdb_id, imdb_id = excluded.imdb_id, tvdb_id = excluded.tvdb_id,
				title = excluded.title, year = excluded.year, file = excluded.file, show_item_id = excluded.show_item_id,
				season = excluded.season, number = excluded.number, match = excluded.match, match_reason = NULL,
				match_hint = NULL, matched_at = excluded.matched_at, added_at = excluded.added_at, seen_at = excluded.seen_at`,
			serverID, libraryKey, it.Key, it.Type, it.GUID, it.TMDB, it.IMDb, it.TVDB, it.Title, it.Year, it.File,
			show, season, number, match, matchedAt, added, at); err != nil {
			return fmt.Errorf("media item: %w", err)
		}
		if it.Type == "show" {
			delete(shows, it.Key)
		}
	}
	// Matched by the server's TMDB id now: its plays read before get it.
	if err := fillWatchTitles(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// FinishMediaLibraryScan ends a scan that read every item of a library: the
// items it didn't see (seen before scanStart) are deleted, episodes of a
// deleted show with it, and the library is marked synced. It answers how
// many items were deleted.
func (s *Store) FinishMediaLibraryScan(ctx context.Context, serverID int64, libraryKey string, scanStart, at time.Time) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `DELETE FROM media_items WHERE server_id = ? AND library_key = ? AND seen_at < ?`,
		serverID, libraryKey, formatTime(scanStart))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE media_libraries SET synced_at = ? WHERE server_id = ? AND key = ?`,
		formatTime(at), serverID, libraryKey); err != nil {
		return 0, err
	}
	return n, tx.Commit()
}

// MediaItemToMatch is a movie or a show waiting to be matched.
type MediaItemToMatch struct {
	ID    int64
	Type  string // "movie" or "show"
	Title string
	Year  int
	IMDb  string
	TVDB  int
}

// MediaItemsToMatch lists up to limit movies and shows not matched yet, in
// the order they were stored.
func (s *Store) MediaItemsToMatch(ctx context.Context, limit int) ([]MediaItemToMatch, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, type, title, COALESCE(year, 0), COALESCE(imdb_id, ''), COALESCE(tvdb_id, 0)
		FROM media_items WHERE match IS NULL AND type <> 'episode' ORDER BY id LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MediaItemToMatch
	for rows.Next() {
		var m MediaItemToMatch
		if err := rows.Scan(&m.ID, &m.Type, &m.Title, &m.Year, &m.IMDb, &m.TVDB); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// MediaCandidate is a title TMDB offered for an item that is not matched.
type MediaCandidate struct {
	Title string `json:"title"`
	Year  int    `json:"year,omitempty"`
}

// MediaMatch is the answer of matching for one item.
type MediaMatch struct {
	ItemID     int64
	TMDB       int    // 0 when not matched
	Match      string // "found", "search", "none"
	Reason     string // when not matched: "no_ids", "unknown_id", "no_year", "several"
	Candidates []MediaCandidate
}

// SaveMediaMatches stores a batch of matching answers in one transaction.
// An item matched or changed again since it was listed is left as it is.
func (s *Store) SaveMediaMatches(ctx context.Context, matches []MediaMatch, at time.Time) error {
	if len(matches) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, m := range matches {
		var hint any
		if len(m.Candidates) > 0 {
			b, err := json.Marshal(m.Candidates)
			if err != nil {
				return err
			}
			hint = string(b)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE media_items SET tmdb_id = NULLIF(?, 0), match = ?, match_reason = NULLIF(?, ''),
			match_hint = ?, matched_at = ? WHERE id = ? AND match IS NULL`,
			m.TMDB, m.Match, m.Reason, hint, formatTime(at), m.ItemID); err != nil {
			return err
		}
	}
	if err := fillWatchTitles(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// UnmatchedMediaItem is an item of the user's libraries that is not matched.
type UnmatchedMediaItem struct {
	ID           int64
	ServerID     int64
	ServerName   string
	LibraryKey   string
	LibraryTitle string
	Type         string // "movie" or "show"
	Title        string
	Year         int
	File         string
	IMDb         string
	TVDB         int
	Reason       string
	Candidates   []MediaCandidate
}

// userLibraries is the libraries a user can open now: their usable
// accounts' access, on servers that answered them (for an administrator's
// link, the access the owner's sharing gives, while the server answers its
// owner). It needs ? = the user id.
const userLibraries = `
	SELECT DISTINCT la.server_id, la.library_key FROM media_library_access la
	JOIN media_server_access x ON x.server_id = la.server_id AND x.account_id = la.account_id
	JOIN media_accounts a ON a.id = la.account_id JOIN users u ON u.id = a.user_id
	WHERE a.user_id = ? AND x.error IS NULL AND ` + mediaAccountCounts + `
		AND (a.link = 'self' OR EXISTS (SELECT 1 FROM media_servers sv JOIN media_server_access o
			ON o.server_id = sv.id AND o.account_id = sv.owner_account_id
			JOIN media_accounts oa ON oa.id = o.account_id JOIN users ou ON ou.id = oa.user_id
			WHERE sv.id = la.server_id AND o.error IS NULL AND o.token_sealed IS NOT NULL
				AND oa.link = 'self' AND oa.link_state = 'accepted' AND oa.token_sealed IS NOT NULL AND oa.error IS NULL
				AND ou.blocked_at IS NULL))`

// UnmatchedMediaItems lists the movies and shows of the libraries the user
// can open that are not matched, by server, library and title, and how many
// there still wait to be matched.
func (s *Store) UnmatchedMediaItems(ctx context.Context, userID int64) ([]UnmatchedMediaItem, int, error) {
	return s.unmatchedIn(ctx, userLibraries, userID)
}

// unmatchedIn lists the not matched movies and shows of the libraries libs
// selects (server_id, library_key; its one argument is arg), and how many
// there still wait to be matched.
func (s *Store) unmatchedIn(ctx context.Context, libs string, arg any) ([]UnmatchedMediaItem, int, error) {
	rows, err := s.db.QueryContext(ctx, `
		WITH libs AS (`+libs+`)
		SELECT i.id, i.server_id, sv.name, i.library_key, l.title, i.type, i.title, COALESCE(i.year, 0), COALESCE(i.file, ''),
			COALESCE(i.imdb_id, ''), COALESCE(i.tvdb_id, 0), COALESCE(i.match_reason, ''), COALESCE(i.match_hint, '')
		FROM libs JOIN media_items i ON i.server_id = libs.server_id AND i.library_key = libs.library_key
		JOIN media_servers sv ON sv.id = i.server_id
		JOIN media_libraries l ON l.server_id = i.server_id AND l.key = i.library_key
		WHERE i.match = 'none'
		ORDER BY sv.name COLLATE NOCASE, sv.id, l.title COLLATE NOCASE, l.key, i.title COLLATE NOCASE, i.year, i.id`, arg)
	if err != nil {
		return nil, 0, err
	}
	var out []UnmatchedMediaItem
	for rows.Next() {
		var m UnmatchedMediaItem
		var hint string
		if err := rows.Scan(&m.ID, &m.ServerID, &m.ServerName, &m.LibraryKey, &m.LibraryTitle, &m.Type, &m.Title, &m.Year,
			&m.File, &m.IMDb, &m.TVDB, &m.Reason, &hint); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if hint != "" {
			if err := json.Unmarshal([]byte(hint), &m.Candidates); err != nil {
				rows.Close()
				return nil, 0, fmt.Errorf("media item %d: candidates: %w", m.ID, err)
			}
		}
		out = append(out, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var pending int
	err = s.db.QueryRowContext(ctx, `
		WITH libs AS (`+libs+`)
		SELECT COUNT(*) FROM libs JOIN media_items i ON i.server_id = libs.server_id AND i.library_key = libs.library_key
		WHERE i.match IS NULL AND i.type <> 'episode'`, arg).Scan(&pending)
	return out, pending, err
}

// MediaUnmatchedCount is how many movies and shows of the libraries the
// user can open are not matched.
func (s *Store) MediaUnmatchedCount(ctx context.Context, userID int64) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `
		WITH libs AS (`+userLibraries+`)
		SELECT COUNT(*) FROM libs JOIN media_items i ON i.server_id = libs.server_id AND i.library_key = libs.library_key
		WHERE i.match = 'none'`, userID).Scan(&n)
	return n, err
}
