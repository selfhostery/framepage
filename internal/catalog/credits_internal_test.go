package catalog

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"framepage/internal/store"
	"framepage/internal/tmdb"
)

func crew(person int64, dept, job string, pos int) store.CreditRow {
	return store.CreditRow{PersonID: person, PersonPub: "p" + string(rune('a'+person)), Names: map[string]string{"en": "Person " + string(rune('A'+person))},
		Kind: store.CreditCrew, Department: dept, Job: job, Position: pos}
}

func names(es []CrewEntry) []string {
	var out []string
	for _, e := range es {
		out = append(out, e.Person.Name+":"+strings.Join(e.Jobs, "+"))
	}
	return out
}

func TestMakersMergeAndOrder(t *testing.T) {
	rows := []store.CreditRow{
		crew(1, "Production", "Producer", 0),
		crew(2, "Production", "Executive Producer", 1), // not a key job
		crew(3, "Sound", "Original Music Composer", 2),
		crew(4, "Writing", "Writer", 3),
		crew(5, "Directing", "Director", 4),
		crew(5, "Writing", "Screenplay", 5),
		crew(5, "Production", "Producer", 6),
		crew(6, "Writing", "Novel", 7),
		crew(7, "Camera", "Director of Photography", 8),
		crew(8, "Writing", "Screenplay", 9),   // same group as 4 (Writer), later in TMDB's list
		crew(1, "Production", "Producer", 10), // listed twice: one job
		crew(9, "Directing", "Director", 11),
		{PersonID: 10, Kind: store.CreditCast, Job: "Actor", Names: map[string]string{"en": "Actor"}}, // cast is never a maker
	}
	got := names(Makers(rows, "en"))
	want := []string{
		"Person F:Director+Screenplay+Producer", // person 5: Director first, then in table order
		"Person J:Director",                     // person 9: another director, later in the list
		"Person E:Writer",                       // person 4
		"Person I:Screenplay",                   // person 8: same group, later position
		"Person G:Novel",
		"Person D:Original Music Composer",
		"Person H:Director of Photography",
		"Person B:Producer",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("makers:\n got %q\nwant %q", got, want)
	}
	if Makers(nil, "en") == nil || len(Makers(nil, "en")) != 0 {
		t.Fatal("no crew: an empty list, not nil")
	}
}

func TestDepartmentsOrderAndMerge(t *testing.T) {
	rows := []store.CreditRow{
		crew(1, "Lighting", "Gaffer", 0),
		crew(2, "Zebra", "Wrangler", 1),
		crew(3, "Visual Effects", "VFX Supervisor", 2),
		crew(4, "Costume & Make-Up", "Costume Design", 3),
		crew(5, "Art", "Production Design", 4),
		crew(6, "Editing", "Editor", 5),
		crew(7, "Camera", "Director of Photography", 6),
		crew(8, "Sound", "Sound Designer", 7),
		crew(9, "Production", "Producer", 8),
		crew(10, "Writing", "Screenplay", 9),
		crew(11, "Directing", "Director", 10),
		crew(12, "Crew", "Stunts", 11),
		// One person, two jobs in one department: one entry with both jobs; the job listed twice once.
		crew(9, "Production", "Executive Producer", 12),
		crew(9, "Production", "Producer", 13),
		crew(9, "Directing", "Assistant Director", 14),
		crew(13, "Production", "Line Producer", 7), // earlier in the list than person 9's second job
	}
	deps := Departments(rows, "en")
	var order []string
	for _, d := range deps {
		order = append(order, d.Name)
	}
	if want := []string{"Directing", "Writing", "Production", "Sound", "Camera", "Editing", "Art", "Costume & Make-Up", "Visual Effects", "Crew", "Lighting", "Zebra"}; !slices.Equal(order, want) {
		t.Fatalf("order:\n got %q\nwant %q", order, want)
	}
	if got := names(deps[2].People); !slices.Equal(got, []string{"Person N:Line Producer", "Person J:Producer+Executive Producer"}) {
		t.Fatalf("production: %q", got)
	}
	if got := names(deps[0].People); !slices.Equal(got, []string{"Person L:Director", "Person J:Assistant Director"}) {
		t.Fatalf("directing: %q", got)
	}
}

func TestSummarizeLimitsTheCastAndCountsPeople(t *testing.T) {
	var rows []store.CreditRow
	for i := 0; i < 15; i++ {
		rows = append(rows, store.CreditRow{PersonID: int64(i + 1), PersonPub: "x", Kind: store.CreditCast, Position: i,
			Names: map[string]string{"ru": "Имя", "en": "Name"}, Characters: map[string]string{"en": "Role"}})
	}
	rows = append(rows, store.CreditRow{PersonID: 1, Kind: store.CreditCast, Position: 15}, // the same actor again: a second role
		crew(100, "Directing", "Director", 0), crew(100, "Writing", "Screenplay", 1), crew(101, "Sound", "Mixer", 2))
	s := Summarize(rows, "ru")
	if len(s.Cast) != CastOnMoviePage || s.CastCount != 15 || s.CrewCount != 2 || s.Cast[0].Person.Name != "Имя" || s.Cast[0].Character != "Role" {
		t.Fatalf("%d cast, counts %d/%d, first %+v", len(s.Cast), s.CastCount, s.CrewCount, s.Cast[0])
	}
	if full := FullCredits(rows, "en"); len(full.Cast) != 16 {
		t.Fatalf("the full list keeps every billing line: %d", len(full.Cast))
	}
}

func TestFallbackLanguageForNamesAndCharacters(t *testing.T) {
	r := store.CreditRow{Kind: store.CreditCast, Names: map[string]string{"en": "Only English"}, Characters: map[string]string{"ru": "Только русский"}}
	c := castOf([]store.CreditRow{r}, "ru")[0]
	if c.Person.Name != "Only English" || c.Character != "Только русский" {
		t.Fatalf("%+v", c)
	}
}

func movieOf(cast []tmdb.CastMember, crew []tmdb.CrewMember) tmdb.Movie {
	var m tmdb.Movie
	m.Credits.Cast, m.Credits.Crew = cast, crew
	return m
}

func TestCreditsFromTMDBJoinsLanguages(t *testing.T) {
	en := movieOf(
		[]tmdb.CastMember{{ID: 1, Name: "Anna", Character: "Eve", Order: 0, ProfilePath: "/a.jpg", KnownFor: "Acting"},
			{ID: 1, Name: "Anna", Character: "Eve (old)", Order: 5}, {ID: 0, Name: "No id"}},
		[]tmdb.CrewMember{{ID: 2, Name: "Boris", Department: "Directing", Job: "Director"},
			{ID: 2, Name: "Boris", Department: "Directing", Job: "Director"}, // TMDB lists some twice
			{ID: 2, Name: "Boris", Department: "Writing", Job: "Screenplay"}})
	ru := movieOf(
		[]tmdb.CastMember{{ID: 1, Name: "Анна", Character: "Ева", Order: 0, ProfilePath: "/a.jpg"}, {ID: 1, Name: "Анна", Character: "Ева (старая)", Order: 5}},
		[]tmdb.CrewMember{{ID: 2, Name: "Борис", Department: "Directing", Job: "Director"}, {ID: 3, Name: "Только русский", Department: "Sound", Job: "Mixer"}})
	got := creditsFromTMDB(map[string]tmdb.Movie{"ru": ru, "en": en})
	if len(got) != 5 {
		t.Fatalf("%d credits: %+v", len(got), got)
	}
	a, a2, d, w, mixer := got[0], got[1], got[2], got[3], got[4]
	if a.Person.Names["ru"] != "Анна" || a.Person.Names["en"] != "Anna" || a.Characters["ru"] != "Ева" || a.Characters["en"] != "Eve" ||
		a.Person.ProfilePath != "/a.jpg" || a.Person.KnownFor != "Acting" || a.Position != 0 || a.Kind != store.CreditCast || a.Job != store.CastJob {
		t.Fatalf("first role: %+v", a)
	}
	// The second role of one actor is its own credit, matched across languages.
	if a2.Characters["ru"] != "Ева (старая)" || a2.Characters["en"] != "Eve (old)" || a2.Position != 5 {
		t.Fatalf("second role: %+v", a2)
	}
	if d.Job != "Director" || d.Position != 0 || d.Person.Names["ru"] != "Борис" || d.Person.Names["en"] != "Boris" || len(d.Characters) != 0 ||
		w.Job != "Screenplay" || w.Position != 2 {
		t.Fatalf("crew: %+v / %+v", d, w)
	}
	// A person's data is joined across all their credits: the screenplay credit,
	// missing from the Russian answer, still has the Russian name, and the
	// second role the photo and department of the first.
	if w.Person.Names["ru"] != "Борис" || a2.Person.KnownFor != "Acting" || a2.Person.ProfilePath != "/a.jpg" {
		t.Fatalf("person data not joined: %+v / %+v", w.Person, a2.Person)
	}
	// A person only the Russian answer has still gets a credit, with a Russian name.
	if mixer.Person.TMDBID != 3 || mixer.Person.Names["ru"] != "Только русский" || len(mixer.Person.Names) != 1 {
		t.Fatalf("russian-only: %+v", mixer)
	}
}

// fakeCatalog is a list of movies with an id each; next and fill work on it.
type fakeCatalog struct {
	ids    []int64
	filled []int64
	fail   map[int64]error
}

func (f *fakeCatalog) next(_ context.Context, after int64) (store.TitleRef, bool, error) {
	for _, id := range f.ids {
		if id > after && !slices.Contains(f.filled, id) {
			return store.TitleRef{ID: id, TMDBID: int(id) * 10}, true, nil
		}
	}
	return store.TitleRef{}, false, nil
}

func (f *fakeCatalog) fill(_ context.Context, ref store.TitleRef) error {
	if err := f.fail[ref.ID]; err != nil {
		return err
	}
	f.filled = append(f.filled, ref.ID)
	return nil
}

func logTo(buf *bytes.Buffer) *slog.Logger { return slog.New(slog.NewTextHandler(buf, nil)) }

func TestBackfillFillsOneByOneAndStops(t *testing.T) {
	f := &fakeCatalog{ids: []int64{3, 5, 9}}
	var logs bytes.Buffer
	backfillCredits(context.Background(), 0, logTo(&logs), f.next, f.fill)
	if !slices.Equal(f.filled, []int64{3, 5, 9}) {
		t.Fatalf("filled %v", f.filled)
	}
	if !strings.Contains(logs.String(), "filled=3") {
		t.Fatalf("log: %q", logs.String())
	}
	// Nothing missing: nothing to do, nothing logged.
	logs.Reset()
	backfillCredits(context.Background(), 0, logTo(&logs), f.next, f.fill)
	if logs.Len() != 0 {
		t.Fatalf("a quiet run logged %q", logs.String())
	}
}

// A movie TMDB gives no credits for stays "missing" but is not tried again in the run.
func TestBackfillDoesNotRetryTheSameMovie(t *testing.T) {
	calls := map[int64]int{}
	ids := []int64{1, 2}
	next := func(_ context.Context, after int64) (store.TitleRef, bool, error) {
		for _, id := range ids {
			if id > after {
				return store.TitleRef{ID: id, TMDBID: int(id)}, true, nil
			}
		}
		return store.TitleRef{}, false, nil
	}
	fill := func(_ context.Context, ref store.TitleRef) error { calls[ref.ID]++; return nil }
	backfillCredits(context.Background(), 0, logTo(&bytes.Buffer{}), next, fill)
	if calls[1] != 1 || calls[2] != 1 {
		t.Fatalf("calls %v", calls)
	}
}

func TestBackfillSkipsAMovieTMDBLostAndStopsWhenTMDBIsInTrouble(t *testing.T) {
	f := &fakeCatalog{ids: []int64{1, 2, 3, 4}, fail: map[int64]error{1: tmdb.ErrNotFound, 3: tmdb.ErrRateLimited}}
	var logs bytes.Buffer
	backfillCredits(context.Background(), 0, logTo(&logs), f.next, f.fill)
	if !slices.Equal(f.filled, []int64{2}) {
		t.Fatalf("filled %v: 1 is skipped, 3 stops the run, 4 is left for the next start", f.filled)
	}
	if !strings.Contains(logs.String(), "stopped") || !strings.Contains(logs.String(), "failed=2") {
		t.Fatalf("log: %q", logs.String())
	}
}

func TestBackfillPausesBetweenMoviesAndStopsOnShutdown(t *testing.T) {
	f := &fakeCatalog{ids: []int64{1, 2, 3}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fill := func(c context.Context, ref store.TitleRef) error {
		if err := f.fill(c, ref); err != nil {
			return err
		}
		cancel() // the server is shutting down after the first movie
		return nil
	}
	start := time.Now()
	backfillCredits(ctx, time.Hour, logTo(&bytes.Buffer{}), f.next, fill)
	if !slices.Equal(f.filled, []int64{1}) || time.Since(start) > 5*time.Second {
		t.Fatalf("filled %v after %v: it must not wait out the pause", f.filled, time.Since(start))
	}

	// The pause is kept between movies.
	g := &fakeCatalog{ids: []int64{1, 2, 3}}
	start = time.Now()
	backfillCredits(context.Background(), 30*time.Millisecond, logTo(&bytes.Buffer{}), g.next, g.fill)
	if d := time.Since(start); d < 55*time.Millisecond || len(g.filled) != 3 {
		t.Fatalf("3 movies took %v: two pauses expected", d)
	}
}

func TestBackfillStopsOnADatabaseError(t *testing.T) {
	var logs bytes.Buffer
	next := func(context.Context, int64) (store.TitleRef, bool, error) {
		return store.TitleRef{}, false, errors.New("disk on fire")
	}
	backfillCredits(context.Background(), 0, logTo(&logs), next, func(context.Context, store.TitleRef) error {
		t.Fatal("nothing to fill")
		return nil
	})
	if !strings.Contains(logs.String(), "disk on fire") {
		t.Fatalf("log: %q", logs.String())
	}
}

// A problem of one movie (TMDB answering about another one) skips it; the run goes on.
func TestBackfillGoesOnPastAMovieThatFailsOnItsOwn(t *testing.T) {
	wrong := fmt.Errorf("movie 2: %w %w", errWrongAnswer, tmdb.ErrUnavailable)
	f := &fakeCatalog{ids: []int64{1, 2, 3}, fail: map[int64]error{2: wrong}}
	var logs bytes.Buffer
	backfillCredits(context.Background(), 0, logTo(&logs), f.next, f.fill)
	if !slices.Equal(f.filled, []int64{1, 3}) || strings.Contains(logs.String(), "stopped") {
		t.Fatalf("filled %v, log %q", f.filled, logs.String())
	}
}

// Any other failure (a key that can't be opened, the database) may hit every
// movie: the run stops, and nothing counts as tried.
func TestBackfillStopsOnAnUnknownFailure(t *testing.T) {
	f := &fakeCatalog{ids: []int64{1, 2}, fail: map[int64]error{1: errors.New("open TMDB key: cipher: message authentication failed")}}
	var logs bytes.Buffer
	backfillCredits(context.Background(), 0, logTo(&logs), f.next, f.fill)
	if len(f.filled) != 0 || !strings.Contains(logs.String(), "stopped") {
		t.Fatalf("filled %v, log %q", f.filled, logs.String())
	}
	if movieOnly(errors.New("open TMDB key")) || !movieOnly(fmt.Errorf("x: %w %w", errWrongAnswer, tmdb.ErrUnavailable)) || !movieOnly(tmdb.ErrNotFound) {
		t.Fatal("movieOnly")
	}
}
