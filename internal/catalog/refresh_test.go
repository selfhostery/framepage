package catalog_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"framepage/internal/catalog"
	"framepage/internal/publicid"
	"framepage/internal/store"
	"framepage/internal/tmdb"
	"framepage/internal/tmdb/tmdbfake"
)

func seriesPid(tmdbID int) string { return publicid.MustFor(publicid.TMDBSeries, tmdbID) }

func TestRefreshInterval(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	series := func(status, last, next string) *store.SeriesInfo {
		return &store.SeriesInfo{Status: status, LastAirDate: last, NextAirDate: next}
	}
	for _, c := range []struct {
		name   string
		typ    string
		date   string
		series *store.SeriesInfo
		want   time.Duration
	}{
		{"movie out last week", store.TitleTypeMovie, "2026-11-30", nil, catalog.RefreshDaily},
		{"movie out in two months", store.TitleTypeMovie, "2027-02-07", nil, catalog.RefreshDaily},
		{"movie out three months ago", store.TitleTypeMovie, "2026-09-09", nil, catalog.RefreshDaily},
		{"movie out four months ago", store.TitleTypeMovie, "2026-08-07", nil, catalog.RefreshWeekly},
		{"movie out in half a year", store.TitleTypeMovie, "2027-06-01", nil, catalog.RefreshWeekly},
		{"movie with no date", store.TitleTypeMovie, "", nil, catalog.RefreshWeekly},
		{"movie with a broken date", store.TitleTypeMovie, "2026", nil, catalog.RefreshWeekly},
		{"movie out eleven months ago", store.TitleTypeMovie, "2026-01-10", nil, catalog.RefreshWeekly},
		{"movie out two years ago", store.TitleTypeMovie, "2024-12-01", nil, catalog.RefreshMonthly},
		{"series on the air", store.TitleTypeSeries, "2020-01-01", series("Returning Series", "2026-12-01", "2026-12-08"), catalog.RefreshDaily},
		{"series whose next episode is near", store.TitleTypeSeries, "2020-01-01", series("Returning Series", "2025-05-01", "2026-12-20"), catalog.RefreshDaily},
		{"series whose next date has passed", store.TitleTypeSeries, "2020-01-01", series("Returning Series", "2025-05-01", "2026-12-01"), catalog.RefreshDaily},
		{"series between seasons", store.TitleTypeSeries, "2020-01-01", series("Returning Series", "2025-05-01", "2027-04-01"), catalog.RefreshWeekly},
		{"announced series", store.TitleTypeSeries, "", series("Planned", "", ""), catalog.RefreshWeekly},
		{"series that ended", store.TitleTypeSeries, "2020-01-01", series("Ended", "2026-12-01", ""), catalog.RefreshMonthly},
		{"canceled series", store.TitleTypeSeries, "2020-01-01", series("Canceled", "2021-01-01", ""), catalog.RefreshMonthly},
	} {
		if got := catalog.RefreshInterval(c.typ, c.date, c.series, now); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestTheImportSetsTheNextRefresh(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	m, err := e.svc.Movie(ctx, e.account.ID, pid(157336)) // 2014: monthly
	if err != nil || !m.Title.RefreshDueAt.Equal(e.now.Add(catalog.RefreshMonthly)) {
		t.Fatalf("movie: %v %v", m.Title.RefreshDueAt, err)
	}
	s, err := e.svc.Series(ctx, e.account.ID, seriesPid(95396)) // returning, last episode in 2025: weekly
	if err != nil || !s.Title.RefreshDueAt.Equal(e.now.Add(catalog.RefreshWeekly)) {
		t.Fatalf("series: %v %v", s.Title.RefreshDueAt, err)
	}
}

// oldTitles saves titles as an older server did: no credits, facts, videos
// or franchise, and due at once.
func oldTitles(t *testing.T, e *env, typ string, tmdbIDs ...int) []store.Title {
	t.Helper()
	var out []store.Title
	for i, id := range tmdbIDs {
		saved, err := e.store.UpsertTitle(context.Background(), store.Title{Type: typ, TMDBID: id, OriginalTitle: "Old",
			Texts: map[string]store.TitleText{"en": {Title: "Old"}}, RefreshDueAt: e.now.Add(-time.Duration(len(tmdbIDs)-i) * time.Hour)}, e.now)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, saved)
	}
	return out
}

func TestARoundRefreshesWhatIsDueAndFillsInOlderTitles(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	movies := oldTitles(t, e, store.TitleTypeMovie, 157336, 1, 129)
	shows := oldTitles(t, e, store.TitleTypeSeries, 95396)
	before := tmdbfake.Requests.Load()
	var logs bytes.Buffer
	e.svc.RefreshRound(ctx, 0, logTo(&logs))
	// Interstellar: the movie and its collection in the three languages; the
	// unknown movie: one failed request; Spirited Away: the three languages and
	// its Japanese videos; Severance: one request per language and one per
	// season and language for the seasons' people.
	if n := tmdbfake.Requests.Load() - before; n != 6+1+4+3+3*3 {
		t.Errorf("TMDB requests = %d, want 23", n)
	}
	inter, err := e.store.TitleByID(ctx, movies[0].ID)
	if err != nil || inter.OriginalTitle != "Interstellar" || !inter.FactsChecked || inter.RefreshError != "" ||
		!inter.RefreshedAt.Equal(e.now) || !inter.RefreshDueAt.Equal(e.now.Add(catalog.RefreshMonthly)) {
		t.Fatalf("Interstellar: %+v %v", inter, err)
	}
	if rows, _ := e.store.CreditsOf(ctx, inter.ID); len(rows) == 0 {
		t.Error("credits were not filled in")
	}
	if vids, _ := e.store.VideosOf(ctx, inter.ID); len(vids) == 0 {
		t.Error("videos were not filled in")
	}
	if f, _ := e.store.FranchiseOfTitle(ctx, inter.ID); f == nil || f.TMDBID != tmdbfake.CollectionID {
		t.Errorf("franchise: %+v", f)
	}
	// TMDB doesn't know movie 1: the old data stays, the error is kept and it
	// is tried again at its usual interval (no release date: weekly).
	lost, err := e.store.TitleByID(ctx, movies[1].ID)
	if err != nil || lost.OriginalTitle != "Old" || lost.RefreshError != store.RefreshNotFound || lost.RefreshFailedAt == nil ||
		!lost.RefreshDueAt.Equal(e.now.Add(catalog.RefreshWeekly)) {
		t.Fatalf("lost: %+v %v", lost, err)
	}
	if eps, err := e.store.EpisodesOf(ctx, shows[0].ID, 1); err != nil || len(eps) != 3 {
		t.Fatalf("series episodes: %d %v", len(eps), err)
	}
	st, err := e.svc.RefreshStatus(ctx)
	if err != nil || !st.KeySet || st.Running || st.DueNow != 0 || st.Failed != 1 || st.LastRound == nil ||
		st.LastRound.Refreshed != 3 || st.LastRound.Failed != 1 || st.LastRound.StoppedBy != "" || st.LastRound.FinishedAt == nil {
		t.Fatalf("status: %+v %+v %v", st, st.LastRound, err)
	}
	if !strings.Contains(logs.String(), "refreshed=3") {
		t.Errorf("log: %q", logs.String())
	}
	// Nothing is due any more: the next round asks TMDB nothing and keeps the
	// last round that did something.
	before = tmdbfake.Requests.Load()
	e.svc.RefreshRound(ctx, 0, quietLog())
	if n := tmdbfake.Requests.Load() - before; n != 0 {
		t.Errorf("second round: %d requests", n)
	}
	if st, _ := e.svc.RefreshStatus(ctx); st.LastRound == nil || st.LastRound.Refreshed != 3 {
		t.Fatalf("last round: %+v", st.LastRound)
	}
}

func TestARoundWithoutAKeyDoesNothing(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, false)
	oldTitles(t, e, store.TitleTypeMovie, 157336)
	before := tmdbfake.Requests.Load()
	var logs bytes.Buffer
	e.svc.RefreshRound(ctx, 0, logTo(&logs))
	st, err := e.svc.RefreshStatus(ctx)
	if tmdbfake.Requests.Load() != before || logs.Len() != 0 || err != nil || st.KeySet || st.LastRound != nil || st.DueNow != 1 {
		t.Fatalf("no key: %d requests, log %q, status %+v %v", tmdbfake.Requests.Load()-before, logs.String(), st, err)
	}
}

// TMDB-wide trouble stops the round at the first title; it stays due.
func TestARoundStopsWhenTMDBIsInTrouble(t *testing.T) {
	for _, c := range []struct {
		key, format, code string
	}{
		{tmdbfake.BusyAPIKey, "api_key", catalog.RefreshStopRateLimited},
		{tmdbfake.RejectedAPIKey, "api_key", catalog.RefreshStopKeyRejected},
	} {
		ctx := context.Background()
		e := newEnv(t, true)
		e.setKey(t, c.key, c.format)
		oldTitles(t, e, store.TitleTypeMovie, 157336, 129)
		before := tmdbfake.Requests.Load()
		var logs bytes.Buffer
		e.svc.RefreshRound(ctx, 0, logTo(&logs))
		st, err := e.svc.RefreshStatus(ctx)
		if n := tmdbfake.Requests.Load() - before; n != 1 || err != nil || st.DueNow != 2 || st.Failed != 0 ||
			st.LastRound == nil || st.LastRound.StoppedBy != c.code || st.LastRound.Refreshed != 0 || st.LastRound.Failed != 0 {
			t.Fatalf("%s: %d requests, status %+v %+v %v", c.code, n, st, st.LastRound, err)
		}
		if !strings.Contains(logs.String(), "stopped") {
			t.Fatalf("%s: log %q", c.code, logs.String())
		}
	}
}

// A refresh that saved the title but couldn't fetch a part of it (the
// franchise, videos in the original language) because TMDB is in trouble
// keeps it due and stops the round; the next round brings the rest. A first
// open takes the same title as imported.
func TestARefreshMissingAPartKeepsTheTitleDue(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	real := e.svc.TMDB
	movies := oldTitles(t, e, store.TitleTypeMovie, 157336, 129)
	e.svc.TMDB = failingCollections{TMDB: real, err: tmdb.ErrUnavailable}
	e.svc.RefreshRound(ctx, 0, quietLog())
	inter, err := e.store.TitleByID(ctx, movies[0].ID)
	if err != nil || inter.OriginalTitle != "Interstellar" || inter.RefreshDueAt.After(e.now) || inter.RefreshError != "" {
		t.Fatalf("saved and still due: %+v %v", inter, err)
	}
	st, _ := e.svc.RefreshStatus(ctx)
	if st.LastRound == nil || st.LastRound.StoppedBy != catalog.RefreshStopUnavailable || st.DueNow != 2 {
		t.Fatalf("status: %+v %+v", st, st.LastRound)
	}
	e.svc.TMDB = real
	e.svc.RefreshRound(ctx, 0, quietLog())
	if f, _ := e.store.FranchiseOfTitle(ctx, movies[0].ID); f == nil {
		t.Fatal("the next round brings the franchise")
	}
	if st, _ := e.svc.RefreshStatus(ctx); st.DueNow != 0 {
		t.Fatalf("still due: %+v", st)
	}

	// Lupin's videos in French fail (the fake's TMDB is down for them): the
	// first open shows it, a refresh keeps it due.
	if _, err := e.svc.Series(ctx, e.account.ID, seriesPid(61)); err != nil {
		t.Fatalf("first open: %v", err)
	}
	if _, err := e.svc.RefreshNow(ctx, seriesPid(61)); !errors.Is(err, tmdb.ErrUnavailable) {
		t.Fatalf("refresh: %v", err)
	}
	lupin, err := e.store.TitleByPublicID(ctx, seriesPid(61))
	if err != nil || lupin.RefreshDueAt.After(e.now) {
		t.Fatalf("lupin: %v %v", lupin.RefreshDueAt, err)
	}
}

// blockingTMDB holds the answer about one movie until released.
type blockingTMDB struct {
	catalog.TMDB
	id      int
	reached chan struct{}
	release chan struct{}
}

func (b blockingTMDB) Movie(ctx context.Context, key tmdb.Key, id int, lang string) (tmdb.Movie, error) {
	if id == b.id && lang == "ru" {
		close(b.reached)
		<-b.release
	}
	return b.TMDB.Movie(ctx, key, id, lang)
}

// While a round runs, the status shows what it has done so far.
func TestTheStatusShowsARunningRound(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	oldTitles(t, e, store.TitleTypeMovie, 157336, 27205)
	b := blockingTMDB{TMDB: e.svc.TMDB, id: 27205, reached: make(chan struct{}), release: make(chan struct{})}
	e.svc.TMDB = b
	done := make(chan struct{})
	go func() {
		defer close(done)
		e.svc.RefreshRound(ctx, 0, quietLog())
	}()
	<-b.reached
	st, err := e.svc.RefreshStatus(ctx)
	if err != nil || !st.Running || st.LastRound == nil || st.LastRound.Refreshed != 1 || st.LastRound.FinishedAt != nil {
		t.Fatalf("running: %+v %+v %v", st, st.LastRound, err)
	}
	close(b.release)
	<-done
	if st, _ := e.svc.RefreshStatus(ctx); st.Running || st.LastRound.Refreshed != 2 || st.LastRound.FinishedAt == nil {
		t.Fatalf("done: %+v %+v", st, st.LastRound)
	}
}

// recordingTMDB notes the movies it is asked for, in order.
type recordingTMDB struct {
	catalog.TMDB
	mu  *sync.Mutex
	ids *[]int
}

func (r recordingTMDB) Movie(ctx context.Context, key tmdb.Key, id int, lang string) (tmdb.Movie, error) {
	r.mu.Lock()
	if n := len(*r.ids); n == 0 || (*r.ids)[n-1] != id {
		*r.ids = append(*r.ids, id)
	}
	r.mu.Unlock()
	return r.TMDB.Movie(ctx, key, id, lang)
}

// Opening a title whose refresh is overdue puts it first in the queue; the
// page itself shows the saved data and asks TMDB nothing.
func TestOpeningAnOverdueTitleMovesItFirst(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	var asked []int
	e.svc.TMDB = recordingTMDB{TMDB: e.svc.TMDB, mu: &sync.Mutex{}, ids: &asked}
	oldTitles(t, e, store.TitleTypeMovie, 157336, 27205, 129) // due in this order
	p, err := e.svc.Movie(ctx, e.account.ID, pid(129))
	if err != nil || p.Title.OriginalTitle != "Old" || len(asked) != 0 {
		t.Fatalf("open: %q %v, asked %v", p.Title.OriginalTitle, err, asked)
	}
	e.svc.RefreshRound(ctx, 0, quietLog())
	if len(asked) != 3 || asked[0] != 129 || asked[1] != 157336 || asked[2] != 27205 {
		t.Fatalf("order: %v", asked)
	}
	// A title that is not due is not moved: opening it changes nothing.
	asked = asked[:0]
	if _, err := e.svc.Movie(ctx, e.account.ID, pid(129)); err != nil {
		t.Fatal(err)
	}
	e.svc.RefreshRound(ctx, 0, quietLog())
	if len(asked) != 0 {
		t.Fatalf("refreshed again: %v", asked)
	}
}

// A title opened during the pause between two titles is the very next one.
func TestATitleOpenedDuringThePauseIsNext(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	var mu sync.Mutex
	var asked []int
	e.svc.TMDB = recordingTMDB{TMDB: e.svc.TMDB, mu: &mu, ids: &asked}
	oldTitles(t, e, store.TitleTypeMovie, 157336, 27205, 129) // due in this order
	done := make(chan struct{})
	go func() {
		defer close(done)
		e.svc.RefreshRound(ctx, 500*time.Millisecond, quietLog())
	}()
	waitFor(t, func() bool { mu.Lock(); defer mu.Unlock(); return len(asked) > 0 })
	if _, err := e.svc.Movie(ctx, e.account.ID, pid(129)); err != nil {
		t.Fatal(err)
	}
	<-done
	if len(asked) != 3 || asked[0] != 157336 || asked[1] != 129 || asked[2] != 27205 {
		t.Fatalf("order: %v", asked)
	}
}

// A title opened while overdue keeps its place when TMDB trouble stops the
// round at it, and the stop is not counted as a failure of that title.
func TestATitleMovedFirstKeepsItsPlaceWhenTheRoundStops(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	var mu sync.Mutex
	var asked []int
	e.svc.TMDB = recordingTMDB{TMDB: e.svc.TMDB, mu: &mu, ids: &asked}
	oldTitles(t, e, store.TitleTypeMovie, 157336, 129)
	if _, err := e.svc.Movie(ctx, e.account.ID, pid(129)); err != nil {
		t.Fatal(err)
	}
	e.setKey(t, tmdbfake.BusyAPIKey, "api_key")
	e.svc.RefreshRound(ctx, 0, quietLog())
	st, _ := e.svc.RefreshStatus(ctx)
	if len(asked) != 1 || asked[0] != 129 || st.LastRound == nil || st.LastRound.Failed != 0 ||
		st.LastRound.StoppedBy != catalog.RefreshStopRateLimited {
		t.Fatalf("stopped: asked %v, round %+v", asked, st.LastRound)
	}
	asked = asked[:0]
	e.setKey(t, tmdbfake.ValidToken, "token")
	e.svc.RefreshRound(ctx, 0, quietLog())
	if len(asked) != 2 || asked[0] != 129 || asked[1] != 157336 {
		t.Fatalf("order after the stop: %v", asked)
	}
}

func TestRefreshNow(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	titles := oldTitles(t, e, store.TitleTypeMovie, 157336, 1)
	shows := oldTitles(t, e, store.TitleTypeSeries, 95396)

	got, err := e.svc.RefreshNow(ctx, titles[0].PublicID)
	if err != nil || got.ID != titles[0].ID || got.OriginalTitle != "Interstellar" || got.Info != nil ||
		!got.RefreshDueAt.Equal(e.now.Add(catalog.RefreshMonthly)) {
		t.Fatalf("movie: %+v %v", got, err)
	}
	show, err := e.svc.RefreshNow(ctx, shows[0].PublicID)
	if err != nil || show.OriginalTitle != "Severance" || show.Info == nil || show.Info.SeasonCount != 2 {
		t.Fatalf("series: %+v %v", show, err)
	}
	// TMDB doesn't know it: the answer is the title with the error on it.
	lost, err := e.svc.RefreshNow(ctx, titles[1].PublicID)
	if err != nil || lost.RefreshError != store.RefreshNotFound || lost.OriginalTitle != "Old" {
		t.Fatalf("lost: %+v %v", lost, err)
	}
	if _, err := e.svc.RefreshNow(ctx, pid(999999)); !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("not in the catalog: %v", err)
	}
	e.setKey(t, tmdbfake.BusyAPIKey, "api_key")
	if _, err := e.svc.RefreshNow(ctx, titles[0].PublicID); !errors.Is(err, tmdb.ErrRateLimited) {
		t.Fatalf("rate limited: %v", err)
	}
	noKey := newEnv(t, false)
	old := oldTitles(t, noKey, store.TitleTypeMovie, 157336)
	if _, err := noKey.svc.RefreshNow(ctx, old[0].PublicID); !errors.Is(err, catalog.ErrNoKey) {
		t.Fatalf("no key: %v", err)
	}
}

// The loop runs a round at start and another whenever it is asked.
func TestRefreshLoopRunsAtStartAndWhenAsked(t *testing.T) {
	e := newEnv(t, true)
	first := oldTitles(t, e, store.TitleTypeMovie, 157336)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		e.svc.RefreshLoop(ctx, quietLog(), time.Hour, 0)
	}()
	refreshed := func(id int64) func() bool {
		return func() bool {
			got, err := e.store.TitleByID(context.Background(), id)
			return err == nil && got.OriginalTitle != "Old"
		}
	}
	waitFor(t, refreshed(first[0].ID))
	second := oldTitles(t, e, store.TitleTypeMovie, 129)
	e.svc.RunRefresh()
	waitFor(t, refreshed(second[0].ID))
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the loop did not stop")
	}
}
