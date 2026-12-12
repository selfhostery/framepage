package server

import (
	"net/http"
	"testing"
)

type upNextBody struct {
	Season  int     `json:"season"`
	Episode int     `json:"episode"`
	Name    *string `json:"name"`
}

type progressBody struct {
	Watched int         `json:"watched"`
	Aired   int         `json:"aired"`
	Total   int         `json:"total"`
	UpNext  *upNextBody `json:"upNext"`
}

type watchBody struct {
	Entry *struct {
		Status string `json:"status"`
	} `json:"entry"`
	Progress      progressBody `json:"progress"`
	AllWatched    bool         `json:"allWatched"`
	NotAllWatched bool         `json:"notAllWatched"`
}

// expectValidation checks a 422 and returns its fields.
func expectValidation(t *testing.T, resp *http.Response) map[string]string {
	t.Helper()
	return expectError(t, resp, http.StatusUnprocessableEntity, "validation_failed").Fields
}

func watch(t *testing.T, c *client, method, path string, body any) watchBody {
	t.Helper()
	resp := c.do(t, method, path, body)
	expectStatus(t, resp, http.StatusOK)
	var out watchBody
	decode(t, resp, &out)
	return out
}

func episodePath(id string, season, episode string) string {
	return "/api/series/" + id + "/seasons/" + season + "/episodes/" + episode + "/watched"
}

// Ticking an episode adds the series as watching; a skipped episode comes up
// next; the season and the series show what was watched.
func TestTickingEpisodesTracksProgress(t *testing.T) {
	env, _, account := movieEnv(t)
	id := seriesPid(95396)
	getSeries(t, account, id, "en")

	got := watch(t, account, http.MethodPut, episodePath(id, "1", "2"), nil)
	if got.Entry == nil || got.Entry.Status != "watching" {
		t.Fatalf("entry: %+v", got.Entry)
	}
	// Specials don't count: 5 regular episodes, all aired.
	if got.Progress.Watched != 1 || got.Progress.Aired != 5 || got.Progress.Total != 5 {
		t.Fatalf("progress: %+v", got.Progress)
	}
	if n := got.Progress.UpNext; n == nil || n.Season != 1 || n.Episode != 1 || *n.Name != "Good News About Hell" {
		t.Fatalf("up next is the skipped episode: %+v", n)
	}
	// Ticking twice changes nothing.
	if again := watch(t, account, http.MethodPut, episodePath(id, "1", "2"), nil); again.Progress.Watched != 1 {
		t.Fatalf("twice: %+v", again.Progress)
	}

	season := struct {
		WatchedCount int `json:"watchedCount"`
		Episodes     []struct {
			WatchedAt *string `json:"watchedAt"`
		} `json:"episodes"`
	}{}
	resp := account.do(t, http.MethodGet, "/api/series/"+id+"/seasons/1", nil)
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &season)
	if season.WatchedCount != 1 || season.Episodes[0].WatchedAt != nil || season.Episodes[1].WatchedAt == nil {
		t.Fatalf("season: %+v", season)
	}

	// Everything up to S2E1: season 1 and S2E1, not the Specials.
	got = watch(t, account, http.MethodPost, "/api/series/"+id+"/watched-up-to", map[string]any{"season": 2, "episode": 1})
	if got.Progress.Watched != 4 || got.Progress.UpNext == nil || got.Progress.UpNext.Season != 2 || got.Progress.UpNext.Episode != 2 {
		t.Fatalf("up to: %+v", got.Progress)
	}
	var s struct {
		Entry *struct {
			Status string `json:"status"`
		} `json:"entry"`
		Progress progressBody `json:"progress"`
		Seasons  []struct {
			Number       int `json:"number"`
			WatchedCount int `json:"watchedCount"`
		} `json:"seasons"`
	}
	resp = account.do(t, http.MethodGet, "/api/series/"+id, nil)
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &s)
	if s.Entry == nil || s.Progress.Watched != 4 || s.Seasons[0].WatchedCount != 0 || s.Seasons[1].WatchedCount != 3 || s.Seasons[2].WatchedCount != 1 {
		t.Fatalf("series: %+v", s)
	}

	// The whole of season 2: the series is still airing, so it stays watching
	// with nothing up next.
	got = watch(t, account, http.MethodPut, "/api/series/"+id+"/seasons/2/watched", nil)
	if got.Progress.Watched != 5 || got.Progress.UpNext != nil || got.Entry.Status != "watching" {
		t.Fatalf("all watched: %+v %+v", got.Progress, got.Entry)
	}
	// Unmarking never changes the status.
	got = watch(t, account, http.MethodDelete, "/api/series/"+id+"/seasons/1/watched", nil)
	if got.Progress.Watched != 2 || got.Entry.Status != "watching" {
		t.Fatalf("unmarked: %+v %+v", got.Progress, got.Entry)
	}
	got = watch(t, account, http.MethodDelete, episodePath(id, "2", "2"), nil)
	if got.Progress.Watched != 1 {
		t.Fatalf("unmarked one: %+v", got.Progress)
	}

	// Marks are private: another user has no entry and no progress.
	boris := env.registerAccount(t, "boris@example.com", newPassword())
	var theirs struct {
		Entry    any          `json:"entry"`
		Progress progressBody `json:"progress"`
	}
	resp = boris.do(t, http.MethodGet, "/api/series/"+id, nil)
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &theirs)
	if theirs.Entry != nil || theirs.Progress.Watched != 0 {
		t.Fatalf("another user: %+v", theirs)
	}
}

func TestTickingMovesTheStatus(t *testing.T) {
	_, _, account := movieEnv(t)
	id := seriesPid(95396)
	resp := account.do(t, http.MethodPost, "/api/library", map[string]any{"id": id, "status": "planning"})
	expectStatus(t, resp, http.StatusCreated)
	resp.Body.Close()
	if got := watch(t, account, http.MethodPut, episodePath(id, "1", "1"), nil); got.Entry.Status != "watching" {
		t.Fatalf("planning → %s", got.Entry.Status)
	}
	for _, st := range []string{"paused", "dropped"} {
		resp = account.do(t, http.MethodPatch, "/api/library/"+id, map[string]any{"status": st})
		expectStatus(t, resp, http.StatusOK)
		resp.Body.Close()
		if got := watch(t, account, http.MethodPut, episodePath(id, "1", "2"), nil); got.Entry.Status != "watching" {
			t.Fatalf("%s → %s", st, got.Entry.Status)
		}
	}
	// The last episode of an ended series offers Watched (allWatched), but
	// the status is left to the user; unticking takes the offer back.
	aot := seriesPid(1429)
	getSeries(t, account, aot, "en")
	got := watch(t, account, http.MethodPut, episodePath(aot, "1", "1"), nil)
	if got.Entry.Status != "watching" || !got.AllWatched {
		t.Fatalf("ended series: %s, allWatched %v", got.Entry.Status, got.AllWatched)
	}
	if got = watch(t, account, http.MethodPut, "/api/series/"+aot+"/seasons/1/watched", nil); got.Entry.Status != "watching" || !got.AllWatched {
		t.Fatalf("season of an ended series: %s, allWatched %v", got.Entry.Status, got.AllWatched)
	}
	if got = watch(t, account, http.MethodDelete, episodePath(aot, "1", "1"), nil); got.Entry.Status != "watching" || got.AllWatched {
		t.Fatalf("unticked: %s, allWatched %v", got.Entry.Status, got.AllWatched)
	}
	// Once it is Watched, there is nothing to offer.
	resp = account.do(t, http.MethodPatch, "/api/library/"+aot, map[string]any{"status": "completed"})
	expectStatus(t, resp, http.StatusOK)
	resp.Body.Close()
	if got = watch(t, account, http.MethodPut, episodePath(aot, "1", "1"), nil); got.Entry.Status != "completed" || got.AllWatched {
		t.Fatalf("completed: %s, allWatched %v", got.Entry.Status, got.AllWatched)
	}
	// Unticking in a Watched series leaves the status and offers Watching
	// (notAllWatched); it is not offered to one that isn't Watched.
	if got = watch(t, account, http.MethodDelete, episodePath(aot, "1", "1"), nil); got.Entry.Status != "completed" || !got.NotAllWatched || got.AllWatched {
		t.Fatalf("unticked in a watched series: %s, notAllWatched %v", got.Entry.Status, got.NotAllWatched)
	}
	if got = watch(t, account, http.MethodDelete, episodePath(aot, "1", "1"), nil); !got.NotAllWatched {
		t.Fatalf("still not all watched: %+v", got)
	}
	resp = account.do(t, http.MethodPatch, "/api/library/"+aot, map[string]any{"status": "watching"})
	expectStatus(t, resp, http.StatusOK)
	resp.Body.Close()
	if got = watch(t, account, http.MethodDelete, episodePath(aot, "1", "1"), nil); got.Entry.Status != "watching" || got.NotAllWatched {
		t.Fatalf("unticked in a series being watched: %s, notAllWatched %v", got.Entry.Status, got.NotAllWatched)
	}
	// A series still airing never offers it.
	if got = watch(t, account, http.MethodPut, episodePath(id, "1", "3"), nil); got.AllWatched {
		t.Fatalf("returning series: %+v", got)
	}
}

func TestTickingRefusals(t *testing.T) {
	_, _, account := movieEnv(t)
	up := seriesPid(63)
	// Not in the catalog: ticking never imports.
	expectError(t, account.do(t, http.MethodPut, episodePath(up, "1", "1"), nil), http.StatusNotFound, "series_not_found")
	getSeries(t, account, up, "en")
	// An episode that hasn't aired can't be ticked; a season ticks its aired ones.
	e := expectValidation(t, account.do(t, http.MethodPut, episodePath(up, "1", "2"), nil))
	if e["episode"] != "not_allowed" {
		t.Fatalf("future: %+v", e)
	}
	got := watch(t, account, http.MethodPut, "/api/series/"+up+"/seasons/1/watched", nil)
	if got.Progress.Watched != 1 || got.Progress.Aired != 1 || got.Progress.Total != 2 || got.Progress.UpNext != nil {
		t.Fatalf("season: %+v", got.Progress)
	}
	expectError(t, account.do(t, http.MethodPut, episodePath(up, "1", "9"), nil), http.StatusNotFound, "episode_not_found")
	expectError(t, account.do(t, http.MethodPut, episodePath(up, "1", "x"), nil), http.StatusNotFound, "episode_not_found")
	expectError(t, account.do(t, http.MethodPut, "/api/series/"+up+"/seasons/5/watched", nil), http.StatusNotFound, "season_not_found")
	e = expectValidation(t, account.do(t, http.MethodPost, "/api/series/"+up+"/watched-up-to", map[string]any{"season": 1}))
	if e["episode"] != "required" {
		t.Fatalf("up to: %+v", e)
	}
	// Specials have no order to mark "up to".
	e = expectValidation(t, account.do(t, http.MethodPost, "/api/series/"+up+"/watched-up-to", map[string]any{"season": 0, "episode": 1}))
	if e["season"] != "invalid" {
		t.Fatalf("up to Specials: %+v", e)
	}
	// A movie can't be paused, and the movie library has no such status.
	e = expectValidation(t, account.do(t, http.MethodPost, "/api/library", map[string]any{"id": pidOf(157336), "status": "paused"}))
	if e["status"] != "invalid" {
		t.Fatalf("movie paused: %+v", e)
	}
	e = expectValidation(t, account.do(t, http.MethodGet, "/api/library?status=paused", nil))
	if e["status"] != "invalid" {
		t.Fatalf("list: %+v", e)
	}
	e = expectValidation(t, account.do(t, http.MethodGet, "/api/library?type=books", nil))
	if e["type"] != "invalid" {
		t.Fatalf("type: %+v", e)
	}
}

// The library has one type at a time: movies by default, series with their progress.
func TestSeriesList(t *testing.T) {
	_, _, account := movieEnv(t)
	id := seriesPid(95396)
	getSeries(t, account, id, "en")
	watch(t, account, http.MethodPut, episodePath(id, "1", "1"), nil)
	resp := account.do(t, http.MethodPost, "/api/library", map[string]any{"id": pidOf(157336), "status": "planning"})
	expectStatus(t, resp, http.StatusCreated)
	resp.Body.Close()

	var movies struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
		Counts map[string]int `json:"counts"`
	}
	resp = account.do(t, http.MethodGet, "/api/library", nil)
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &movies)
	if len(movies.Items) != 1 || movies.Items[0].ID != pidOf(157336) || movies.Counts["all"] != 1 {
		t.Fatalf("movies: %+v", movies)
	}
	var series struct {
		Items []struct {
			ID       string       `json:"id"`
			Title    string       `json:"title"`
			Progress progressBody `json:"progress"`
		} `json:"items"`
		Counts map[string]int `json:"counts"`
	}
	resp = account.do(t, http.MethodGet, "/api/library?type=series&status=watching&lang=ru", nil)
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &series)
	if len(series.Items) != 1 || series.Items[0].Title != "Разделение" || series.Counts["watching"] != 1 || series.Counts["paused"] != 0 {
		t.Fatalf("series: %+v", series)
	}
	p := series.Items[0].Progress
	// Up next has no Russian name: the English one.
	if p.Watched != 1 || p.UpNext == nil || p.UpNext.Episode != 2 || *p.UpNext.Name != "Half Loop" {
		t.Fatalf("progress: %+v", p)
	}
	// Removing the series keeps the marks; it comes back with its progress.
	resp = account.do(t, http.MethodDelete, "/api/library/"+id, nil)
	expectStatus(t, resp, http.StatusOK)
	resp.Body.Close()
	if got := watch(t, account, http.MethodPut, episodePath(id, "1", "2"), nil); got.Progress.Watched != 2 || got.Entry.Status != "watching" {
		t.Fatalf("back: %+v", got)
	}
}
