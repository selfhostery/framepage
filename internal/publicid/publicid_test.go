package publicid

import "testing"

func TestForRoundTrips(t *testing.T) {
	for _, n := range []int{1, 2, 100, 27205, 27206, 1_500_000, MaxSourceID} {
		id, ok := For(TMDBMovie, n)
		if !ok || !Valid(id) {
			t.Fatalf("For(%d) = %q, %v", n, id, ok)
		}
		k, got, ok := Parse(id)
		if !ok || k != TMDBMovie || got != n {
			t.Fatalf("Parse(%q) = %v %d %v, want %d", id, k, got, ok, n)
		}
	}
}

// The encoding is part of the contract: ids must not change between versions,
// or every saved link would break.
func TestIDsDoNotChange(t *testing.T) {
	for n, want := range map[int]string{27205: golden27205, 100: golden100} {
		if got := MustFor(TMDBMovie, n); got != want {
			t.Errorf("id of TMDB movie %d = %q, want %q", n, got, want)
		}
	}
}

// A person is another kind: the same number gives a different id, and an id
// says which kind it is.
func TestPersonIDs(t *testing.T) {
	for _, n := range []int{1, 525, 1190668, MaxSourceID} {
		id, ok := For(TMDBPerson, n)
		if !ok || !Valid(id) {
			t.Fatalf("For(%d) = %q, %v", n, id, ok)
		}
		k, got, ok := Parse(id)
		if !ok || k != TMDBPerson || got != n {
			t.Fatalf("Parse(%q) = %v %d %v, want %d", id, k, got, ok, n)
		}
		if movie := MustFor(TMDBMovie, n); movie == id {
			t.Fatalf("a person and a movie share the id %q", id)
		}
	}
	if got := MustFor(TMDBPerson, 525); got != goldenPerson525 {
		t.Errorf("id of TMDB person 525 = %q, want %q", got, goldenPerson525)
	}
}

// A collection (a franchise) is a third kind, and its ids never collide with
// a movie's or a person's.
func TestCollectionIDs(t *testing.T) {
	for _, n := range []int{1, 726871, MaxSourceID} {
		id, ok := For(TMDBCollection, n)
		if !ok || !Valid(id) {
			t.Fatalf("For(%d) = %q, %v", n, id, ok)
		}
		k, got, ok := Parse(id)
		if !ok || k != TMDBCollection || got != n {
			t.Fatalf("Parse(%q) = %v %d %v, want %d", id, k, got, ok, n)
		}
		if MustFor(TMDBMovie, n) == id || MustFor(TMDBPerson, n) == id {
			t.Fatalf("a collection shares the id %q", id)
		}
	}
	if got := MustFor(TMDBCollection, 726871); got != goldenCollection726871 {
		t.Errorf("id of TMDB collection 726871 = %q, want %q", got, goldenCollection726871)
	}
}

// A series is a fourth kind: TMDB numbers series apart from movies, so the
// same number must give a different id.
func TestSeriesIDs(t *testing.T) {
	for _, n := range []int{1, 95396, MaxSourceID} {
		id, ok := For(TMDBSeries, n)
		if !ok || !Valid(id) {
			t.Fatalf("For(%d) = %q, %v", n, id, ok)
		}
		k, got, ok := Parse(id)
		if !ok || k != TMDBSeries || got != n {
			t.Fatalf("Parse(%q) = %v %d %v, want %d", id, k, got, ok, n)
		}
		for _, other := range []Kind{TMDBMovie, TMDBPerson, TMDBCollection} {
			if MustFor(other, n) == id {
				t.Fatalf("a series shares the id %q with a %s", id, other.Type)
			}
		}
	}
}

func TestNeighboursLookUnrelated(t *testing.T) {
	a, b := MustFor(TMDBMovie, 27205), MustFor(TMDBMovie, 27206)
	same := 0
	for i := range a {
		if a[i] == b[i] {
			same++
		}
	}
	if same > 4 {
		t.Fatalf("%q and %q share %d characters", a, b, same)
	}
}

func TestForRefuses(t *testing.T) {
	for _, c := range []struct {
		k Kind
		n int
	}{{TMDBMovie, 0}, {TMDBMovie, -1}, {TMDBMovie, MaxSourceID + 1}, {Kind{"tmdb", "tv"}, 1}, {Kind{}, 1}} {
		if id, ok := For(c.k, c.n); ok {
			t.Errorf("For(%v, %d) = %q", c.k, c.n, id)
		}
	}
}

func TestValid(t *testing.T) {
	for s, want := range map[string]bool{
		golden27205: true, "": false, "abc": false, golden27205 + "a": false,
		"abcdefghji": false, "ABCDEFGHJK": false, "abcdefgh-k": false, "abcdefghjo": false,
	} {
		if Valid(s) != want {
			t.Errorf("Valid(%q) = %v", s, !want)
		}
	}
	// Many well-formed strings are not ids: their kind doesn't exist (8 kinds
	// of 15 exist today).
	valid := 0
	for _, s := range []string{"0000000000", "zzzzzzzzzz", "abcdefghjk", "0123456789", "k7m2x9q4ta", "gr8ghvg26m"} {
		if Valid(s) {
			valid++
		}
	}
	if valid > 4 {
		t.Errorf("%d of 6 arbitrary strings are valid ids", valid)
	}
}

const (
	golden27205 = "2cdmka5azc"
	golden100   = "n8q90q3jgz"

	goldenPerson525 = "m1t2swwg3y"

	goldenCollection726871 = "29ns6r7frj"
)
