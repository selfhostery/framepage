-- +goose Up
-- The kinds of titles are called categories now (GLOSSARY.md,
-- docs/title-categories.md): the same data under the new name. Each title type
-- has its own set of categories; movies and series share the four codes.
ALTER TABLE title_kinds RENAME TO title_categories;
ALTER TABLE title_categories RENAME COLUMN kind TO category;
DROP INDEX title_kinds_kind;
CREATE INDEX title_categories_category ON title_categories (category, title_id);

ALTER TABLE titles RENAME COLUMN kinds_set_at TO categories_set_at;
