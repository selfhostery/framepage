package store

import (
	"slices"
	"testing"
)

func TestTextLangs(t *testing.T) {
	for lang, want := range map[string][]string{
		"de": {"de", "en", "ru"},
		"ru": {"ru", "en", "de"},
		"en": {"en", "ru", "de"},
		// A language the catalog doesn't keep still falls back to all of them.
		"fr": {"fr", "en", "ru", "de"},
	} {
		if got := TextLangs(lang); !slices.Equal(got, want) {
			t.Errorf("TextLangs(%q) = %v, want %v", lang, got, want)
		}
	}
}

// A German text is chosen for German, and a missing piece falls back to
// English before Russian.
func TestTitleTextInGerman(t *testing.T) {
	ti := Title{OriginalTitle: "Original", PosterPath: "/fallback.jpg", Texts: map[string]TitleText{
		"ru": {Title: "Название", Overview: "Описание", PosterPath: "/ru.jpg"},
		"en": {Title: "Title", PosterPath: "/en.jpg"},
		"de": {Title: "Titel"},
	}}
	if got := ti.Text("de"); got.Title != "Titel" || got.PosterPath != "/en.jpg" || got.Overview != "Описание" {
		t.Fatalf("Text(de) = %+v", got)
	}
	if got := ti.Text("en"); got.Title != "Title" {
		t.Fatalf("Text(en) = %+v", got)
	}
}
