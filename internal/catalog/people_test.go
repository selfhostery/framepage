package catalog_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"framepage/internal/catalog"
	"framepage/internal/publicid"
	"framepage/internal/store"
	"framepage/internal/tmdb"
	"framepage/internal/tmdb/tmdbfake"
)

func personID(tmdbID int) string { return publicid.MustFor(publicid.TMDBPerson, tmdbID) }

const (
	nolanID = 525
	caineID = 3895
)

func TestPersonIsImportedOnceThenReadLocally(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	before := tmdbfake.Requests.Load()
	p, err := e.svc.Person(ctx, e.account.ID, personID(nolanID), "ru")
	if err != nil {
		t.Fatal(err)
	}
	// One request per catalog language.
	if got := tmdbfake.Requests.Load() - before; got != int64(len(catalog.Languages)) {
		t.Fatalf("import made %d requests", got)
	}
	if p.Name != "Кристофер Нолан" || p.OriginalName != "Christopher Nolan" || p.Person.Birthday != "1970-07-30" || p.Person.DetailsAt == nil {
		t.Fatalf("person: %+v", p)
	}
	en, err := e.svc.Person(ctx, e.account.ID, personID(nolanID), "en")
	if err != nil || en.Name != "Christopher Nolan" || en.OriginalName != "" {
		t.Fatalf("en: %+v %v", en, err)
	}
	if tmdbfake.Requests.Load()-before != int64(len(catalog.Languages)) {
		t.Fatal("the second open called TMDB")
	}
	// Even without a key: the details are ours now.
	offline := &catalog.Service{Store: e.store, Secrets: e.box, Now: e.svc.Now}
	if _, err := offline.Person(ctx, e.account.ID, personID(nolanID), "en"); err != nil {
		t.Fatal(err)
	}
}

func TestPersonKnownOnlyFromCreditsIsImportedOnTheFirstOpen(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	if _, err := e.svc.Movie(ctx, e.account.ID, publicid.MustFor(publicid.TMDBMovie, 157336)); err != nil {
		t.Fatal(err)
	}
	p, err := e.store.PersonByPublicID(ctx, personID(nolanID))
	if err != nil || p.DetailsAt != nil {
		t.Fatalf("from credits: %+v %v", p, err)
	}
	before := tmdbfake.Requests.Load()
	if _, err := e.svc.Person(ctx, e.account.ID, personID(nolanID), "en"); err != nil {
		t.Fatal(err)
	}
	if tmdbfake.Requests.Load() == before {
		t.Fatal("a person without details must be imported")
	}
	p, _ = e.store.PersonByPublicID(ctx, personID(nolanID))
	if p.DetailsAt == nil || len(p.Filmography["ru"]) == 0 || p.Texts["ru"].Name != "Кристофер Нолан" {
		t.Fatalf("after import: %+v", p)
	}
}

func TestPersonNotFoundAndErrors(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	for _, id := range []string{"nonsense", publicid.MustFor(publicid.TMDBMovie, nolanID), personID(1)} {
		if _, err := e.svc.Person(ctx, e.account.ID, id, "en"); !errors.Is(err, catalog.ErrNotFound) {
			t.Fatalf("%q: %v", id, err)
		}
	}
	noKey := newEnv(t, false)
	if _, err := noKey.svc.Person(ctx, noKey.account.ID, personID(nolanID), "en"); !errors.Is(err, catalog.ErrNoKey) {
		t.Fatalf("no key: %v", err)
	}
	e.setKey(t, tmdbfake.BrokenAPIKey, "api_key")
	if _, err := e.svc.Person(ctx, e.account.ID, personID(nolanID), "en"); !errors.Is(err, tmdb.ErrUnavailable) {
		t.Fatalf("TMDB down: %v", err)
	}
	if _, err := e.store.PersonByPublicID(ctx, personID(nolanID)); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("a failed import must save nothing")
	}
}

func TestPeopleOpenedAtOnceShareOneImport(t *testing.T) {
	e := newEnv(t, true)
	before := tmdbfake.Requests.Load()
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := e.svc.Person(context.Background(), e.account.ID, personID(caineID), "en"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got := tmdbfake.Requests.Load() - before; got != int64(len(catalog.Languages)) {
		t.Fatalf("%d requests for one person", got)
	}
}

func groupOf(p catalog.PersonPage, job string) *catalog.FilmographyGroup {
	for i := range p.Groups {
		if p.Groups[i].Job == job {
			return &p.Groups[i]
		}
	}
	return nil
}

func TestFilmographyIsGroupedByJobNewestFirst(t *testing.T) {
	e := newEnv(t, true)
	p, err := e.svc.Person(context.Background(), e.account.ID, personID(nolanID), "en")
	if err != nil {
		t.Fatal(err)
	}
	var jobs []string
	for _, g := range p.Groups {
		jobs = append(jobs, g.Job)
	}
	want := []string{"Director", "Screenplay", "Producer", "Executive Producer"}
	if len(jobs) != len(want) {
		t.Fatalf("groups: %v", jobs)
	}
	for i := range want {
		if jobs[i] != want[i] {
			t.Fatalf("groups: %v, want %v", jobs, want)
		}
	}
	titles := func(g *catalog.FilmographyGroup) []string {
		var out []string
		for _, it := range g.Items {
			out = append(out, it.Movie.Title)
		}
		return out
	}
	// Newest first, the movie with no date last.
	dir := titles(groupOf(p, "Director"))
	wantDir := []string{"Oppenheimer", "Interstellar", "Inception", "The Dark Knight", "Following", "Untitled Christopher Nolan Project"}
	if len(dir) != len(wantDir) {
		t.Fatalf("director: %v", dir)
	}
	for i := range wantDir {
		if dir[i] != wantDir[i] {
			t.Fatalf("director: %v, want %v", dir, wantDir)
		}
	}
	if last := groupOf(p, "Director").Items[5].Movie; last.Year != nil {
		t.Fatalf("undated movie has a year: %+v", last)
	}
	// Screenplay and Writer are one group; Following has both jobs and is listed once.
	sp := groupOf(p, "Screenplay")
	var following *catalog.FilmographyItem
	for i, it := range sp.Items {
		if it.Movie.Title == "Following" {
			following = &sp.Items[i]
		}
	}
	if following == nil || len(following.Jobs) != 2 || following.Jobs[0] != "Screenplay" || following.Jobs[1] != "Writer" || len(sp.Items) != 5 {
		t.Fatalf("screenplay group: %+v", sp.Items)
	}
	if g := groupOf(p, "Writer"); g != nil {
		t.Fatal("Writer is part of the Screenplay group")
	}
	if groupOf(p, "Actor") != nil {
		t.Fatal("Nolan has no acting")
	}
}

func TestActingComesFirstAndRolesOfOneMovieAreJoined(t *testing.T) {
	e := newEnv(t, true)
	p, err := e.svc.Person(context.Background(), e.account.ID, personID(caineID), "ru")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Groups) != 1 || p.Groups[0].Job != "Actor" || p.Groups[0].Department != "Acting" {
		t.Fatalf("groups: %+v", p.Groups)
	}
	var prestige *catalog.FilmographyItem
	for i, it := range p.Groups[0].Items {
		if it.Movie.Title == "Престиж" {
			prestige = &p.Groups[0].Items[i]
		}
	}
	if len(p.Groups[0].Items) != 5 || prestige == nil || prestige.Character != "Катер / Рассказчик" || len(prestige.Jobs) != 0 {
		t.Fatalf("acting: %+v", p.Groups[0].Items)
	}
	// No Russian biography on TMDB: the English one is shown.
	if p.Biography != "Michael Caine is a made-up biography for the tests." {
		t.Fatalf("biography: %q", p.Biography)
	}
}

func TestFilmographyKnowsTheCatalogAndTheUsersLibrary(t *testing.T) {
	e := newEnv(t, true)
	ctx := context.Background()
	// Interstellar is in the library (completed), Inception only in the catalog.
	if _, _, _, err := e.svc.Add(ctx, e.account.ID, publicid.MustFor(publicid.TMDBMovie, 157336), store.StatusCompleted); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Movie(ctx, e.account.ID, publicid.MustFor(publicid.TMDBMovie, 27205)); err != nil {
		t.Fatal(err)
	}
	other, err := e.store.CreateAccount(ctx, "other@example.com", "hash", store.RoleUser)
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.svc.Person(ctx, e.account.ID, personID(nolanID), "en")
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range groupOf(p, "Director").Items {
		switch it.Movie.Title {
		case "Interstellar":
			if it.Movie.Entry == nil || it.Movie.Entry.Status != store.StatusCompleted {
				t.Fatalf("Interstellar: %+v", it.Movie)
			}
		default:
			if it.Movie.Entry != nil {
				t.Fatalf("%s must have no entry: %+v", it.Movie.Title, it.Movie.Entry)
			}
		}
		// Every movie has its public id, in the catalog or not.
		k, _, ok := publicid.Parse(it.Movie.PublicID)
		if !ok || k != publicid.TMDBMovie {
			t.Fatalf("%s: id %q", it.Movie.Title, it.Movie.PublicID)
		}
	}
	if p.MyTotal != 1 || p.MyCompleted != 1 {
		t.Fatalf("my library: %d / %d", p.MyTotal, p.MyCompleted)
	}
	// Someone else's list is not mine.
	op, err := e.svc.Person(ctx, other.ID, personID(nolanID), "en")
	if err != nil || op.MyTotal != 0 || groupOf(op, "Director").Items[1].Movie.Entry != nil {
		t.Fatalf("other user: %+v %v", op.MyTotal, err)
	}
}
