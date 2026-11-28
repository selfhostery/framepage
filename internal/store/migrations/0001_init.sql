-- +goose Up
-- Server-wide key/value settings (registration open/closed, TMDB key, ...).
-- Feature tables (users, titles, list entries) arrive in later migrations.
CREATE TABLE app_settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
) STRICT;
