-- +goose Up
-- Accounts. The first account is the administrator (created by the setup request).
CREATE TABLE users (
    -- AUTOINCREMENT: an id is never given again after its account is deleted,
    -- so a late "delete" from an old page can't hit a newer account.
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    email         TEXT NOT NULL UNIQUE,          -- stored lower-case
    display_name  TEXT NOT NULL DEFAULT '',      -- optional; '' = not set (clients show the e-mail)
    password_hash TEXT NOT NULL,                 -- argon2id, PHC string
    role          TEXT NOT NULL CHECK (role IN ('admin', 'user')),
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
) STRICT;

-- Signed-in browsers. id is the SHA-256 of the cookie token, never the token itself.
CREATE TABLE sessions (
    id         TEXT PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
) STRICT;

CREATE INDEX sessions_user_id ON sessions (user_id);
