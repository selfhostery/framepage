-- +goose Up
-- The catalog refresh (docs/catalog-refresh.md): when each title is next
-- brought up to date with TMDB, and why its last refresh failed.
-- refresh_due_at is set by the import and every refresh from the title's own
-- data; titles saved before this are due at once, so every one is refreshed
-- (and filled in, if it was imported before credits, facts, franchises or
-- videos were kept) once after the update, the oldest first.
ALTER TABLE titles ADD COLUMN refresh_due_at TEXT NOT NULL DEFAULT '';
-- A problem of this one title ('not_found': TMDB no longer has it;
-- 'wrong_answer': TMDB answered about another one), '' when the last refresh
-- worked. The saved data stays as it was.
ALTER TABLE titles ADD COLUMN refresh_error TEXT NOT NULL DEFAULT '';
ALTER TABLE titles ADD COLUMN refresh_failed_at TEXT; -- NULL when refresh_error is ''
UPDATE titles SET refresh_due_at = refreshed_at;
CREATE INDEX titles_refresh_due ON titles (refresh_due_at);
