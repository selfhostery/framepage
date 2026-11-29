package store

import (
	"context"
	"testing"
	"time"
)

// shown is the poster the user sees for a work (ids from seedCatalog) via the list.
func shownInList(t *testing.T, s *Store, userID, titleID int64, lang string) (string, bool) {
	t.Helper()
	items, err := s.ListEntries(context.Background(), userID)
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
	other, err := s.CreateUser(ctx, "anna@example.com", "hash", RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	for _, uid := range []int64{u.ID, other.ID} {
		if _, _, err := s.AddEntry(ctx, uid, id, StatusPlanning, now); err != nil {
			t.Fatal(err)
		}
	}

	if p, mine := shownInList(t, s, u.ID, id, "en"); p != "/inter.jpg" || mine {
		t.Fatalf("before: %q %v", p, mine)
	}
	// A choice shows up for that user and language only.
	if err := s.SetPosterChoice(ctx, u.ID, id, "en", "/mine-en.jpg", now); err != nil {
		t.Fatal(err)
	}
	if p, mine := shownInList(t, s, u.ID, id, "en"); p != "/mine-en.jpg" || !mine {
		t.Fatalf("en choice: %q %v", p, mine)
	}
	if p, mine := shownInList(t, s, u.ID, id, "ru"); p != "/inter-ru.jpg" || mine {
		t.Fatalf("ru is separate: %q %v", p, mine)
	}
	if p, mine := shownInList(t, s, other.ID, id, "en"); p != "/inter.jpg" || mine {
		t.Fatalf("other user: %q %v", p, mine)
	}
	// Replacing, and a separate Russian choice.
	if err := s.SetPosterChoice(ctx, u.ID, id, "en", "/mine-en-2.jpg", now); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPosterChoice(ctx, u.ID, id, "ru", "/mine-ru.jpg", now); err != nil {
		t.Fatal(err)
	}
	if p, _ := shownInList(t, s, u.ID, id, "en"); p != "/mine-en-2.jpg" {
		t.Fatalf("replaced: %q", p)
	}
	if p, _ := shownInList(t, s, u.ID, id, "ru"); p != "/mine-ru.jpg" {
		t.Fatalf("ru: %q", p)
	}
	// The shared catalog is untouched.
	if tt, _ := s.TitleByID(ctx, id); tt.Text("en").PosterPath != "/inter.jpg" || tt.PosterChoices != nil {
		t.Fatalf("catalog changed: %+v", tt)
	}

	// Local search applies it too, for the searching user only.
	hits, err := s.SearchTitles(ctx, u.ID, "interstellar", 5)
	if err != nil || len(hits) != 1 || hits[0].Text("en").PosterPath != "/mine-en-2.jpg" {
		t.Fatalf("search: %+v %v", hits, err)
	}
	hits, _ = s.SearchTitles(ctx, other.ID, "interstellar", 5)
	if hits[0].Text("en").PosterPath != "/inter.jpg" {
		t.Fatalf("search, other user: %+v", hits)
	}

	// Removed from the list: not applied, but kept; back in the list: applied again.
	removed, err := s.DeleteEntry(ctx, u.ID, id)
	if err != nil {
		t.Fatal(err)
	}
	hits, _ = s.SearchTitles(ctx, u.ID, "interstellar", 5)
	if hits[0].Text("en").PosterPath != "/inter.jpg" || hits[0].PosterChoices != nil {
		t.Fatalf("applied outside the list: %+v", hits[0])
	}
	if _, err := s.PutEntry(ctx, removed); err != nil {
		t.Fatal(err)
	}
	if p, mine := shownInList(t, s, u.ID, id, "en"); p != "/mine-en-2.jpg" || !mine {
		t.Fatalf("after restore: %q %v", p, mine)
	}

	// Clearing goes back to the default; clearing nothing is fine.
	if err := s.ClearPosterChoice(ctx, u.ID, id, "en"); err != nil {
		t.Fatal(err)
	}
	if err := s.ClearPosterChoice(ctx, u.ID, id, "en"); err != nil {
		t.Fatal(err)
	}
	if p, mine := shownInList(t, s, u.ID, id, "en"); p != "/inter.jpg" || mine {
		t.Fatalf("cleared: %q %v", p, mine)
	}
	if p, _ := shownInList(t, s, u.ID, id, "ru"); p != "/mine-ru.jpg" {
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
	if _, _, err := s.AddEntry(ctx, u.ID, id, StatusPlanning, now); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPosterChoice(ctx, u.ID, id, "ru", "/mine-ru.jpg", now); err != nil {
		t.Fatal(err)
	}
	if p, mine := shownInList(t, s, u.ID, id, "ru"); p != "/mine-ru.jpg" || !mine {
		t.Fatalf("ru: %q %v", p, mine)
	}
	if p, mine := shownInList(t, s, u.ID, id, "en"); p != "/inter.jpg" || mine {
		t.Fatalf("en must keep the default: %q %v", p, mine)
	}
	if err := s.SetPosterChoice(ctx, u.ID, id, "en", "/mine-en.jpg", now); err != nil {
		t.Fatal(err)
	}
	if err := s.ClearPosterChoice(ctx, u.ID, id, "ru"); err != nil {
		t.Fatal(err)
	}
	if p, mine := shownInList(t, s, u.ID, id, "ru"); p != "/inter.jpg" || mine {
		t.Fatalf("ru must keep the default: %q %v", p, mine)
	}
}
