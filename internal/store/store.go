// Package store owns the SQLite database: opening it, migrations and queries.
// Everything above this package talks to the database only through Store.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"

	_ "modernc.org/sqlite" // pure-Go SQLite driver (no C compiler needed), registers "sqlite"
)

// Store is the data-access layer.
type Store struct {
	db *sql.DB
}

// Open opens (or creates) the database file at path and applies pending migrations.
func Open(ctx context.Context, path string) (*Store, error) {
	q := url.Values{}
	for _, p := range []string{
		"journal_mode(WAL)",   // readers never wait for the writer
		"foreign_keys(1)",     // enforce FOREIGN KEY constraints
		"busy_timeout(5000)",  // wait up to 5 s for a lock instead of failing
		"synchronous(NORMAL)", // safe with WAL, much faster than FULL
	} {
		q.Add("_pragma", p)
	}
	db, err := sql.Open("sqlite", path+"?"+q.Encode())
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	s := &Store{db: db}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Ping checks that the database answers.
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }
