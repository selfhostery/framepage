-- +goose Up
-- A title is found by its names only (the original and each language's), no
-- longer by its directors', creators' or authors' names: those find the
-- person. The index is written again from the titles' names, normalized as
-- the app does it (the tokenizer folds the case; ё is written as е).
DELETE FROM titles_fts;
INSERT INTO titles_fts (rowid, names)
SELECT t.id, replace(replace(t.original_title || ' ' || COALESCE(
        (SELECT group_concat(x.title, ' ') FROM title_texts x WHERE x.title_id = t.id), ''), 'ё', 'е'), 'Ё', 'е')
FROM titles t;

-- People are searched by their names in every language. The index follows
-- person_texts by itself: its triggers write a person's row again whenever
-- one of their names is added, changed or removed (a person deleted takes
-- their names, and with them the row). rowid = people.id.
CREATE VIRTUAL TABLE people_fts USING fts5 (
    names,
    tokenize = 'unicode61 remove_diacritics 2'
);
INSERT INTO people_fts (rowid, names)
SELECT person_id, replace(replace(group_concat(name, ' '), 'ё', 'е'), 'Ё', 'е')
FROM person_texts GROUP BY person_id;

-- +goose StatementBegin
CREATE TRIGGER person_texts_search_insert AFTER INSERT ON person_texts BEGIN
    DELETE FROM people_fts WHERE rowid = NEW.person_id;
    INSERT INTO people_fts (rowid, names)
    SELECT NEW.person_id, replace(replace(group_concat(name, ' '), 'ё', 'е'), 'Ё', 'е')
    FROM person_texts WHERE person_id = NEW.person_id HAVING count(*) > 0;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER person_texts_search_update AFTER UPDATE OF name, person_id ON person_texts BEGIN
    DELETE FROM people_fts WHERE rowid IN (OLD.person_id, NEW.person_id);
    INSERT INTO people_fts (rowid, names)
    SELECT person_id, replace(replace(group_concat(name, ' '), 'ё', 'е'), 'Ё', 'е')
    FROM person_texts WHERE person_id IN (OLD.person_id, NEW.person_id) GROUP BY person_id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER person_texts_search_delete AFTER DELETE ON person_texts BEGIN
    DELETE FROM people_fts WHERE rowid = OLD.person_id;
    INSERT INTO people_fts (rowid, names)
    SELECT OLD.person_id, replace(replace(group_concat(name, ' '), 'ё', 'е'), 'Ё', 'е')
    FROM person_texts WHERE person_id = OLD.person_id HAVING count(*) > 0;
END;
-- +goose StatementEnd
