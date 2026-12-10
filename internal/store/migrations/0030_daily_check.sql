-- +goose Up
-- The daily check and the connection problems (docs/media-servers.md,
-- "Background jobs"): once a day each account reads again everything it
-- watched, started and rated on each server, to catch what the five-minute
-- poll missed; a server that can't be reached for more than a day, a Plex
-- sign-in that plex.tv refused and an administrator's link whose server's
-- owner disconnected Plex wait in the bell until the problem is gone.

-- When the daily check last read the server with this account (NULL: not
-- yet, so the next poll does it).
ALTER TABLE media_server_access ADD COLUMN full_checked_at TEXT;

-- Since when the access has its error (kept while the same error stays, NULL
-- with none): a server unreachable for more than a day is told in the bell.
ALTER TABLE media_server_access ADD COLUMN error_since TEXT;
UPDATE media_server_access SET error_since = checked_at WHERE error IS NOT NULL;

-- The bell's new kinds: plex_signin (plex.tv refused an own link's sign-in;
-- ref_id the account), server_down (a server unreachable for more than a
-- day; ref_id the server), link_paused (the owner of an administrator's
-- link's server disconnected Plex; ref_id the link). SQLite can't change a
-- CHECK, so the table is made again.
CREATE TABLE notifications_new (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('link_offer', 'sync_ready', 'plex_signin', 'server_down', 'link_paused')),
    ref_id     INTEGER,
    created_at TEXT NOT NULL,
    done_at    TEXT
) STRICT;
INSERT INTO notifications_new (id, user_id, kind, ref_id, created_at, done_at)
    SELECT id, user_id, kind, ref_id, created_at, done_at FROM notifications;
DROP TABLE notifications;
ALTER TABLE notifications_new RENAME TO notifications;
CREATE INDEX notifications_waiting ON notifications(user_id, created_at) WHERE done_at IS NULL;
