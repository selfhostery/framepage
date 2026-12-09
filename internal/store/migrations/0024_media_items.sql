-- +goose Up
-- What is on the media servers: every movie, show and episode of the
-- libraries Framepage reads, with the ids the server gave it and how it was
-- matched to TMDB (docs/media-servers.md, "Data model" and "Sync rules").
-- Nothing here is personal: who can open an item comes from
-- media_library_access. The catalog (titles) is not touched: an item keeps
-- its TMDB id, and a title enters the catalog only when something needs it.

-- When the account's servers and libraries were last read and scanned (the
-- hourly sync or "Sync now").
ALTER TABLE media_accounts ADD COLUMN synced_at TEXT;

-- When every item of the library was last read (a scan that ended).
ALTER TABLE media_libraries ADD COLUMN synced_at TEXT;

CREATE TABLE media_items (
    id           INTEGER PRIMARY KEY,
    server_id    INTEGER NOT NULL,
    library_key  TEXT NOT NULL,
    -- The server's id of the item (Plex's ratingKey); a new one when the
    -- item is removed and added again.
    external_key TEXT NOT NULL,
    type         TEXT NOT NULL CHECK (type IN ('movie', 'show', 'episode')),
    -- The server's own id of what the item is ("plex://movie/…", "local://3").
    guid         TEXT NOT NULL,
    -- TMDB's id: the server's (match 'ids') or the one matching found. For
    -- an episode, TMDB's id of the episode as the server gave it.
    tmdb_id      INTEGER,
    imdb_id      TEXT,
    tvdb_id      INTEGER,
    title        TEXT NOT NULL,
    year         INTEGER,
    -- A movie's file on the server, shown when it is not matched.
    file         TEXT,
    -- An episode: its show (an item of the same server), season and number.
    show_item_id INTEGER REFERENCES media_items(id) ON DELETE CASCADE,
    season       INTEGER,
    number       INTEGER,
    -- How a movie or a show was matched: ids (the server's TMDB id), found
    -- (its IMDb or TVDB id through TMDB), search (title, type and year), none
    -- (not matched). NULL: not tried yet (and always for an episode).
    match        TEXT CHECK (match IN ('ids', 'found', 'search', 'none')),
    -- Why it is not matched: no_ids (no ids and nothing found by title),
    -- unknown_id (TMDB doesn't know the ids it has), no_year (found by title,
    -- but without a year nothing is linked), several (several titles fit).
    match_reason TEXT CHECK (match_reason IN ('no_ids', 'unknown_id', 'no_year', 'several')),
    -- The candidates TMDB offered, JSON: [{"title": "Solaris", "year": 1972}].
    match_hint   TEXT,
    matched_at   TEXT,
    added_at     TEXT,
    -- The last scan that saw it; a scan deletes what it didn't see.
    seen_at      TEXT NOT NULL,
    UNIQUE (server_id, external_key),
    FOREIGN KEY (server_id, library_key) REFERENCES media_libraries(server_id, key) ON DELETE CASCADE
) STRICT;

CREATE INDEX media_items_library ON media_items(server_id, library_key);
CREATE INDEX media_items_show ON media_items(show_item_id) WHERE show_item_id IS NOT NULL;
-- The movies and shows waiting to be matched.
CREATE INDEX media_items_to_match ON media_items(id) WHERE match IS NULL AND type <> 'episode';
