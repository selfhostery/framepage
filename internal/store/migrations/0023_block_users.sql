-- +goose Up
-- The administrator can block an account: it keeps everything it has (list,
-- ratings, history, access tokens) but cannot sign in, and its tokens stop
-- working until it is unblocked. NULL = not blocked; otherwise when it was
-- blocked. No reason is kept.
ALTER TABLE users ADD COLUMN blocked_at TEXT;
