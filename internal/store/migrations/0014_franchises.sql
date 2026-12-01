-- +goose Up
-- Franchises: the groups of movies TMDB calls "collections" (Dune, The Dark
-- Knight trilogy). A franchise is a shared catalog row like a person; a movie
-- belongs to at most one.
CREATE TABLE franchises (
    id            INTEGER PRIMARY KEY,
    public_id     TEXT NOT NULL UNIQUE,          -- the id addresses and the API use (internal/publicid)
    tmdb_id       INTEGER NOT NULL UNIQUE,
    poster_path   TEXT NOT NULL DEFAULT '',      -- TMDB image path, '' if none
    backdrop_path TEXT NOT NULL DEFAULT '',
    fetched_at    TEXT NOT NULL
) STRICT;

-- The name, the overview and the parts per language. The parts are a snapshot
-- (a JSON list, see store.FranchisePart) because they may be movies the
-- catalog doesn't have, like a person's filmography.
CREATE TABLE franchise_texts (
    franchise_id INTEGER NOT NULL REFERENCES franchises (id) ON DELETE CASCADE,
    lang         TEXT NOT NULL,
    name         TEXT NOT NULL,
    overview     TEXT NOT NULL DEFAULT '',
    parts        TEXT NOT NULL,
    PRIMARY KEY (franchise_id, lang)
) STRICT;

-- A movie's franchise. franchise_checked_at is NULL until the movie's franchise
-- was looked up (a background job does it for movies imported before this
-- table existed); after that franchise_id NULL means "in no franchise".
ALTER TABLE titles ADD COLUMN franchise_id INTEGER REFERENCES franchises (id) ON DELETE SET NULL;
ALTER TABLE titles ADD COLUMN franchise_checked_at TEXT;
CREATE INDEX titles_franchise ON titles (franchise_id);
