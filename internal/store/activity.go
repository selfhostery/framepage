package store

import (
	"context"
	"fmt"
	"time"
)

// LibraryActivity answers, for each title of one type in the user's library (by
// title id), the time of the user's last action with it: adding it or
// changing its status or rating, ticking an episode, a play on a media
// server (finished, or the newest point of one in progress). The local
// database only; the library's "activity" order.
func (s *Store) LibraryActivity(ctx context.Context, accountID int64, typ string) (map[int64]time.Time, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT e.title_id, e.updated_at FROM library_entries e JOIN titles t ON t.id = e.title_id
		WHERE e.account_id = ?1 AND t.type = ?2
		UNION ALL
		SELECT ep.title_id, w.watched_at FROM episode_watches w JOIN episodes ep ON ep.id = w.episode_id
		JOIN library_entries e ON e.account_id = w.account_id AND e.title_id = ep.title_id JOIN titles t ON t.id = e.title_id
		WHERE w.account_id = ?1 AND t.type = ?2
		UNION ALL
		SELECT e.title_id, we.watched_at FROM watch_events we
		JOIN titles t ON t.type = we.title_type AND t.tmdb_id = we.tmdb_id
		JOIN library_entries e ON e.account_id = we.account_id AND e.title_id = t.id
		WHERE we.account_id = ?1 AND we.title_type = ?2
		UNION ALL
		SELECT e.title_id, st.last_viewed_at FROM media_server_item_states st
		JOIN media_server_accounts a ON a.id = st.media_server_account_id JOIN accounts u ON u.id = a.account_id
		JOIN media_server_items i ON i.id = st.item_id LEFT JOIN media_server_items sh ON sh.id = i.show_item_id
		JOIN titles t ON t.type = ?2 AND t.tmdb_id = CASE WHEN i.type = 'episode' THEN sh.tmdb_id ELSE i.tmdb_id END
		JOIN library_entries e ON e.account_id = a.account_id AND e.title_id = t.id
		WHERE a.account_id = ?1 AND st.last_viewed_at IS NOT NULL
			AND i.type = CASE ?2 WHEN 'series' THEN 'episode' ELSE 'movie' END
			-- A play in progress counts only while it is shown (finished plays count above).
			AND st.view_offset > 0 AND st.duration > 0 AND `+stateReadable, accountID, typ)
	if err != nil {
		return nil, fmt.Errorf("library activity: %w", err)
	}
	defer rows.Close()
	out := map[int64]time.Time{}
	for rows.Next() {
		var id int64
		var at string
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		t, err := parseTime(at)
		if err != nil {
			return nil, err
		}
		if t.After(out[id]) {
			out[id] = t
		}
	}
	return out, rows.Err()
}
