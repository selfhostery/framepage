package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func openTemp(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestOpenAppliesMigrationsOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()

	s := openTemp(t, path)
	p, err := s.migrations()
	if err != nil {
		t.Fatal(err)
	}
	files := p.ListSources()
	last := int(files[len(files)-1].Version)
	v, err := s.SchemaVersion(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if v != last {
		t.Fatalf("schema version = %d, want %d", v, last)
	}
	s.Close()

	// Reopening must not re-apply anything: one record per migration file.
	s2 := openTemp(t, path)
	var n int
	if err := s2.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM goose_db_version WHERE version_id > 0`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != len(files) {
		t.Fatalf("applied migrations = %d, want %d", n, len(files))
	}
}

func TestPragmas(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	var mode string
	if err := s.db.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", mode)
	}
	var fk int
	if err := s.db.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&fk); err != nil {
		t.Fatal(err)
	}
	if fk != 1 {
		t.Fatalf("foreign_keys = %d, want 1", fk)
	}
}

func TestFirstMigrationCreatesSettings(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO app_settings (key, value) VALUES ('k', 'v')`); err != nil {
		t.Fatal(err)
	}
	var v, at string
	if err := s.db.QueryRowContext(ctx, `SELECT value, updated_at FROM app_settings WHERE key = 'k'`).Scan(&v, &at); err != nil {
		t.Fatal(err)
	}
	if v != "v" || at == "" {
		t.Fatalf("value = %q, updated_at = %q", v, at)
	}
}

func TestPingAfterClose(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	if err := s.Ping(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}
	s.Close()
	if err := s.Ping(ctx); err == nil {
		t.Fatal("ping after close must fail")
	}
}

// The driver would cut the path at "?" and open another file; Open refuses it.
func TestOpenRefusesQuestionMarkInPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "frame?page", "framepage.db")
	_, err := Open(context.Background(), path)
	if !errors.Is(err, ErrPathHasQuestionMark) {
		t.Fatalf("err = %v, want ErrPathHasQuestionMark", err)
	}
}

func TestOpenFailsOnBadPath(t *testing.T) {
	// A directory that doesn't exist: SQLite can't create the file.
	if _, err := Open(context.Background(), filepath.Join(t.TempDir(), "missing", "test.db")); err == nil {
		t.Fatal("want an error for a path in a missing directory")
	}
}
