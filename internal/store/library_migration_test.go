package store

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
)

// 0033: the list becomes the library under new names, the data stays, a
// suggestion of kind list becomes library, and ids are never reused.
func TestMigrationRenamesListToLibrary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()
	old, err := openUpTo(ctx, path, 32)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, email, display_name, password_hash, role) VALUES (1, 'a@example.com', '', 'x', 'user')`,
		`INSERT INTO titles (id, type, tmdb_id, original_title, created_at, refreshed_at) VALUES (1, 'movie', 1, 'A', '2026', '2026'), (2, 'movie', 2, 'B', '2026', '2026')`,
		`INSERT INTO list_entries (user_id, title_id, status, rating, added_at, updated_at) VALUES (1, 1, 'completed', 8, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		`INSERT INTO list_removals (user_id, title_id, removed_at) VALUES (1, 2, '2026-01-02T00:00:00Z')`,
		`INSERT INTO media_suggestions (id, user_id, title_id, kind, proposal, event_at, created_at, updated_at) VALUES
			(1, 1, 1, 'list', '{"status": "watching"}', '2026', '2026', '2026'),
			(2, 1, 2, 'rating', '{"rating": 14}', '2026', '2026', '2026'),
			(3, 1, 2, 'list', '{"status": "planning"}', '2026', '2026', '2026')`,
		`DELETE FROM media_suggestions WHERE id = 3`,
	} {
		if _, err := old.db.ExecContext(ctx, q); err != nil {
			t.Fatalf("%.60s: %v", q, err)
		}
	}
	old.Close()

	s := openTemp(t, path)
	e, err := s.LibraryEntryFor(ctx, 1, 1)
	if err != nil || e.Status != StatusCompleted || e.Rating == nil || *e.Rating != 8 {
		t.Fatalf("entry: %+v, %v", e, err)
	}
	if at, err := s.LibraryRemovedAt(ctx, 1, 2); err != nil || at.IsZero() {
		t.Fatalf("removal: %v, %v", at, err)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, kind FROM media_suggestions ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var id int
		var kind string
		if err := rows.Scan(&id, &kind); err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%d:%s", id, kind))
	}
	if !slices.Equal(got, []string{"1:library", "2:rating"}) {
		t.Fatalf("suggestions: %v", got)
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO media_suggestions (account_id, title_id, kind, proposal, event_at, created_at, updated_at) VALUES (1, 2, 'library', '{}', '2026', '2026', '2026')`)
	if err != nil {
		t.Fatal(err)
	}
	if id, _ := res.LastInsertId(); id != 4 {
		t.Fatalf("new suggestion id = %d, want 4 (3 was used before)", id)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO media_suggestions (account_id, title_id, kind, proposal, event_at, created_at, updated_at) VALUES (1, 2, 'list', '{}', '2026', '2026', '2026')`); err == nil {
		t.Fatal("kind list must be refused")
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE name IN ('library_entries_account_added', 'media_server_item_states_events', 'media_suggestions_open', 'media_suggestions_decided')`).Scan(&n); err != nil || n != 4 {
		t.Fatalf("indexes: %d, %v", n, err)
	}
}
