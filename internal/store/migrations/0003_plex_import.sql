-- +goose Up
-- Import from Plex (docs/media-servers.md): the user chooses which Plex
-- libraries Framepage reads before anything is read, a library that is off
-- isn't read at all, and the first read ends on the import page instead of
-- suggestions.

-- When the user chose the libraries to read; NULL: not yet (only the servers
-- and their libraries are read).
ALTER TABLE media_server_accounts ADD COLUMN libraries_chosen_at TEXT;

-- Every library the account sees on the server, read or not and of any kind
-- (music and photos too, which Framepage never reads), with its size, as JSON:
-- [{"key", "uuid", "title", "type", "scannedAt", "size", "episodes"}].
-- NULL until the server answered.
ALTER TABLE media_server_access ADD COLUMN libraries TEXT CHECK (libraries IS NULL OR json_valid(libraries));

-- The libraries the user chose to read with an account (one row each).
-- media_library_access holds only these; a library with no row isn't read.
CREATE TABLE media_library_choices (
    server_id               INTEGER NOT NULL,
    media_server_account_id INTEGER NOT NULL,
    library_key             TEXT NOT NULL,
    PRIMARY KEY (media_server_account_id, server_id, library_key),
    FOREIGN KEY (server_id, media_server_account_id) REFERENCES media_server_access (server_id, media_server_account_id) ON DELETE CASCADE
) STRICT;

-- The items that aren't matched which a user chose to ignore on the import page.
CREATE TABLE media_item_ignores (
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    item_id    INTEGER NOT NULL REFERENCES media_server_items (id) ON DELETE CASCADE,
    ignored_at TEXT NOT NULL,
    PRIMARY KEY (account_id, item_id)
) STRICT;
CREATE INDEX media_item_ignores_item ON media_item_ignores (item_id);

-- What was read before keeps being read: the accounts whose servers were
-- read chose every library they open.
UPDATE media_server_accounts SET libraries_chosen_at = COALESCE(checked_at, created_at) WHERE checked_at IS NOT NULL;
INSERT INTO media_library_choices (server_id, media_server_account_id, library_key)
    SELECT server_id, media_server_account_id, library_key FROM media_library_access;

-- sync_ready becomes import_ready ("Plex is read, titles are ready to
-- import"). SQLite can't change a CHECK, and nothing refers to
-- notifications, so it is made anew.
CREATE TABLE notifications_new (
    id         INTEGER PRIMARY KEY,
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('import_ready', 'plex_signin', 'server_down')),
    ref_id     INTEGER,
    created_at TEXT NOT NULL,
    done_at    TEXT
) STRICT;
INSERT INTO notifications_new (id, account_id, kind, ref_id, created_at, done_at)
    SELECT id, account_id, CASE kind WHEN 'sync_ready' THEN 'import_ready' ELSE kind END, ref_id, created_at, done_at FROM notifications;
DROP TABLE notifications;
ALTER TABLE notifications_new RENAME TO notifications;
CREATE INDEX notifications_waiting ON notifications (account_id, created_at) WHERE done_at IS NULL;
