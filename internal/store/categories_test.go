package store

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// categoryCases are titles and the categories the rule gives them (docs/title-categories.md).
var categoryCases = []struct {
	name   string
	genres []string
	lang   string
	want   []string
}{
	{"live action", []string{"Action", "Science Fiction"}, "en", []string{CategoryLiveAction}},
	{"no genres", nil, "en", []string{CategoryLiveAction}},
	{"animation", []string{"Animation", "Family"}, "en", []string{CategoryAnimation}},
	{"anime", []string{"Animation", "Fantasy"}, "ja", []string{CategoryAnime}},
	{"Japanese live action", []string{"Drama"}, "ja", []string{CategoryLiveAction}},
	{"documentary", []string{"Documentary"}, "en", []string{CategoryDocumentary}},
	{"animated documentary", []string{"Animation", "Documentary", "War"}, "he", []string{CategoryAnimation, CategoryDocumentary}},
	{"anime documentary", []string{"Documentary", "Animation"}, "ja", []string{CategoryAnime, CategoryDocumentary}},
}

func TestAutoCategories(t *testing.T) {
	for _, c := range categoryCases {
		if got := AutoCategories(c.genres, c.lang); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestSortCategories(t *testing.T) {
	if got := SortCategories(TitleTypeMovie, []string{CategoryDocumentary, "nope", CategoryLiveAction, CategoryDocumentary}); !slices.Equal(got, []string{CategoryLiveAction, CategoryDocumentary}) {
		t.Fatal(got)
	}
	if got := SortCategories("manga", []string{CategoryLiveAction}); len(got) != 0 {
		t.Fatalf("a type without a set: %v", got)
	}
	if got := SortCategories(TitleTypeBook, []string{CategoryLiveAction, CategoryLightNovel, CategoryFiction}); !slices.Equal(got, []string{CategoryFiction, CategoryLightNovel}) {
		t.Fatalf("a book's: %v", got)
	}
}

// Each title type has its own set: movies and series share one, books have theirs.
func TestCategoriesOf(t *testing.T) {
	want := []string{CategoryLiveAction, CategoryAnimation, CategoryAnime, CategoryDocumentary}
	for _, typ := range []string{TitleTypeMovie, TitleTypeSeries} {
		if got := CategoriesOf(typ); !slices.Equal(got, want) {
			t.Errorf("%s: %v", typ, got)
		}
	}
	if got := CategoriesOf(TitleTypeBook); !slices.Equal(got, []string{CategoryFiction, CategoryNonFiction, CategoryLightNovel}) {
		t.Errorf("book: %v", got)
	}
	if got := CategoriesOf(TitleTypeManga); !slices.Equal(got, []string{CategoryManga, CategoryManhwa, CategoryManhua, CategoryManfra, CategoryOELManga}) {
		t.Errorf("manga: %v", got)
	}
	if got := CategoriesOf("comics"); got != nil {
		t.Errorf("comics: %v", got)
	}
}

// Books get their category from Open Library's subjects.
func TestBookCategories(t *testing.T) {
	for _, c := range []struct {
		subjects []string
		want     string
	}{
		{[]string{"Fiction", "Horror tales", "Hotels"}, CategoryFiction},
		{[]string{"Ghost stories", "FICTION / Horror"}, CategoryFiction},
		{[]string{"Science fiction, American"}, CategoryFiction},
		{[]string{"Short stories"}, CategoryFiction},
		{[]string{"Manga", "Fantasy"}, CategoryFiction},
		{[]string{"History", "Non-Fiction", "nyt:combined-print-and-e-book-nonfiction=2015-03-01"}, CategoryNonFiction},
		{[]string{"Civilization", "Nonfiction"}, CategoryNonFiction},
		{nil, CategoryNonFiction},
		{[]string{"Fiction", "Light novels"}, CategoryLightNovel},
		{[]string{"ライトノベル"}, CategoryLightNovel},
	} {
		if got := BookCategories(c.subjects); !slices.Equal(got, []string{c.want}) {
			t.Errorf("%v: %v, want %s", c.subjects, got, c.want)
		}
	}
}

// The migration gives the titles that were in the catalog before it the same
// categories as the Go rule.
func TestMigrationFillsCategoriesByTheRule(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()
	old, err := openUpTo(ctx, path, 18)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range categoryCases {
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
	for i, c := range categoryCases {
		got, err := s.TitleByID(ctx, int64(i+1))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got.Categories, c.want) || got.CategoriesManual {
			t.Errorf("%s: %v (manual %v), want %v", c.name, got.Categories, got.CategoriesManual, c.want)
		}
	}
	if got, err := s.TitleByID(ctx, 100); err != nil || !slices.Equal(got.Categories, []string{CategoryLiveAction}) {
		t.Fatalf("no English text: %v, %v", got.Categories, err)
	}
}

func TestCategoriesFollowTheRuleUntilSetByHand(t *testing.T) {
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
	if !slices.Equal(saved.Categories, []string{CategoryLiveAction}) || saved.CategoriesManual {
		t.Fatalf("imported: %v %v", saved.Categories, saved.CategoriesManual)
	}

	// A refresh with other genres applies the rule again.
	rabbit.Texts["en"] = TitleText{Title: "Who Framed Roger Rabbit", Genres: []string{"Animation", "Comedy"}}
	if saved, err = s.UpsertTitle(ctx, rabbit, now); err != nil || !slices.Equal(saved.Categories, []string{CategoryAnimation}) {
		t.Fatalf("refreshed: %v, %v", saved.Categories, err)
	}

	// Set by hand (in any order): kept in the order of Categories, and a refresh keeps them.
	if err := s.SetCategories(ctx, saved.ID, []string{CategoryAnimation, CategoryLiveAction}, now); err != nil {
		t.Fatal(err)
	}
	rabbit.Texts["en"] = TitleText{Title: "Who Framed Roger Rabbit", Genres: []string{"Documentary"}}
	if saved, err = s.UpsertTitle(ctx, rabbit, now); err != nil || !slices.Equal(saved.Categories, []string{CategoryLiveAction, CategoryAnimation}) || !saved.CategoriesManual {
		t.Fatalf("refresh after the edit: %v %v, %v", saved.Categories, saved.CategoriesManual, err)
	}

	// Back to automatic: the rule over the stored data, at once.
	if err := s.ResetCategories(ctx, saved.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := s.TitleByID(ctx, saved.ID); err != nil || !slices.Equal(got.Categories, []string{CategoryDocumentary}) || got.CategoriesManual {
		t.Fatalf("reset: %v %v, %v", got.Categories, got.CategoriesManual, err)
	}

	if err := s.SetCategories(ctx, 999, []string{CategoryAnime}, now); err != ErrNotFound {
		t.Fatalf("set unknown title: %v", err)
	}
	if err := s.ResetCategories(ctx, 999); err != ErrNotFound {
		t.Fatalf("reset unknown title: %v", err)
	}
}

func TestCatalogPageByCategory(t *testing.T) {
	s, _, saved := seedCatalog(t)
	ctx := context.Background()
	// The sample titles have no Animation genre, so all are live action;
	// make one anime by hand.
	if err := s.SetCategories(ctx, saved[1].ID, []string{CategoryAnime}, time.Now()); err != nil {
		t.Fatal(err)
	}
	page, total, err := s.CatalogPage(ctx, TitleTypeMovie, CategoryAnime, "", 0, 10)
	if err != nil || total != 1 || len(page) != 1 || page[0].ID != saved[1].ID || !slices.Equal(page[0].Categories, []string{CategoryAnime}) {
		t.Fatalf("anime: %d %v, %v", total, page, err)
	}
	if _, total, err = s.CatalogPage(ctx, TitleTypeMovie, CategoryLiveAction, "", 0, 10); err != nil || total != 3 {
		t.Fatalf("live action: %d, %v", total, err)
	}
	if _, total, err = s.CatalogPage(ctx, TitleTypeMovie, CategoryAnime, "interstellar", 0, 10); err != nil || total != 0 {
		t.Fatalf("anime and a search: %d, %v", total, err)
	}
	if _, total, err = s.CatalogPage(ctx, TitleTypeMovie, CategoryAnime, "spirited", 0, 10); err != nil || total != 1 {
		t.Fatalf("anime and its title: %d, %v", total, err)
	}
}

// Manga get their category from AniList's country of origin.
func TestMangaCategories(t *testing.T) {
	for country, want := range map[string]string{
		"JP": CategoryManga, "jp": CategoryManga, "KR": CategoryManhwa, "CN": CategoryManhua, "TW": CategoryManhua,
		"FR": CategoryManfra, "US": CategoryOELManga, "": CategoryOELManga,
	} {
		if got := MangaCategories(country); !slices.Equal(got, []string{want}) {
			t.Errorf("%q: %v, want %s", country, got, want)
		}
	}
}
