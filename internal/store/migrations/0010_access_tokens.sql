-- +goose Up
-- Personal access tokens: how an assistant (MCP) signs in instead of a browser.
-- Like sessions, only the SHA-256 of the token is stored.
CREATE TABLE access_tokens (
    id           INTEGER PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    scopes       TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    expires_at   TEXT,
    last_used_at TEXT
) STRICT;

CREATE INDEX access_tokens_user_id ON access_tokens(user_id);
