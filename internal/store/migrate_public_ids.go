package store

import (
	"context"
	"database/sql"

	"github.com/pressly/goose/v3"

	"framepage/internal/publicid"
)

// publicIDsMigration (version 8) gives every title its public id (see
// internal/publicid), the id addresses use. It is written in Go because SQLite
// can't compute the encoding. New titles get theirs in UpsertTitle.
var publicIDsMigration = goose.NewGoMigration(8, &goose.GoFunc{RunTx: addPublicIDs}, nil)

func addPublicIDs(ctx context.Context, tx *sql.Tx) error {
	// A column added to an existing table can't be NOT NULL without a default;
	// every row gets a value right here, and UpsertTitle always sets one.
	if _, err := tx.ExecContext(ctx, `ALTER TABLE titles ADD COLUMN public_id TEXT`); err != nil {
		return err
	}
	// A unique index allows any number of NULLs, so it can come first.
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
		if _, err := tx.ExecContext(ctx, `UPDATE titles SET public_id = ? WHERE id = ?`, titlePublicID(r.typ, r.tmdbID), r.id); err != nil {
			return err
		}
	}
	return nil
}

// titlePublicID is the public id of a TMDB title (see internal/publicid).
func titlePublicID(typ string, tmdbID int) string {
	return publicid.MustFor(publicid.Kind{Source: "tmdb", Type: typ}, tmdbID)
}
