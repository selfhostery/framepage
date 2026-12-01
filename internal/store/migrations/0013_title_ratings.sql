-- +goose Up
-- Ratings from outside the catalog's own source: IMDb, Rotten Tomatoes (critics
-- and audience) and Metacritic (critics and users), fetched from MDBList by a
-- background job and kept here, so a movie page never waits for them.
-- imdb_id comes from TMDB at import (MDBList's fills it when TMDB had none);
-- ratings_fetched_at is NULL until the job has asked about the movie.
ALTER TABLE titles ADD COLUMN imdb_id TEXT;
ALTER TABLE titles ADD COLUMN ratings_fetched_at TEXT;

-- One row per source that has a value for the movie; a movie MDBList knows
-- nothing about has none (and a ratings_fetched_at, so it is asked again only
-- when stale).
CREATE TABLE title_ratings (
    title_id INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    source   TEXT NOT NULL CHECK (source IN ('imdb', 'tomatoes', 'popcorn', 'metacritic', 'metacriticuser')),
    value    REAL NOT NULL,                      -- imdb and metacriticuser 0-10, the others 0-100
    votes    INTEGER,                            -- NULL when unknown
    url      TEXT,                               -- the movie's page at the source, NULL when unknown
    PRIMARY KEY (title_id, source)
) STRICT;

