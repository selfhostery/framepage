-- +goose Up
-- The facts about a movie shown beside it: budget, box office, studios and the
-- releases by country (date and age rating). All come with the movie's TMDB
-- details; a background job fills them in for movies imported before.
-- budget and revenue are US dollars, NULL when unknown (TMDB sends 0).
-- companies: JSON list of studio names in TMDB order.
-- releases: JSON object, country code -> {"date": "YYYY-MM-DD", "certification": "16+"}.
-- facts_checked_at is NULL until the movie was fetched with these fields.
ALTER TABLE titles ADD COLUMN budget INTEGER;
ALTER TABLE titles ADD COLUMN revenue INTEGER;
ALTER TABLE titles ADD COLUMN companies TEXT NOT NULL DEFAULT '[]';
ALTER TABLE titles ADD COLUMN releases TEXT NOT NULL DEFAULT '{}';
ALTER TABLE titles ADD COLUMN facts_checked_at TEXT;
