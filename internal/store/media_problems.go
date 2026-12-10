package store

import (
	"context"
	"time"
)

// The problems of media servers in the bell (docs/media-servers.md,
// "Background jobs"): only those the user can understand and that last —
// plex.tv refused the sign-in of the user's own link (plex_signin: only a
// new sign-in fixes it), a server the user reads can't be reached for more
// than a day (server_down), and an accepted administrator's link whose
// server's owner disconnected Plex (link_paused). One notification per
// problem; it is done by itself when the problem is gone. A short outage
// shows nothing; the rest is a state in the settings.

// Kinds of the bell's notifications.
const (
	NotificationLinkOffer  = "link_offer"
	NotificationSyncReady  = "sync_ready"
	NotificationPlexSignIn = "plex_signin"
	NotificationServerDown = "server_down"
	NotificationLinkPaused = "link_paused"
)

// ServerDownAfter is how long a server must be unreachable before the bell
// says so.
const ServerDownAfter = 24 * time.Hour

// downErrors are the access errors that mean the server can't be reached
// (not a refused token: then the sharing is gone, and the next read of the
// account's servers drops it).
const downErrors = `('unreachable', 'wrong_server', 'address_not_allowed')`

// mediaProblemsSQL lists the problems that should be in the bell now, as
// (user_id, kind, ref_id). Its argument: the time before which an error
// started for a server to count as down.
const mediaProblemsSQL = `
	SELECT a.user_id AS user_id, '` + NotificationPlexSignIn + `' AS kind, a.id AS ref_id FROM media_accounts a JOIN users u ON u.id = a.user_id
	WHERE a.link = 'self' AND a.error = 'token_invalid' AND u.blocked_at IS NULL
	UNION
	SELECT a.user_id, '` + NotificationLinkPaused + `', a.id FROM media_accounts a JOIN users u ON u.id = a.user_id
	JOIN media_server_access x ON x.account_id = a.id JOIN media_servers sv ON sv.id = x.server_id
	WHERE a.link = 'admin' AND a.link_state = 'accepted' AND u.blocked_at IS NULL AND sv.owner_account_id IS NULL
	UNION
	SELECT a.user_id, '` + NotificationServerDown + `', x.server_id FROM media_accounts a JOIN users u ON u.id = a.user_id
	JOIN media_server_access x ON x.account_id = a.id
	LEFT JOIN media_servers sv ON sv.id = x.server_id LEFT JOIN media_accounts oa ON oa.id = sv.owner_account_id
	LEFT JOIN media_server_access o ON o.server_id = x.server_id AND o.account_id = oa.id
	WHERE a.link_state = 'accepted' AND u.blocked_at IS NULL AND (
		(a.link = 'self' AND a.token_sealed IS NOT NULL AND a.error IS NULL AND x.error IN ` + downErrors + ` AND x.error_since <= ?1)
		OR (a.link = 'admin' AND oa.link = 'self' AND oa.token_sealed IS NOT NULL AND oa.error IS NULL
			AND o.error IN ` + downErrors + ` AND o.error_since <= ?1))
`

// SyncMediaProblems brings the bell's problem notifications in line with
// the problems now: a new problem gets one, one that is gone is done. A
// server counts as down when the user's access to it (for an
// administrator's link, its owner's) couldn't reach it since before now
// minus ServerDownAfter. It answers the users whose paused links resumed
// (their link_paused went), so their reading can start at once.
func (s *Store) SyncMediaProblems(ctx context.Context, now time.Time) ([]int64, error) {
	at := formatTime(now)
	since := formatTime(now.Add(-ServerDownAfter))
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// Done first (it writes, so the write lock is taken at once): what is
	// no longer a problem.
	rows, err := tx.QueryContext(ctx, `UPDATE notifications SET done_at = ?2
		WHERE done_at IS NULL AND kind IN ('`+NotificationPlexSignIn+`', '`+NotificationServerDown+`', '`+NotificationLinkPaused+`')
			AND (user_id, kind, ref_id) NOT IN (`+mediaProblemsSQL+`)
		RETURNING user_id, kind = '`+NotificationLinkPaused+`'`, since, at)
	if err != nil {
		return nil, err
	}
	var resumed []int64
	seen := map[int64]bool{}
	for rows.Next() {
		var id int64
		var paused bool
		if err := rows.Scan(&id, &paused); err != nil {
			rows.Close()
			return nil, err
		}
		if paused && !seen[id] {
			seen[id] = true
			resumed = append(resumed, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO notifications (user_id, kind, ref_id, created_at)
		SELECT p.user_id, p.kind, p.ref_id, ?2 FROM (`+mediaProblemsSQL+`) AS p
		WHERE NOT EXISTS (SELECT 1 FROM notifications n WHERE n.user_id = p.user_id AND n.kind = p.kind
			AND n.ref_id = p.ref_id AND n.done_at IS NULL)`, since, at); err != nil {
		return nil, err
	}
	return resumed, tx.Commit()
}
