-- +goose Up
-- Series in users' lists: the statuses 'watching' and 'paused' (which types
-- may use which status is decided by the app, catalog.StatusesFor), and the
-- episodes a user has watched. SQLite can't change a CHECK in place, so
-- list_entries is rebuilt; no other table references it.
CREATE TABLE list_entries_new (
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title_id   INTEGER NOT NULL REFERENCES titles (id) ON DELETE RESTRICT,
    status     TEXT NOT NULL CHECK (status IN ('planning', 'watching', 'paused', 'completed', 'dropped')),
    rating     INTEGER CHECK (rating BETWEEN 1 AND 20), -- half points: 15 = 7.5 of 10
    added_at   TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (user_id, title_id)
) STRICT;

INSERT INTO list_entries_new (user_id, title_id, status, rating, added_at, updated_at)
SELECT user_id, title_id, status, rating, added_at, updated_at FROM list_entries;

DROP TABLE list_entries;
ALTER TABLE list_entries_new RENAME TO list_entries;
CREATE INDEX list_entries_user_added ON list_entries (user_id, added_at DESC);

-- One row per user and watched episode. Private like list_entries; it stays
-- when the series leaves the user's list (removing is undoable, and ticking
-- again brings the series back with its progress).
CREATE TABLE episode_watches (
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    episode_id INTEGER NOT NULL REFERENCES episodes (id) ON DELETE CASCADE,
    watched_at TEXT NOT NULL,
    PRIMARY KEY (user_id, episode_id)
) STRICT;

CREATE INDEX episode_watches_episode ON episode_watches (episode_id);
