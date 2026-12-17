package store

import (
	"context"
	"database/sql"
	"net/url"
	"path/filepath"
	"testing"
	"time"
)

// openAtVersion makes a database brought up to migration version only, the
// way an older server left it.
func openAtVersion(t *testing.T, path string, version int64) *sql.DB {
	t.Helper()
	q := url.Values{}
	q.Add("_pragma", "foreign_keys(1)")
	db, err := sql.Open("sqlite", path+"?"+q.Encode())
	if err != nil {
		t.Fatal(err)
	}
	s := &Store{db: db}
	p, err := s.migrations()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(context.Background(), version); err != nil {
		t.Fatal(err)
	}
	return db
}

// A database made by 0001_base.sql is brought up to date by 0002: German is
// a language an account can choose, every account keeps its id, its data and
// its rows elsewhere, an id is still never given twice, and movies and series
// without German texts are due for the refresh now.
func TestGermanMigration(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	db := openAtVersion(t, path, 1)
	future := time.Now().Add(30 * 24 * time.Hour).UTC().Format(timeFormat)
	for _, q := range []string{
		`INSERT INTO accounts (email, password_hash, role, locale) VALUES ('admin@example.com', 'x', 'admin', 'ru')`,
		`INSERT INTO accounts (email, password_hash, role) VALUES ('gone@example.com', 'x', 'user')`,
		`INSERT INTO accounts (email, password_hash, role, locale, theme) VALUES ('anna@example.com', 'x', 'user', 'en', 'dark')`,
		`DELETE FROM accounts WHERE email = 'gone@example.com'`,
		`INSERT INTO titles (id, public_id, type, tmdb_id, openlibrary_id, original_title, created_at, refreshed_at, refresh_due_at)
			VALUES (1, 'a', 'movie', 10, NULL, 'Old', '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z', '` + future + `'),
			(2, 'b', 'series', 11, NULL, 'Has German', '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z', '` + future + `'),
			(3, 'c', 'book', NULL, 5, 'A book', '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z', '` + future + `')`,
		`INSERT INTO title_texts (title_id, lang, title) VALUES (1, 'en', 'Old'), (2, 'en', 'Has German'), (2, 'de', 'Hat Deutsch'), (3, 'en', 'A book')`,
		`INSERT INTO library_entries (account_id, title_id, status, added_at, updated_at)
			VALUES (3, 1, 'planning', '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z')`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if _, err := db.ExecContext(ctx, `UPDATE accounts SET locale = 'de' WHERE id = 1`); err == nil {
		t.Fatal("version 1 must refuse locale 'de'")
	}
	db.Close()

	s := openTemp(t, path)
	if v, err := s.SchemaVersion(ctx); err != nil || v < 2 {
		t.Fatalf("schema version = %d, %v; want 2 or later", v, err)
	}
	var mark int
	if err := s.db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&mark); err != nil || mark != baselineMark {
		t.Fatalf("user_version = %d, %v; want %d", mark, err, baselineMark)
	}
	anna, err := s.AccountByEmail(ctx, "anna@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if anna.ID != 3 || anna.Locale == nil || *anna.Locale != "en" || anna.Theme != "dark" {
		t.Fatalf("account after the migration = %+v", anna)
	}
	de := "de"
	if anna, err = s.UpdateProfile(ctx, anna.ID, Profile{Locale: &de}); err != nil || anna.Locale == nil || *anna.Locale != "de" {
		t.Fatalf("locale = %v, %v; want de", anna.Locale, err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE accounts SET locale = 'fr' WHERE id = 1`); err == nil {
		t.Fatal("locale 'fr' must still be refused")
	}
	var entries int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM library_entries WHERE account_id = 3`).Scan(&entries); err != nil || entries != 1 {
		t.Fatalf("library entries = %d, %v; want 1", entries, err)
	}
	// The deleted account's id (2) is not given again, and a new account still
	// starts with Movies and Series.
	var id int64
	if err := s.db.QueryRowContext(ctx, `INSERT INTO accounts (email, password_hash, role) VALUES ('new@example.com', 'x', 'user') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if id != 4 {
		t.Fatalf("new account id = %d, want 4", id)
	}
	var types int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM account_library_types WHERE account_id = ?`, id).Scan(&types); err != nil || types != 2 {
		t.Fatalf("library types of a new account = %d, %v; want 2", types, err)
	}
	// Deleting an account still removes its rows elsewhere.
	if _, err := s.db.ExecContext(ctx, `DELETE FROM accounts WHERE id = 3`); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM library_entries WHERE account_id = 3`).Scan(&entries); err != nil || entries != 0 {
		t.Fatalf("library entries of a deleted account = %d, %v; want 0", entries, err)
	}
	due := map[int64]string{}
	rows, err := s.db.QueryContext(ctx, `SELECT id, refresh_due_at FROM titles`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id int64
		var at string
		if err := rows.Scan(&id, &at); err != nil {
			t.Fatal(err)
		}
		due[id] = at
	}
	rows.Close()
	if due[1] >= future || due[2] != future || due[3] != future {
		t.Fatalf("refresh_due_at = %v; want title 1 due now, 2 (has German) and 3 (a book) as they were (%s)", due, future)
	}
	var fkOn int
	if err := s.db.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&fkOn); err != nil || fkOn != 1 {
		t.Fatalf("foreign_keys = %d, %v; want 1", fkOn, err)
	}
	s.Close()

	// Reopening applies nothing again.
	s2 := openTemp(t, path)
	if v, err := s2.SchemaVersion(ctx); err != nil || v < 2 {
		t.Fatalf("schema version after reopening = %d, %v", v, err)
	}
}
