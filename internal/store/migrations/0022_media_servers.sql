-- +goose Up
-- Media servers (Plex now, Jellyfin later): the accounts users link, the
-- servers those accounts can open, and the libraries on them each account
-- can open (docs/media-servers.md, "Data model"). Tokens are stored only
-- encrypted with secret.key (internal/secret), like the TMDB key.

-- An account on a media service (a plex.tv account). One account belongs to
-- one Framepage user.
CREATE TABLE media_accounts (
    -- AUTOINCREMENT: an id is never given again, so a late "disconnect"
    -- from an old page can't hit a newer link.
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    kind         TEXT NOT NULL CHECK (kind IN ('plex')),
    -- The service's id of the account (the plex.tv user id).
    external_id  TEXT NOT NULL,
    name         TEXT NOT NULL,
    user_id      INTEGER REFERENCES users(id) ON DELETE CASCADE,
    -- self: the user signed in themselves; admin: an administrator offered it.
    link         TEXT NOT NULL CHECK (link IN ('self', 'admin')),
    link_state   TEXT NOT NULL CHECK (link_state IN ('offered', 'accepted', 'declined')),
    -- When the link was accepted (for a self link: the sign-in).
    decided_at   TEXT,
    -- The account's own token (plex.tv), sealed; NULL for an administrator's link.
    token_sealed TEXT,
    -- When the servers and libraries were last read with this account.
    checked_at   TEXT,
    -- token_invalid: the service refused the token; sign in again.
    error        TEXT CHECK (error IN ('token_invalid')),
    created_at   TEXT NOT NULL
) STRICT;

CREATE UNIQUE INDEX media_accounts_external ON media_accounts(kind, external_id);
CREATE INDEX media_accounts_user ON media_accounts(user_id);

-- A media server. Shared: several accounts may open the same one.
CREATE TABLE media_servers (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    kind             TEXT NOT NULL CHECK (kind IN ('plex')),
    -- Plex's machineIdentifier: the server's stable id.
    machine_id       TEXT NOT NULL,
    name             TEXT NOT NULL,
    -- The linked account that owns the server, when it is linked.
    owner_account_id INTEGER REFERENCES media_accounts(id) ON DELETE SET NULL,
    -- When any account last reached it.
    last_seen_at     TEXT,
    UNIQUE (kind, machine_id)
) STRICT;

-- An account on a server: the server's token for that account and the
-- address that answered.
CREATE TABLE media_server_access (
    server_id       INTEGER NOT NULL REFERENCES media_servers(id) ON DELETE CASCADE,
    account_id      INTEGER NOT NULL REFERENCES media_accounts(id) ON DELETE CASCADE,
    -- The server's accessToken for this account, sealed.
    token_sealed    TEXT,
    -- The address that answered (NULL while none did).
    connection      TEXT,
    connection_type TEXT CHECK (connection_type IN ('local', 'remote', 'relay')),
    checked_at      TEXT NOT NULL,
    -- Why the server can't be read with this account, NULL when it can.
    error           TEXT CHECK (error IN ('unreachable', 'address_not_allowed', 'wrong_server', 'token_refused')),
    PRIMARY KEY (server_id, account_id)
) STRICT;

CREATE INDEX media_server_access_account ON media_server_access(account_id);

-- A library of a server (only movies and shows: Framepage reads nothing else).
CREATE TABLE media_libraries (
    server_id  INTEGER NOT NULL REFERENCES media_servers(id) ON DELETE CASCADE,
    key        TEXT NOT NULL,
    uuid       TEXT NOT NULL,
    title      TEXT NOT NULL,
    type       TEXT NOT NULL CHECK (type IN ('movie', 'show')),
    scanned_at TEXT,
    PRIMARY KEY (server_id, key)
) STRICT;

-- A library an account can open. Written only from an exact source: the
-- account's own token for the server.
CREATE TABLE media_library_access (
    server_id   INTEGER NOT NULL,
    library_key TEXT NOT NULL,
    account_id  INTEGER NOT NULL,
    PRIMARY KEY (server_id, library_key, account_id),
    FOREIGN KEY (server_id, library_key) REFERENCES media_libraries(server_id, key) ON DELETE CASCADE,
    FOREIGN KEY (server_id, account_id) REFERENCES media_server_access(server_id, account_id) ON DELETE CASCADE
) STRICT;

CREATE INDEX media_library_access_account ON media_library_access(account_id);
