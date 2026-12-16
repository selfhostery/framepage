package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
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
	var mark int
	if err := s2.db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&mark); err != nil {
		t.Fatal(err)
	}
	if mark != baselineMark {
		t.Fatalf("user_version = %d, want %d", mark, baselineMark)
	}
}

// rawDB makes a database file with the given statements, without Open.
func rawDB(t *testing.T, stmts ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range stmts {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	return path
}

// schemaOf lists what is in a database file: its objects, goose's records
// and the mark.
func schemaOf(t *testing.T, path string) string {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	queries := []string{
		`SELECT type || ' ' || name FROM sqlite_master ORDER BY name`,
		`SELECT 'user_version ' || user_version FROM pragma_user_version`,
	}
	var goose int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = 'goose_db_version'`).Scan(&goose); err != nil {
		t.Fatal(err)
	}
	if goose > 0 {
		queries = append(queries, `SELECT 'goose ' || version_id FROM goose_db_version ORDER BY id`)
	}
	var out []string
	for _, q := range queries {
		rows, err := db.Query(q)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				t.Fatal(err)
			}
			out = append(out, v)
		}
		rows.Close()
	}
	return strings.Join(out, "\n")
}

const gooseTable = `CREATE TABLE goose_db_version (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	version_id INTEGER NOT NULL,
	is_applied INTEGER NOT NULL,
	tstamp TIMESTAMP DEFAULT (datetime('now'))
)`

// A database made by the migrations before v0.4.0 is refused with a clear
// error and left exactly as it was.
func TestOpenRefusesOldDatabase(t *testing.T) {
	stmts := []string{gooseTable}
	for v := 0; v <= 41; v++ {
		stmts = append(stmts, fmt.Sprintf(`INSERT INTO goose_db_version (version_id, is_applied) VALUES (%d, 1)`, v))
	}
	stmts = append(stmts,
		`CREATE TABLE app_settings (key TEXT PRIMARY KEY, value TEXT NOT NULL) STRICT`,
		`CREATE TABLE accounts (id INTEGER PRIMARY KEY AUTOINCREMENT, email TEXT NOT NULL UNIQUE) STRICT`,
	)
	path := rawDB(t, stmts...)
	before := schemaOf(t, path)

	_, err := Open(context.Background(), path)
	if !errors.Is(err, ErrOldDatabase) {
		t.Fatalf("err = %v, want ErrOldDatabase", err)
	}
	if !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "start with a new database") {
		t.Fatalf("the error must name the file and say what to do: %v", err)
	}
	if after := schemaOf(t, path); after != before {
		t.Fatalf("the database changed:\n%s\nwant:\n%s", after, before)
	}
}

// A database that has tables but no record of goose isn't a new one either.
func TestOpenRefusesDatabaseWithoutMark(t *testing.T) {
	path := rawDB(t, `CREATE TABLE notes (id INTEGER PRIMARY KEY, text TEXT)`)
	before := schemaOf(t, path)
	if _, err := Open(context.Background(), path); !errors.Is(err, ErrOldDatabase) {
		t.Fatalf("err = %v, want ErrOldDatabase", err)
	}
	if after := schemaOf(t, path); after != before {
		t.Fatalf("the database changed:\n%s\nwant:\n%s", after, before)
	}
}

// goose makes its table before the first migration; if that migration
// failed, the database is still new, and the next start fills it.
func TestOpenFillsDatabaseWithOnlyGooseTable(t *testing.T) {
	path := rawDB(t, gooseTable, `INSERT INTO goose_db_version (version_id, is_applied) VALUES (0, 1)`)
	s := openTemp(t, path)
	if _, err := s.db.ExecContext(context.Background(), `INSERT INTO app_settings (key, value) VALUES ('k', 'v')`); err != nil {
		t.Fatal(err)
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
