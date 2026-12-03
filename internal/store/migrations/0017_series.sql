-- +goose Up
-- TV series. A series is a row of titles with type 'series' (its texts,
-- posters, votes, credits, videos and search entry use the movie tables);
-- what only series have is here. Seasons and episodes are shared catalog data
-- like titles, and are replaced as a whole when a series is imported again,
-- except that an episode keeps its row (found by its TMDB id), so what users
-- link to it later survives a refresh.
CREATE TABLE series (
    title_id      INTEGER PRIMARY KEY REFERENCES titles (id) ON DELETE CASCADE,
    status        TEXT NOT NULL DEFAULT '',   -- TMDB's: Returning Series, Ended, Canceled, In Production, Planned, Pilot
    kind          TEXT NOT NULL DEFAULT '',   -- TMDB's type: Scripted, Miniseries, Documentary, Reality, ...
    last_air_date TEXT NOT NULL DEFAULT '',   -- YYYY-MM-DD or ''
    next_air_date TEXT NOT NULL DEFAULT '',   -- the next episode's date, '' = none known
    season_count  INTEGER NOT NULL DEFAULT 0, -- regular seasons (Specials not counted)
    episode_count INTEGER NOT NULL DEFAULT 0, -- regular episodes
    networks      TEXT NOT NULL DEFAULT '[]'  -- JSON list of names
) STRICT;

CREATE TABLE seasons (
    id            INTEGER PRIMARY KEY,
    title_id      INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    number        INTEGER NOT NULL,           -- 0 = Specials
    tmdb_id       INTEGER NOT NULL DEFAULT 0,
    air_date      TEXT NOT NULL DEFAULT '',
    episode_count INTEGER NOT NULL DEFAULT 0,
    vote_average  REAL,
    UNIQUE (title_id, number)
) STRICT;

-- Per language: TMDB localizes a season's name and overview and picks its
-- poster per language.
CREATE TABLE season_texts (
    season_id   INTEGER NOT NULL REFERENCES seasons (id) ON DELETE CASCADE,
    lang        TEXT NOT NULL,
    name        TEXT NOT NULL DEFAULT '',
    overview    TEXT NOT NULL DEFAULT '',
    poster_path TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (season_id, lang)
) STRICT;

CREATE TABLE episodes (
    id            INTEGER PRIMARY KEY,
    title_id      INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    season_number INTEGER NOT NULL,
    number        INTEGER NOT NULL,
    tmdb_id       INTEGER NOT NULL UNIQUE,
    air_date      TEXT NOT NULL DEFAULT '',   -- YYYY-MM-DD, '' = not known yet
    runtime       INTEGER,                    -- minutes
    still_path    TEXT NOT NULL DEFAULT '',   -- a 16:9 picture from the episode
    vote_average  REAL,
    vote_count    INTEGER,
    kind          TEXT NOT NULL DEFAULT '',   -- TMDB's episode_type: standard, finale, mid_season
    UNIQUE (title_id, season_number, number)
) STRICT;

-- Per language; '' = TMDB has no name there (it says "Episode 5" instead).
CREATE TABLE episode_texts (
    episode_id INTEGER NOT NULL REFERENCES episodes (id) ON DELETE CASCADE,
    lang       TEXT NOT NULL,
    name       TEXT NOT NULL DEFAULT '',
    overview   TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (episode_id, lang)
) STRICT;

-- How many episodes a person is in (series only; NULL for movies).
ALTER TABLE credits ADD COLUMN episodes INTEGER;
