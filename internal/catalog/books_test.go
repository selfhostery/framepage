package catalog

import (
	"slices"
	"testing"
	"time"
)

func TestOpenLibraryDate(t *testing.T) {
	for in, want := range map[string]string{
		"21 September 1947": "1947-09-21", "September 21, 1947": "1947-09-21", "Sept. 21, 1947": "",
		"Sep 21 1947": "1947-09-21", "1947-09-21": "1947-09-21", "1947": "", "": "", "31 February 1950": "",
		"c. 1564": "", "5 January 1941": "1941-01-05",
	} {
		if got := OpenLibraryDate(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestShownSubjects(t *testing.T) {
	got := ShownSubjects([]string{"fiction", "Fiction", "nyt:x=1", "FICTION / Horror", "Fiction, horror", "Accessible book", " ", "ghosts"})
	if !slices.Equal(got, []string{"Fiction", "Ghosts"}) {
		t.Fatalf("%v", got)
	}
	if got := ShownSubjects(nil); got == nil || len(got) != 0 {
		t.Fatalf("nil: %v", got)
	}
}

func TestCleanDescription(t *testing.T) {
	if got := CleanDescription("One.\r\n\r\nTwo.\r\n\r\n----------\r\n- [x](y)"); got != "One.\n\nTwo." {
		t.Fatalf("%q", got)
	}
	if got := CleanDescription("  Plain.  "); got != "Plain." {
		t.Fatalf("%q", got)
	}
}

func TestBookRefreshInterval(t *testing.T) {
	now := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	y := func(v int) *int { return &v }
	for _, c := range []struct {
		year *int
		want time.Duration
	}{{y(2026), 7 * 24 * time.Hour}, {y(2025), 7 * 24 * time.Hour}, {y(2024), 30 * 24 * time.Hour}, {nil, 30 * 24 * time.Hour}} {
		if got := BookRefreshInterval(c.year, now); got != c.want {
			t.Errorf("%v: %v, want %v", c.year, got, c.want)
		}
	}
}
