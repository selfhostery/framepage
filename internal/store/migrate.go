package store

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"github.com/pressly/goose/v3"
)

// Migrations are SQL files named NNNN_description.sql, run by goose
// (github.com/pressly/goose). Each starts with "-- +goose Up" and runs once,
// in order, in its own transaction; goose records them in goose_db_version.
// Never edit an applied file; add a new one instead. A migration that needs Go
// (version 8, migrate_public_ids.go; version 39, migrate_books.go; version 41,
// migrate_manga.go) is registered in
// migrations() instead of a file.
//
//go:embed migrations/*.sql
var migrationsFS embed.FS

func (s *Store) migrations() (*goose.Provider, error) {
	dir, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return nil, err
	}
	return goose.NewProvider(goose.DialectSQLite3, s.db, dir, goose.WithGoMigrations(publicIDsMigration, booksMigration, mangaMigration))
}

// migrate applies pending migrations up to version upTo (0 = all). Only tests
// pass a version, to build an older database and check a migration's data changes.
func (s *Store) migrate(ctx context.Context, upTo int) error {
	p, err := s.migrations()
	if err != nil {
		return fmt.Errorf("load migrations: %w", err)
	}
	if upTo > 0 {
		_, err = p.UpTo(ctx, int64(upTo))
	} else {
		_, err = p.Up(ctx)
	}
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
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
