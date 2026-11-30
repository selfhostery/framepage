-- +goose Up
-- People and credits: who is in a movie and who made it. People are a shared
-- catalog like titles: one row per person, whichever movies they are on.
CREATE TABLE people (
    id             INTEGER PRIMARY KEY,
    public_id      TEXT NOT NULL UNIQUE,          -- the id addresses and the API use (internal/publicid)
    tmdb_id        INTEGER NOT NULL UNIQUE,
    profile_path   TEXT NOT NULL DEFAULT '',      -- TMDB image path of the photo, '' if none
    known_for      TEXT NOT NULL DEFAULT '',      -- TMDB department: Acting, Directing...
    -- Filled when the person's own page is first opened (details_at is NULL until then).
    birthday       TEXT NOT NULL DEFAULT '',      -- YYYY-MM-DD or ''
    deathday       TEXT NOT NULL DEFAULT '',
    place_of_birth TEXT NOT NULL DEFAULT '',
    imdb_id        TEXT NOT NULL DEFAULT '',
    details_at     TEXT,
    created_at     TEXT NOT NULL
) STRICT;

-- The name (and later the biography) per language: TMDB writes "Тимоти Шаламе"
-- in Russian and "Timothée Chalamet" in English.
CREATE TABLE person_texts (
    person_id INTEGER NOT NULL REFERENCES people (id) ON DELETE CASCADE,
    lang      TEXT NOT NULL,
    name      TEXT NOT NULL,
    biography TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (person_id, lang)
) STRICT;

-- One row per credit: an actor gets one per role, a crew member one per
-- department and job. Deleting a title deletes its credits;
-- a person stays (they may be on other movies).
CREATE TABLE credits (
    id         INTEGER PRIMARY KEY,
    title_id   INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    person_id  INTEGER NOT NULL REFERENCES people (id) ON DELETE RESTRICT,
    kind       TEXT NOT NULL CHECK (kind IN ('cast', 'crew')),
    department TEXT NOT NULL,                     -- Acting for cast; TMDB's department for crew
    job        TEXT NOT NULL,                     -- Actor for cast; TMDB's English job name for crew
    position   INTEGER NOT NULL                   -- billing order for cast; the order in TMDB's list for crew
) STRICT;

CREATE INDEX credits_title ON credits (title_id, kind, position);
CREATE INDEX credits_person ON credits (person_id);

-- The character an actor plays, per language (TMDB translates characters too).
CREATE TABLE credit_texts (
    credit_id INTEGER NOT NULL REFERENCES credits (id) ON DELETE CASCADE,
    lang      TEXT NOT NULL,
    character TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (credit_id, lang)
) STRICT;

-- Directors are credits now (and the search index still finds a movie by its
-- director). Movies already in the catalog get their credits from a background
-- task at server start.
ALTER TABLE titles DROP COLUMN directors;
ALTER TABLE title_texts DROP COLUMN directors;
