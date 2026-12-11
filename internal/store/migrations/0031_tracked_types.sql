-- +goose Up
-- Tracked types (GLOSSARY.md): the types of titles each user keeps track of.
-- A row per type the user tracks; a type without a row is turned off for that
-- user (their data stays). The server keeps at least one row per account.
CREATE TABLE user_tracked_types (
    user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    type    TEXT NOT NULL CHECK (type IN ('movie', 'series')),
    PRIMARY KEY (user_id, type)
) STRICT, WITHOUT ROWID;

-- 0 until the user has answered "What do you want to track?" (after sign-up,
-- or at the first sign-in of an account made otherwise, such as the first
-- administrator).
ALTER TABLE users ADD COLUMN tracked_types_chosen INTEGER NOT NULL DEFAULT 0 CHECK (tracked_types_chosen IN (0, 1));

-- A new account tracks Movies and Series until it chooses. A type added
-- later is not in this list, so it starts turned off for everyone.
-- +goose StatementBegin
CREATE TRIGGER users_track_default AFTER INSERT ON users
BEGIN
    INSERT INTO user_tracked_types (user_id, type) VALUES (NEW.id, 'movie'), (NEW.id, 'series');
END;
-- +goose StatementEnd

-- The accounts that exist already track everything there is and are not asked.
INSERT INTO user_tracked_types (user_id, type)
    SELECT id, 'movie' FROM users UNION ALL SELECT id, 'series' FROM users;
UPDATE users SET tracked_types_chosen = 1;
