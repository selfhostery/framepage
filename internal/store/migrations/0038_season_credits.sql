-- +goose Up
-- The people of a season and of an episode are credits too, still pointing at
-- the series' title: a season's cast and crew (TMDB's aggregate over its
-- episodes, with each person's episode count) have season_id; an episode's
-- guest stars (cast, job 'Guest Star') and crew have episode_id. The series'
-- own credits have neither. A season's row is replaced by every import, and
-- its credits with it; an episode TMDB drops takes its credits along.
ALTER TABLE credits ADD COLUMN season_id INTEGER REFERENCES seasons (id) ON DELETE CASCADE;
ALTER TABLE credits ADD COLUMN episode_id INTEGER REFERENCES episodes (id) ON DELETE CASCADE;
CREATE INDEX credits_season ON credits (season_id, kind, position) WHERE season_id IS NOT NULL;
CREATE INDEX credits_episode ON credits (episode_id, kind, position) WHERE episode_id IS NOT NULL;

-- Series already in the catalog get the people of their seasons and episodes
-- from the next round of the catalog refresh.
UPDATE titles SET refresh_due_at = refreshed_at WHERE type = 'series';

-- A person's filmography now lists series too: the snapshots taken before
-- have movies only, so they go, and the next open of such a page imports the
-- person again.
DELETE FROM person_filmography;
UPDATE people SET details_at = NULL WHERE details_at IS NOT NULL;
