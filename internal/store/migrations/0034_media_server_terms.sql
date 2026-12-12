-- +goose Up
-- A media account is a media server account and a media item a media server
-- item now (GLOSSARY.md): the same data under the new names. Renaming a table
-- also changes the foreign keys that point at it; its indexes keep their old
-- names, so they are made again under the new ones.
ALTER TABLE media_accounts RENAME TO media_server_accounts;
DROP INDEX media_accounts_external;
DROP INDEX media_accounts_user;
CREATE UNIQUE INDEX media_server_accounts_external ON media_server_accounts(kind, external_id);
CREATE INDEX media_server_accounts_user ON media_server_accounts(user_id);

ALTER TABLE media_items RENAME TO media_server_items;
DROP INDEX media_items_library;
DROP INDEX media_items_show;
DROP INDEX media_items_to_match;
DROP INDEX media_items_tmdb;
CREATE INDEX media_server_items_library ON media_server_items(server_id, library_key);
CREATE INDEX media_server_items_show ON media_server_items(show_item_id) WHERE show_item_id IS NOT NULL;
-- The movies and shows waiting to be matched.
CREATE INDEX media_server_items_to_match ON media_server_items(id) WHERE match IS NULL AND type <> 'episode';
-- "On your server" looks titles up by it.
CREATE INDEX media_server_items_tmdb ON media_server_items(type, tmdb_id) WHERE tmdb_id IS NOT NULL;

ALTER TABLE media_item_states RENAME TO media_server_item_states;
DROP INDEX media_item_states_item;
DROP INDEX media_item_states_to_check;
DROP INDEX media_item_states_events;
CREATE INDEX media_server_item_states_item ON media_server_item_states(item_id);
-- The hourly check reads again what still has a rating or a progress.
CREATE INDEX media_server_item_states_to_check ON media_server_item_states(account_id) WHERE rating IS NOT NULL OR view_offset > 0;
-- The states with something new for the suggestions.
CREATE INDEX media_server_item_states_events ON media_server_item_states(account_id)
    WHERE library_event_at IS NOT NULL OR rating_event_at IS NOT NULL;
