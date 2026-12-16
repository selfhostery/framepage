package store

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"github.com/pressly/goose/v3"
)

// Migrations are SQL files named NNNN_description.sql, run by goose
// (github.com/pressly/goose). Each starts with "-- +goose Up" and runs once,
// in order, in its own transaction; goose records them in goose_db_version.
// 0001_base.sql is the whole schema as of v0.4.0, when the migrations before
// it were folded into it. Never edit a migration that has been merged; add a
// new one instead. A migration that needs Go (version 2, migrate_german.go)
// is registered in migrations() instead of a file.
//
//go:embed migrations/*.sql
var migrationsFS embed.FS

// baselineMark is the user_version 0001_base.sql sets. A database with tables
// but another user_version was made by the migrations before v0.4.0. Later
// migrations leave it as it is: it marks a database goose can bring up to
// date, and goose_db_version says how far it is.
const baselineMark = 1

// ErrOldDatabase is returned by Open for a database made by a version of
// Framepage older than v0.4.0: its migrations are gone, so it can't be
// brought up to date. Open leaves such a database as it is.
var ErrOldDatabase = errors.New("the database was created by an older version of Framepage (before v0.4.0) and can't be upgraded; move it aside and start with a new database")

func (s *Store) migrations() (*goose.Provider, error) {
	dir, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return nil, err
	}
	return goose.NewProvider(goose.DialectSQLite3, s.db, dir, goose.WithGoMigrations(germanMigration))
}

// migrate applies pending migrations, after checking that the database is
// new or was made by 0001_base.sql.
func (s *Store) migrate(ctx context.Context) error {
	if err := s.checkBaseline(ctx); err != nil {
		return err
	}
	p, err := s.migrations()
	if err != nil {
		return fmt.Errorf("load migrations: %w", err)
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

// checkBaseline returns ErrOldDatabase for a database that has anything in it
// (a table of its own, or a migration recorded by goose) but not the mark of
// 0001_base.sql. An empty database, or one where goose made only its own
// table before the first migration failed, is new.
func (s *Store) checkBaseline(ctx context.Context) error {
	var mark int
	if err := s.db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&mark); err != nil {
		return fmt.Errorf("read database mark: %w", err)
	}
	if mark == baselineMark {
		return nil
	}
	var tables int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master
		WHERE name NOT IN ('goose_db_version', 'sqlite_sequence')`).Scan(&tables); err != nil {
		return fmt.Errorf("read database schema: %w", err)
	}
	applied := 0
	if tables == 0 {
		var hasGoose int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master
			WHERE type = 'table' AND name = 'goose_db_version'`).Scan(&hasGoose); err != nil {
			return fmt.Errorf("read database schema: %w", err)
		}
		if hasGoose > 0 {
			if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM goose_db_version
				WHERE version_id > 0`).Scan(&applied); err != nil {
				return fmt.Errorf("read applied migrations: %w", err)
			}
		}
	}
	if tables > 0 || applied > 0 {
		return ErrOldDatabase
	}
	return nil
}

// SchemaVersion returns the highest applied migration version.
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	p, err := s.migrations()
	if err != nil {
		return 0, err
	}
	v, err := p.GetDBVersion(ctx)
	return int(v), err
}
