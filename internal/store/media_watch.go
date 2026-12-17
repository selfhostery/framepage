package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"
)

// What users did on their media servers, as information
// (docs/media-servers.md, "Sync rules"): the poll's targets and cursors,
// each account's state of each item (media_server_item_states) and the watch
// history (watch_events). Nothing here changes a user's library.

// pollWriteOK is the condition on a media_server_access row that a poll's
// write needs: the access still has the server token the poll used, and the
// account is still usable (its user wasn't blocked, it wasn't disconnected,
// while the server was read). Its arguments: server id, account id, sealed
// token.
const pollWriteOK = `server_id = ? AND media_server_account_id = ? AND token_sealed = ?
	AND media_server_account_id IN (SELECT a.id FROM media_server_accounts a JOIN accounts u ON u.id = a.account_id WHERE ` + mediaServerAccountUsable + `)`

// playSlack is how far apart the time of a play in the server's history
// and the account's lastViewedAt may be and still be the same play.
const playSlack = time.Minute

// MediaPollTarget is one account on one server, as the poll reads it.
type MediaPollTarget struct {
	MediaServerAccountID, AccountID, ServerID int64
	MachineID, ServerName                     string
	Connection                                string
	TokenSealed                               string // the server's token for the account, sealed
	// Owner: the account owns the server, so it reads the server's history
	// of every account.
	Owner bool
	// The cursors, by name (Cursor…); a missing one was never read.
	Cursors MediaPollCursors
	// FullCheckedAt is when the daily check last read everything again;
	// zero: never.
	FullCheckedAt time.Time
}

// The poll's cursors: the newest time each read got to, by its column in
// media_server_access.
const (
	CursorMovieViewed   = "movie_viewed_cursor"   // movies started, finished or marked (lastViewedAt)
	CursorEpisodeViewed = "episode_viewed_cursor" // episodes, the same
	CursorMovieRated    = "movie_rated_cursor"    // movies rated (lastRatedAt)
	CursorShowRated     = "show_rated_cursor"     // shows rated
	CursorHistory       = "history_cursor"        // the server's history (viewedAt; the owner's access)
)

var pollCursors = []string{CursorMovieViewed, CursorEpisodeViewed, CursorMovieRated, CursorShowRated, CursorHistory}

// MediaPollTargets lists the servers the account can read now (they
// answered it with its token) that were not polled since polledBefore.
func (s *Store) MediaPollTargets(ctx context.Context, mediaServerAccountID int64, polledBefore time.Time) ([]MediaPollTarget, error) {
	cols := ""
	for _, c := range pollCursors {
		cols += ", COALESCE(x." + c + ", '')"
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id, a.account_id, sv.id, sv.machine_id, sv.name, x.connection, x.token_sealed, sv.owner_media_server_account_id IS a.id, COALESCE(x.full_checked_at, '')`+cols+`
		FROM media_server_access x
		JOIN media_servers sv ON sv.id = x.server_id
		JOIN media_server_accounts a ON a.id = x.media_server_account_id JOIN accounts u ON u.id = a.account_id
		WHERE x.media_server_account_id = ? AND x.error IS NULL AND x.connection IS NOT NULL AND x.token_sealed IS NOT NULL
			AND (x.polled_at IS NULL OR x.polled_at < ?) AND `+mediaServerAccountUsable+`
			-- Only a server where the account reads a library the user chose.
			AND EXISTS (SELECT 1 FROM media_library_access la WHERE la.server_id = x.server_id AND la.media_server_account_id = x.media_server_account_id)
		ORDER BY sv.id`, mediaServerAccountID, formatTime(polledBefore))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MediaPollTarget
	for rows.Next() {
		t := MediaPollTarget{Cursors: MediaPollCursors{}}
		cursors := make([]string, len(pollCursors))
		var full string
		dst := []any{&t.MediaServerAccountID, &t.AccountID, &t.ServerID, &t.MachineID, &t.ServerName, &t.Connection, &t.TokenSealed, &t.Owner, &full}
		for i := range cursors {
			dst = append(dst, &cursors[i])
		}
		if err := rows.Scan(dst...); err != nil {
			return nil, err
		}
		if full != "" {
			if t.FullCheckedAt, err = parseTime(full); err != nil {
				return nil, fmt.Errorf("media daily check: %w", err)
			}
		}
		for i, c := range cursors {
			if c == "" {
				continue
			}
			at, err := parseTime(c)
			if err != nil {
				return nil, fmt.Errorf("media poll cursor: %w", err)
			}
			t.Cursors[pollCursors[i]] = at
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// MediaPollCursors are the cursors a poll reached, by name (Cursor…); the
// others are left as they are, and a cursor never moves back.
type MediaPollCursors map[string]time.Time

// MediaPolled records how far a poll of the account on the server got (see
// pollWriteOK): the cursors move on, and when at is not zero the poll ended
// and the access is marked polled at at.
func (s *Store) MediaPolled(ctx context.Context, serverID, mediaServerAccountID int64, tokenSealed string, c MediaPollCursors, at time.Time) error {
	opt := func(t time.Time) any {
		if t.IsZero() {
			return nil
		}
		return formatTime(t)
	}
	// max() of two texts keeps the later time (the format sorts), and the
	// other one when either is NULL.
	set := "polled_at = COALESCE(?, polled_at)"
	args := []any{opt(at)}
	for _, name := range pollCursors {
		set += ", " + name + " = COALESCE(max(" + name + ", ?), " + name + ", ?)"
		args = append(args, opt(c[name]), opt(c[name]))
	}
	args = append(args, serverID, mediaServerAccountID, tokenSealed)
	_, err := s.db.ExecContext(ctx, `UPDATE media_server_access SET `+set+` WHERE `+pollWriteOK, args...)
	return err
}

// MediaFullChecked marks the end of the daily check of the account on the
// server (see pollWriteOK).
func (s *Store) MediaFullChecked(ctx context.Context, t MediaPollTarget, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE media_server_access SET full_checked_at = ? WHERE `+pollWriteOK,
		formatTime(at), t.ServerID, t.MediaServerAccountID, t.TokenSealed)
	return err
}

// MediaWatchedKeys lists the keys of the movies and episodes whose stored
// state of the account counts a play or has a last view: the daily check
// reads again those the server no longer lists as viewed (marked unwatched).
func (s *Store) MediaWatchedKeys(ctx context.Context, serverID, mediaServerAccountID int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.external_key FROM media_server_item_states st JOIN media_server_items i ON i.id = st.item_id
		WHERE st.media_server_account_id = ? AND i.server_id = ? AND i.type <> 'show' AND (st.view_count > 0 OR st.last_viewed_at IS NOT NULL)
		ORDER BY i.id`, mediaServerAccountID, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// MediaStateSeen is an account's state of an item, as the server said it.
type MediaStateSeen struct {
	Key          string // the item's key on the server
	ViewCount    int
	LastViewedAt time.Time // zero: unset
	ViewOffset   time.Duration
	Duration     time.Duration // zero: unknown
	Rating       *float64
	RatedAt      time.Time
}

// mediaServerItemRef is what a play needs to know about the item it is of.
type mediaServerItemRef struct {
	id        int64
	titleType string // "movie" or "series"
	show      bool   // a series: it has a state (its rating), never plays
	tmdb      int64  // the movie's or the series' TMDB id; 0 while not matched
	episode   int64  // TMDB's id of an episode; 0 when none
	season    sql.NullInt64
	number    sql.NullInt64
}

// itemRef finds an item of a server by its key; ok is false when it is not
// stored.
func itemRef(ctx context.Context, tx *sql.Tx, serverID int64, key string) (mediaServerItemRef, bool, error) {
	var r mediaServerItemRef
	var typ string
	err := tx.QueryRowContext(ctx, `
		SELECT i.id, i.type,
			CASE WHEN i.type = 'episode' THEN CASE WHEN sh.match IN ('ids', 'found', 'search') THEN sh.tmdb_id END
				WHEN i.match IN ('ids', 'found', 'search') THEN i.tmdb_id END,
			CASE WHEN i.type = 'episode' THEN i.tmdb_id END, i.season, i.number
		FROM media_server_items i LEFT JOIN media_server_items sh ON sh.id = i.show_item_id
		WHERE i.server_id = ? AND i.external_key = ?`, serverID, key).Scan(&r.id, &typ, nullInt(&r.tmdb), nullInt(&r.episode), &r.season, &r.number)
	if errors.Is(err, sql.ErrNoRows) {
		return r, false, nil
	}
	if err != nil {
		return r, false, err
	}
	switch typ {
	case "movie":
		r.titleType = TitleTypeMovie
	case "episode":
		r.titleType = TitleTypeSeries
	default:
		r.titleType, r.show = TitleTypeSeries, true
	}
	return r, true, nil
}

// itemReadBy tells whether the item is in a library the account reads.
func itemReadBy(ctx context.Context, tx *sql.Tx, itemID, mediaServerAccountID int64) (bool, error) {
	var ok bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM media_server_items i
		JOIN media_library_access la ON la.server_id = i.server_id AND la.library_key = i.library_key
		WHERE i.id = ? AND la.media_server_account_id = ?)`, itemID, mediaServerAccountID).Scan(&ok)
	return ok, err
}

// nullInt scans a nullable integer into an int64 (0 for NULL).
type nullIntScanner struct{ dst *int64 }

func nullInt(dst *int64) nullIntScanner { return nullIntScanner{dst} }

func (n nullIntScanner) Scan(v any) error {
	var x sql.NullInt64
	if err := x.Scan(v); err != nil {
		return err
	}
	*n.dst = x.Int64
	return nil
}

// SaveMediaStates stores one batch of an account's states of items on a
// server in one transaction (see pollWriteOK). When an item's viewCount grew, the plays it
// counts are added to the user's history, unless the server's history
// already brought them (docs/media-servers.md, "Watch history"). It answers
// the keys of the items that are not stored (the library scan hasn't seen
// them yet); their states are left out.
func (s *Store) SaveMediaStates(ctx context.Context, t MediaPollTarget, states []MediaStateSeen, now time.Time) ([]string, error) {
	if len(states) == 0 {
		return nil, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// Write first, so the write lock is taken at once.
	res, err := tx.ExecContext(ctx, `UPDATE media_server_access SET polled_at = polled_at WHERE `+pollWriteOK,
		t.ServerID, t.MediaServerAccountID, t.TokenSealed)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return nil, err
	}
	var unknown []string
	for _, st := range states {
		ref, ok, err := itemRef(ctx, tx, t.ServerID, st.Key)
		if err != nil {
			return nil, err
		}
		if !ok {
			unknown = append(unknown, st.Key)
			continue
		}
		// A library the account doesn't read is not read at all: nothing of
		// it is kept for the account (docs/media-servers.md, "Import from Plex").
		if read, err := itemReadBy(ctx, tx, ref.id, t.MediaServerAccountID); err != nil || !read {
			if err != nil {
				return nil, err
			}
			continue
		}
		var oldCount int
		var oldOffset int64
		var oldViewed, oldRatedAt sql.NullString
		var oldRating sql.NullFloat64
		err = tx.QueryRowContext(ctx, `SELECT view_count, last_viewed_at, view_offset, rating, rated_at FROM media_server_item_states WHERE media_server_account_id = ? AND item_id = ?`,
			t.MediaServerAccountID, ref.id).Scan(&oldCount, &oldViewed, &oldOffset, &oldRating, &oldRatedAt)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		libraryEvent, ratingEvent := stateEvents(ref, st, oldCount, oldViewed, oldOffset, oldRating, oldRatedAt, now)
		var duration any
		if st.Duration > 0 {
			duration = st.Duration.Milliseconds()
		}
		var rating, ratedAt any
		if st.Rating != nil {
			rating = *st.Rating
			if !st.RatedAt.IsZero() {
				ratedAt = formatTime(st.RatedAt)
			}
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO media_server_item_states (media_server_account_id, item_id, view_count, last_viewed_at, view_offset, duration, rating, rated_at, checked_at,
				library_event_at, rating_event_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (media_server_account_id, item_id) DO UPDATE SET view_count = excluded.view_count,
				last_viewed_at = excluded.last_viewed_at, view_offset = excluded.view_offset,
				duration = COALESCE(excluded.duration, media_server_item_states.duration), rating = excluded.rating,
				rated_at = excluded.rated_at, checked_at = excluded.checked_at,
				library_event_at = COALESCE(max(media_server_item_states.library_event_at, excluded.library_event_at), media_server_item_states.library_event_at, excluded.library_event_at),
				rating_event_at = COALESCE(max(media_server_item_states.rating_event_at, excluded.rating_event_at), media_server_item_states.rating_event_at, excluded.rating_event_at)`,
			t.MediaServerAccountID, ref.id, st.ViewCount, optTime(st.LastViewedAt), max(st.ViewOffset.Milliseconds(), 0), duration,
			rating, ratedAt, formatTime(now), optTime(libraryEvent), optTime(ratingEvent)); err != nil {
			return nil, fmt.Errorf("media server item state: %w", err)
		}
		if st.ViewCount <= oldCount || ref.show {
			continue // the same, or marked unwatched: the history keeps its plays
		}
		if err := addCountedPlays(ctx, tx, t, ref, st, oldCount, oldViewed, now); err != nil {
			return nil, err
		}
	}
	return unknown, tx.Commit()
}

// stateEvents tells what in a state just read is new for the suggestions
// (docs/media-servers.md, "Sync rules"): a play, a start or a mark of a movie
// or an episode (its lastViewedAt moved on, or its viewCount grew), and a
// rating of a movie or a series that is new, changed or removed. It answers
// their times, zero for none; a removal has no time of its own, so it is
// now. Marking unwatched is no event: nothing goes backwards.
func stateEvents(ref mediaServerItemRef, st MediaStateSeen, oldCount int, oldViewed sql.NullString, oldOffset int64, oldRating sql.NullFloat64, oldRatedAt sql.NullString, now time.Time) (library, rating time.Time) {
	if !ref.show {
		viewedNewer := false
		if !st.LastViewedAt.IsZero() {
			prev, err := parseTime(oldViewed.String)
			viewedNewer = !oldViewed.Valid || err != nil || st.LastViewedAt.After(prev)
		}
		started := st.ViewOffset > 0 && oldOffset == 0
		if viewedNewer || st.ViewCount > oldCount || started {
			library = st.LastViewedAt
			if library.IsZero() {
				library = now
			}
		}
	}
	if ref.titleType == TitleTypeMovie || ref.show {
		switch {
		case st.Rating == nil && oldRating.Valid:
			rating = now
		case st.Rating != nil && (!oldRating.Valid || oldRating.Float64 != *st.Rating || optTimeString(st.RatedAt) != oldRatedAt.String):
			rating = st.RatedAt
			if rating.IsZero() {
				rating = now
			}
		}
	}
	return library, rating
}

func optTimeString(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return formatTime(t)
}

// addCountedPlays adds the plays a grown viewCount counts (oldCount+1 up to
// the new one), at lastViewedAt. The plays the server's history brought
// since the state was last read are the same plays, so only what they don't
// explain is added (a manual mark, or an account without the history); a
// play number already stored (marked unwatched and watched again) is not
// added again.
func addCountedPlays(ctx context.Context, tx *sql.Tx, t MediaPollTarget, ref mediaServerItemRef, st MediaStateSeen, oldCount int, oldViewed sql.NullString, now time.Time) error {
	at := st.LastViewedAt
	if at.IsZero() {
		at = now
	}
	from := ""
	if oldViewed.Valid {
		prev, err := parseTime(oldViewed.String)
		if err != nil {
			return err
		}
		from = formatTime(prev.Add(playSlack))
	}
	var fromHistory int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM watch_events
		WHERE account_id = ? AND server_machine_id = ? AND item_key = ? AND external_key LIKE 'h:%'
			AND watched_at > ? AND watched_at <= ?`,
		t.AccountID, t.MachineID, st.Key, from, formatTime(at.Add(playSlack))).Scan(&fromHistory); err != nil {
		return err
	}
	for n := oldCount + fromHistory + 1; n <= st.ViewCount; n++ {
		var known int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM watch_events
			WHERE account_id = ? AND server_machine_id = ? AND item_key = ? AND play_number = ?`,
			t.AccountID, t.MachineID, st.Key, n).Scan(&known); err != nil {
			return err
		}
		if known > 0 {
			continue
		}
		key := "rk:" + st.Key + ":" + strconv.Itoa(n)
		if err := insertWatchEvent(ctx, tx, t.AccountID, t, ref, st.Key, at, sql.NullInt64{Int64: int64(n), Valid: true}, key); err != nil {
			return err
		}
	}
	return nil
}

func insertWatchEvent(ctx context.Context, tx *sql.Tx, accountID int64, t MediaPollTarget, ref mediaServerItemRef, itemKey string, at time.Time, playNumber sql.NullInt64, key string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO watch_events (account_id, title_type, tmdb_id, episode_tmdb_id, season, number, watched_at, source,
			server_id, server_machine_id, server_name, item_key, play_number, external_key)
		VALUES (?, ?, NULLIF(?, 0), NULLIF(?, 0), ?, ?, ?, 'plex', ?, ?, ?, ?, ?, ?)
		ON CONFLICT (account_id, server_machine_id, external_key) DO NOTHING`,
		accountID, ref.titleType, ref.tmdb, ref.episode, ref.season, ref.number, formatTime(at),
		t.ServerID, t.MachineID, t.ServerName, itemKey, playNumber, key)
	if err != nil {
		return fmt.Errorf("watch event: %w", err)
	}
	return nil
}

func optTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return formatTime(t)
}

// MediaPlaySeen is one row of a server's watch history.
type MediaPlaySeen struct {
	ID              string // the server's id of the row
	ItemKey         string // "" when the item was deleted since
	ViewedAt        time.Time
	ServerAccountID string // the server's id of the account: "1" is the owner, others plex.tv ids
}

// SaveMediaPlays stores one batch of a server's history, read with the
// owner's token (t is the owner's access), in one transaction (see
// pollWriteOK). A row belongs to the Framepage user whose usable account it
// names (the owner's own rows are "1"); rows of other accounts, of blocked
// users and of items that were deleted are left out. A play already counted
// from that account's state (stored at its lastViewedAt, at or after the
// play) becomes this row: it gets the row's id and time, so it is never
// stored twice. It answers the keys of the items of linked users' plays
// that are not stored (the library scan hasn't seen them yet); their plays
// are left out.
func (s *Store) SaveMediaPlays(ctx context.Context, t MediaPollTarget, plays []MediaPlaySeen) ([]string, error) {
	if len(plays) == 0 {
		return nil, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE media_server_access SET polled_at = polled_at WHERE `+pollWriteOK,
		t.ServerID, t.MediaServerAccountID, t.TokenSealed)
	if err != nil {
		return nil, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return nil, err
	}
	// The Framepage user and the media server account behind a history
	// row's account.
	type link struct{ user, mediaServerAccount int64 }
	accounts := map[string]link{}
	accountOf := func(account string) (link, error) {
		if l, ok := accounts[account]; ok {
			return l, nil
		}
		var l link
		var err error
		if account == "1" {
			l = link{t.AccountID, t.MediaServerAccountID}
		} else {
			// Another account on the owner's server: a usable link of a
			// Framepage user that can open this server.
			err = tx.QueryRowContext(ctx, `
				SELECT a.account_id, a.id FROM media_server_accounts a JOIN accounts u ON u.id = a.account_id
				JOIN media_server_access x ON x.media_server_account_id = a.id AND x.server_id = ? AND x.error IS NULL
				WHERE a.kind = 'plex' AND a.external_id = ? AND `+mediaServerAccountUsable, t.ServerID, account).Scan(&l.user, &l.mediaServerAccount)
			if errors.Is(err, sql.ErrNoRows) {
				err = nil
			}
		}
		accounts[account] = l
		return l, err
	}
	var unknown []string
	unknownSeen := map[string]bool{}
	for _, p := range plays {
		if p.ItemKey == "" || p.ViewedAt.IsZero() {
			continue
		}
		who, err := accountOf(p.ServerAccountID)
		if err != nil {
			return nil, err
		}
		accountID := who.user
		if accountID == 0 {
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
		// Only plays of a library that account reads.
		if read, err := itemReadBy(ctx, tx, ref.id, who.mediaServerAccount); err != nil || !read {
			if err != nil {
				return nil, err
			}
			continue
		}
		key := "h:" + p.ID
		var known int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM watch_events WHERE account_id = ? AND server_machine_id = ? AND external_key = ?`,
			accountID, t.MachineID, key).Scan(&known); err != nil {
			return nil, err
		}
		if known > 0 {
			continue
		}
		res, err := tx.ExecContext(ctx, `UPDATE watch_events SET external_key = ?, watched_at = ?
			WHERE id = (SELECT id FROM watch_events WHERE account_id = ? AND server_machine_id = ? AND item_key = ?
				AND external_key LIKE 'rk:%' AND watched_at >= ? ORDER BY watched_at, id LIMIT 1)`,
			key, formatTime(p.ViewedAt), accountID, t.MachineID, p.ItemKey, formatTime(p.ViewedAt.Add(-playSlack)))
		if err != nil {
			return nil, err
		}
		if n, err := res.RowsAffected(); err != nil {
			return nil, err
		} else if n > 0 {
			continue
		}
		if err := insertWatchEvent(ctx, tx, accountID, t, ref, p.ItemKey, p.ViewedAt, sql.NullInt64{}, key); err != nil {
			return nil, err
		}
	}
	return unknown, tx.Commit()
}

// MediaStateKeysToCheck lists the keys of the items whose stored state of
// the account still has a rating or a progress: the hourly check reads them
// again, since the poll can't see a removed rating or an unmarked play.
func (s *Store) MediaStateKeysToCheck(ctx context.Context, serverID, mediaServerAccountID int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.external_key FROM media_server_item_states st JOIN media_server_items i ON i.id = st.item_id
		WHERE st.media_server_account_id = ? AND i.server_id = ? AND (st.rating IS NOT NULL OR st.view_offset > 0)
		ORDER BY i.id`, mediaServerAccountID, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// ClearMediaStates forgets the rating and the progress of the account's
// states of these items (the server no longer lists them for it).
func (s *Store) ClearMediaStates(ctx context.Context, t MediaPollTarget, keys []string, now time.Time) error {
	if len(keys) == 0 {
		return nil
	}
	args := []any{formatTime(now), t.MediaServerAccountID, t.ServerID}
	for _, k := range keys {
		args = append(args, k)
	}
	args = append(args, t.ServerID, t.MediaServerAccountID, t.TokenSealed)
	// A rating that is gone is an event for the suggestions (its time is
	// now); a progress that is gone is not.
	args = append([]any{formatTime(now)}, args...)
	_, err := s.db.ExecContext(ctx, `UPDATE media_server_item_states SET
			rating_event_at = CASE WHEN rating IS NOT NULL AND (SELECT type FROM media_server_items WHERE id = media_server_item_states.item_id) <> 'episode' THEN ? ELSE rating_event_at END,
			rating = NULL, rated_at = NULL, view_offset = 0, checked_at = ?
		WHERE media_server_account_id = ? AND item_id IN (SELECT id FROM media_server_items WHERE server_id = ? AND external_key IN (`+placeholders(len(keys))+`))
			AND EXISTS (SELECT 1 FROM media_server_access WHERE `+pollWriteOK+`)`, args...)
	return err
}

// fillWatchTitles gives the plays of items that were not matched when they
// were read the TMDB id their item (an episode: its series) has now. The
// server is found by its machine id: a play stays after its server row is
// gone (the user disconnected), and the server read again is a new row.
func fillWatchTitles(ctx context.Context, tx *sql.Tx) error {
	const matched = `FROM media_servers sv JOIN media_server_items i ON i.server_id = sv.id LEFT JOIN media_server_items sh ON sh.id = i.show_item_id
		WHERE sv.kind = 'plex' AND sv.machine_id = watch_events.server_machine_id AND i.external_key = watch_events.item_key
			AND CASE WHEN i.type = 'episode' THEN sh.match ELSE i.match END IN ('ids', 'found', 'search')`
	_, err := tx.ExecContext(ctx, `
		UPDATE watch_events SET tmdb_id = (
			SELECT CASE WHEN i.type = 'episode' THEN sh.tmdb_id ELSE i.tmdb_id END `+matched+` ORDER BY i.id LIMIT 1)
		WHERE tmdb_id IS NULL AND item_key IS NOT NULL AND EXISTS (SELECT 1 `+matched+`)`)
	return err
}

// ServerRating is the user's rating of a title on a media server.
type ServerRating struct {
	Value   float64
	Server  string
	RatedAt time.Time
}

// ServerProgress is a play in progress on a media server.
type ServerProgress struct {
	Offset, Duration time.Duration
	Server           string
	At               time.Time
	// For a series: the episode.
	Season, Number int
	// Rewatch: the movie or episode was watched before.
	Rewatch bool
}

// WatchPlay is one play in the user's history.
type WatchPlay struct {
	At             time.Time
	Server         string
	Season, Number int // an episode's; 0 for a movie
}

// TitleServerInfo is what the user did with a title on their media
// servers: Plex's rating and progress, and the history of plays.
type TitleServerInfo struct {
	Rating   *ServerRating
	Progress *ServerProgress
	// Watches counts the plays; Plays are the newest of them, newest first.
	Watches int
	Plays   []WatchPlay
}

// maxPlaysShown is how many plays a title's page lists.
const maxPlaysShown = 20

// matchedItem is the condition on an item i that is matched to a title.
const matchedItem = `i.match IN ('ids', 'found', 'search')`

// stateReadable is the condition on a state st of an item i, with its
// account a and the account's user u, that is shown: the account is usable
// and can open the item's library now. A state the poll no longer reads (a
// server that refused the token, an account plex.tv refused) is not shown;
// the plays stay.
const stateReadable = mediaServerAccountUsable + ` AND EXISTS (SELECT 1 FROM media_library_access la
		JOIN media_server_access x ON x.server_id = la.server_id AND x.media_server_account_id = la.media_server_account_id
		WHERE la.server_id = i.server_id AND la.library_key = i.library_key AND la.media_server_account_id = st.media_server_account_id AND x.error IS NULL)`

// shownServerRating is the user's rating of a title on their media servers
// that is shown: the one rated last over all their accounts and servers; nil
// when none. It answers the server's id too.
func (s *Store) shownServerRating(ctx context.Context, accountID int64, titleType string, tmdbID int) (*ServerRating, int64, error) {
	var r ServerRating
	var server int64
	var ratedAt sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT st.rating, st.rated_at, sv.name, sv.id FROM media_server_item_states st
		JOIN media_server_accounts a ON a.id = st.media_server_account_id JOIN accounts u ON u.id = a.account_id
		JOIN media_server_items i ON i.id = st.item_id JOIN media_servers sv ON sv.id = i.server_id
		WHERE a.account_id = ? AND i.type = ? AND i.tmdb_id = ? AND `+matchedItem+` AND st.rating IS NOT NULL AND `+stateReadable+`
		ORDER BY st.rated_at IS NULL, st.rated_at DESC, st.item_id LIMIT 1`, accountID, mediaServerItemType(titleType), tmdbID).
		Scan(&r.Value, &ratedAt, &r.Server, &server)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	if ratedAt.Valid {
		if r.RatedAt, err = parseTime(ratedAt.String); err != nil {
			return nil, 0, err
		}
	}
	return &r, server, nil
}

// TitleServerInfo reads what the user did with a title (its type and TMDB
// id) on their media servers, from the local database only. The rating
// shown is the one rated last over all the user's accounts and servers; the
// progress is the newest play in progress (for a series, of an episode).
func (s *Store) TitleServerInfo(ctx context.Context, accountID int64, titleType string, tmdbID int) (TitleServerInfo, error) {
	var out TitleServerInfo
	var err error
	if out.Rating, _, err = s.shownServerRating(ctx, accountID, titleType, tmdbID); err != nil {
		return out, err
	}

	progressFrom := `media_server_items i WHERE i.type = 'movie' AND i.tmdb_id = ? AND ` + matchedItem
	if titleType == TitleTypeSeries {
		progressFrom = `media_server_items sh JOIN media_server_items i ON i.show_item_id = sh.id
			WHERE sh.type = 'show' AND sh.tmdb_id = ? AND sh.match IN ('ids', 'found', 'search')`
	}
	var p ServerProgress
	var offset, duration int64
	var at sql.NullString
	var season, number sql.NullInt64
	var count int
	err = s.db.QueryRowContext(ctx, `
		SELECT st.view_offset, st.duration, st.last_viewed_at, sv.name, i.season, i.number, st.view_count
		FROM media_server_item_states st JOIN media_server_accounts a ON a.id = st.media_server_account_id JOIN accounts u ON u.id = a.account_id
		JOIN (SELECT i.* FROM `+progressFrom+`) i ON i.id = st.item_id
		JOIN media_servers sv ON sv.id = i.server_id
		WHERE a.account_id = ? AND st.view_offset > 0 AND st.duration > 0 AND `+stateReadable+`
		ORDER BY st.last_viewed_at IS NULL, st.last_viewed_at DESC, st.item_id LIMIT 1`, tmdbID, accountID).
		Scan(&offset, &duration, &at, &p.Server, &season, &number, &count)
	switch {
	case err == nil:
		p.Offset, p.Duration = time.Duration(offset)*time.Millisecond, time.Duration(duration)*time.Millisecond
		p.Season, p.Number, p.Rewatch = int(season.Int64), int(number.Int64), count > 0
		if at.Valid {
			if p.At, err = parseTime(at.String); err != nil {
				return out, err
			}
		}
		out.Progress = &p
	case !errors.Is(err, sql.ErrNoRows):
		return out, err
	}

	// One statement, so the count and the plays agree: the count is taken
	// before the limit.
	rows, err := s.db.QueryContext(ctx, `
		SELECT watched_at, server_name, COALESCE(season, 0), COALESCE(number, 0), COUNT(*) OVER () FROM watch_events
		WHERE account_id = ? AND title_type = ? AND tmdb_id = ?
		ORDER BY watched_at DESC, id DESC LIMIT ?`, accountID, titleType, tmdbID, maxPlaysShown)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var w WatchPlay
		var at string
		if err := rows.Scan(&at, &w.Server, &w.Season, &w.Number, &out.Watches); err != nil {
			return out, err
		}
		if w.At, err = parseTime(at); err != nil {
			return out, err
		}
		out.Plays = append(out.Plays, w)
	}
	return out, rows.Err()
}

// MovieServerProgress reads the user's plays of movies in progress on their
// media servers, by the movie's TMDB id: the newest one of each, the same one
// TitleServerInfo shows on the movie's page. From the local database only.
func (s *Store) MovieServerProgress(ctx context.Context, accountID int64) (map[int]ServerProgress, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.tmdb_id, st.view_offset, st.duration, st.last_viewed_at, sv.name, st.view_count
		FROM media_server_items i JOIN media_server_item_states st ON st.item_id = i.id JOIN media_server_accounts a ON a.id = st.media_server_account_id
		JOIN accounts u ON u.id = a.account_id JOIN media_servers sv ON sv.id = i.server_id
		WHERE i.type = 'movie' AND i.tmdb_id IS NOT NULL AND `+matchedItem+`
			AND a.account_id = ? AND st.view_offset > 0 AND st.duration > 0 AND `+stateReadable+`
		ORDER BY st.last_viewed_at IS NULL, st.last_viewed_at DESC, st.item_id`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]ServerProgress{}
	for rows.Next() {
		var tmdbID int
		var offset, duration int64
		var at sql.NullString
		var count int
		var p ServerProgress
		if err := rows.Scan(&tmdbID, &offset, &duration, &at, &p.Server, &count); err != nil {
			return nil, err
		}
		if _, ok := out[tmdbID]; ok {
			continue // a newer one is kept
		}
		p.Rewatch = count > 0
		p.Offset, p.Duration = time.Duration(offset)*time.Millisecond, time.Duration(duration)*time.Millisecond
		if at.Valid {
			if p.At, err = parseTime(at.String); err != nil {
				return nil, err
			}
		}
		out[tmdbID] = p
	}
	return out, rows.Err()
}

// EpisodeServerProgress reads the user's plays in progress of a season's
// episodes on their media servers (the series by its TMDB id), by episode
// number: the newest one of each.
func (s *Store) EpisodeServerProgress(ctx context.Context, accountID int64, seriesTMDBID, season int) (map[int]ServerProgress, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.number, st.view_offset, st.duration, st.last_viewed_at, sv.name, st.view_count
		FROM media_server_items sh JOIN media_server_items i ON i.show_item_id = sh.id
		JOIN media_server_item_states st ON st.item_id = i.id JOIN media_server_accounts a ON a.id = st.media_server_account_id
		JOIN accounts u ON u.id = a.account_id JOIN media_servers sv ON sv.id = i.server_id
		WHERE sh.type = 'show' AND sh.tmdb_id = ? AND sh.match IN ('ids', 'found', 'search') AND i.season = ?
			AND a.account_id = ? AND st.view_offset > 0 AND st.duration > 0 AND `+stateReadable+`
		ORDER BY st.last_viewed_at IS NULL, st.last_viewed_at DESC, st.item_id`, seriesTMDBID, season, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]ServerProgress{}
	for rows.Next() {
		var number int
		var offset, duration int64
		var at sql.NullString
		var count int
		p := ServerProgress{Season: season}
		if err := rows.Scan(&number, &offset, &duration, &at, &p.Server, &count); err != nil {
			return nil, err
		}
		if _, ok := out[number]; ok {
			continue // a newer one is kept
		}
		p.Number, p.Rewatch = number, count > 0
		p.Offset, p.Duration = time.Duration(offset)*time.Millisecond, time.Duration(duration)*time.Millisecond
		if at.Valid {
			if p.At, err = parseTime(at.String); err != nil {
				return nil, err
			}
		}
		out[number] = p
	}
	return out, rows.Err()
}
