-- +goose Up
-- The first connection (docs/media-servers.md, "Sync rules"): from the
-- moment a user links a Plex account until Framepage has read it whole —
-- its libraries, the matching, what the account watched and rated, and the
-- titles its suggestions need — no suggestion is made for the user, so the
-- sync screen opens complete and does not fill up while the user looks at
-- it. Then the flag goes and the bell says the suggestions are ready
-- (a sync_ready notification).
ALTER TABLE media_accounts ADD COLUMN first_read INTEGER NOT NULL DEFAULT 0 CHECK (first_read IN (0, 1));
