-- +goose Up
-- User management for the administrator: when each account last signed in,
-- and the one-time links an administrator makes to reset a password.
ALTER TABLE users ADD COLUMN last_sign_in_at TEXT; -- NULL = never signed in since this was added

-- One live link per user (user_id is the key: a new link replaces the old
-- one). Like sessions, only the SHA-256 of the token is stored. The row is
-- deleted when the link is used, so a link works once.
CREATE TABLE password_resets (
    user_id    INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
) STRICT;
