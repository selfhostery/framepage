-- +goose Up
-- Tracked types are library types now: the types of titles a user's library
-- holds. The same data under the new names; the trigger is made again under
-- its new name.
DROP TRIGGER accounts_track_default;
ALTER TABLE account_tracked_types RENAME TO account_library_types;
ALTER TABLE accounts RENAME COLUMN tracked_types_chosen TO library_types_chosen;

-- A new account's library holds Movies and Series until it chooses. A type
-- added later is not in this list, so it starts turned off for everyone.
-- +goose StatementBegin
CREATE TRIGGER accounts_library_types_default AFTER INSERT ON accounts
BEGIN
    INSERT INTO account_library_types (account_id, type) VALUES (NEW.id, 'movie'), (NEW.id, 'series');
END;
-- +goose StatementEnd
