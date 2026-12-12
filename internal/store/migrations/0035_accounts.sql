-- +goose Up
-- A user's record is an account now (GLOSSARY.md): the users table becomes
-- accounts and every user_id becomes account_id, with the same data. Renaming
-- a table or a column also changes the foreign keys, indexes and triggers
-- that use it; indexes and triggers keep their old names, so the ones named
-- after users are made again under new names.
--
-- The media tables already had an account_id: the media server account. It
-- becomes media_server_account_id first, so that account_id means only an
-- account in Framepage.
ALTER TABLE media_server_access RENAME COLUMN account_id TO media_server_account_id;
ALTER TABLE media_library_access RENAME COLUMN account_id TO media_server_account_id;
ALTER TABLE media_server_item_states RENAME COLUMN account_id TO media_server_account_id;
ALTER TABLE media_servers RENAME COLUMN owner_account_id TO owner_media_server_account_id;
DROP INDEX media_server_access_account;
DROP INDEX media_library_access_account;
CREATE INDEX media_server_access_media_server_account ON media_server_access(media_server_account_id);
CREATE INDEX media_library_access_media_server_account ON media_library_access(media_server_account_id);

ALTER TABLE users RENAME TO accounts;
ALTER TABLE user_tracked_types RENAME TO account_tracked_types;

ALTER TABLE access_tokens RENAME COLUMN user_id TO account_id;
ALTER TABLE account_tracked_types RENAME COLUMN user_id TO account_id;
ALTER TABLE episode_watches RENAME COLUMN user_id TO account_id;
ALTER TABLE library_entries RENAME COLUMN user_id TO account_id;
ALTER TABLE library_removals RENAME COLUMN user_id TO account_id;
ALTER TABLE media_server_accounts RENAME COLUMN user_id TO account_id;
ALTER TABLE media_suggestions RENAME COLUMN user_id TO account_id;
ALTER TABLE notifications RENAME COLUMN user_id TO account_id;
ALTER TABLE password_resets RENAME COLUMN user_id TO account_id;
ALTER TABLE poster_choices RENAME COLUMN user_id TO account_id;
ALTER TABLE sessions RENAME COLUMN user_id TO account_id;
ALTER TABLE watch_events RENAME COLUMN user_id TO account_id;

DROP INDEX access_tokens_user_id;
DROP INDEX library_entries_user_added;
DROP INDEX media_server_accounts_user;
DROP INDEX sessions_user_id;
CREATE INDEX access_tokens_account_id ON access_tokens(account_id);
CREATE INDEX library_entries_account_added ON library_entries (account_id, added_at DESC);
CREATE INDEX media_server_accounts_account ON media_server_accounts(account_id);
CREATE INDEX sessions_account_id ON sessions (account_id);

-- A new account tracks movies and series until its user chooses.
DROP TRIGGER users_track_default;
-- +goose StatementBegin
CREATE TRIGGER accounts_track_default AFTER INSERT ON accounts
BEGIN
    INSERT INTO account_tracked_types (account_id, type) VALUES (NEW.id, 'movie'), (NEW.id, 'series');
END;
-- +goose StatementEnd
