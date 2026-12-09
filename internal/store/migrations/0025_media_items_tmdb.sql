-- +goose Up
-- "On your server" (docs/media-servers.md): a title's page and My list ask
-- which matched items have a TMDB id, by type.
CREATE INDEX media_items_tmdb ON media_items(type, tmdb_id) WHERE tmdb_id IS NOT NULL;
