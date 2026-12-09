-- +goose Up
-- What users did in Plex, as information (docs/media-servers.md, "Data
-- model" and "Sync rules"): each account's state of each item as the server
-- last said (Plex's rating and progress), and the watch history, one row per
-- play. Nothing here changes a user's list: suggestions come later.

-- The poll (every five minutes) asks each server again from these cursors,
-- one per read: the newest lastViewedAt of the account's movies and of its
-- episodes, the newest lastRatedAt of its movies and of its shows, and, on
-- the owner's access, the newest viewedAt of the server's history. NULL:
-- never read, so everything is read (the whole history on the first poll).
ALTER TABLE media_server_access ADD COLUMN movie_viewed_cursor TEXT;
ALTER TABLE media_server_access ADD COLUMN episode_viewed_cursor TEXT;
ALTER TABLE media_server_access ADD COLUMN movie_rated_cursor TEXT;
ALTER TABLE media_server_access ADD COLUMN show_rated_cursor TEXT;
ALTER TABLE media_server_access ADD COLUMN history_cursor TEXT;
-- When the poll last read the server with this account.
ALTER TABLE media_server_access ADD COLUMN polled_at TEXT;

-- What one account did with one item, as the server last said.
CREATE TABLE media_item_states (
    account_id     INTEGER NOT NULL REFERENCES media_accounts(id) ON DELETE CASCADE,
    item_id        INTEGER NOT NULL REFERENCES media_items(id) ON DELETE CASCADE,
    -- How many times it counts as watched (Plex's viewCount).
    view_count     INTEGER NOT NULL DEFAULT 0,
    last_viewed_at TEXT,
    -- Where a play in progress stopped, in milliseconds; 0 when none.
    view_offset    INTEGER NOT NULL DEFAULT 0,
    -- The item's length in milliseconds, NULL when the server didn't say.
    duration       INTEGER,
    -- The account's rating, 0 to 10 (halves kept); NULL when none.
    rating         REAL,
    rated_at       TEXT,
    checked_at     TEXT NOT NULL,
    PRIMARY KEY (account_id, item_id)
) STRICT;

CREATE INDEX media_item_states_item ON media_item_states(item_id);
-- The hourly check reads again what still has a rating or a progress.
CREATE INDEX media_item_states_to_check ON media_item_states(account_id) WHERE rating IS NOT NULL OR view_offset > 0;

-- One play of a movie or an episode. The title is kept by its TMDB id, not
-- as a catalog row: a title watched in Plex need not be in the catalog, and
-- the poll never asks TMDB.
CREATE TABLE watch_events (
    id                INTEGER PRIMARY KEY,
    user_id           INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title_type        TEXT NOT NULL CHECK (title_type IN ('movie', 'series')),
    -- The movie's or the series' TMDB id; NULL while the item (or an
    -- episode's show) is not matched: filled when it is.
    tmdb_id           INTEGER,
    -- An episode: TMDB's id of the episode (when the server gave one), its
    -- season and number.
    episode_tmdb_id   INTEGER,
    season            INTEGER,
    number            INTEGER,
    watched_at        TEXT NOT NULL,
    source            TEXT NOT NULL CHECK (source IN ('plex')),
    server_id         INTEGER REFERENCES media_servers(id) ON DELETE SET NULL,
    -- Copied, so the row keeps them after the server is gone and comes back
    -- under a new id (a user who disconnects and connects again).
    server_machine_id TEXT NOT NULL,
    server_name       TEXT NOT NULL,
    -- The item's key on the server when the play was read (Plex's ratingKey).
    item_key          TEXT,
    -- Counted from the state: the viewCount this play reached. NULL for a
    -- play read only from the history.
    play_number       INTEGER,
    -- What the play was read as: "h:<history row id>", or
    -- "rk:<ratingKey>:<viewCount>" when counted from the state.
    external_key      TEXT NOT NULL,
    UNIQUE (user_id, server_machine_id, external_key)
) STRICT;

CREATE INDEX watch_events_title ON watch_events(user_id, title_type, tmdb_id, watched_at);
CREATE INDEX watch_events_item ON watch_events(user_id, server_machine_id, item_key, play_number);
CREATE INDEX watch_events_unmatched ON watch_events(server_machine_id, item_key) WHERE tmdb_id IS NULL;
