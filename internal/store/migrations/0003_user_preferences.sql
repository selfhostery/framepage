-- +goose Up
-- Per-account interface preferences, so they follow the user to any device.
-- locale NULL = not chosen yet (the browser language is used).
ALTER TABLE users ADD COLUMN locale TEXT CHECK (locale IN ('ru', 'en'));
ALTER TABLE users ADD COLUMN theme TEXT NOT NULL DEFAULT 'system' CHECK (theme IN ('system', 'light', 'dark'));
