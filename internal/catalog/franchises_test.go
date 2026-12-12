package catalog_test

import (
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
	in, err := e.svc.Movie(ctx, e.account.ID, pid(27205))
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

	alone, err := e.svc.Movie(ctx, e.account.ID, pid(129))
	if err != nil || alone.FranchiseIn("en") != nil {
		t.Fatalf("a movie without a collection: %+v %v", alone.FranchiseIn("en"), err)
	}

	// The page of a franchise never calls TMDB and counts the user's movies.
	if _, _, _, err := e.svc.Add(ctx, e.account.ID, pid(27205), store.StatusCompleted); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := e.svc.Add(ctx, e.account.ID, pid(157336), store.StatusPlanning); err != nil {
		t.Fatal(err)
	}
	before := tmdbfake.Requests.Load()
	page, err := e.svc.Franchise(ctx, e.account.ID, franchisePid(), "ru")
	if err != nil || tmdbfake.Requests.Load() != before {
		t.Fatalf("%v, %d requests", err, tmdbfake.Requests.Load()-before)
	}
	if page.InLibrary != 2 || page.Completed != 1 || page.Parts[0].Entry == nil || page.Parts[0].Entry.Status != store.StatusCompleted ||
		page.Parts[1].Entry == nil || page.Parts[1].Entry.Status != store.StatusPlanning || page.Parts[2].Entry != nil || page.Parts[2].InCatalog {
		t.Fatalf("counts: %d in list, %d completed, %+v", page.InLibrary, page.Completed, page.Parts)
	}
}

func TestFranchiseIsNotFoundForWhatIsNotOne(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	if _, err := e.svc.Movie(ctx, e.account.ID, pid(27205)); err != nil {
		t.Fatal(err)
	}
	other := publicid.MustFor(publicid.TMDBCollection, 1) // a collection nobody imported
	for _, id := range []string{"", "nothing", pid(27205), publicid.MustFor(publicid.TMDBPerson, tmdbfake.CollectionID), other} {
		before := tmdbfake.Requests.Load()
		if _, err := e.svc.Franchise(ctx, e.account.ID, id, "en"); !errors.Is(err, catalog.ErrNotFound) {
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

// The movie is saved though its collection can't be fetched; its next
// refresh brings the franchise.
func TestAFailedCollectionDoesNotFailTheImport(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	real := e.svc.TMDB
	e.svc.TMDB = failingCollections{TMDB: real, err: tmdb.ErrUnavailable}
	p, err := e.svc.Movie(ctx, e.account.ID, pid(27205))
	if err != nil || p.FranchiseIn("en") != nil {
		t.Fatalf("import: %v, franchise %+v", err, p.FranchiseIn("en"))
	}
	e.svc.TMDB = real
	if _, err := e.svc.RefreshNow(ctx, pid(27205)); err != nil {
		t.Fatal(err)
	}
	again, err := e.svc.Movie(ctx, e.account.ID, pid(27205))
	if err != nil || again.FranchiseIn("en") == nil || len(again.FranchiseIn("en").Parts) != 5 {
		t.Fatalf("after the refresh: %+v %v", again.FranchiseIn("en"), err)
	}
}
