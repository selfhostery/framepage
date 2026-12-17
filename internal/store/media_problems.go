package store

import (
	"context"
	"time"
)

// The problems of media servers in the bell (docs/media-servers.md,
// "Background jobs"): only those the user can understand and that last —
// plex.tv refused the sign-in of the user's Plex account (plex_signin: only
// a new sign-in fixes it) and a server the user reads can't be reached for
// more than a day (server_down). One notification per problem; it is done
// by itself when the problem is gone. A short outage shows nothing; the rest
// is a state in the settings.

// Kinds of the bell's notifications.
const (
	NotificationImportReady = "import_ready"
	NotificationPlexSignIn  = "plex_signin"
	NotificationServerDown  = "server_down"
)

// ServerDownAfter is how long a server must be unreachable before the bell
// says so.
const ServerDownAfter = 24 * time.Hour

// downErrors are the access errors that mean the server can't be reached
// (not a refused token: then the sharing is gone, and the next read of the
// account's servers drops it).
const downErrors = `('unreachable', 'wrong_server', 'address_not_allowed')`

// mediaProblemsSQL lists the problems that should be in the bell now, as
// (account_id, kind, ref_id). Its argument: the time before which an error
// started for a server to count as down.
const mediaProblemsSQL = `
	SELECT a.account_id AS account_id, '` + NotificationPlexSignIn + `' AS kind, a.id AS ref_id FROM media_server_accounts a JOIN accounts u ON u.id = a.account_id
	WHERE a.error = 'token_invalid' AND u.blocked_at IS NULL
	UNION
	SELECT a.account_id, '` + NotificationServerDown + `', x.server_id FROM media_server_accounts a JOIN accounts u ON u.id = a.account_id
	JOIN media_server_access x ON x.media_server_account_id = a.id
	WHERE a.error IS NULL AND u.blocked_at IS NULL AND x.error IN ` + downErrors + ` AND x.error_since <= ?1
`

// SyncMediaProblems brings the bell's problem notifications in line with
// the problems now: a new problem gets one, one that is gone is done. A
// server counts as down when the user's access to it couldn't reach it
// since before now minus ServerDownAfter.
func (s *Store) SyncMediaProblems(ctx context.Context, now time.Time) error {
	at := formatTime(now)
	since := formatTime(now.Add(-ServerDownAfter))
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Done first (it writes, so the write lock is taken at once): what is
	// no longer a problem.
	if _, err := tx.ExecContext(ctx, `UPDATE notifications SET done_at = ?2
		WHERE done_at IS NULL AND kind IN ('`+NotificationPlexSignIn+`', '`+NotificationServerDown+`')
			AND (account_id, kind, ref_id) NOT IN (`+mediaProblemsSQL+`)`, since, at); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO notifications (account_id, kind, ref_id, created_at)
		SELECT p.account_id, p.kind, p.ref_id, ?2 FROM (`+mediaProblemsSQL+`) AS p
		WHERE NOT EXISTS (SELECT 1 FROM notifications n WHERE n.account_id = p.account_id AND n.kind = p.kind
			AND n.ref_id = p.ref_id AND n.done_at IS NULL)`, since, at); err != nil {
		return err
	}
	return tx.Commit()
}
