-- +goose Up
-- Device sessions (docs/development.md, "Sessions"): an app signs in with the
-- e-mail and password and gets the session's key in the answer instead of a
-- cookie. The name of the device the app sends is kept for a future list of
-- sessions; NULL for a browser's session.
ALTER TABLE sessions ADD COLUMN device TEXT CHECK (device IS NULL OR length(device) BETWEEN 1 AND 64);
