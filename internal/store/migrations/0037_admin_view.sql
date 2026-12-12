-- +goose Up
-- An administrator may look at the app as an ordinary user sees it; the
-- choice is kept in the account, like the language and the theme. It changes
-- only what clients show: the role and its rights stay. On by default.
ALTER TABLE accounts ADD COLUMN admin_view INTEGER NOT NULL DEFAULT 1 CHECK (admin_view IN (0, 1));
