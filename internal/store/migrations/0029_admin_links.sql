-- +goose Up
-- The administrator's offers (docs/media-servers.md, "Links"): an
-- administrator who owns a Plex server offers to link a Plex account on it
-- to a Framepage user, who accepts or declines. Nothing is read for an
-- offer until it is accepted; an accepted link reads the owner's history of
-- that account (finished plays only), with the owner's token: the link
-- itself has none.

-- Who offered the link and when (an administrator's link only).
ALTER TABLE media_accounts ADD COLUMN offered_by INTEGER REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE media_accounts ADD COLUMN offered_at TEXT;

-- The account's id in the server's history (Plex's accountID): the owner is
-- 1, the others their plex.tv id. Set for an administrator's link, whose
-- plays are read from the owner's history by it.
ALTER TABLE media_server_access ADD COLUMN local_account_id TEXT;

-- The Plex accounts on a server, as its owner's sharing tells them: the
-- owner, the friends it is shared with and the members of the owner's Plex
-- Home. Read with the owner's token every sync; the administrator offers
-- links to them. A row a link points at stays when the server no longer
-- lists it.
CREATE TABLE media_server_accounts (
    server_id        INTEGER NOT NULL REFERENCES media_servers(id) ON DELETE CASCADE,
    -- The plex.tv id of the account.
    external_id      TEXT NOT NULL,
    name             TEXT NOT NULL,
    kind             TEXT NOT NULL CHECK (kind IN ('owner', 'friend', 'home')),
    -- Its id in the server's history.
    local_account_id TEXT NOT NULL,
    -- JSON: the keys of the libraries shared with it (a friend); NULL when
    -- the sharing doesn't say (the owner, a Home member).
    libraries        TEXT CHECK (libraries IS NULL OR json_valid(libraries)),
    seen_at          TEXT NOT NULL,
    PRIMARY KEY (server_id, external_id)
) STRICT;
