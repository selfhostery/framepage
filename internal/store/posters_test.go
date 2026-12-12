package store

import (
	"context"
	"testing"
	"time"
)

// shown is the poster the user sees for a title (ids from seedCatalog) via the library.
func shownInLibrary(t *testing.T, s *Store, accountID, titleID int64, lang string) (string, bool) {
	t.Helper()
	items, err := s.LibraryEntries(context.Background(), accountID, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.TitleID == titleID {
			return it.Title.Text(lang).PosterPath, it.Title.PosterChoices[lang] != ""
		}
	}
	return "", false
}

func TestPosterChoices(t *testing.T) {
	s, u, saved := seedCatalog(t)
	ctx := context.Background()
	now := time.Date(2026, 11, 28, 14, 0, 0, 0, time.UTC)
	// Interstellar with a default poster per language, as TMDB gives them.
	inter := sampleTitles()[0]
	inter.Texts["ru"] = TitleText{Title: "Интерстеллар", PosterPath: "/inter-ru.jpg"}
	inter.Texts["en"] = TitleText{Title: "Interstellar", PosterPath: "/inter.jpg"}
	if _, err := s.UpsertTitle(ctx, inter, now); err != nil {
		t.Fatal(err)
	}
	id := saved[0].ID
	other, err := s.CreateAccount(ctx, "anna@example.com", "hash", RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	for _, uid := range []int64{u.ID, other.ID} {
		if _, _, err := s.AddLibraryEntry(ctx, uid, id, StatusPlanning, now); err != nil {
			t.Fatal(err)
		}
	}

	if p, mine := shownInLibrary(t, s, u.ID, id, "en"); p != "/inter.jpg" || mine {
		t.Fatalf("before: %q %v", p, mine)
	}
	// A choice shows up for that user and language only.
	if _, err := s.SetPosterChoice(ctx, u.ID, id, "en", "/mine-en.jpg", now); err != nil {
		t.Fatal(err)
	}
	if p, mine := shownInLibrary(t, s, u.ID, id, "en"); p != "/mine-en.jpg" || !mine {
		t.Fatalf("en choice: %q %v", p, mine)
	}
	if p, mine := shownInLibrary(t, s, u.ID, id, "ru"); p != "/inter-ru.jpg" || mine {
		t.Fatalf("ru is separate: %q %v", p, mine)
	}
	if p, mine := shownInLibrary(t, s, other.ID, id, "en"); p != "/inter.jpg" || mine {
		t.Fatalf("other user: %q %v", p, mine)
	}
	// Replacing, and a separate Russian choice.
	if _, err := s.SetPosterChoice(ctx, u.ID, id, "en", "/mine-en-2.jpg", now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPosterChoice(ctx, u.ID, id, "ru", "/mine-ru.jpg", now); err != nil {
		t.Fatal(err)
	}
	if p, _ := shownInLibrary(t, s, u.ID, id, "en"); p != "/mine-en-2.jpg" {
		t.Fatalf("replaced: %q", p)
	}
	if p, _ := shownInLibrary(t, s, u.ID, id, "ru"); p != "/mine-ru.jpg" {
		t.Fatalf("ru: %q", p)
	}
	// The shared catalog is untouched.
	if tt, _ := s.TitleByID(ctx, id); tt.Text("en").PosterPath != "/inter.jpg" || tt.PosterChoices != nil {
		t.Fatalf("catalog changed: %+v", tt)
	}

	// Local search applies it too, for the searching user only.
	hits, err := s.SearchTitles(ctx, u.ID, "interstellar", 5, "")
	if err != nil || len(hits) != 1 || hits[0].Text("en").PosterPath != "/mine-en-2.jpg" {
		t.Fatalf("search: %+v %v", hits, err)
	}
	hits, _ = s.SearchTitles(ctx, other.ID, "interstellar", 5, "")
	if hits[0].Text("en").PosterPath != "/inter.jpg" {
		t.Fatalf("search, other user: %+v", hits)
	}

	// Removed from the library: not applied, but kept; back in the library: applied again.
	removed, err := s.DeleteLibraryEntry(ctx, u.ID, id, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	hits, _ = s.SearchTitles(ctx, u.ID, "interstellar", 5, "")
	if hits[0].Text("en").PosterPath != "/inter.jpg" || hits[0].PosterChoices != nil {
		t.Fatalf("applied outside the library: %+v", hits[0])
	}
	if _, err := s.PutLibraryEntry(ctx, removed); err != nil {
		t.Fatal(err)
	}
	if p, mine := shownInLibrary(t, s, u.ID, id, "en"); p != "/mine-en-2.jpg" || !mine {
		t.Fatalf("after restore: %q %v", p, mine)
	}

	// Clearing goes back to the default; clearing nothing is fine.
	if _, err := s.ClearPosterChoice(ctx, u.ID, id, "en"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClearPosterChoice(ctx, u.ID, id, "en"); err != nil {
		t.Fatal(err)
	}
	if p, mine := shownInLibrary(t, s, u.ID, id, "en"); p != "/inter.jpg" || mine {
		t.Fatalf("cleared: %q %v", p, mine)
	}
	if p, _ := shownInLibrary(t, s, u.ID, id, "ru"); p != "/mine-ru.jpg" {
		t.Fatalf("ru must stay: %q", p)
	}
}

// A choice for one language must not show up as another language's fallback
// when that language has no localized poster of its own.
func TestPosterChoiceDoesNotLeakToOtherLanguage(t *testing.T) {
	s, u, saved := seedCatalog(t) // the sample movies have no localized poster paths
	ctx := context.Background()
	now := time.Date(2026, 11, 28, 14, 0, 0, 0, time.UTC)
	id := saved[0].ID
	if _, _, err := s.AddLibraryEntry(ctx, u.ID, id, StatusPlanning, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetPosterChoice(ctx, u.ID, id, "ru", "/mine-ru.jpg", now); err != nil {
		t.Fatal(err)
	}
	if p, mine := shownInLibrary(t, s, u.ID, id, "ru"); p != "/mine-ru.jpg" || !mine {
		t.Fatalf("ru: %q %v", p, mine)
	}
	if p, mine := shownInLibrary(t, s, u.ID, id, "en"); p != "/inter.jpg" || mine {
		t.Fatalf("en must keep the default: %q %v", p, mine)
	}
	if _, err := s.SetPosterChoice(ctx, u.ID, id, "en", "/mine-en.jpg", now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClearPosterChoice(ctx, u.ID, id, "ru"); err != nil {
		t.Fatal(err)
	}
	if p, mine := shownInLibrary(t, s, u.ID, id, "ru"); p != "/inter.jpg" || mine {
		t.Fatalf("ru must keep the default: %q %v", p, mine)
	}
}

// The write reports the choice it replaced, as stored right before it.
func TestPosterChoiceReportsReplacedValue(t *testing.T) {
	s, u, saved := seedCatalog(t)
	ctx := context.Background()
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	id := saved[0].ID
	if _, _, err := s.AddLibraryEntry(ctx, u.ID, id, StatusPlanning, now); err != nil {
		t.Fatal(err)
	}
	step := func(name string, got string, err error, want string) {
		t.Helper()
		if err != nil || got != want {
			t.Fatalf("%s: previous %q, err %v; want %q", name, got, err, want)
		}
	}
	prev, err := s.SetPosterChoice(ctx, u.ID, id, "en", "/b.jpg", now)
	step("default to B", prev, err, "")
	prev, err = s.SetPosterChoice(ctx, u.ID, id, "en", "/c.jpg", now)
	step("B to C", prev, err, "/b.jpg")
	prev, err = s.SetPosterChoice(ctx, u.ID, id, "ru", "/r.jpg", now)
	step("other language", prev, err, "")
	prev, err = s.ClearPosterChoice(ctx, u.ID, id, "en")
	step("clear C", prev, err, "/c.jpg")
	prev, err = s.ClearPosterChoice(ctx, u.ID, id, "en")
	step("clear nothing", prev, err, "")
}
