package catalog_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"framepage/internal/catalog"
	"framepage/internal/publicid"
	"framepage/internal/secret"
	"framepage/internal/store"
	"framepage/internal/tmdb"
	"framepage/internal/tmdb/tmdbfake"
)

type env struct {
	svc   *catalog.Service
	store *store.Store
	user  store.User
	box   *secret.Box
	now   time.Time
}

// newEnv is a real database, the fake TMDB and a user; withKey stores a working key.
func newEnv(t *testing.T, withKey bool) *env {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	user, err := st.CreateFirstAdmin(ctx, "admin@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	box, err := secret.LoadOrCreate(filepath.Join(t.TempDir(), "secret.key"))
	if err != nil {
		t.Fatal(err)
	}
	fake := httptest.NewServer(tmdbfake.Handler())
	t.Cleanup(fake.Close)
	e := &env{store: st, user: user, box: box, now: time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)}
	e.svc = &catalog.Service{Store: st, TMDB: tmdb.New(fake.URL + "/3"), Secrets: box, Now: func() time.Time { return e.now }}
	if withKey {
		e.setKey(t, tmdbfake.ValidToken, "token")
	}
	return e
}

func (e *env) setKey(t *testing.T, key, format string) {
	t.Helper()
	sealed, err := e.box.Seal(key)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.store.SetTMDBKey(context.Background(), store.TMDBKey{Sealed: sealed, Format: format, CheckedAt: e.now}); err != nil {
		t.Fatal(err)
	}
}

func TestHasKey(t *testing.T) {
	ctx := context.Background()
	if ok, err := newEnv(t, false).svc.HasKey(ctx); err != nil || ok {
		t.Fatalf("no key: %v %v", ok, err)
	}
	if ok, err := newEnv(t, true).svc.HasKey(ctx); err != nil || !ok {
		t.Fatalf("key: %v %v", ok, err)
	}
}

func TestSearchTMDBNeedsAKey(t *testing.T) {
	e := newEnv(t, false)
	if _, err := e.svc.SearchTMDB(context.Background(), e.user.ID, "inter", "en", catalog.SearchMovies); !errors.Is(err, catalog.ErrNoKey) {
		t.Fatalf("err = %v, want ErrNoKey", err)
	}
}

// pid is the public id of a TMDB movie.
func pid(tmdbID int) string { return publicid.MustFor(publicid.TMDBMovie, tmdbID) }

func TestSearchTMDBMarksWhatIsInTheCatalog(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	if _, _, _, err := e.svc.Add(ctx, e.user.ID, pid(157336), store.StatusCompleted); err != nil {
		t.Fatal(err)
	}
	hits, err := e.svc.SearchTMDB(ctx, e.user.ID, "nothing like this", "en", catalog.SearchMovies)
	if err != nil || len(hits) != 0 {
		t.Fatalf("no match: %+v %v", hits, err)
	}
	hits, err = e.svc.SearchTMDB(ctx, e.user.ID, "inter", "en", catalog.SearchMovies)
	if err != nil || len(hits) != 1 || hits[0].ID != 157336 || hits[0].PublicID != pid(157336) || hits[0].Entry == nil || hits[0].Entry.Status != store.StatusCompleted {
		t.Fatalf("hits: %+v %v", hits, err)
	}
	hits, err = e.svc.SearchTMDB(ctx, e.user.ID, "arrival", "en", catalog.SearchMovies)
	if err != nil || len(hits) != 1 || hits[0].PublicID != pid(329865) || hits[0].Entry != nil {
		t.Fatalf("not in the catalog: %+v %v", hits, err)
	}
}

func TestAddRefusesUnknownStatusBeforeAnythingElse(t *testing.T) {
	e := newEnv(t, false) // not even a key: the status is checked first
	for _, status := range []string{"", "watching", "PLANNING"} {
		if _, _, _, err := e.svc.Add(context.Background(), e.user.ID, pid(157336), status); !errors.Is(err, catalog.ErrBadStatus) {
			t.Errorf("%q: err = %v, want ErrBadStatus", status, err)
		}
	}
}

func TestAddAllStatusesAndNotFound(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	ids := []int{157336, 27205, 329865, 129, 496243}
	for i, status := range catalog.MovieStatuses {
		entry, title, created, err := e.svc.Add(ctx, e.user.ID, pid(ids[i]), status)
		if err != nil || !created || entry.Status != status || title.TMDBID != ids[i] {
			t.Fatalf("%s: %+v %+v %v %v", status, entry, title, created, err)
		}
	}
	if _, _, _, err := e.svc.Add(ctx, e.user.ID, pid(1), store.StatusPlanning); !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("unknown movie: %v", err)
	}
}

// Language-neutral fields come from the English answer; texts and
// posters are kept per language.
func TestAddKeepsEveryLanguage(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	_, title, _, err := e.svc.Add(ctx, e.user.ID, pid(129), store.StatusPlanning)
	if err != nil {
		t.Fatal(err)
	}
	if title.PosterPath != "/spirited.jpg" || title.OriginalLanguage != "ja" ||
		*title.Year != 2001 || *title.Runtime != 125 || *title.VoteCount != 17300 || title.Countries[0] != "JP" {
		t.Fatalf("title-level fields: %+v", title)
	}
	ru, en := title.Texts["ru"], title.Texts["en"]
	if ru.Title != "Унесённые призраками" || ru.PosterPath != "/spirited-ru.jpg" ||
		en.Title != "Spirited Away" || en.PosterPath != "/spirited.jpg" {
		t.Fatalf("texts: %+v / %+v", ru, en)
	}
	if !title.RefreshedAt.Equal(e.now) {
		t.Fatalf("RefreshedAt = %v, want the service's clock", title.RefreshedAt)
	}
}

func TestAddFromTheCatalogNeedsNoKeyAndNoTMDB(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	if _, _, _, err := e.svc.Add(ctx, e.user.ID, pid(27205), store.StatusPlanning); err != nil {
		t.Fatal(err)
	}
	if err := e.store.DeleteTMDBKey(ctx); err != nil {
		t.Fatal(err)
	}
	// Registration is closed by default: open it to make a second user.
	if err := e.store.SetRegistrationOpen(ctx, true); err != nil {
		t.Fatal(err)
	}
	boris, err := e.store.RegisterUser(ctx, "boris@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	entry, _, created, err := e.svc.Add(ctx, boris.ID, pid(27205), store.StatusCompleted)
	if err != nil || !created || entry.Status != store.StatusCompleted {
		t.Fatalf("add from the catalog without a key: %+v %v %v", entry, created, err)
	}
	if _, _, _, err := e.svc.Add(ctx, boris.ID, pid(129), store.StatusPlanning); !errors.Is(err, catalog.ErrNoKey) {
		t.Fatalf("a movie only TMDB has: %v", err)
	}
}

func TestAddTwiceKeepsTheFirstEntry(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	first, _, created, _ := e.svc.Add(ctx, e.user.ID, pid(27205), store.StatusPlanning)
	e.now = e.now.Add(time.Hour)
	again, _, created2, err := e.svc.Add(ctx, e.user.ID, pid(27205), store.StatusDropped)
	if err != nil || !created || created2 || again.Status != store.StatusPlanning || !again.AddedAt.Equal(first.AddedAt) {
		t.Fatalf("again: %+v created=%v/%v %v", again, created, created2, err)
	}
}

func TestPreview(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)

	// Not in the catalog: imported in every language (one request per language), then found by search.
	before := tmdbfake.Requests.Load()
	p, err := e.svc.Movie(ctx, e.user.ID, pid(129))
	if err != nil || p.Entry != nil || p.Title.ID == 0 || p.Title.Text("ru").Title != "Унесённые призраками" ||
		catalog.Directors(p.Credits, "ru")[0] != "Хаяо Миядзаки" || p.Title.Text("en").Title != "Spirited Away" {
		t.Fatalf("imported: %+v %v", p, err)
	}
	// Spirited Away is Japanese: TMDB's videos in that language need one more request.
	if got := tmdbfake.Requests.Load() - before; got != int64(len(catalog.Languages))+1 {
		t.Fatalf("TMDB calls = %d, want one per language and one for the videos in Japanese", got)
	}
	if hits, _ := e.svc.SearchLocal(ctx, e.user.ID, "унесенные", catalog.SearchAll); len(hits) != 1 || hits[0].ID != p.Title.ID {
		t.Fatalf("a preview fills the catalog: %+v", hits)
	}

	// In the catalog: no TMDB call, with the user's status.
	if _, _, _, err := e.svc.Add(ctx, e.user.ID, pid(129), store.StatusDropped); err != nil {
		t.Fatal(err)
	}
	before = tmdbfake.Requests.Load()
	p, err = e.svc.Movie(ctx, e.user.ID, pid(129))
	if err != nil || p.Entry == nil || p.Entry.Status != store.StatusDropped || p.Title.Text("en").Title != "Spirited Away" || tmdbfake.Requests.Load() != before {
		t.Fatalf("from the catalog: %+v %v (TMDB calls: %d)", p, err, tmdbfake.Requests.Load()-before)
	}

	if _, err := e.svc.Movie(ctx, e.user.ID, pid(1)); !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("unknown movie: %v", err)
	}
}

func TestPreviewsOfANewMovieAtOnceShareOneImport(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	before := tmdbfake.Requests.Load()
	var wg sync.WaitGroup
	ids := make([]int64, 8)
	for i := range ids {
		wg.Go(func() {
			if p, err := e.svc.Movie(ctx, e.user.ID, pid(27205)); err == nil {
				ids[i] = p.Title.ID
			}
		})
	}
	wg.Wait()
	for _, id := range ids {
		if id == 0 || id != ids[0] {
			t.Fatalf("title ids: %v", ids)
		}
	}
	// Inception is in a collection: one request per language for the movie and for the collection.
	if got := tmdbfake.Requests.Load() - before; got != int64(2*len(catalog.Languages)) {
		t.Fatalf("TMDB calls = %d, want one import (%d)", got, 2*len(catalog.Languages))
	}
}

func TestPreviewNeedsAKeyOnlyForMoviesTheCatalogLacks(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, false)
	if _, err := e.svc.Movie(ctx, e.user.ID, pid(129)); !errors.Is(err, catalog.ErrNoKey) {
		t.Fatalf("err = %v, want ErrNoKey", err)
	}
}

func TestKeyThatCannotBeOpenedIsReported(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, false)
	if err := e.store.SetTMDBKey(ctx, store.TMDBKey{Sealed: "garbage", Format: "token", CheckedAt: e.now}); err != nil {
		t.Fatal(err)
	}
	_, err := e.svc.SearchTMDB(ctx, e.user.ID, "inter", "en", catalog.SearchMovies)
	if err == nil || errors.Is(err, catalog.ErrNoKey) {
		t.Fatalf("err = %v, want a real error", err)
	}
}

func TestTMDBErrorsPassThrough(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	e.setKey(t, tmdbfake.RejectedAPIKey, "api_key")
	if _, err := e.svc.SearchTMDB(ctx, e.user.ID, "inter", "en", catalog.SearchMovies); !errors.Is(err, tmdb.ErrRejected) {
		t.Fatalf("search: %v", err)
	}
	if _, _, _, err := e.svc.Add(ctx, e.user.ID, pid(157336), store.StatusPlanning); !errors.Is(err, tmdb.ErrRejected) {
		t.Fatalf("add: %v", err)
	}
	e.setKey(t, tmdbfake.BusyAPIKey, "api_key")
	if _, err := e.svc.Movie(ctx, e.user.ID, pid(157336)); !errors.Is(err, tmdb.ErrRateLimited) {
		t.Fatalf("preview: %v", err)
	}
	if res, _ := e.svc.List(ctx, e.user.ID, catalog.ListOptions{}); len(res.Items) != 0 {
		t.Fatalf("a failed add must leave the list alone: %+v", res.Items)
	}
}

func TestListIsNewestFirstAndPrivate(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	for i, id := range []int{27205, 129, 329865} {
		e.now = e.now.Add(time.Duration(i) * time.Minute)
		if _, _, _, err := e.svc.Add(ctx, e.user.ID, pid(id), store.StatusPlanning); err != nil {
			t.Fatal(err)
		}
	}
	res, err := e.svc.List(ctx, e.user.ID, catalog.ListOptions{})
	items := res.Items
	if err != nil || len(items) != 3 || items[0].Title.TMDBID != 329865 || items[2].Title.TMDBID != 27205 {
		t.Fatalf("list: %+v %v", items, err)
	}
	if res, err := e.svc.List(ctx, e.user.ID+100, catalog.ListOptions{}); err != nil || len(res.Items) != 0 {
		t.Fatalf("someone else's list: %+v %v", res.Items, err)
	}
}

func TestYearOf(t *testing.T) {
	cases := map[string]int{"2014-11-05": 2014, "1999": 1999, "2001-07-20": 2001}
	for in, want := range cases {
		if got := catalog.YearOf(in); got == nil || *got != want {
			t.Errorf("%q: got %v, want %d", in, got, want)
		}
	}
	for _, in := range []string{"", "abc", "20", "0001-01-01", "xxxx-01-01"} {
		if got := catalog.YearOf(in); got != nil {
			t.Errorf("%q: got %d, want nil", in, *got)
		}
	}
}

// failingPosters is the real store whose poster overlay fails.
type failingPosters struct{ *store.Store }

func (failingPosters) ApplyPosterChoices(context.Context, int64, []store.Title) error {
	return errors.New("disk on fire")
}

// The entry is saved before the user's poster is applied; if only that
// overlay fails, Add still succeeds and returns the unmodified title.
func TestAddSurvivesAFailingPosterOverlay(t *testing.T) {
	e := newEnv(t, true)
	e.svc.Store = failingPosters{e.store}
	entry, title, created, err := e.svc.Add(context.Background(), e.user.ID, pid(157336), store.StatusPlanning)
	if err != nil || !created || entry.TitleID != title.ID || title.ID == 0 {
		t.Fatalf("add: %+v %+v %v %v", entry, title, created, err)
	}
	if _, err := e.store.EntryFor(context.Background(), e.user.ID, title.ID); err != nil {
		t.Fatalf("the entry must be saved: %v", err)
	}
}

// wrongID answers like TMDB, but in one language with another id.
type wrongID struct {
	catalog.TMDB
	lang string
	id   int
}

func (w wrongID) Movie(ctx context.Context, key tmdb.Key, id int, lang string) (tmdb.Movie, error) {
	m, err := w.TMDB.Movie(ctx, key, id, lang)
	if lang == w.lang {
		m.ID = w.id
	}
	return m, err
}

func TestImportRefusesAnAnswerAboutAnotherMovie(t *testing.T) {
	for _, c := range []struct {
		lang string
		id   int
	}{{"en", 0}, {"ru", 0}, {"ru", 157336}} {
		e := newEnv(t, true)
		e.svc.TMDB = wrongID{e.svc.TMDB, c.lang, c.id}
		if _, err := e.svc.Movie(context.Background(), e.user.ID, pid(129)); !errors.Is(err, tmdb.ErrUnavailable) {
			t.Fatalf("%+v: err = %v", c, err)
		}
		if _, err := e.svc.TitleID(context.Background(), pid(129)); !errors.Is(err, catalog.ErrNotFound) {
			t.Fatalf("%+v: saved anyway: %v", c, err)
		}
	}
}

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// An import keeps the credits of both languages, with the person shared between movies.
func TestImportStoresTheCredits(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	p, err := e.svc.Movie(ctx, e.user.ID, pid(157336))
	if err != nil || len(p.Credits) != 14+14 {
		t.Fatalf("credits: %d %v", len(p.Credits), err)
	}
	if p.Credits[0].Characters["ru"] != "Купер" || p.Credits[0].Names["en"] != "Matthew McConaughey" {
		t.Fatalf("first: %+v", p.Credits[0])
	}
	if d := catalog.Directors(p.Credits, "ru"); len(d) != 1 || d[0] != "Кристофер Нолан" {
		t.Fatalf("directors: %v", d)
	}
	// A movie in the catalog is read, not fetched: its credits come with it.
	before := tmdbfake.Requests.Load()
	if again, _ := e.svc.Movie(ctx, e.user.ID, pid(157336)); len(again.Credits) != len(p.Credits) || tmdbfake.Requests.Load() != before {
		t.Fatalf("second open: %d credits, %d requests", len(again.Credits), tmdbfake.Requests.Load()-before)
	}
	// The credits endpoint's rows: the same, no TMDB, no import for an unknown movie.
	if rows, err := e.svc.Credits(ctx, pid(157336)); err != nil || len(rows) != len(p.Credits) {
		t.Fatalf("Credits: %d %v", len(rows), err)
	}
	if _, err := e.svc.Credits(ctx, pid(129)); !errors.Is(err, catalog.ErrNotFound) || tmdbfake.Requests.Load() != before {
		t.Fatalf("not in the catalog: %v", err)
	}
	// Nolan is one person on two movies.
	inc, _ := e.svc.Movie(ctx, e.user.ID, pid(27205))
	var a, b string
	for _, r := range p.Credits {
		if r.Job == "Director" {
			a = r.PersonPub
		}
	}
	for _, r := range inc.Credits {
		if r.Job == "Director" {
			b = r.PersonPub
		}
	}
	if a == "" || a != b {
		t.Fatalf("director ids: %q / %q", a, b)
	}
}

func TestBackfillFillsMoviesThatHaveNoCredits(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	// Movies as an older server saved them: no credits. One of them TMDB doesn't know.
	var ids []int64
	for _, tmdbID := range []int{157336, 1, 129} {
		title, err := e.store.UpsertTitle(ctx, store.Title{Type: store.TitleTypeMovie, TMDBID: tmdbID, OriginalTitle: "Old",
			Texts: map[string]store.TitleText{"en": {Title: "Old"}}}, e.now)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, title.ID)
	}
	before := tmdbfake.Requests.Load()
	e.svc.BackfillCredits(ctx, 0, quietLog())
	for i, want := range []bool{true, false, true} {
		rows, err := e.store.CreditsOf(ctx, ids[i])
		if err != nil || (len(rows) > 0) != want {
			t.Errorf("movie %d: %d credits, %v", ids[i], len(rows), err)
		}
	}
	// One fetch per language for each movie TMDB knows (Interstellar also has a
	// collection, fetched per language), one failed fetch for the other, and
	// one more for the videos of Spirited Away in Japanese, its original language.
	if n := tmdbfake.Requests.Load() - before; n != 2+2+1+2+1 {
		t.Errorf("TMDB requests = %d, want 8", n)
	}
	// The import also refreshed the movie's own texts, and it is found by its director now.
	if hits, _ := e.svc.SearchLocal(ctx, e.user.ID, "nolan", catalog.SearchAll); len(hits) != 1 || hits[0].TMDBID != 157336 {
		t.Fatalf("search by director: %+v", hits)
	}
	// Run again: only the movie TMDB doesn't know is still without credits, and
	// it was tried already, so the hourly run asks TMDB nothing.
	before = tmdbfake.Requests.Load()
	e.svc.BackfillCredits(ctx, 0, quietLog())
	if n := tmdbfake.Requests.Load() - before; n != 0 {
		t.Errorf("second run: %d requests, want 0", n)
	}
}

func TestBackfillWithoutAKeyDoesNothing(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, false)
	title, err := e.store.UpsertTitle(ctx, store.Title{Type: store.TitleTypeMovie, TMDBID: 157336, OriginalTitle: "Old"}, e.now)
	if err != nil {
		t.Fatal(err)
	}
	before := tmdbfake.Requests.Load()
	var logs bytes.Buffer
	e.svc.BackfillCredits(ctx, 0, slog.New(slog.NewTextHandler(&logs, nil)))
	if rows, _ := e.store.CreditsOf(ctx, title.ID); len(rows) != 0 || tmdbfake.Requests.Load() != before || logs.Len() != 0 {
		t.Fatalf("no key: %d credits, %d requests, log %q", len(rows), tmdbfake.Requests.Load()-before, logs.String())
	}
}

func TestBackfillStopsWhenTheKeyIsRejected(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	e.setKey(t, tmdbfake.RejectedAPIKey, "api_key")
	for _, tmdbID := range []int{157336, 129} {
		if _, err := e.store.UpsertTitle(ctx, store.Title{Type: store.TitleTypeMovie, TMDBID: tmdbID, OriginalTitle: "Old"}, e.now); err != nil {
			t.Fatal(err)
		}
	}
	before := tmdbfake.Requests.Load()
	var logs bytes.Buffer
	e.svc.BackfillCredits(ctx, 0, slog.New(slog.NewTextHandler(&logs, nil)))
	if n := tmdbfake.Requests.Load() - before; n != 1 || !strings.Contains(logs.String(), "stopped") {
		t.Fatalf("%d requests, log %q", n, logs.String())
	}
}

// noCredits answers like TMDB without any credits, and counts the movie requests.
type noCredits struct {
	catalog.TMDB
	calls *int
}

func (n noCredits) Movie(ctx context.Context, key tmdb.Key, id int, lang string) (tmdb.Movie, error) {
	*n.calls++
	m, err := n.TMDB.Movie(ctx, key, id, lang)
	m.Credits.Cast, m.Credits.Crew = nil, nil
	return m, err
}

// A movie TMDB has no credits for is tried once, not again on every hourly run.
func TestBackfillTriesAMovieWithoutCreditsOnce(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	calls := 0
	e.svc.TMDB = noCredits{e.svc.TMDB, &calls}
	if _, err := e.svc.Movie(ctx, e.user.ID, pid(129)); err != nil {
		t.Fatal(err)
	}
	calls = 0
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	e.svc.BackfillCredits(ctx, 0, log)
	first := calls
	e.svc.BackfillCredits(ctx, 0, log)
	if first == 0 || calls != first {
		t.Fatalf("TMDB calls: %d in the first run, %d after the second", first, calls)
	}
}
