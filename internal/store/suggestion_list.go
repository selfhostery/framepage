package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// The sync screen (docs/media-servers.md, "Screens"): the user's open
// suggestions as a preview of the changes, in groups, filtered and paged.
// The screen reads them as of one moment (AsOf), so the list it shows is
// stable: a suggestion opened later is not in it until the screen is read
// again.

// The groups of the sync screen, in its order.
const (
	GroupAdd      = "add"      // a library suggestion for a title not in the library
	GroupStatus   = "status"   // a library suggestion that changes only the status
	GroupEpisodes = "episodes" // a library suggestion that ticks episodes
	GroupRating   = "rating"   // a rating suggestion
)

// SuggestionGroups are the groups in the screen's order.
var SuggestionGroups = []string{GroupAdd, GroupStatus, GroupEpisodes, GroupRating}

// suggestionGroupSQL names a suggestion's group (g: the suggestion, e: the
// user's entry of the title, if any).
const suggestionGroupSQL = `CASE WHEN g.kind = 'rating' THEN 'rating' WHEN e.status IS NULL THEN 'add'
	WHEN json_array_length(g.proposal, '$.episodes') > 0 THEN 'episodes' ELSE 'status' END`

// ofTypes is a condition that the title col names is of one of the types
// (the user's library types), with its arguments; "" for nil (every type).
// A suggestion of a type the user turned off stays, unseen, until the type
// is turned on again.
func ofTypes(col string, types []string) (string, []any) {
	if types == nil {
		return "", nil
	}
	args := make([]any, len(types))
	marks := make([]string, len(types))
	for i, t := range types {
		args[i], marks[i] = t, "?"
	}
	return ` AND ` + col + ` IN (SELECT id FROM titles WHERE type IN (` + strings.Join(marks, ",") + `))`, args
}

// SuggestionFilter narrows the sync screen's list.
type SuggestionFilter struct {
	// AsOf: only the suggestions opened at or before it.
	AsOf time.Time
	// Types are the user's library types: suggestions of other types are
	// left out of the page and its counts. nil: every type.
	Types []string
	// Type is "movie" or "series"; "" for both.
	Type string
	// ServerID: only the suggestions whose newest event happened on that
	// server; with LibraryKey, only titles in that library of it.
	ServerID   int64
	LibraryKey string
	// Group is one of SuggestionGroups; "" for all.
	Group string
	// Query: a part of the title's name in any language, or of its original
	// name.
	Query         string
	Offset, Limit int
}

// SuggestionRow is an open suggestion as the sync screen shows it: with its
// title, what the user has now and where Plex saw it.
type SuggestionRow struct {
	Suggestion
	Group string
	Title Title
	// What the user has now: the entry's status ("" when the title is not
	// in the library) and rating.
	EntryStatus string
	EntryRating *int
	// Library is the title's library on the suggestion's server; "" when
	// unknown.
	Library string
	// RemovedAt: when the user removed the title from the library (a play
	// newer than that suggests adding it again); zero when not.
	RemovedAt time.Time
	// EpisodeNumbers are the episodes to tick by season and number, in order.
	EpisodeNumbers [][2]int
	// Progress is how far the movie was played in Plex, in percent, for a
	// play in progress (the newest one); nil when there is none.
	Progress *int
}

// SuggestionPage is one page of the sync screen.
type SuggestionPage struct {
	Rows []SuggestionRow
	// Matching counts the suggestions the filter matches; Groups the ones
	// it matches without its group, by group.
	Matching int
	Groups   map[string]int
	// Total and Titles count every open suggestion as of AsOf and their
	// titles.
	Total, Titles int
	// First: the first connection's suggestions wait for the user (a
	// sync_ready notification is not done): the rows left unticked are
	// declined by Sync.
	First bool
	// Reading: an account of the user is read for the first time; its
	// suggestions come all together when it is done, and the page is empty
	// until then.
	Reading bool
}

// firstReadingSQL tells whether one of the user's accounts (the ?) is being
// read for the first time; see MediaFirstReading.
const firstReadingSQL = `EXISTS (SELECT 1 FROM media_server_accounts
	WHERE account_id = ? AND first_read = 1 AND error IS NULL)`

// SuggestionsPage reads one page of the user's open suggestions for the
// sync screen: the groups in their order, the newest events first.
func (s *Store) SuggestionsPage(ctx context.Context, accountID int64, f SuggestionFilter) (SuggestionPage, error) {
	p := SuggestionPage{Groups: map[string]int{}}
	asOf := formatTime(f.AsOf)
	// One snapshot for the counts and the page.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return p, err
	}
	defer tx.Rollback()
	if err := tx.QueryRowContext(ctx, `SELECT `+firstReadingSQL, accountID).Scan(&p.Reading); err != nil {
		return p, err
	}
	if p.Reading {
		return p, tx.Commit()
	}
	typesCond, typesArgs := ofTypes("title_id", f.Types)
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), COUNT(DISTINCT title_id) FROM media_suggestions
		WHERE account_id = ? AND state = 'open' AND created_at <= ?`+typesCond,
		append([]any{accountID, asOf}, typesArgs...)...).Scan(&p.Total, &p.Titles); err != nil {
		return p, fmt.Errorf("suggestions count: %w", err)
	}
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM notifications
		WHERE account_id = ? AND kind = 'sync_ready' AND done_at IS NULL)`, accountID).Scan(&p.First); err != nil {
		return p, err
	}

	from := ` FROM media_suggestions g JOIN titles t ON t.id = g.title_id
		LEFT JOIN library_entries e ON e.account_id = g.account_id AND e.title_id = g.title_id
		WHERE g.account_id = ? AND g.state = 'open' AND g.created_at <= ?`
	args := []any{accountID, asOf}
	if cond, targs := ofTypes("g.title_id", f.Types); cond != "" {
		from += cond
		args = append(args, targs...)
	}
	if f.Type != "" {
		from += ` AND t.type = ?`
		args = append(args, f.Type)
	}
	if f.ServerID != 0 {
		from += ` AND g.server_id = ?`
		args = append(args, f.ServerID)
		if f.LibraryKey != "" {
			from += ` AND EXISTS (SELECT 1 FROM media_server_items mi WHERE mi.server_id = g.server_id AND mi.library_key = ?
				AND mi.tmdb_id = t.tmdb_id AND mi.type = CASE t.type WHEN 'series' THEN 'show' ELSE 'movie' END
				AND EXISTS (SELECT 1 FROM media_library_access la JOIN media_server_accounts ma ON ma.id = la.media_server_account_id
					WHERE la.server_id = mi.server_id AND la.library_key = mi.library_key AND ma.account_id = g.account_id))`
			args = append(args, f.LibraryKey)
		}
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		pattern := "%" + likeEscape(NormalizeSearch(q)) + "%"
		from += ` AND (fp_fold(t.original_title) LIKE ? ESCAPE '\'
			OR EXISTS (SELECT 1 FROM title_texts x WHERE x.title_id = t.id AND fp_fold(x.title) LIKE ? ESCAPE '\'))`
		args = append(args, pattern, pattern)
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+suggestionGroupSQL+` AS grp, COUNT(*)`+from+` GROUP BY grp`, args...)
	if err != nil {
		return p, fmt.Errorf("suggestion groups: %w", err)
	}
	for rows.Next() {
		var g string
		var n int
		if err := rows.Scan(&g, &n); err != nil {
			rows.Close()
			return p, err
		}
		p.Groups[g] = n
		if f.Group == "" || f.Group == g {
			p.Matching += n
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return p, err
	}

	where := from
	if f.Group != "" {
		where += ` AND ` + suggestionGroupSQL + ` = ?`
		args = append(args, f.Group)
	}
	args = append(args, f.Limit, f.Offset)
	rows, err = tx.QueryContext(ctx, `SELECT `+suggestionColumns+`, `+suggestionGroupSQL+`, COALESCE(e.status, ''), e.rating,
		COALESCE((SELECT l.title FROM media_server_items mi JOIN media_libraries l ON l.server_id = mi.server_id AND l.key = mi.library_key
			WHERE mi.server_id = g.server_id AND mi.tmdb_id = t.tmdb_id
				AND mi.type = CASE t.type WHEN 'series' THEN 'show' ELSE 'movie' END
				AND EXISTS (SELECT 1 FROM media_library_access la JOIN media_server_accounts ma ON ma.id = la.media_server_account_id
					WHERE la.server_id = mi.server_id AND la.library_key = mi.library_key AND ma.account_id = g.account_id)
			ORDER BY l.title LIMIT 1), ''),
		(SELECT removed_at FROM library_removals r WHERE r.account_id = g.account_id AND r.title_id = g.title_id),
		(SELECT MIN(MAX(st.view_offset * 100 / st.duration, 0), 100)
			FROM media_server_item_states st JOIN media_server_accounts a ON a.id = st.media_server_account_id JOIN accounts u ON u.id = a.account_id
				JOIN media_server_items i ON i.id = st.item_id
			WHERE t.type = 'movie' AND a.account_id = g.account_id AND i.type = 'movie' AND i.tmdb_id = t.tmdb_id AND `+matchedItem+`
				AND st.view_offset > 0 AND st.duration > 0 AND `+stateReadable+`
			ORDER BY st.last_viewed_at IS NULL, st.last_viewed_at DESC, st.item_id LIMIT 1)
		FROM media_suggestions g LEFT JOIN media_servers sv ON sv.id = g.server_id`+strings.TrimPrefix(where, ` FROM media_suggestions g`)+`
		ORDER BY CASE `+suggestionGroupSQL+` WHEN 'add' THEN 0 WHEN 'status' THEN 1 WHEN 'episodes' THEN 2 ELSE 3 END,
			g.event_at DESC, g.id DESC
		LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return p, fmt.Errorf("suggestions page: %w", err)
	}
	for rows.Next() {
		var r SuggestionRow
		var rating sql.NullInt64
		var removed sql.NullString
		var progress sql.NullInt64
		sg, err := scanSuggestion(rows, &r.Group, &r.EntryStatus, &rating, &r.Library, &removed, &progress)
		if err != nil {
			rows.Close()
			return p, err
		}
		r.Suggestion = sg
		if rating.Valid {
			v := int(rating.Int64)
			r.EntryRating = &v
		}
		if progress.Valid {
			v := int(progress.Int64)
			r.Progress = &v
		}
		if removed.Valid {
			if r.RemovedAt, err = parseTime(removed.String); err != nil {
				rows.Close()
				return p, err
			}
		}
		p.Rows = append(p.Rows, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return p, err
	}
	if len(p.Rows) == 0 {
		return p, tx.Commit()
	}

	// The titles, and the episodes by season and number.
	ids := make([]int64, 0, len(p.Rows))
	for _, r := range p.Rows {
		if !slices.Contains(ids, r.TitleID) {
			ids = append(ids, r.TitleID)
		}
	}
	targs, marks := idArgs(ids)
	trows, err := tx.QueryContext(ctx, `SELECT `+titleColumns+` FROM titles t WHERE t.id IN (`+marks+`)`, targs...)
	if err != nil {
		return p, fmt.Errorf("suggestion titles: %w", err)
	}
	var titles []Title
	for trows.Next() {
		t, err := scanTitle(trows)
		if err != nil {
			trows.Close()
			return p, err
		}
		titles = append(titles, t)
	}
	trows.Close()
	if err := trows.Err(); err != nil {
		return p, err
	}
	// The episodes in the same snapshot, so they are the rows' versions.
	sids := make([]int64, 0, len(p.Rows))
	for i := range p.Rows {
		if len(p.Rows[i].Episodes) > 0 {
			sids = append(sids, p.Rows[i].ID)
		}
	}
	if len(sids) > 0 {
		if err := episodeNumbers(ctx, tx, p.Rows, sids); err != nil {
			return p, err
		}
	}
	if err := tx.Commit(); err != nil {
		return p, err
	}
	if err := s.loadTexts(ctx, titles); err != nil {
		return p, err
	}
	byID := make(map[int64]Title, len(titles))
	for _, t := range titles {
		byID[t.ID] = t
	}
	for i := range p.Rows {
		p.Rows[i].Title = byID[p.Rows[i].TitleID]
	}
	return p, nil
}

// episodeNumbers fills the rows' EpisodeNumbers: the episodes of the
// suggestions sids by season and number.
func episodeNumbers(ctx context.Context, tx *sql.Tx, rows []SuggestionRow, sids []int64) error {
	sargs, smarks := idArgs(sids)
	erows, err := tx.QueryContext(ctx, `SELECT g.id, e.season_number, e.number
		FROM media_suggestions g, json_each(g.proposal, '$.episodes') j JOIN episodes e ON e.id = j.value AND e.title_id = g.title_id
		WHERE g.id IN (`+smarks+`) ORDER BY g.id, e.season_number, e.number`, sargs...)
	if err != nil {
		return fmt.Errorf("suggestion episodes: %w", err)
	}
	defer erows.Close()
	at := map[int64]int{}
	for i, r := range rows {
		at[r.ID] = i
	}
	for erows.Next() {
		var id int64
		var season, number int
		if err := erows.Scan(&id, &season, &number); err != nil {
			return err
		}
		i := at[id]
		rows[i].EpisodeNumbers = append(rows[i].EpisodeNumbers, [2]int{season, number})
	}
	return erows.Err()
}

// declineRest declines, in the transaction of ApplySuggestions, the user's
// open suggestions the screen showed (opened at or before asOf and not
// changed since) that are not among keep, and marks the first connection's
// notification done. It answers the titles it declined something of.
func declineRest(ctx context.Context, tx *sql.Tx, accountID int64, types []string, asOf time.Time, keep map[int64]bool, now time.Time) (int, []int64, error) {
	cond, targs := ofTypes("title_id", types)
	rows, err := tx.QueryContext(ctx, `SELECT id, title_id FROM media_suggestions
		WHERE account_id = ? AND state = 'open' AND created_at <= ? AND updated_at <= ?`+cond,
		append([]any{accountID, formatTime(asOf), formatTime(asOf)}, targs...)...)
	if err != nil {
		return 0, nil, err
	}
	type idTitle struct{ id, title int64 }
	var rest []idTitle
	for rows.Next() {
		var x idTitle
		if err := rows.Scan(&x.id, &x.title); err != nil {
			rows.Close()
			return 0, nil, err
		}
		if !keep[x.id] {
			rest = append(rest, x)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, nil, err
	}
	var titles []int64
	for _, x := range rest {
		if _, err := tx.ExecContext(ctx, `UPDATE media_suggestions SET state = 'declined', decided_at = ?, updated_at = ? WHERE id = ?`,
			formatTime(now), formatTime(now), x.id); err != nil {
			return 0, nil, err
		}
		titles = append(titles, x.title)
	}
	return len(rest), titles, nil
}

// finishSyncReady marks the first connection's notification done when the
// user decided all it brought: Sync or Decline all on a screen read as of
// asOf (all: only a notice the screen knew, written by then), or nothing
// open is left (every notice). Suggestions of a type the user's library doesn't hold
// count as left: they are not decided, only not shown.
func finishSyncReady(ctx context.Context, tx *sql.Tx, accountID int64, all bool, asOf, now time.Time) error {
	var open bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM media_suggestions WHERE account_id = ? AND state = 'open')`,
		accountID).Scan(&open); err != nil {
		return err
	}
	if open && !all {
		return nil
	}
	q := `UPDATE notifications SET done_at = ? WHERE account_id = ? AND kind = 'sync_ready' AND done_at IS NULL`
	args := []any{formatTime(now), accountID}
	if open {
		q += ` AND created_at <= ?`
		args = append(args, formatTime(asOf))
	}
	_, err := tx.ExecContext(ctx, q, args...)
	return err
}

// MediaFirstReading tells whether one of the user's accounts is being read
// for the first time: their suggestions wait until it is done. An account
// that can't be read (no token, refused) doesn't hold them.
func (s *Store) MediaFirstReading(ctx context.Context, accountID int64) (bool, error) {
	var b bool
	err := s.db.QueryRowContext(ctx, `SELECT `+firstReadingSQL, accountID).Scan(&b)
	return b, err
}

// FinishFirstRead ends the account's first read. When it ends now (once)
// and it brought suggestions, the bell says they are ready: a sync_ready
// notification. It answers whether one was written.
func (s *Store) FinishFirstRead(ctx context.Context, mediaServerAccountID int64, now time.Time) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var accountID int64
	var linked string
	err = tx.QueryRowContext(ctx, `UPDATE media_server_accounts SET first_read = 0
		WHERE id = ? AND first_read = 1 RETURNING account_id, linked_at`, mediaServerAccountID).Scan(&accountID, &linked)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Only what this read brought: suggestions opened or changed since the
	// account was linked (older open ones are no news).
	var open bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM media_suggestions WHERE account_id = ? AND state = 'open'
		AND updated_at >= ?)`, accountID, linked).Scan(&open); err != nil {
		return false, err
	}
	if !open {
		return false, tx.Commit()
	}
	// One waits at a time: a second account read first meanwhile joins it.
	res, err := tx.ExecContext(ctx, `INSERT INTO notifications (account_id, kind, ref_id, created_at)
		SELECT ?, 'sync_ready', ?, ? WHERE NOT EXISTS (
			SELECT 1 FROM notifications WHERE account_id = ? AND kind = 'sync_ready' AND done_at IS NULL)`,
		accountID, mediaServerAccountID, formatTime(now), accountID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n == 1, tx.Commit()
}
