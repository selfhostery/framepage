package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/pressly/goose/v3"
)

// germanMigration (version 2) adds German: accounts.locale accepts 'de', and
// every movie and series without German texts is due for the catalog refresh
// at once, so the refresh brings them (books and manga have English texts
// only). SQLite can't change a CHECK, so accounts is made anew (the "12
// steps" of https://www.sqlite.org/lang_altertable.html): that needs the
// foreign keys off, which can't change inside a transaction, so this
// migration is in Go and runs on one connection of its own. Every account
// keeps its id, and the AUTOINCREMENT counter is kept, so an id is still never
// given again.
var germanMigration = goose.NewGoMigration(2, &goose.GoFunc{RunDB: addGerman}, nil)

const germanSQL = `
CREATE TABLE accounts_new (
    id                   INTEGER PRIMARY KEY AUTOINCREMENT,
    email                TEXT NOT NULL UNIQUE,
    display_name         TEXT NOT NULL DEFAULT '',
    password_hash        TEXT NOT NULL,
    role                 TEXT NOT NULL CHECK (role IN ('admin', 'user')),
    created_at           TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    -- NULL = not chosen yet (the browser language is used).
    locale               TEXT CHECK (locale IN ('ru', 'en', 'de')),
    theme                TEXT NOT NULL DEFAULT 'system' CHECK (theme IN ('system', 'light', 'dark')),
    last_sign_in_at      TEXT,
    blocked_at           TEXT,
    library_types_chosen INTEGER NOT NULL DEFAULT 0 CHECK (library_types_chosen IN (0, 1)),
    admin_view           INTEGER NOT NULL DEFAULT 1 CHECK (admin_view IN (0, 1))
) STRICT;
INSERT INTO accounts_new (id, email, display_name, password_hash, role, created_at, locale, theme,
    last_sign_in_at, blocked_at, library_types_chosen, admin_view)
SELECT id, email, display_name, password_hash, role, created_at, locale, theme,
    last_sign_in_at, blocked_at, library_types_chosen, admin_view
FROM accounts;
-- The counter of the old table (it counts deleted accounts too) goes with it.
UPDATE sqlite_sequence SET seq = (SELECT seq FROM sqlite_sequence WHERE name = 'accounts')
WHERE name = 'accounts_new' AND EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'accounts');
INSERT INTO sqlite_sequence (name, seq)
SELECT 'accounts_new', seq FROM sqlite_sequence WHERE name = 'accounts'
    AND NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = 'accounts_new');
-- The trigger names the table, so it goes while the table is made anew.
DROP TRIGGER accounts_library_types_default;
DROP TABLE accounts;
ALTER TABLE accounts_new RENAME TO accounts;
CREATE TRIGGER accounts_library_types_default AFTER INSERT ON accounts
BEGIN
    INSERT INTO account_library_types (account_id, type) VALUES (NEW.id, 'movie'), (NEW.id, 'series');
END;

-- Movies and series imported before German was kept get it at their next
-- refresh: make that now.
UPDATE titles SET refresh_due_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
WHERE type IN ('movie', 'series') AND refresh_due_at > strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
    AND NOT EXISTS (SELECT 1 FROM title_texts x WHERE x.title_id = titles.id AND x.lang = 'de');
`

func addGerman(ctx context.Context, db *sql.DB) error {
	return rebuildTables(ctx, db, 2, germanSQL)
}

// rebuildTables runs a migration that makes tables anew (see germanMigration)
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
		return fmt.Errorf("migration %d: %w", version, err)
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
