package store

import (
	"context"
	"path/filepath"
	"testing"
)

// A database of version 2 is brought up to date by 0003: an account whose
// servers were read keeps reading every library it read (its choice is
// made), one never read chooses first, and the first connection's notice
// becomes "ready to import".
func TestPlexImportMigration(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	db := openAtVersion(t, path, 2)
	at := "2026-12-01T00:00:00.000Z"
	for _, q := range []string{
		`INSERT INTO accounts (id, email, password_hash, role) VALUES (1, 'anna@example.com', 'x', 'user'), (2, 'boris@example.com', 'x', 'user')`,
		`INSERT INTO media_server_accounts (id, kind, external_id, name, account_id, linked_at, token_sealed, created_at, checked_at, first_read)
			VALUES (1, 'plex', '11', 'Anna', 1, '` + at + `', 'sealed', '` + at + `', '` + at + `', 0),
			(2, 'plex', '12', 'Boris', 2, '` + at + `', 'sealed', '` + at + `', NULL, 1)`,
		`INSERT INTO media_servers (id, kind, machine_id, name) VALUES (1, 'plex', 'm1', 'Home')`,
		`INSERT INTO media_server_access (server_id, media_server_account_id, checked_at) VALUES (1, 1, '` + at + `')`,
		`INSERT INTO media_libraries (server_id, key, uuid, title, type) VALUES (1, '1', 'u1', 'Movies', 'movie'), (1, '3', 'u3', 'TV Shows', 'show')`,
		`INSERT INTO media_library_access (server_id, library_key, media_server_account_id) VALUES (1, '1', 1), (1, '3', 1)`,
		`INSERT INTO notifications (id, account_id, kind, ref_id, created_at) VALUES (7, 1, 'sync_ready', 1, '` + at + `'), (8, 1, 'server_down', 1, '` + at + `')`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	db.Close()

	s := openTemp(t, path)
	if v, err := s.SchemaVersion(ctx); err != nil || v < 3 {
		t.Fatalf("schema version = %d, %v; want 3 or later", v, err)
	}
	accounts, err := s.MediaServerAccounts(ctx, 1)
	if err != nil || len(accounts) != 1 {
		t.Fatalf("Anna's accounts: %+v %v", accounts, err)
	}
	a := accounts[0]
	if !a.LibrariesChosen || a.FirstRead || len(a.Servers) != 1 || len(a.Servers[0].Libraries) != 2 {
		t.Fatalf("Anna's account: %+v", a)
	}
	for _, l := range a.Servers[0].Libraries {
		if !l.Read || !l.Supported() {
			t.Errorf("library after the migration: %+v", l)
		}
	}
	if b, err := s.MediaServerAccounts(ctx, 2); err != nil || len(b) != 1 || b[0].LibrariesChosen {
		t.Fatalf("Boris' account, never read, chooses first: %+v %v", b, err)
	}
	var kinds string
	if err := s.db.QueryRowContext(ctx, `SELECT group_concat(id || ':' || kind, ',') FROM (SELECT id, kind FROM notifications ORDER BY id)`).Scan(&kinds); err != nil {
		t.Fatal(err)
	}
	if kinds != "7:import_ready,8:server_down" {
		t.Fatalf("notifications: %s", kinds)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO notifications (account_id, kind, created_at) VALUES (1, 'sync_ready', ?)`, at); err == nil {
		t.Fatal("sync_ready is no longer a kind")
	}
}
