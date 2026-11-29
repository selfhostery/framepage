-- +goose Up
-- A user's own choice of poster for a work, separately for each interface
-- language. Personal: nobody else sees it. Deliberately not tied to
-- list_entries: removing a work from the list keeps the choice, so "Undo"
-- after a removal brings the poster back too. The choice is applied only
-- while the work is in the user's list.
CREATE TABLE poster_choices (
    user_id     INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title_id    INTEGER NOT NULL REFERENCES titles (id) ON DELETE RESTRICT,
    lang        TEXT NOT NULL,                  -- 'ru' or 'en'
    poster_path TEXT NOT NULL,                  -- TMDB image path, e.g. /abc.jpg
    updated_at  TEXT NOT NULL,
    PRIMARY KEY (user_id, title_id, lang)
) STRICT;
