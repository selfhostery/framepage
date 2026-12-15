package catalog

import (
	"testing"
	"time"
)

func TestMangaJob(t *testing.T) {
	for role, want := range map[string]string{
		"Story & Art": "Story & Art", "Story": "Story", "Original Story": "Story", "Original Creator": "Story",
		"Art": "Art", "Assistant": "", "Translator (English)": "", "": "",
	} {
		if got := MangaJob(role); got != want {
			t.Errorf("%q: %q, want %q", role, got, want)
		}
	}
}

func TestCleanAniListText(t *testing.T) {
	for in, want := range map[string]string{
		"One.<br><br>Two. <i>(Source: X)</i>":                 "One.\n\nTwo. (Source: X)",
		"A<br/>B<br />C":                                      "A\nB\nC",
		"Before ~!the twist!~ after &amp; more &#039;x&#039;": "Before  after & more 'x'",
		"One.<br><br><br><br>Two.":                            "One.\n\nTwo.",
		"  ":                                                  "",
	} {
		if got := CleanAniListText(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestMangaRefreshInterval(t *testing.T) {
	for pub, want := range map[string]time.Duration{
		"releasing": 7 * 24 * time.Hour, "hiatus": 7 * 24 * time.Hour, "not_yet_released": 7 * 24 * time.Hour,
		"finished": 30 * 24 * time.Hour, "cancelled": 30 * 24 * time.Hour, "": 30 * 24 * time.Hour,
	} {
		if got := MangaRefreshInterval(pub); got != want {
			t.Errorf("%q: %v, want %v", pub, got, want)
		}
	}
}
