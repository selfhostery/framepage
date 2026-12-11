-- +goose Up
-- Suggestions and the bell (docs/media-servers.md, "Data model" and "Sync
-- rules"): what Plex would change in a user's list waits for the user's
-- decision; Plex never changes it by itself.

-- What the poll saw that no suggestion was made from yet: the time of the
-- newest new play, start or mark (list_event_at) and of the newest new,
-- changed or removed rating (rating_event_at; a removal has no time of its
-- own in Plex, so it is when Framepage saw it). Cleared once the title's
-- suggestions are made; kept while the item is not matched, while the title
-- can't be imported into the catalog yet, and, for a rating, while the
-- user's status allows none.
ALTER TABLE media_item_states ADD COLUMN list_event_at TEXT;
ALTER TABLE media_item_states ADD COLUMN rating_event_at TEXT;
CREATE INDEX media_item_states_events ON media_item_states(account_id)
    WHERE list_event_at IS NOT NULL OR rating_event_at IS NOT NULL;

-- What was read before suggestions existed is new to them.
UPDATE media_item_states SET list_event_at = COALESCE(last_viewed_at, checked_at)
    WHERE view_count > 0 OR view_offset > 0;
UPDATE media_item_states SET rating_event_at = COALESCE(rated_at, checked_at)
    WHERE rating IS NOT NULL;

-- A title the user removed from their list: a play newer than the removal
-- suggests adding it again, older plays never bring it back. Deleted by
-- Undo and by adding the title again.
CREATE TABLE list_removals (
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title_id   INTEGER NOT NULL REFERENCES titles(id) ON DELETE CASCADE,
    removed_at TEXT NOT NULL,
    PRIMARY KEY (user_id, title_id)
) STRICT;

-- One change Plex suggests for one title.
CREATE TABLE media_suggestions (
    -- AUTOINCREMENT: an id is never used again, so an answer to a deleted
    -- suggestion ({id, version}) can never reach a new one.
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title_id   INTEGER NOT NULL REFERENCES titles(id) ON DELETE CASCADE,
    -- list: add the title, add it again or change its status, with the
    -- episodes to tick; rating: copy, change or remove the rating.
    kind       TEXT NOT NULL CHECK (kind IN ('list', 'rating')),
    -- JSON: {"status": "watching", "episodes": [episode ids]} for list,
    -- {"rating": 14} (half points, 1 to 20) or {"rating": null} ("remove")
    -- for rating.
    proposal   TEXT NOT NULL CHECK (json_valid(proposal)),
    -- Where the newest Plex event behind it happened, and when.
    server_id  INTEGER REFERENCES media_servers(id) ON DELETE SET NULL,
    event_at   TEXT NOT NULL,
    -- Grows with every change of the row: an answer to an older version is
    -- not applied.
    version    INTEGER NOT NULL DEFAULT 1,
    state      TEXT NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'accepted', 'declined')),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    decided_at TEXT
) STRICT;

-- At most one open suggestion per user, title and kind: a new event
-- updates it.
CREATE UNIQUE INDEX media_suggestions_open ON media_suggestions(user_id, title_id, kind) WHERE state = 'open';
-- The newest decided one tells what is new since.
CREATE INDEX media_suggestions_decided ON media_suggestions(user_id, title_id, kind, event_at) WHERE state <> 'open';

-- Something else that waits for the user in the bell: "your Plex is read,
-- the suggestions are ready" (sync_ready; ref_id the account), plex.tv
-- refused the sign-in of a connected Plex account (plex_signin; ref_id the
-- account), a server unreachable for more than a day (server_down; ref_id
-- the server). The problems are written from 0029 on.
CREATE TABLE notifications (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('sync_ready', 'plex_signin', 'server_down')),
    ref_id     INTEGER,
    created_at TEXT NOT NULL,
    done_at    TEXT
) STRICT;

CREATE INDEX notifications_waiting ON notifications(user_id, created_at) WHERE done_at IS NULL;
