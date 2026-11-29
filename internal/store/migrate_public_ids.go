package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/pressly/goose/v3"

	"framepage/internal/publicid"
)

// publicIDsMigration (version 8) gives every title its public id (see
// internal/publicid), the id addresses use. It is written in Go because SQLite
// can't compute SHA-256. New titles get theirs in UpsertTitle.
var publicIDsMigration = goose.NewGoMigration(8, &goose.GoFunc{RunTx: addPublicIDs}, nil)

func addPublicIDs(ctx context.Context, tx *sql.Tx) error {
	// A column added to an existing table can't be NOT NULL without a default;
	// every row gets a value right here, and UpsertTitle always sets one.
	if _, err := tx.ExecContext(ctx, `ALTER TABLE titles ADD COLUMN public_id TEXT`); err != nil {
		return err
	}
	// Before filling it, so every check for a taken id uses the index (a unique
	// index allows any number of NULLs).
	if _, err := tx.ExecContext(ctx, `CREATE UNIQUE INDEX titles_public_id ON titles (public_id)`); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, type, tmdb_id FROM titles ORDER BY id`)
	if err != nil {
		return err
	}
	type row struct {
		id     int64
		typ    string
		tmdbID int
	}
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.typ, &r.tmdbID); err != nil {
			rows.Close()
			return err
		}
		all = append(all, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range all {
		pid, err := freePublicID(ctx, tx, r.typ, r.tmdbID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE titles SET public_id = ? WHERE id = ?`, pid, r.id); err != nil {
			return err
		}
	}
	return nil
}

// freePublicID returns the public id for a TMDB title that no other title has
// (normally the first attempt; see publicid.For).
func freePublicID(ctx context.Context, tx *sql.Tx, typ string, tmdbID int) (string, error) {
	for attempt := 0; attempt < 100; attempt++ {
		pid := publicid.For("tmdb", typ, tmdbID, attempt)
		var taken int
		err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM titles WHERE public_id = ? AND NOT (type = ? AND tmdb_id = ?)`,
			pid, typ, tmdbID).Scan(&taken)
		if err != nil {
			return "", err
		}
		if taken == 0 {
			return pid, nil
		}
	}
	return "", fmt.Errorf("no free public id for %s %d", typ, tmdbID)
}
