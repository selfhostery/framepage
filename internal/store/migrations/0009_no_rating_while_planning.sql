-- +goose Up
-- A movie you only plan to watch has no rating (the app enforces it from now
-- on: moving an entry to planning clears its rating). Clear the ratings that
-- planned entries already have.
UPDATE list_entries SET rating = NULL WHERE status = 'planning' AND rating IS NOT NULL;
