package store

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// kindCases are titles and the kinds the rule gives them (docs/title-kinds.md).
var kindCases = []struct {
	name   string
	genres []string
	lang   string
	want   []string
}{
	{"live action", []string{"Action", "Science Fiction"}, "en", []string{KindLiveAction}},
	{"no genres", nil, "en", []string{KindLiveAction}},
	{"animation", []string{"Animation", "Family"}, "en", []string{KindAnimation}},
	{"anime", []string{"Animation", "Fantasy"}, "ja", []string{KindAnime}},
	{"Japanese live action", []string{"Drama"}, "ja", []string{KindLiveAction}},
	{"documentary", []string{"Documentary"}, "en", []string{KindDocumentary}},
	{"animated documentary", []string{"Animation", "Documentary", "War"}, "he", []string{KindAnimation, KindDocumentary}},
	{"anime documentary", []string{"Documentary", "Animation"}, "ja", []string{KindAnime, KindDocumentary}},
}

func TestAutoKinds(t *testing.T) {
	for _, c := range kindCases {
		if got := AutoKinds(c.genres, c.lang); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestSortKinds(t *testing.T) {
	if got := SortKinds([]string{KindDocumentary, "nope", KindLiveAction, KindDocumentary}); !slices.Equal(got, []string{KindLiveAction, KindDocumentary}) {
		t.Fatal(got)
	}
}

// The migration gives the titles that were in the catalog before it the same
// kinds as the Go rule.
func TestMigrationFillsKindsByTheRule(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()
	old, err := openUpTo(ctx, path, 18)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range kindCases {
		id := i + 1
		genres := jsonList(c.genres)
		for _, q := range []struct {
			sql  string
			args []any
		}{
			{`INSERT INTO titles (id, public_id, type, tmdb_id, original_title, original_language, created_at, refreshed_at)
				VALUES (?, ?, 'movie', ?, ?, ?, '2026-12-01T00:00:00.000Z', '2026-12-01T00:00:00.000Z')`, []any{id, fmt.Sprintf("p%09d", id), id, c.name, c.lang}},
			// The Russian genres never count: only the English names do.
			{`INSERT INTO title_texts (title_id, lang, title, genres) VALUES (?, 'ru', ?, '["мультфильм","документальный"]')`, []any{id, c.name}},
			{`INSERT INTO title_texts (title_id, lang, title, genres) VALUES (?, 'en', ?, ?)`, []any{id, c.name, genres}},
		} {
			if _, err := old.db.ExecContext(ctx, q.sql, q.args...); err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
		}
	}
	// A title with no English text at all is live action.
	if _, err := old.db.ExecContext(ctx, `INSERT INTO titles (id, public_id, type, tmdb_id, original_title, original_language, created_at, refreshed_at)
		VALUES (100, 'p000000100', 'series', 100, 'X', 'ja', '2026-12-01T00:00:00.000Z', '2026-12-01T00:00:00.000Z')`); err != nil {
		t.Fatal(err)
	}
	old.Close()

	s := openTemp(t, path)
	for i, c := range kindCases {
		got, err := s.TitleByID(ctx, int64(i+1))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got.Kinds, c.want) || got.KindsManual {
			t.Errorf("%s: %v (manual %v), want %v", c.name, got.Kinds, got.KindsManual, c.want)
		}
	}
	if got, err := s.TitleByID(ctx, 100); err != nil || !slices.Equal(got.Kinds, []string{KindLiveAction}) {
		t.Fatalf("no English text: %v, %v", got.Kinds, err)
	}
}

func TestKindsFollowTheRuleUntilSetByHand(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	rabbit := Title{Type: TitleTypeMovie, TMDBID: 856, OriginalTitle: "Who Framed Roger Rabbit", OriginalLanguage: "en",
		Texts: map[string]TitleText{
			"en": {Title: "Who Framed Roger Rabbit", Genres: []string{"Fantasy", "Comedy"}},
			"ru": {Title: "Кто подставил кролика Роджера", Genres: []string{"фэнтези"}},
		}}
	saved, err := s.UpsertTitle(ctx, rabbit, now)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(saved.Kinds, []string{KindLiveAction}) || saved.KindsManual {
		t.Fatalf("imported: %v %v", saved.Kinds, saved.KindsManual)
	}

	// A refresh with other genres applies the rule again.
	rabbit.Texts["en"] = TitleText{Title: "Who Framed Roger Rabbit", Genres: []string{"Animation", "Comedy"}}
	if saved, err = s.UpsertTitle(ctx, rabbit, now); err != nil || !slices.Equal(saved.Kinds, []string{KindAnimation}) {
		t.Fatalf("refreshed: %v, %v", saved.Kinds, err)
	}

	// Set by hand (in any order): kept in the order of Kinds, and a refresh keeps them.
	if err := s.SetKinds(ctx, saved.ID, []string{KindAnimation, KindLiveAction}, now); err != nil {
		t.Fatal(err)
	}
	rabbit.Texts["en"] = TitleText{Title: "Who Framed Roger Rabbit", Genres: []string{"Documentary"}}
	if saved, err = s.UpsertTitle(ctx, rabbit, now); err != nil || !slices.Equal(saved.Kinds, []string{KindLiveAction, KindAnimation}) || !saved.KindsManual {
		t.Fatalf("refresh after the edit: %v %v, %v", saved.Kinds, saved.KindsManual, err)
	}

	// Back to automatic: the rule over the stored data, at once.
	if err := s.ResetKinds(ctx, saved.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := s.TitleByID(ctx, saved.ID); err != nil || !slices.Equal(got.Kinds, []string{KindDocumentary}) || got.KindsManual {
		t.Fatalf("reset: %v %v, %v", got.Kinds, got.KindsManual, err)
	}

	if err := s.SetKinds(ctx, 999, []string{KindAnime}, now); err != ErrNotFound {
		t.Fatalf("set unknown title: %v", err)
	}
	if err := s.ResetKinds(ctx, 999); err != ErrNotFound {
		t.Fatalf("reset unknown title: %v", err)
	}
}

func TestCatalogPageByKind(t *testing.T) {
	s, _, saved := seedCatalog(t)
	ctx := context.Background()
	// The sample titles have no Animation genre, so all are live action;
	// make one anime by hand.
	if err := s.SetKinds(ctx, saved[1].ID, []string{KindAnime}, time.Now()); err != nil {
		t.Fatal(err)
	}
	page, total, err := s.CatalogPage(ctx, TitleTypeMovie, KindAnime, "", 0, 10)
	if err != nil || total != 1 || len(page) != 1 || page[0].ID != saved[1].ID || !slices.Equal(page[0].Kinds, []string{KindAnime}) {
		t.Fatalf("anime: %d %v, %v", total, page, err)
	}
	if _, total, err = s.CatalogPage(ctx, TitleTypeMovie, KindLiveAction, "", 0, 10); err != nil || total != 3 {
		t.Fatalf("live action: %d, %v", total, err)
	}
	if _, total, err = s.CatalogPage(ctx, TitleTypeMovie, KindAnime, "interstellar", 0, 10); err != nil || total != 0 {
		t.Fatalf("anime and a search: %d, %v", total, err)
	}
	if _, total, err = s.CatalogPage(ctx, TitleTypeMovie, KindAnime, "spirited", 0, 10); err != nil || total != 1 {
		t.Fatalf("anime and its title: %d, %v", total, err)
	}
}
