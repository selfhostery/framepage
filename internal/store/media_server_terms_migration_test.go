package store

import (
	"context"
	"path/filepath"
	"testing"
)

// 0034: media accounts and media items become media server accounts and
// media server items under new names; the data stays and the foreign keys
// follow the renamed tables.
func TestMigrationRenamesMediaServerTerms(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()
	old, err := openUpTo(ctx, path, 33)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, email, display_name, password_hash, role) VALUES (1, 'a@example.com', '', 'x', 'user')`,
		`INSERT INTO media_accounts (id, kind, external_id, name, user_id, linked_at, token_sealed, created_at) VALUES (5, 'plex', '42', 'anna', 1, '2026', 'sealed', '2026')`,
		`INSERT INTO media_servers (id, kind, machine_id, name, owner_account_id) VALUES (3, 'plex', 'm1', 'Home', 5)`,
		`INSERT INTO media_server_access (server_id, account_id, checked_at) VALUES (3, 5, '2026')`,
		`INSERT INTO media_libraries (server_id, key, uuid, title, type) VALUES (3, '1', 'u1', 'TV Shows', 'show')`,
		`INSERT INTO media_library_access (server_id, library_key, account_id) VALUES (3, '1', 5)`,
		`INSERT INTO media_items (id, server_id, library_key, external_key, type, guid, tmdb_id, title, seen_at) VALUES
			(10, 3, '1', '100', 'show', 'plex://show/1', 7, 'Show', '2026')`,
		`INSERT INTO media_items (id, server_id, library_key, external_key, type, guid, title, show_item_id, season, number, seen_at) VALUES
			(11, 3, '1', '101', 'episode', 'plex://episode/1', 'Pilot', 10, 1, 1, '2026')`,
		`INSERT INTO media_item_states (account_id, item_id, view_count, rating, checked_at, rating_event_at) VALUES (5, 10, 0, 8, '2026', '2026'), (5, 11, 1, NULL, '2026', NULL)`,
	} {
		if _, err := old.db.ExecContext(ctx, q); err != nil {
			t.Fatalf("%.60s: %v", q, err)
		}
	}
	old.Close()

	s := openTemp(t, path)
	count := func(q string) int {
		t.Helper()
		var n int
		if err := s.db.QueryRowContext(ctx, q).Scan(&n); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return n
	}
	if n := count(`SELECT count(*) FROM media_server_accounts WHERE id = 5 AND name = 'anna' AND external_id = '42'`); n != 1 {
		t.Fatalf("account: %d", n)
	}
	if n := count(`SELECT count(*) FROM media_server_items WHERE server_id = 3`); n != 2 {
		t.Fatalf("items: %d", n)
	}
	if n := count(`SELECT count(*) FROM media_server_item_states WHERE media_server_account_id = 5`); n != 2 {
		t.Fatalf("states: %d", n)
	}
	if n := count(`SELECT count(*) FROM sqlite_master WHERE name IN ('media_accounts', 'media_items', 'media_item_states')`); n != 0 {
		t.Fatalf("old tables left: %d", n)
	}
	if n := count(`SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name IN (
		'media_server_accounts_external', 'media_server_accounts_account',
		'media_server_items_library', 'media_server_items_show', 'media_server_items_to_match', 'media_server_items_tmdb',
		'media_server_item_states_item', 'media_server_item_states_to_check', 'media_server_item_states_events')`); n != 9 {
		t.Fatalf("indexes: %d", n)
	}
	if n := count(`SELECT count(*) FROM pragma_foreign_key_check`); n != 0 {
		t.Fatalf("foreign key violations: %d", n)
	}

	// The foreign keys point at the renamed tables: deleting the show takes
	// its episode and their states, deleting the account its access rows.
	if _, err := s.db.ExecContext(ctx, `DELETE FROM media_server_items WHERE id = 10`); err != nil {
		t.Fatal(err)
	}
	if n := count(`SELECT count(*) FROM media_server_items`) + count(`SELECT count(*) FROM media_server_item_states`); n != 0 {
		t.Fatalf("items and states after deleting the show: %d", n)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM media_server_accounts WHERE id = 5`); err != nil {
		t.Fatal(err)
	}
	if n := count(`SELECT count(*) FROM media_server_access`) + count(`SELECT count(*) FROM media_library_access`); n != 0 {
		t.Fatalf("access rows after disconnecting: %d", n)
	}
	if n := count(`SELECT count(*) FROM media_servers WHERE id = 3 AND owner_media_server_account_id IS NULL`); n != 1 {
		t.Fatalf("server owner after disconnecting: %d", n)
	}
}
