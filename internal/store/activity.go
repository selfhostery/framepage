package store

import (
	"context"
	"fmt"
	"time"
)

// ListActivity answers, for each title of one type in the user's list (by
// title id), the time of the user's last action with it: adding it or
// changing its status or rating, ticking an episode, a play on a media
// server (finished, or the newest point of one in progress). The local
// database only; the list's "activity" order.
func (s *Store) ListActivity(ctx context.Context, userID int64, typ string) (map[int64]time.Time, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT e.title_id, e.updated_at FROM list_entries e JOIN titles t ON t.id = e.title_id
		WHERE e.user_id = ?1 AND t.type = ?2
		UNION ALL
		SELECT ep.title_id, w.watched_at FROM episode_watches w JOIN episodes ep ON ep.id = w.episode_id
		JOIN list_entries e ON e.user_id = w.user_id AND e.title_id = ep.title_id JOIN titles t ON t.id = e.title_id
		WHERE w.user_id = ?1 AND t.type = ?2
		UNION ALL
		SELECT e.title_id, we.watched_at FROM watch_events we
		JOIN titles t ON t.type = we.title_type AND t.tmdb_id = we.tmdb_id
		JOIN list_entries e ON e.user_id = we.user_id AND e.title_id = t.id
		WHERE we.user_id = ?1 AND we.title_type = ?2
		UNION ALL
		SELECT e.title_id, st.last_viewed_at FROM media_item_states st
		JOIN media_accounts a ON a.id = st.account_id JOIN users u ON u.id = a.user_id
		JOIN media_items i ON i.id = st.item_id LEFT JOIN media_items sh ON sh.id = i.show_item_id
		JOIN titles t ON t.type = ?2 AND t.tmdb_id = CASE WHEN i.type = 'episode' THEN sh.tmdb_id ELSE i.tmdb_id END
		JOIN list_entries e ON e.user_id = a.user_id AND e.title_id = t.id
		WHERE a.user_id = ?1 AND st.last_viewed_at IS NOT NULL
			AND i.type = CASE ?2 WHEN 'series' THEN 'episode' ELSE 'movie' END
			-- A play in progress counts only while it is shown (finished plays count above).
			AND st.view_offset > 0 AND st.duration > 0 AND `+stateReadable, userID, typ)
	if err != nil {
		return nil, fmt.Errorf("list activity: %w", err)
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
