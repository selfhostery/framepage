-- +goose Up
-- Ratings go in half steps (0.5 ... 10). Store them as whole "half points"
-- 1 ... 20 (7.5 -> 15) so the column stays an exact INTEGER. Existing ratings
-- (whole 1 ... 10) are doubled. SQLite can't change a CHECK in place, so the
-- table is rebuilt. No other table references list_entries, so dropping it is
-- safe with foreign keys on.
CREATE TABLE list_entries_new (
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title_id   INTEGER NOT NULL REFERENCES titles (id) ON DELETE RESTRICT,
    status     TEXT NOT NULL CHECK (status IN ('planning', 'in_progress', 'completed', 'paused', 'dropped')),
    rating     INTEGER CHECK (rating BETWEEN 1 AND 20), -- half points: 15 = 7.5 of 10
    note       TEXT NOT NULL DEFAULT '',
    added_at   TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (user_id, title_id)
) STRICT;

INSERT INTO list_entries_new (user_id, title_id, status, rating, note, added_at, updated_at)
SELECT user_id, title_id, status, rating * 2, note, added_at, updated_at FROM list_entries;

DROP TABLE list_entries;
ALTER TABLE list_entries_new RENAME TO list_entries;
CREATE INDEX list_entries_user_added ON list_entries (user_id, added_at DESC);
