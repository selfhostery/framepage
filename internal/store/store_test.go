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

// 0006: whole ratings 1-10 become half points 1-20 (8 -> 16); no rating stays
// empty; the new CHECK allows 20 and refuses 21.
func TestMigrationHalfStarRatings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()
	old, err := openUpTo(ctx, path, 5)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, email, display_name, password_hash, role) VALUES (1, 'a@example.com', '', 'x', 'user')`,
		`INSERT INTO titles (id, type, tmdb_id, original_title, created_at, refreshed_at) VALUES (1, 'movie', 1, 'A', '2026', '2026'), (2, 'movie', 2, 'B', '2026', '2026')`,
		`INSERT INTO list_entries (user_id, title_id, status, rating, note, added_at, updated_at) VALUES
			(1, 1, 'completed', 8, 'n', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
			(1, 2, 'planning', NULL, '', '2026-01-02T00:00:00Z', '2026-01-02T00:00:00Z')`,
	} {
		if _, err := old.db.ExecContext(ctx, q); err != nil {
			t.Fatalf("%.60s: %v", q, err)
		}
	}
	old.Close()

	s := openTemp(t, path)
	a, err := s.EntryFor(ctx, 1, 1)
	if err != nil || a.Rating == nil || *a.Rating != 16 || a.Note != "n" || a.Status != StatusCompleted {
		t.Fatalf("entry 1: %+v, %v", a, err)
	}
	b, err := s.EntryFor(ctx, 1, 2)
	if err != nil || b.Rating != nil {
		t.Fatalf("entry 2: %+v, %v", b, err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE list_entries SET rating = 20 WHERE title_id = 1`); err != nil {
		t.Fatalf("rating 20 must be allowed: %v", err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE list_entries SET rating = 21 WHERE title_id = 1`); err == nil {
		t.Fatal("rating 21 must be refused")
	}
	var idx int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='index' AND name='list_entries_user_added'`).Scan(&idx); err != nil || idx != 1 {
		t.Fatalf("index kept: %d, %v", idx, err)
	}
}

func TestMigrationClearsRatingsOfPlannedEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()
	old, err := openUpTo(ctx, path, 8)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, email, display_name, password_hash, role) VALUES (1, 'a@example.com', '', 'x', 'user')`,
		`INSERT INTO titles (id, public_id, type, tmdb_id, original_title, created_at, refreshed_at) VALUES
			(1, 'aaaaaaaaaa', 'movie', 1, 'A', '2026', '2026'), (2, 'bbbbbbbbbb', 'movie', 2, 'B', '2026', '2026')`,
		`INSERT INTO list_entries (user_id, title_id, status, rating, note, added_at, updated_at) VALUES
			(1, 1, 'completed', 16, '', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
			(1, 2, 'planning', 14, '', '2026-01-02T00:00:00Z', '2026-01-02T00:00:00Z')`,
	} {
		if _, err := old.db.ExecContext(ctx, q); err != nil {
			t.Fatalf("%.60s: %v", q, err)
		}
	}
	old.Close()

	s := openTemp(t, path)
	if a, err := s.EntryFor(ctx, 1, 1); err != nil || a.Rating == nil || *a.Rating != 16 {
		t.Fatalf("watched keeps its rating: %+v, %v", a, err)
	}
	if b, err := s.EntryFor(ctx, 1, 2); err != nil || b.Rating != nil || b.Status != StatusPlanning {
		t.Fatalf("planned loses its rating: %+v, %v", b, err)
	}
}
