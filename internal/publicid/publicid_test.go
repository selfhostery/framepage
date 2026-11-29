package publicid

import "testing"

func TestForIsStableAndLooksRight(t *testing.T) {
	a := For("tmdb", "movie", 27205, 0)
	if a != For("tmdb", "movie", 27205, 0) {
		t.Fatal("not deterministic")
	}
	if !Valid(a) {
		t.Fatalf("%q is not valid", a)
	}
	// The formula is part of the contract: ids must not change between versions,
	// or every saved link would break.
	if a != "gr8ghvg26m" {
		t.Fatalf("id of TMDB movie 27205 = %q, want gr8ghvg26m", a)
	}
	for _, other := range []string{For("tmdb", "movie", 27206, 0), For("tmdb", "tv", 27205, 0), For("other", "movie", 27205, 0), For("tmdb", "movie", 27205, 1)} {
		if other == a || !Valid(other) {
			t.Fatalf("%q vs %q", other, a)
		}
	}
}

func TestValid(t *testing.T) {
	for s, want := range map[string]bool{
		"0123456789": true, "abcdefghjk": true, "": false, "abc": false, "abcdefghjkm": false,
		"abcdefghji": false, "ABCDEFGHJK": false, "abcdefgh-k": false, "abcdefghjo": false,
	} {
		if Valid(s) != want {
			t.Errorf("Valid(%q) = %v", s, !want)
		}
	}
}
