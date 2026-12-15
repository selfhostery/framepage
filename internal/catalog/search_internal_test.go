package catalog

import (
	"slices"
	"testing"

	"framepage/internal/store"
)

func TestMatchOf(t *testing.T) {
	for _, tc := range []struct {
		query string
		names []string
		want  int
	}{
		{"rebecca", []string{"Rebecca"}, MatchExact},
		{"  REBECCA ", []string{"Rebecca"}, MatchExact},
		{"amelie", []string{"Le Fabuleux Destin d'Amélie Poulain", "Amélie"}, MatchExact},
		{"елки", []string{"Ёлки"}, MatchExact},
		{"spider-man", []string{"Spider Man"}, MatchExact},
		{"rebec", []string{"Rebecca"}, MatchStart},
		{"the shin", []string{"The Shining"}, MatchStart},
		{"shining", []string{"The Shining"}, MatchWord},
		{"king stephen", []string{"Stephen King"}, MatchWord},
		{"stranger", []string{"Rebecca Thomas"}, MatchNone},
		{"ing", []string{"The Shining"}, MatchNone},
		{"", []string{"Anything"}, MatchNone},
		// The best of the names counts.
		{"солярис", []string{"Solaris", "Солярис"}, MatchExact},
		{"inter", []string{"Interstellar", "Интерстеллар"}, MatchStart},
	} {
		if got := MatchOf(tc.query, tc.names...); got != tc.want {
			t.Errorf("MatchOf(%q, %q) = %d, want %d", tc.query, tc.names, got, tc.want)
		}
	}
}

func hit(typ, id string, match int, inLibrary bool, popularity float64) Hit {
	h := Hit{Type: typ, PublicID: id, Match: match, popularity: popularity}
	if inLibrary {
		h.Entry = &store.LibraryEntry{}
	}
	return h
}

func hitIDs(hits []Hit) []string {
	var out []string
	for _, h := range hits {
		out = append(out, h.PublicID)
	}
	return out
}

func TestArrange(t *testing.T) {
	m, s, b, p := store.TitleTypeMovie, store.TitleTypeSeries, store.TitleTypeBook, SearchPeople
	by := map[string][]Hit{
		m: {hit(m, "m-word", MatchWord, false, 900), hit(m, "m-start", MatchStart, false, 10), hit(m, "m-start-lib", MatchStart, true, 1),
			hit(m, "m-start-pop", MatchStart, false, 500), hit(m, "m5", MatchWord, false, 1), hit(m, "m6", MatchNone, false, 9000)},
		s: {hit(s, "s-start", MatchStart, false, 1)},
		b: {hit(b, "b-start", MatchStart, false, 1)},
		p: {hit(p, "p-exact", MatchExact, false, 1), hit(p, "p-word", MatchWord, false, 50)},
	}
	top, sections := arrange(by, true, 4)
	// The exact match of all is on top; its section, now with a worse best
	// match, keeps its place: the order is the best match before the top was taken.
	if top == nil || top.PublicID != "p-exact" {
		t.Fatalf("top: %+v", top)
	}
	var order []string
	for _, sec := range sections {
		order = append(order, sec.Type)
	}
	if !slices.Equal(order, []string{p, m, s, b}) {
		t.Fatalf("order: %v", order)
	}
	// Start before word before none; the library first among equals, then popularity; at most 4.
	if got := hitIDs(sections[1].Hits); !slices.Equal(got, []string{"m-start-lib", "m-start-pop", "m-start", "m-word"}) {
		t.Fatalf("movies: %v", got)
	}
	// Equal matches across types: the one in the library on top, else the order of the types.
	top, sections = arrange(map[string][]Hit{
		m: {hit(m, "m", MatchExact, false, 100)},
		b: {hit(b, "b", MatchExact, true, 1)},
	}, true, 4)
	if top.PublicID != "b" || len(sections) != 1 || sections[0].Type != m {
		t.Fatalf("library first: %+v %+v", top, sections)
	}
	top, sections = arrange(map[string][]Hit{
		b: {hit(b, "b", MatchExact, false, 1)},
		m: {hit(m, "m", MatchExact, false, 1)},
	}, true, 4)
	if top.PublicID != "m" || len(sections) != 1 || sections[0].Type != b {
		t.Fatalf("type order: %+v %+v", top, sections)
	}
	// A type's tab: no top.
	top, sections = arrange(map[string][]Hit{m: {hit(m, "m", MatchExact, false, 1)}}, false, 20)
	if top != nil || len(sections) != 1 || len(sections[0].Hits) != 1 {
		t.Fatalf("tab: %+v %+v", top, sections)
	}
}
