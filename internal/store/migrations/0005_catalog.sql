-- +goose Up
-- Shared catalog: one row per work (a movie now; series, books... later),
-- shared by everyone who has it in their list. Nobody sees who added what.
CREATE TABLE titles (
    id                INTEGER PRIMARY KEY,
    type              TEXT NOT NULL,              -- 'movie' (more types later)
    tmdb_id           INTEGER NOT NULL,
    original_title    TEXT NOT NULL,
    original_language TEXT NOT NULL DEFAULT '',
    release_date      TEXT NOT NULL DEFAULT '',   -- YYYY-MM-DD or ''
    year              INTEGER,
    runtime           INTEGER,                    -- minutes
    -- Fallbacks (the English answer) for when title_texts has no value for a language.
    poster_path       TEXT NOT NULL DEFAULT '',   -- TMDB image path, e.g. /abc.jpg
    backdrop_path     TEXT NOT NULL DEFAULT '',
    directors         TEXT NOT NULL DEFAULT '[]', -- JSON array of names
    vote_average      REAL,
    vote_count        INTEGER,
    countries         TEXT NOT NULL DEFAULT '[]', -- JSON array of ISO 3166-1 codes
    created_at        TEXT NOT NULL,
    refreshed_at      TEXT NOT NULL,              -- last time data came from TMDB
    UNIQUE (type, tmdb_id)
) STRICT;

-- Everything TMDB localizes, per language (ru, en): the title, overview and
-- genre names, but also people's names (directors) and the poster and backdrop
-- TMDB picks for the language.
CREATE TABLE title_texts (
    title_id      INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    lang          TEXT NOT NULL,
    title         TEXT NOT NULL,
    overview      TEXT NOT NULL DEFAULT '',
    genres        TEXT NOT NULL DEFAULT '[]',     -- JSON array of names
    poster_path   TEXT NOT NULL DEFAULT '',
    backdrop_path TEXT NOT NULL DEFAULT '',
    directors     TEXT NOT NULL DEFAULT '[]',     -- JSON array of names
    PRIMARY KEY (title_id, lang)
) STRICT;

-- Full-text search over all titles of a work (original, ru, en), normalized
-- by the app (lower case, e for yo). rowid = titles.id. FTS5 tables are
-- virtual and are not STRICT.
CREATE VIRTUAL TABLE titles_fts USING fts5 (
    names,
    tokenize = 'unicode61 remove_diacritics 2'
);

-- Each user's list: their status, rating and note for a work. The rating is
-- kept in half points, 1 ... 20 (15 = 7.5 of 10), so half stars are exact
-- integers; the API shows it as 0.5 ... 10.
CREATE TABLE list_entries (
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title_id   INTEGER NOT NULL REFERENCES titles (id) ON DELETE RESTRICT,
    status     TEXT NOT NULL CHECK (status IN ('planning', 'in_progress', 'completed', 'paused', 'dropped')),
    rating     INTEGER CHECK (rating BETWEEN 1 AND 20),
    note       TEXT NOT NULL DEFAULT '',
    added_at   TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (user_id, title_id)
) STRICT;

CREATE INDEX list_entries_user_added ON list_entries (user_id, added_at DESC);
