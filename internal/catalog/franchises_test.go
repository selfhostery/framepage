package catalog_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"framepage/internal/catalog"
	"framepage/internal/publicid"
	"framepage/internal/store"
	"framepage/internal/tmdb"
	"framepage/internal/tmdb/tmdbfake"
)

func franchisePid() string {
	return publicid.MustFor(publicid.TMDBCollection, tmdbfake.CollectionID)
}

func partIDs(parts []catalog.FranchisePartView) []string {
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = p.Title
	}
	return out
}

// A movie of a collection brings the franchise with it; a movie of none is
// marked as looked up; the franchise page reads the database only.
func TestImportStoresTheFranchise(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	in, err := e.svc.Movie(ctx, e.user.ID, pid(27205))
	if err != nil {
		t.Fatal(err)
	}
	fr := in.FranchiseIn("en")
	if fr == nil || fr.Name != "Stargazers Collection" || fr.Franchise.PublicID != franchisePid() || fr.Overview == "" ||
		fr.Franchise.PosterPath != "/stargazers.jpg" || fr.Franchise.BackdropPath != "/stargazers-bg.jpg" {
		t.Fatalf("franchise: %+v", fr)
	}
	// Release order, the movie without a date last; the parts the catalog doesn't have are listed too.
	want := []string{"Inception", "Interstellar", "Arrival", "Stargazers: Beyond", "Stargazers: Untitled"}
	if got := partIDs(fr.Parts); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("parts = %v, want %v", got, want)
	}
	if p := fr.Parts[0]; !p.InCatalog || p.PublicID != pid(27205) || p.Year == nil || *p.Year != 2010 || p.PosterPath != "/inception.jpg" || p.OriginalTitle != "Inception" {
		t.Fatalf("first part: %+v", p)
	}
	if p := fr.Parts[3]; p.InCatalog || p.Entry != nil || p.PublicID != pid(tmdbfake.BeyondID) {
		t.Fatalf("a part outside the catalog: %+v", p)
	}
	if p := fr.Parts[4]; p.Year != nil || p.ReleaseDate != "" {
		t.Fatalf("undated part: %+v", p)
	}
	if ru := in.FranchiseIn("ru"); ru.Name != "Звездочёты: Коллекция" || ru.Parts[0].Title != "Начало" {
		t.Fatalf("ru: %+v", ru)
	}

	alone, err := e.svc.Movie(ctx, e.user.ID, pid(129))
	if err != nil || alone.FranchiseIn("en") != nil {
		t.Fatalf("a movie without a collection: %+v %v", alone.FranchiseIn("en"), err)
	}
	if _, ok, _ := e.store.NextWithoutFranchiseCheck(ctx, 0); ok {
		t.Fatal("both movies were looked up at import")
	}

	// The page of a franchise never calls TMDB and counts the user's movies.
	if _, _, _, err := e.svc.Add(ctx, e.user.ID, pid(27205), store.StatusCompleted); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := e.svc.Add(ctx, e.user.ID, pid(157336), store.StatusPlanning); err != nil {
		t.Fatal(err)
	}
	before := tmdbfake.Requests.Load()
	page, err := e.svc.Franchise(ctx, e.user.ID, franchisePid(), "ru")
	if err != nil || tmdbfake.Requests.Load() != before {
		t.Fatalf("%v, %d requests", err, tmdbfake.Requests.Load()-before)
	}
	if page.InList != 2 || page.Completed != 1 || page.Parts[0].Entry == nil || page.Parts[0].Entry.Status != store.StatusCompleted ||
		page.Parts[1].Entry == nil || page.Parts[1].Entry.Status != store.StatusPlanning || page.Parts[2].Entry != nil || page.Parts[2].InCatalog {
		t.Fatalf("counts: %d in list, %d completed, %+v", page.InList, page.Completed, page.Parts)
	}
}

func TestFranchiseIsNotFoundForWhatIsNotOne(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	if _, err := e.svc.Movie(ctx, e.user.ID, pid(27205)); err != nil {
		t.Fatal(err)
	}
	other := publicid.MustFor(publicid.TMDBCollection, 1) // a collection nobody imported
	for _, id := range []string{"", "nothing", pid(27205), publicid.MustFor(publicid.TMDBPerson, tmdbfake.CollectionID), other} {
		before := tmdbfake.Requests.Load()
		if _, err := e.svc.Franchise(ctx, e.user.ID, id, "en"); !errors.Is(err, catalog.ErrNotFound) {
			t.Errorf("Franchise(%q) = %v, want ErrNotFound", id, err)
		}
		if tmdbfake.Requests.Load() != before {
			t.Errorf("Franchise(%q) called TMDB", id)
		}
	}
}

// failingCollections answers every collection request with an error.
type failingCollections struct {
	catalog.TMDB
	err error
}

func (f failingCollections) Collection(context.Context, tmdb.Key, int, string) (tmdb.Collection, error) {
	return tmdb.Collection{}, f.err
}

// The movie is saved though its collection can't be fetched; the backfill
// then finds it again.
func TestAFailedCollectionDoesNotFailTheImport(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	real := e.svc.TMDB
	e.svc.TMDB = failingCollections{TMDB: real, err: tmdb.ErrUnavailable}
	p, err := e.svc.Movie(ctx, e.user.ID, pid(27205))
	if err != nil || p.FranchiseIn("en") != nil {
		t.Fatalf("import: %v, franchise %+v", err, p.FranchiseIn("en"))
	}
	if ref, ok, _ := e.store.NextWithoutFranchiseCheck(ctx, 0); !ok || ref.TMDBID != 27205 {
		t.Fatalf("the movie should still wait for its franchise: %+v %v", ref, ok)
	}
	e.svc.TMDB = real
	e.svc.BackfillFranchises(ctx, 0, quietLog())
	again, err := e.svc.Movie(ctx, e.user.ID, pid(27205))
	if err != nil || again.FranchiseIn("en") == nil || len(again.FranchiseIn("en").Parts) != 5 {
		t.Fatalf("after the backfill: %+v %v", again.FranchiseIn("en"), err)
	}
}

func TestBackfillLooksUpTheFranchiseOfOlderMovies(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	// Movies as an older server saved them (never looked up); TMDB doesn't know one.
	ids := map[int]int64{}
	for _, tmdbID := range []int{157336, 1, 129} {
		title, err := e.store.UpsertTitle(ctx, store.Title{Type: store.TitleTypeMovie, TMDBID: tmdbID, OriginalTitle: "Old",
			Texts: map[string]store.TitleText{"en": {Title: "Old"}}}, e.now)
		if err != nil {
			t.Fatal(err)
		}
		ids[tmdbID] = title.ID
	}
	before := tmdbfake.Requests.Load()
	var logs bytes.Buffer
	e.svc.BackfillFranchises(ctx, 0, logTo(&logs))
	// Interstellar: the movie and the collection in both languages; the unknown
	// movie: one failed request; Spirited Away: the movie only.
	if n := tmdbfake.Requests.Load() - before; n != 3+1+1 {
		t.Errorf("TMDB requests = %d, want 5", n)
	}
	if f, err := e.store.FranchiseOfTitle(ctx, ids[157336]); err != nil || f == nil || f.TMDBID != tmdbfake.CollectionID || len(f.Texts) != 2 {
		t.Fatalf("Interstellar: %+v %v", f, err)
	}
	if f, err := e.store.FranchiseOfTitle(ctx, ids[129]); err != nil || f != nil {
		t.Fatalf("Spirited Away: %+v %v", f, err)
	}
	if ref, ok, _ := e.store.NextWithoutFranchiseCheck(ctx, 0); !ok || ref.TMDBID != 1 {
		t.Fatalf("only the movie TMDB doesn't know is left: %+v %v", ref, ok)
	}
	if !strings.Contains(logs.String(), "franchise backfill") {
		t.Fatalf("log: %q", logs.String())
	}
	// It was tried: the hourly run asks TMDB nothing.
	before = tmdbfake.Requests.Load()
	e.svc.BackfillFranchises(ctx, 0, quietLog())
	if n := tmdbfake.Requests.Load() - before; n != 0 {
		t.Errorf("second run: %d requests, want 0", n)
	}
}

func TestFranchiseBackfillWithoutAKeyDoesNothingAndStopsWhenTMDBIsInTrouble(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, false)
	for _, tmdbID := range []int{157336, 129} {
		if _, err := e.store.UpsertTitle(ctx, store.Title{Type: store.TitleTypeMovie, TMDBID: tmdbID, OriginalTitle: "Old"}, e.now); err != nil {
			t.Fatal(err)
		}
	}
	before := tmdbfake.Requests.Load()
	e.svc.BackfillFranchises(ctx, 0, quietLog())
	if tmdbfake.Requests.Load() != before {
		t.Fatal("no key: TMDB was called")
	}
	e.setKey(t, tmdbfake.BusyAPIKey, "api_key")
	var logs bytes.Buffer
	e.svc.BackfillFranchises(ctx, 0, logTo(&logs))
	if n := tmdbfake.Requests.Load() - before; n != 1 || !strings.Contains(logs.String(), "stopped") {
		t.Fatalf("%d requests, log %q", n, logs.String())
	}
	// Not marked as tried: with a working key the next run does it.
	e.setKey(t, tmdbfake.ValidToken, "token")
	e.svc.BackfillFranchises(ctx, 0, quietLog())
	if _, ok, _ := e.store.NextWithoutFranchiseCheck(ctx, 0); ok {
		t.Fatal("movies are still not looked up")
	}
}
