package store

import (
	"context"
	"path/filepath"
	"testing"
)

// 0035: users become accounts and every user_id an account_id; the media
// server account's own account_id becomes media_server_account_id. The data
// stays and the foreign keys follow the renamed table and columns.
func TestMigrationRenamesUsersToAccounts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()
	old, err := openUpTo(ctx, path, 34)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, email, display_name, password_hash, role) VALUES (1, 'a@example.com', 'Anna', 'x', 'user'), (2, 'b@example.com', '', 'x', 'user')`,
		`DELETE FROM users WHERE id = 2`,
		`INSERT INTO titles (id, public_id, type, tmdb_id, original_title, created_at, refreshed_at) VALUES
			(1, 'aaaaaaaaaa', 'movie', 1, 'A', '2026', '2026'), (2, 'bbbbbbbbbb', 'series', 2, 'B', '2026', '2026')`,
		`INSERT INTO episodes (id, title_id, season_number, number, tmdb_id) VALUES (1, 2, 1, 1, 20)`,
		`INSERT INTO sessions (id, user_id, created_at, expires_at) VALUES ('s1', 1, '2026', '2027')`,
		`INSERT INTO access_tokens (id, user_id, name, token_hash, scopes, created_at) VALUES (1, 1, 'cli', 'h1', 'read', '2026')`,
		`INSERT INTO password_resets (user_id, token_hash, created_at, expires_at) VALUES (1, 'r1', '2026', '2027')`,
		`INSERT INTO library_entries (user_id, title_id, status, rating, added_at, updated_at) VALUES (1, 1, 'completed', 8, '2026', '2026')`,
		`INSERT INTO library_removals (user_id, title_id, removed_at) VALUES (1, 2, '2026')`,
		`INSERT INTO poster_choices (user_id, title_id, lang, poster_path, updated_at) VALUES (1, 1, 'en', '/p.jpg', '2026')`,
		`INSERT INTO episode_watches (user_id, episode_id, watched_at) VALUES (1, 1, '2026')`,
		`INSERT INTO media_server_accounts (id, kind, external_id, name, user_id, linked_at, token_sealed, created_at) VALUES (5, 'plex', '42', 'anna', 1, '2026', 'sealed', '2026')`,
		`INSERT INTO media_servers (id, kind, machine_id, name, owner_account_id) VALUES (3, 'plex', 'm1', 'Home', 5)`,
		`INSERT INTO media_server_access (server_id, account_id, checked_at) VALUES (3, 5, '2026')`,
		`INSERT INTO media_libraries (server_id, key, uuid, title, type) VALUES (3, '1', 'u1', 'Movies', 'movie')`,
		`INSERT INTO media_library_access (server_id, library_key, account_id) VALUES (3, '1', 5)`,
		`INSERT INTO media_server_items (id, server_id, library_key, external_key, type, guid, tmdb_id, title, seen_at) VALUES (10, 3, '1', '100', 'movie', 'plex://movie/1', 1, 'A', '2026')`,
		`INSERT INTO media_server_item_states (account_id, item_id, view_count, rating, checked_at, rating_event_at) VALUES (5, 10, 1, 8, '2026', '2026')`,
		`INSERT INTO watch_events (user_id, title_type, tmdb_id, watched_at, source, server_id, server_machine_id, server_name, external_key) VALUES (1, 'movie', 1, '2026', 'plex', 3, 'm1', 'Home', 'h:1')`,
		`INSERT INTO media_suggestions (id, user_id, title_id, kind, proposal, event_at, created_at, updated_at) VALUES (1, 1, 1, 'rating', '{"rating": 8}', '2026', '2026', '2026')`,
		`INSERT INTO notifications (user_id, kind, created_at) VALUES (1, 'sync_ready', '2026')`,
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
	if n := count(`SELECT count(*) FROM accounts WHERE id = 1 AND email = 'a@example.com' AND display_name = 'Anna'`); n != 1 {
		t.Fatalf("account: %d", n)
	}
	// Each table with an account's data still has its row of account 1.
	for _, table := range []string{"sessions", "access_tokens", "password_resets", "library_entries", "library_removals",
		"poster_choices", "episode_watches", "media_server_accounts", "watch_events", "media_suggestions", "notifications"} {
		if n := count(`SELECT count(*) FROM ` + table + ` WHERE account_id = 1`); n != 1 {
			t.Fatalf("%s: %d", table, n)
		}
	}
	if n := count(`SELECT count(*) FROM account_library_types WHERE account_id = 1`); n != 2 {
		t.Fatalf("library types: %d", n)
	}
	for _, table := range []string{"media_server_access", "media_library_access", "media_server_item_states"} {
		if n := count(`SELECT count(*) FROM ` + table + ` WHERE media_server_account_id = 5`); n != 1 {
			t.Fatalf("%s: %d", table, n)
		}
	}
	if n := count(`SELECT count(*) FROM media_servers WHERE owner_media_server_account_id = 5`); n != 1 {
		t.Fatalf("owner: %d", n)
	}
	if n := count(`SELECT count(*) FROM sqlite_master WHERE name IN ('users', 'user_tracked_types', 'users_track_default',
		'sessions_user_id', 'access_tokens_user_id', 'library_entries_user_added', 'media_server_accounts_user',
		'media_server_access_account', 'media_library_access_account')`); n != 0 {
		t.Fatalf("old names left: %d", n)
	}
	if n := count(`SELECT count(*) FROM sqlite_master WHERE name IN ('accounts_library_types_default',
		'sessions_account_id', 'access_tokens_account_id', 'library_entries_account_added', 'media_server_accounts_account',
		'media_server_access_media_server_account', 'media_library_access_media_server_account')`); n != 7 {
		t.Fatalf("new names: %d", n)
	}
	if n := count(`SELECT count(*) FROM pragma_foreign_key_check`); n != 0 {
		t.Fatalf("foreign key violations: %d", n)
	}

	// A new account gets its default library types, and the id of a deleted
	// account is still never given again.
	a, err := s.CreateAccount(ctx, "c@example.com", "hash", RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	if a.ID != 3 || len(a.LibraryTypes) != 2 {
		t.Fatalf("new account: %+v", a)
	}

	// The foreign keys point at accounts: deleting the account takes all its data.
	if _, err := s.db.ExecContext(ctx, `DELETE FROM accounts WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"sessions", "access_tokens", "password_resets", "library_entries", "library_removals",
		"poster_choices", "episode_watches", "media_server_accounts", "watch_events", "media_suggestions", "notifications",
		"media_server_access", "media_library_access", "media_server_item_states"} {
		if n := count(`SELECT count(*) FROM ` + table); n != 0 {
			t.Fatalf("%s after deleting the account: %d", table, n)
		}
	}
	if n := count(`SELECT count(*) FROM media_servers WHERE id = 3 AND owner_media_server_account_id IS NULL`); n != 1 {
		t.Fatalf("server owner after deleting the account: %d", n)
	}
}
