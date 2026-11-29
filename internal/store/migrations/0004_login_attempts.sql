-- +goose Up
-- Failed sign-in attempts, to stop password guessing. One row per counted
-- thing: 'email:<lower-case e-mail>' (also for e-mails that have no account,
-- so the answer never reveals whether one exists) and 'ip:<client address>'.
-- Persisted so that a restart does not reset the counting.
CREATE TABLE login_attempts (
    key          TEXT PRIMARY KEY,
    failures     INTEGER NOT NULL,              -- failures in the current window
    window_start TEXT NOT NULL,                 -- when the first of them happened
    locked_until TEXT                           -- NULL = not locked
) STRICT;
