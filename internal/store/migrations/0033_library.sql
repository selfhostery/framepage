-- +goose Up
-- The user's list is called the Library now (GLOSSARY.md): the same data
-- under the new names.
ALTER TABLE list_entries RENAME TO library_entries;
DROP INDEX list_entries_user_added;
CREATE INDEX library_entries_user_added ON library_entries (user_id, added_at DESC);

ALTER TABLE list_removals RENAME TO library_removals;

-- The index reads the column, so it goes while the column is renamed.
DROP INDEX media_item_states_events;
ALTER TABLE media_item_states RENAME COLUMN list_event_at TO library_event_at;
CREATE INDEX media_item_states_events ON media_item_states(account_id)
    WHERE library_event_at IS NOT NULL OR rating_event_at IS NOT NULL;

-- The kind of a suggestion 'list' is 'library': the CHECK changes, so the
-- table is rebuilt (ids kept; nothing references it).
CREATE TABLE media_suggestions_new (
    -- AUTOINCREMENT: an id is never used again, so an answer to a deleted
    -- suggestion ({id, version}) can never reach a new one.
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title_id   INTEGER NOT NULL REFERENCES titles(id) ON DELETE CASCADE,
    -- library: add the title, add it again or change its status, with the
    -- episodes to tick; rating: copy, change or remove the rating.
    kind       TEXT NOT NULL CHECK (kind IN ('library', 'rating')),
    -- JSON: {"status": "watching", "episodes": [episode ids]} for library,
    -- {"rating": 14} (half points, 1 to 20) or {"rating": null} ("remove")
    -- for rating.
    proposal   TEXT NOT NULL CHECK (json_valid(proposal)),
    server_id  INTEGER REFERENCES media_servers(id) ON DELETE SET NULL,
    event_at   TEXT NOT NULL,
    version    INTEGER NOT NULL DEFAULT 1,
    state      TEXT NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'accepted', 'declined')),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    decided_at TEXT
) STRICT;
INSERT INTO media_suggestions_new (id, user_id, title_id, kind, proposal, server_id, event_at, version, state, created_at, updated_at, decided_at)
    SELECT id, user_id, title_id, CASE kind WHEN 'list' THEN 'library' ELSE kind END, proposal, server_id, event_at, version, state, created_at, updated_at, decided_at
    FROM media_suggestions;
-- AUTOINCREMENT keeps counting from the old table's sequence.
DELETE FROM sqlite_sequence WHERE name = 'media_suggestions_new';
INSERT INTO sqlite_sequence (name, seq) SELECT 'media_suggestions_new', seq FROM sqlite_sequence WHERE name = 'media_suggestions';
DROP TABLE media_suggestions;
ALTER TABLE media_suggestions_new RENAME TO media_suggestions;
CREATE UNIQUE INDEX media_suggestions_open ON media_suggestions(user_id, title_id, kind) WHERE state = 'open';
CREATE INDEX media_suggestions_decided ON media_suggestions(user_id, title_id, kind, event_at) WHERE state <> 'open';
