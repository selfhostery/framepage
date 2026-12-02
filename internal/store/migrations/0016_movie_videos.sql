-- +goose Up
-- A movie's videos (trailers, teasers, clips) from TMDB: only YouTube ones, so
-- a page can show a thumbnail and open the player on demand. Replaced as a
-- whole on every import of the movie, like its credits.
-- lang is the video's language (iso_639_1), '' when TMDB gives none.
-- type is TMDB's: Trailer, Teaser, Clip, Featurette, Behind the Scenes, ...
-- published_at is TMDB's timestamp, '' when unknown.
CREATE TABLE title_videos (
    title_id     INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    key          TEXT NOT NULL,
    lang         TEXT NOT NULL DEFAULT '',
    type         TEXT NOT NULL,
    name         TEXT NOT NULL,
    official     INTEGER NOT NULL DEFAULT 0,
    published_at TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (title_id, key)
) STRICT;

-- The thumbnail endpoint looks a key up without knowing the movie.
CREATE INDEX title_videos_key ON title_videos (key);

-- videos_checked_at is NULL until the movie was fetched with its videos; a
-- background job fills them in for movies imported before.
ALTER TABLE titles ADD COLUMN videos_checked_at TEXT;
