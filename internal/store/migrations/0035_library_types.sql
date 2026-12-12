-- +goose Up
-- Tracked types are library types now: the types of titles a user's library
-- holds. The same data under the new names; the trigger is made again under
-- its new name.
DROP TRIGGER users_track_default;
ALTER TABLE user_tracked_types RENAME TO user_library_types;
ALTER TABLE users RENAME COLUMN tracked_types_chosen TO library_types_chosen;

-- A new account's library holds Movies and Series until it chooses. A type
-- added later is not in this list, so it starts turned off for everyone.
-- +goose StatementBegin
CREATE TRIGGER users_library_types_default AFTER INSERT ON users
BEGIN
    INSERT INTO user_library_types (user_id, type) VALUES (NEW.id, 'movie'), (NEW.id, 'series');
END;
-- +goose StatementEnd
