package store

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"framepage/internal/publicid"
)

func intp(v int) *int { return &v }

func sampleTitles() []Title {
	return []Title{
		{Type: TitleTypeMovie, TMDBID: 157336, OriginalTitle: "Interstellar", OriginalLanguage: "en", ReleaseDate: "2014-11-05",
			Year: intp(2014), Runtime: intp(169), PosterPath: "/inter.jpg", Directors: []string{"Christopher Nolan"}, Countries: []string{"US", "GB"},
			Texts: map[string]TitleText{
				"ru": {Title: "Интерстеллар", Overview: "Про червоточину.", Genres: []string{"Приключения", "Фантастика"}},
				"en": {Title: "Interstellar", Overview: "About a wormhole.", Genres: []string{"Adventure", "Science Fiction"}},
			}},
		{Type: TitleTypeMovie, TMDBID: 129, OriginalTitle: "千と千尋の神隠し", OriginalLanguage: "ja", Year: intp(2001),
			Texts: map[string]TitleText{"ru": {Title: "Унесённые призраками"}, "en": {Title: "Spirited Away"}}},
		{Type: TitleTypeMovie, TMDBID: 194, OriginalTitle: "Le Fabuleux Destin d'Amélie Poulain", OriginalLanguage: "fr", Year: intp(2001),
			Texts: map[string]TitleText{"ru": {Title: "Амели"}, "en": {Title: "Amélie"}}},
		{Type: TitleTypeMovie, TMDBID: 9999, OriginalTitle: "Ёлки", OriginalLanguage: "ru", Year: intp(2010),
			Texts: map[string]TitleText{"ru": {Title: "Ёлки"}, "en": {Title: "Yolki"}}},
	}
}

func seedCatalog(t *testing.T) (*Store, User, []Title) {
	t.Helper()
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	u, err := s.CreateFirstAdmin(ctx, "admin@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	var saved []Title
	for i, tt := range sampleTitles() {
		got, err := s.UpsertTitle(ctx, tt, now.Add(time.Duration(i)*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		saved = append(saved, got)
	}
	return s, u, saved
}

func TestUpsertTitleRoundTripAndRefresh(t *testing.T) {
	s, _, saved := seedCatalog(t)
	ctx := context.Background()
	got, err := s.TitleByTMDB(ctx, TitleTypeMovie, 157336)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != saved[0].ID || *got.Runtime != 169 || got.Directors[0] != "Christopher Nolan" || got.Countries[1] != "GB" ||
		got.Text("ru").Title != "Интерстеллар" || got.Text("en").Genres[1] != "Science Fiction" {
		t.Fatalf("round trip: %+v", got)
	}

	// Refreshing keeps the id and updates data.
	upd := sampleTitles()[0]
	upd.Runtime = intp(170)
	upd.Texts["ru"] = TitleText{Title: "Интерстеллар (2014)"}
	again, err := s.UpsertTitle(ctx, upd, time.Now())
	if err != nil || again.ID != saved[0].ID || *again.Runtime != 170 || again.Text("ru").Title != "Интерстеллар (2014)" {
		t.Fatalf("refresh: %+v %v", again, err)
	}
	if _, err := s.TitleByTMDB(ctx, TitleTypeMovie, 1); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
}

func TestTextPerLanguageWithFallbacks(t *testing.T) {
	tt := Title{
		OriginalTitle: "Original", PosterPath: "/base.jpg", Directors: []string{"Base Director"},
		Texts: map[string]TitleText{
			"en": {Title: "English", PosterPath: "/en.jpg", Directors: []string{"Zach Cregger"}},
			"ru": {Title: "Русское", PosterPath: "/ru.jpg", Directors: []string{"Зак Креггер"}, BackdropPath: "/ru-bg.jpg"},
		},
	}
	en := tt.Text("en")
	if en.Title != "English" || en.PosterPath != "/en.jpg" || en.Directors[0] != "Zach Cregger" {
		t.Fatalf("en: %+v", en)
	}
	if en.BackdropPath != "/ru-bg.jpg" { // missing in English → falls back to another language
		t.Fatalf("en backdrop fallback: %+v", en)
	}
	if ru := tt.Text("ru"); ru.Title != "Русское" || ru.PosterPath != "/ru.jpg" || ru.Directors[0] != "Зак Креггер" {
		t.Fatalf("ru: %+v", ru)
	}
	// An unknown language uses English first.
	if de := tt.Text("de"); de.Title != "English" || de.Directors[0] != "Zach Cregger" {
		t.Fatalf("de: %+v", de)
	}
	// Each piece falls back on its own: an English title with no overview or
	// genres still gets them from another language.
	part := Title{OriginalTitle: "Original", Texts: map[string]TitleText{
		"en": {Title: "English"},
		"ru": {Title: "Русское", Overview: "Описание", Genres: []string{"Драма"}},
	}}
	if p := part.Text("en"); p.Title != "English" || p.Overview != "Описание" || len(p.Genres) != 1 || p.Genres[0] != "Драма" {
		t.Fatalf("per-field fallback: %+v", p)
	}
	// No texts at all → title-level values.
	bare := Title{OriginalTitle: "Original", PosterPath: "/base.jpg", Directors: []string{"Base Director"}}
	if b := bare.Text("en"); b.Title != "Original" || b.PosterPath != "/base.jpg" || b.Directors[0] != "Base Director" {
		t.Fatalf("bare: %+v", b)
	}
}

func TestSearchTitles(t *testing.T) {
	s, u, _ := seedCatalog(t)
	ctx := context.Background()
	cases := map[string]int{ // query → TMDB id of the expected first hit
		"интерст":       157336, // start of a word, Russian title
		"INTERSTELLAR":  157336, // English, case-insensitive
		"унесенные":     129,    // е matches ё
		"千と":            129,    // original Japanese title
		"amelie":        194,    // diacritics ignored
		"елки":          9999,   // ё in the title, е in the query
		"spirited away": 129,    // several words
	}
	for q, want := range cases {
		hits, err := s.SearchTitles(ctx, u.ID, q, 10)
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		if len(hits) == 0 || hits[0].TMDBID != want {
			t.Errorf("%q: got %v, want first %d", q, hits, want)
		}
	}
	for _, q := range []string{"", "   ", "!!!", "zzzz"} {
		hits, err := s.SearchTitles(ctx, u.ID, q, 10)
		if err != nil || len(hits) != 0 {
			t.Errorf("%q: hits=%d err=%v", q, len(hits), err)
		}
	}
	// Quotes and FTS syntax in the query are treated as text, not operators.
	if _, err := s.SearchTitles(ctx, u.ID, `inter" OR "x`, 10); err != nil {
		t.Fatalf("query with quotes: %v", err)
	}
}

func TestSearchPutsMyListFirstAndShowsStatus(t *testing.T) {
	s, u, saved := seedCatalog(t)
	ctx := context.Background()
	// A second work whose title shares a word with "Spirited Away".
	extra := Title{Type: TitleTypeMovie, TMDBID: 777, OriginalTitle: "Spirited", Texts: map[string]TitleText{"en": {Title: "Spirited"}}}
	other, err := s.UpsertTitle(ctx, extra, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.AddEntry(ctx, u.ID, other.ID, StatusPlanning, time.Now()); err != nil {
		t.Fatal(err)
	}
	hits, err := s.SearchTitles(ctx, u.ID, "spirited", 10)
	if err != nil || len(hits) != 2 {
		t.Fatalf("hits=%v err=%v", hits, err)
	}
	if hits[0].TMDBID != 777 || hits[0].Status != StatusPlanning || hits[1].ID != saved[1].ID || hits[1].Status != "" {
		t.Fatalf("order/status: %+v", hits)
	}
}

func TestEntriesAndLookup(t *testing.T) {
	s, u, saved := seedCatalog(t)
	ctx := context.Background()
	t0 := time.Date(2026, 11, 28, 13, 0, 0, 0, time.UTC)

	e, created, err := s.AddEntry(ctx, u.ID, saved[0].ID, StatusPlanning, t0)
	if err != nil || !created || e.Status != StatusPlanning || e.Rating != nil || !e.AddedAt.Equal(t0) {
		t.Fatalf("add: %+v created=%v err=%v", e, created, err)
	}
	// Adding again keeps the existing entry.
	e2, created, err := s.AddEntry(ctx, u.ID, saved[0].ID, StatusCompleted, t0.Add(time.Hour))
	if err != nil || created || e2.Status != StatusPlanning {
		t.Fatalf("re-add: %+v created=%v err=%v", e2, created, err)
	}
	if _, _, err := s.AddEntry(ctx, u.ID, saved[1].ID, "watching", t0); err == nil {
		t.Fatal("unknown status must be refused by the database")
	}
	if _, _, err := s.AddEntry(ctx, u.ID, saved[1].ID, StatusDropped, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}

	items, err := s.ListEntries(ctx, u.ID)
	if err != nil || len(items) != 2 || items[0].Title.TMDBID != 129 || items[1].Title.Text("ru").Title != "Интерстеллар" {
		t.Fatalf("list: %+v %v", items, err)
	}

	known, err := s.LookupTMDB(ctx, u.ID, TitleTypeMovie, []int{157336, 194, 424242})
	if err != nil || len(known) != 2 || known[157336].Status != StatusPlanning || known[194].Status != "" || known[194].TitleID != saved[2].ID {
		t.Fatalf("lookup: %+v %v", known, err)
	}
}

func TestUpdateDeletePutEntry(t *testing.T) {
	s, u, saved := seedCatalog(t)
	ctx := context.Background()
	t0 := time.Date(2026, 11, 28, 13, 0, 0, 0, time.UTC)
	id := saved[0].ID
	if _, _, err := s.AddEntry(ctx, u.ID, id, StatusPlanning, t0); err != nil {
		t.Fatal(err)
	}
	done, seven5, note := StatusCompleted, 15, "Сцена с волнами" // 15 half points = 7.5
	e, err := s.UpdateEntry(ctx, u.ID, id, EntryPatch{Status: &done, Rating: &seven5, Note: &note}, t0.Add(time.Hour))
	if err != nil || e.Status != done || *e.Rating != 15 || e.Note != note || !e.AddedAt.Equal(t0) || !e.UpdatedAt.Equal(t0.Add(time.Hour)) {
		t.Fatalf("update: %+v %v", e, err)
	}
	// Only the note changes; rating and status stay.
	other := "другая заметка"
	if e, _ = s.UpdateEntry(ctx, u.ID, id, EntryPatch{Note: &other}, t0); e.Status != done || *e.Rating != 15 || e.Note != other {
		t.Fatalf("partial update: %+v", e)
	}
	if e, _ = s.UpdateEntry(ctx, u.ID, id, EntryPatch{ClearRating: true}, t0); e.Rating != nil || e.Note != other {
		t.Fatalf("clear rating: %+v", e)
	}
	tooHigh := 21 // 10.5 of 10
	if _, err := s.UpdateEntry(ctx, u.ID, id, EntryPatch{Rating: &tooHigh}, t0); err == nil {
		t.Fatal("rating 10.5 must be refused by the database")
	}
	zero, top := 0, 20
	if _, err := s.UpdateEntry(ctx, u.ID, id, EntryPatch{Rating: &zero}, t0); err == nil {
		t.Fatal("rating 0 must be refused by the database")
	}
	if e, err = s.UpdateEntry(ctx, u.ID, id, EntryPatch{Rating: &top}, t0); err != nil || *e.Rating != 20 {
		t.Fatalf("rating 10: %+v %v", e, err)
	}
	if e, _ = s.UpdateEntry(ctx, u.ID, id, EntryPatch{ClearRating: true}, t0); e.Rating != nil {
		t.Fatalf("clear rating again: %+v", e)
	}
	if _, err := s.UpdateEntry(ctx, u.ID, saved[1].ID, EntryPatch{Note: &other}, t0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("not in list: %v", err)
	}

	removed, err := s.DeleteEntry(ctx, u.ID, id)
	if err != nil || removed.Note != other || removed.UserID != u.ID || removed.TitleID != id || removed.Status != done ||
		removed.Rating != nil || !removed.AddedAt.Equal(t0) || !removed.UpdatedAt.Equal(t0) {
		t.Fatalf("delete must return the removed row as it was: %+v %v", removed, err)
	}
	if _, err := s.EntryFor(ctx, u.ID, id); !errors.Is(err, ErrNotFound) {
		t.Fatal("entry must be gone")
	}
	if _, err := s.TitleByID(ctx, id); err != nil {
		t.Fatal("the movie must stay in the catalog")
	}
	if _, err := s.DeleteEntry(ctx, u.ID, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}

	back, err := s.PutEntry(ctx, removed)
	if err != nil || back.Status != removed.Status || back.Note != other || !back.AddedAt.Equal(t0) {
		t.Fatalf("restore: %+v %v", back, err)
	}
	// Restoring never replaces an existing entry.
	newer := removed
	newer.Status, newer.Note = StatusPlanning, "newer"
	if _, err := s.PutEntry(ctx, newer); !errors.Is(err, ErrEntryExists) {
		t.Fatalf("restore over an existing entry: %v", err)
	}
	if kept, err := s.EntryFor(ctx, u.ID, id); err != nil || kept.Note != other || kept.Status != done {
		t.Fatalf("the existing entry must stay as it was: %+v %v", kept, err)
	}
}

func TestFTSQuery(t *testing.T) {
	cases := map[string]string{
		"Интерстеллар":      `"интерстеллар"*`,
		"  spirited  away ": `"spirited"* "away"*`,
		`a"b`:               `"a"* "b"*`,
		"Ёлки-палки":        `"елки"* "палки"*`,
		"":                  "",
		"Amélie":           `"amélie"*`, // decomposed accent stays in the word
	}
	for in, want := range cases {
		if got := ftsQuery(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestSearchFindsADecomposedAccent(t *testing.T) {
	s, u, _ := seedCatalog(t)
	hits, err := s.SearchTitles(context.Background(), u.ID, "Amélie", 10)
	if err != nil || len(hits) != 1 || hits[0].TMDBID != 194 {
		t.Fatalf("hits = %+v, %v", hits, err)
	}
}

func TestNormalizeSearch(t *testing.T) {
	for in, want := range map[string]string{"ЁЛКИ": "елки", "Унесённые": "унесенные", "Amélie": "amélie", "": ""} {
		if got := NormalizeSearch(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

// A user's entries go with the user; a work that is in someone's list can't be removed from the catalog.
func TestEntriesAndTheirOwners(t *testing.T) {
	s, u, saved := seedCatalog(t)
	ctx := context.Background()
	if _, _, err := s.AddEntry(ctx, u.ID, saved[0].ID, StatusPlanning, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM titles WHERE id = ?`, saved[0].ID); err == nil {
		t.Fatal("a work in a list must not be deleted")
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, u.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM list_entries`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("entries left after their user was deleted: %d %v", n, err)
	}
	// Now nobody lists it, and its texts go with it.
	if _, err := s.db.ExecContext(ctx, `DELETE FROM titles WHERE id = ?`, saved[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM title_texts WHERE title_id = ?`, saved[0].ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("texts left after the title was deleted: %d %v", n, err)
	}
}

// A refreshed work is found under its new names only.
func TestRefreshReplacesTheSearchIndexEntry(t *testing.T) {
	s, u, _ := seedCatalog(t)
	ctx := context.Background()
	upd := sampleTitles()[0]
	upd.Texts = map[string]TitleText{"ru": {Title: "Звёзды"}, "en": {Title: "Stars"}}
	if _, err := s.UpsertTitle(ctx, upd, time.Now()); err != nil {
		t.Fatal(err)
	}
	if hits, _ := s.SearchTitles(ctx, u.ID, "звезды", 10); len(hits) != 1 || hits[0].TMDBID != 157336 {
		t.Fatalf("new name: %+v", hits)
	}
	if hits, _ := s.SearchTitles(ctx, u.ID, "интерстеллар", 10); len(hits) != 0 {
		t.Fatalf("old name still found: %+v", hits)
	}
	// The original title is kept in the index.
	if hits, _ := s.SearchTitles(ctx, u.ID, "interstellar", 10); len(hits) != 1 {
		t.Fatalf("original title: %+v", hits)
	}
}

// Damaged JSON in a row is reported, not ignored.
func TestDamagedRowsAreReported(t *testing.T) {
	for _, column := range []string{"directors", "countries"} {
		s, u, saved := seedCatalog(t)
		ctx := context.Background()
		if _, err := s.db.ExecContext(ctx, `UPDATE titles SET `+column+` = 'not json' WHERE id = ?`, saved[0].ID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.TitleByID(ctx, saved[0].ID); err == nil {
			t.Errorf("%s: damaged JSON must be an error", column)
		}
		if _, err := s.SearchTitles(ctx, u.ID, "interstellar", 10); err == nil {
			t.Errorf("%s: search must report it", column)
		}
	}
	for _, column := range []string{"genres", "directors"} {
		s, _, saved := seedCatalog(t)
		if _, err := s.db.ExecContext(context.Background(), `UPDATE title_texts SET `+column+` = 'not json' WHERE title_id = ?`, saved[0].ID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.TitleByID(context.Background(), saved[0].ID); err == nil {
			t.Errorf("text %s: damaged JSON must be an error", column)
		}
	}
}

func TestLookupTMDBWithNoIDs(t *testing.T) {
	s, u, _ := seedCatalog(t)
	if known, err := s.LookupTMDB(context.Background(), u.ID, TitleTypeMovie, nil); err != nil || len(known) != 0 {
		t.Fatalf("%+v %v", known, err)
	}
	if _, err := s.EntryFor(context.Background(), u.ID, 12345); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing entry: %v", err)
	}
}

func TestCatalogPage(t *testing.T) {
	s, _, saved := seedCatalog(t)
	ctx := context.Background()
	page, total, err := s.CatalogPage(ctx, "", 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	// Newest first: the seed adds them a minute apart.
	if total != 4 || len(page) != 2 || page[0].ID != saved[3].ID || page[1].ID != saved[2].ID || page[0].Text("ru").Title != "Ёлки" {
		t.Fatalf("first page: total %d, %+v", total, page)
	}
	page, total, err = s.CatalogPage(ctx, "", 2, 2)
	if err != nil || total != 4 || len(page) != 2 || page[1].ID != saved[0].ID {
		t.Fatalf("second page: total %d, %+v, %v", total, page, err)
	}
	page, total, err = s.CatalogPage(ctx, "spirited", 0, 10)
	if err != nil || total != 1 || len(page) != 1 || page[0].TMDBID != 129 {
		t.Fatalf("search: total %d, %+v, %v", total, page, err)
	}
	page, total, err = s.CatalogPage(ctx, "!!!", 0, 10)
	if err != nil || total != 0 || len(page) != 0 {
		t.Fatalf("query without words: total %d, %+v, %v", total, page, err)
	}
}

func TestMigrationGivesExistingTitlesTheirPublicIDs(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	// A database from before version 8, with two movies in the catalog.
	old, err := openUpTo(ctx, path, 7)
	if err != nil {
		t.Fatal(err)
	}
	for _, tmdbID := range []int{27205, 129} {
		if _, err := old.db.ExecContext(ctx, `INSERT INTO titles (type, tmdb_id, original_title, created_at, refreshed_at)
			VALUES ('movie', ?, 'x', '2026-11-29T12:00:00Z', '2026-11-29T12:00:00Z')`, tmdbID); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()

	s := openTemp(t, path)
	got, err := s.TitleByTMDB(ctx, TitleTypeMovie, 27205)
	if err != nil {
		t.Fatal(err)
	}
	// The same id a new import would get (and any other server has).
	if got.PublicID != publicid.For("tmdb", "movie", 27205, 0) {
		t.Fatalf("public id = %q", got.PublicID)
	}
	byID, err := s.TitleByPublicID(ctx, got.PublicID)
	if err != nil || byID.ID != got.ID {
		t.Fatalf("by public id: %+v %v", byID, err)
	}
	other, _ := s.TitleByTMDB(ctx, TitleTypeMovie, 129)
	if other.PublicID == "" || other.PublicID == got.PublicID {
		t.Fatalf("second title: %q", other.PublicID)
	}
}

func TestPublicIDIsSetOnceAndStaysOnRefresh(t *testing.T) {
	s, _, saved := seedCatalog(t)
	ctx := context.Background()
	first := saved[0]
	if first.PublicID != publicid.For("tmdb", "movie", first.TMDBID, 0) {
		t.Fatalf("public id = %q", first.PublicID)
	}
	again, err := s.UpsertTitle(ctx, sampleTitles()[0], time.Now())
	if err != nil || again.PublicID != first.PublicID || again.ID != first.ID {
		t.Fatalf("refresh: %+v %v", again, err)
	}
	if _, err := s.TitleByPublicID(ctx, "zzzzzzzzzz"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
}

func TestATakenPublicIDMovesToTheNextAttempt(t *testing.T) {
	s, _, saved := seedCatalog(t)
	ctx := context.Background()
	// Pretend another title already holds the id a new movie would get.
	want := publicid.For("tmdb", "movie", 424242, 0)
	if _, err := s.db.ExecContext(ctx, `UPDATE titles SET public_id = ? WHERE id = ?`, want, saved[1].ID); err != nil {
		t.Fatal(err)
	}
	got, err := s.UpsertTitle(ctx, Title{Type: TitleTypeMovie, TMDBID: 424242, OriginalTitle: "New", Texts: map[string]TitleText{"en": {Title: "New"}}}, time.Now())
	if err != nil || got.PublicID != publicid.For("tmdb", "movie", 424242, 1) {
		t.Fatalf("got %+v %v", got, err)
	}
}

// Imports of different movies at the same moment must all succeed: each upsert
// takes the write lock first, so none works from an outdated snapshot.
func TestConcurrentImportsOfDifferentMovies(t *testing.T) {
	s, _, _ := seedCatalog(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	errs := make([]error, 12)
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = s.UpsertTitle(ctx, Title{Type: TitleTypeMovie, TMDBID: 700000 + i, OriginalTitle: "Movie",
				Texts: map[string]TitleText{"en": {Title: "Movie"}}}, time.Now())
		})
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("import %d: %v", i, err)
		}
	}
}

func TestAFreshSaveGivesAMissingPublicID(t *testing.T) {
	s, _, saved := seedCatalog(t)
	ctx := context.Background()
	// As if an older version had written the row after the migration.
	if _, err := s.db.ExecContext(ctx, `UPDATE titles SET public_id = NULL WHERE id = ?`, saved[0].ID); err != nil {
		t.Fatal(err)
	}
	got, err := s.UpsertTitle(ctx, sampleTitles()[0], time.Now())
	if err != nil || got.PublicID != publicid.For("tmdb", "movie", saved[0].TMDBID, 0) {
		t.Fatalf("got %+v %v", got, err)
	}
}

func TestAPlannedEntryHasNoRating(t *testing.T) {
	s, u, saved := seedCatalog(t)
	ctx := context.Background()
	now := time.Now()
	id := saved[0].ID
	if _, _, err := s.AddEntry(ctx, u.ID, id, StatusPlanning, now); err != nil {
		t.Fatal(err)
	}
	str := func(v string) *string { return &v }
	// Rating a planned entry is refused, and nothing changes.
	if _, err := s.UpdateEntry(ctx, u.ID, id, EntryPatch{Rating: intp(14)}, now); !errors.Is(err, ErrRatingNotAllowed) {
		t.Fatalf("rate planned: %v", err)
	}
	// So is moving to planning and rating in one go.
	if _, err := s.UpdateEntry(ctx, u.ID, id, EntryPatch{Status: str(StatusPlanning), Rating: intp(14)}, now); !errors.Is(err, ErrRatingNotAllowed) {
		t.Fatalf("planning + rating: %v", err)
	}
	// Watched and rated in one go is fine (this is what "Undo" sends).
	e, err := s.UpdateEntry(ctx, u.ID, id, EntryPatch{Status: str(StatusCompleted), Rating: intp(14)}, now)
	if err != nil || e.Rating == nil || *e.Rating != 14 {
		t.Fatalf("watched + rating: %+v %v", e, err)
	}
	// Back to planning: the rating goes.
	e, err = s.UpdateEntry(ctx, u.ID, id, EntryPatch{Status: str(StatusPlanning)}, now)
	if err != nil || e.Rating != nil || e.Status != StatusPlanning {
		t.Fatalf("back to planning: %+v %v", e, err)
	}
	// Clearing a rating that isn't there, or changing the note, still works.
	if _, err := s.UpdateEntry(ctx, u.ID, id, EntryPatch{ClearRating: true, Note: str("n")}, now); err != nil {
		t.Fatalf("clear + note: %v", err)
	}
	// Not in the list at all is still ErrNotFound.
	if _, err := s.UpdateEntry(ctx, u.ID, saved[1].ID, EntryPatch{Rating: intp(14)}, now); !errors.Is(err, ErrNotFound) {
		t.Fatalf("not in the list: %v", err)
	}
	// Putting back a planned entry with a rating is refused too.
	if _, err := s.PutEntry(ctx, Entry{UserID: u.ID, TitleID: saved[2].ID, Status: StatusPlanning, Rating: intp(10), AddedAt: now, UpdatedAt: now}); !errors.Is(err, ErrRatingNotAllowed) {
		t.Fatalf("put planned + rating: %v", err)
	}
}
