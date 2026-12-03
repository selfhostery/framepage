-- +goose Up
-- Kinds of titles: live action, animation, anime, documentary (docs/title-kinds.md).
-- A title has one or more. They follow the automatic rule (store.AutoKinds)
-- unless an administrator set them by hand (titles.kinds_set_at).
CREATE TABLE title_kinds (
    title_id INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    kind     TEXT NOT NULL CHECK (kind IN ('live_action', 'animation', 'anime', 'documentary')),
    PRIMARY KEY (title_id, kind)
) STRICT, WITHOUT ROWID;
CREATE INDEX title_kinds_kind ON title_kinds (kind, title_id);

ALTER TABLE titles ADD COLUMN kinds_set_at TEXT;

-- The titles already in the catalog get their kinds by the same rule as
-- store.AutoKinds, from the English genre names and the original language
-- (a test checks the two agree).
INSERT INTO title_kinds (title_id, kind)
SELECT t.id, CASE WHEN t.original_language = 'ja' THEN 'anime' ELSE 'animation' END
FROM titles t
WHERE EXISTS (SELECT 1 FROM title_texts x, json_each(x.genres) g
              WHERE x.title_id = t.id AND x.lang = 'en' AND g.value = 'Animation');

INSERT INTO title_kinds (title_id, kind)
SELECT t.id, 'documentary'
FROM titles t
WHERE EXISTS (SELECT 1 FROM title_texts x, json_each(x.genres) g
              WHERE x.title_id = t.id AND x.lang = 'en' AND g.value = 'Documentary');

INSERT INTO title_kinds (title_id, kind)
SELECT t.id, 'live_action'
FROM titles t
WHERE NOT EXISTS (SELECT 1 FROM title_kinds k WHERE k.title_id = t.id);
