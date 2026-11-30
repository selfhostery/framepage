-- +goose Up
-- A person's filmography: the movies TMDB lists for them (cast and crew), taken
-- once, when their page is first opened. It lists movies that may not be in the
-- catalog, so it can't be rows of credits: a snapshot per language.
CREATE TABLE person_filmography (
    person_id  INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    lang       TEXT NOT NULL,
    items      TEXT NOT NULL,                     -- JSON list of the credits, see store.FilmographyItem
    fetched_at TEXT NOT NULL,
    PRIMARY KEY (person_id, lang)
) STRICT;
