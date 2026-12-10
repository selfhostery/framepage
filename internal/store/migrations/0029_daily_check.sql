-- +goose Up
-- The daily check and the connection problems (docs/media-servers.md,
-- "Background jobs"): once a day each account reads again everything it
-- watched, started and rated on each server, to catch what the five-minute
-- poll missed; a server that can't be reached for more than a day and a Plex
-- sign-in that plex.tv refused wait in the bell (notifications plex_signin
-- and server_down) until the problem is gone.

-- When the daily check last read the server with this account (NULL: not
-- yet, so the next poll does it).
ALTER TABLE media_server_access ADD COLUMN full_checked_at TEXT;

-- Since when the access has its error (kept while the same error stays, NULL
-- with none): a server unreachable for more than a day is told in the bell.
ALTER TABLE media_server_access ADD COLUMN error_since TEXT;
UPDATE media_server_access SET error_since = checked_at WHERE error IS NOT NULL;
