package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/pressly/goose/v3"
)

// booksMigration (version 39) adds books (docs/books.md): titles and people
// from Open Library next to TMDB's. A book has no TMDB id and an author may
// have none either, so titles.tmdb_id and people.tmdb_id may be NULL now.
// SQLite can't drop a NOT NULL, so both tables are made anew (the "12 steps"
// of https://www.sqlite.org/lang_altertable.html): that needs the foreign keys
// off, which can't change inside a transaction, so this migration is in Go
// and runs on one connection of its own. Every row keeps its id, so nothing
// that refers to a title or a person changes.
var booksMigration = goose.NewGoMigration(39, &goose.GoFunc{RunDB: addBooks}, nil)

const booksSQL = `
CREATE TABLE titles_new (
    id                   INTEGER PRIMARY KEY,
    public_id            TEXT,
    type                 TEXT NOT NULL,              -- 'movie', 'series' or 'book'
    tmdb_id              INTEGER,                    -- movies and series
    openlibrary_id       INTEGER,                    -- books: the number of the Open Library work (OL81633W → 81633)
    original_title       TEXT NOT NULL,
    original_language    TEXT NOT NULL DEFAULT '',
    release_date         TEXT NOT NULL DEFAULT '',   -- YYYY-MM-DD or ''
    year                 INTEGER,
    runtime              INTEGER,                    -- minutes
    -- Fallbacks (the English answer) for when title_texts has no value for a language.
    poster_path          TEXT NOT NULL DEFAULT '',   -- TMDB image path, e.g. /abc.jpg; a book's cover /olcover-123.jpg
    backdrop_path        TEXT NOT NULL DEFAULT '',
    vote_average         REAL,
    vote_count           INTEGER,
    countries            TEXT NOT NULL DEFAULT '[]', -- JSON array of ISO 3166-1 codes
    created_at           TEXT NOT NULL,
    refreshed_at         TEXT NOT NULL,              -- last time data came from the source
    imdb_id              TEXT,
    ratings_fetched_at   TEXT,
    franchise_id         INTEGER REFERENCES franchises (id) ON DELETE SET NULL,
    franchise_checked_at TEXT,
    budget               INTEGER,
    revenue              INTEGER,
    companies            TEXT NOT NULL DEFAULT '[]',
    releases             TEXT NOT NULL DEFAULT '{}',
    facts_checked_at     TEXT,
    videos_checked_at    TEXT,
    categories_set_at    TEXT,
    refresh_due_at       TEXT NOT NULL DEFAULT '',
    refresh_error        TEXT NOT NULL DEFAULT '',
    refresh_failed_at    TEXT,
    UNIQUE (type, tmdb_id),
    UNIQUE (type, openlibrary_id),
    CHECK (tmdb_id IS NOT NULL OR openlibrary_id IS NOT NULL)
) STRICT;
INSERT INTO titles_new (id, public_id, type, tmdb_id, original_title, original_language, release_date, year, runtime,
    poster_path, backdrop_path, vote_average, vote_count, countries, created_at, refreshed_at, imdb_id, ratings_fetched_at,
    franchise_id, franchise_checked_at, budget, revenue, companies, releases, facts_checked_at, videos_checked_at,
    categories_set_at, refresh_due_at, refresh_error, refresh_failed_at)
SELECT id, public_id, type, tmdb_id, original_title, original_language, release_date, year, runtime,
    poster_path, backdrop_path, vote_average, vote_count, countries, created_at, refreshed_at, imdb_id, ratings_fetched_at,
    franchise_id, franchise_checked_at, budget, revenue, companies, releases, facts_checked_at, videos_checked_at,
    categories_set_at, refresh_due_at, refresh_error, refresh_failed_at
FROM titles;
DROP TABLE titles;
ALTER TABLE titles_new RENAME TO titles;
CREATE UNIQUE INDEX titles_public_id ON titles (public_id);
CREATE INDEX titles_franchise ON titles (franchise_id);
CREATE INDEX titles_refresh_due ON titles (refresh_due_at);

CREATE TABLE people_new (
    id             INTEGER PRIMARY KEY,
    public_id      TEXT NOT NULL UNIQUE,          -- the id addresses and the API use (internal/publicid)
    tmdb_id        INTEGER UNIQUE,                -- a person from TMDB
    openlibrary_id INTEGER UNIQUE,                -- an author from Open Library (OL19981A → 19981)
    wikidata_id    TEXT NOT NULL DEFAULT '',      -- "Q39829": ties TMDB's person and Open Library's author
    profile_path   TEXT NOT NULL DEFAULT '',      -- TMDB image path of the photo, or /olphoto-123.jpg; '' if none
    known_for      TEXT NOT NULL DEFAULT '',      -- TMDB department: Acting, Directing...
    -- Filled when the person's own page is first opened (details_at is NULL until then).
    birthday       TEXT NOT NULL DEFAULT '',      -- YYYY-MM-DD or ''
    deathday       TEXT NOT NULL DEFAULT '',
    place_of_birth TEXT NOT NULL DEFAULT '',
    imdb_id        TEXT NOT NULL DEFAULT '',
    details_at     TEXT,                          -- when TMDB's details were fetched
    books_at       TEXT,                          -- when Open Library's author and books were fetched
    created_at     TEXT NOT NULL,
    CHECK (tmdb_id IS NOT NULL OR openlibrary_id IS NOT NULL)
) STRICT;
INSERT INTO people_new (id, public_id, tmdb_id, profile_path, known_for, birthday, deathday, place_of_birth, imdb_id, details_at, created_at)
SELECT id, public_id, tmdb_id, profile_path, known_for, birthday, deathday, place_of_birth, imdb_id, details_at, created_at
FROM people;
DROP TABLE people;
ALTER TABLE people_new RENAME TO people;
CREATE INDEX people_wikidata ON people (wikidata_id) WHERE wikidata_id <> '';
CREATE INDEX people_imdb ON people (imdb_id) WHERE imdb_id <> '';

-- What only a book has: Open Library's subjects, as it gives them. The
-- categories and the subjects a page shows are worked out of them in Go.
CREATE TABLE books (
    title_id INTEGER PRIMARY KEY REFERENCES titles (id) ON DELETE CASCADE,
    subjects TEXT NOT NULL DEFAULT '[]'           -- JSON list
) STRICT;

-- An author's books as Open Library lists them, taken when the author's page
-- is first opened: a snapshot, like person_filmography.
CREATE TABLE person_books (
    person_id  INTEGER PRIMARY KEY REFERENCES people (id) ON DELETE CASCADE,
    items      TEXT NOT NULL,                     -- JSON list, see store.PersonBook
    fetched_at TEXT NOT NULL
) STRICT;

-- The categories of books join the CHECK.
CREATE TABLE title_categories_new (
    title_id INTEGER NOT NULL REFERENCES titles (id) ON DELETE CASCADE,
    category TEXT NOT NULL CHECK (category IN ('live_action', 'animation', 'anime', 'documentary', 'fiction', 'non_fiction', 'light_novel')),
    PRIMARY KEY (title_id, category)
) STRICT, WITHOUT ROWID;
INSERT INTO title_categories_new (title_id, category) SELECT title_id, category FROM title_categories;
DROP TABLE title_categories;
ALTER TABLE title_categories_new RENAME TO title_categories;
CREATE INDEX title_categories_category ON title_categories (category, title_id);

-- A library can hold books now. The trigger names the table, so it goes
-- while the table is made anew; a new account still starts with Movies and
-- Series.
DROP TRIGGER accounts_library_types_default;
CREATE TABLE account_library_types_new (
    account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    type       TEXT NOT NULL CHECK (type IN ('movie', 'series', 'book')),
    PRIMARY KEY (account_id, type)
) STRICT, WITHOUT ROWID;
INSERT INTO account_library_types_new (account_id, type) SELECT account_id, type FROM account_library_types;
DROP TABLE account_library_types;
ALTER TABLE account_library_types_new RENAME TO account_library_types;
CREATE TRIGGER accounts_library_types_default AFTER INSERT ON accounts
BEGIN
    INSERT INTO account_library_types (account_id, type) VALUES (NEW.id, 'movie'), (NEW.id, 'series');
END;
`

func addBooks(ctx context.Context, db *sql.DB) error {
	return rebuildTables(ctx, db, 39, booksSQL)
}

// rebuildTables runs a migration that makes tables anew (see booksMigration)
// with the foreign keys off, on one connection of its own, and checks that
// every reference still holds before it commits.
func rebuildTables(ctx context.Context, db *sql.DB, version int, script string) (err error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		return err
	}
	// The connection goes back to the pool: the foreign keys must be on again
	// whatever happens.
	defer func() {
		if _, e := conn.ExecContext(context.WithoutCancel(ctx), `PRAGMA foreign_keys = ON`); e != nil && err == nil {
			err = e
		}
	}()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, script); err != nil {
		return err
	}
	// The tables were made anew with the same ids, so every reference must
	// still hold; if one doesn't, nothing is changed.
	rows, err := tx.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	broken := rows.Next()
	rows.Close()
	if broken {
		return fmt.Errorf("migration %d: a foreign key no longer holds", version)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("migration %d: %w", version, err)
	}
	return tx.Commit()
}
