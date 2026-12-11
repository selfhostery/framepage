package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"framepage/internal/mediaserver/plex/plexfake"
	"framepage/internal/tmdb/tmdbfake"
)

// libraryProgressBody is the part of GET /api/library a client reads for Home's
// Continue watching: a movie's play in progress in Plex, a series' next episode.
type libraryProgressBody struct {
	Items []struct {
		ID             string           `json:"id"`
		ServerProgress *json.RawMessage `json:"serverProgress"`
		Progress       *struct {
			UpNext *struct {
				Season  int     `json:"season"`
				Episode int     `json:"episode"`
				Name    *string `json:"name"`
			} `json:"upNext"`
		} `json:"progress"`
	} `json:"items"`
}

func libraryProgress(t *testing.T, c *client, query string) (libraryProgressBody, []map[string]json.RawMessage) {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/library?"+query, nil)
	expectStatus(t, resp, http.StatusOK)
	raw := readMediaBody(t, resp)
	var b libraryProgressBody
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	var fields struct {
		Items []map[string]json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	return b, fields.Items
}

// ids lists the items' ids in the answer's order.
// titanID is Attack on Titan in the fake TMDB: one episode, ended.
const titanID = 1429

func ids(b libraryProgressBody) []string {
	out := make([]string, len(b.Items))
	for i, it := range b.Items {
		out[i] = it.ID
	}
	return out
}

func TestLibrarySortsByLastActivity(t *testing.T) {
	env, _, anna, boris := serverEnv(t)
	step := func() { env.advance(time.Minute) }
	addToLibrary(t, anna, arrivalID, "watching", http.StatusCreated)
	step()
	addToLibrary(t, anna, inceptionID, "watching", http.StatusCreated)
	step()
	addToLibrary(t, anna, recallID, "watching", http.StatusCreated)
	step()
	order := func(query string, want ...string) {
		t.Helper()
		b, _ := libraryProgress(t, anna, query)
		if got := ids(b); strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("%s: %v, want %v", query, got, want)
		}
	}
	arrival, inception, recall := pidOf(arrivalID), pidOf(inceptionID), pidOf(recallID)
	// Nothing done since adding: the newest added first, as "added".
	order("sort=activity", recall, inception, arrival)

	// A rating is an action.
	patchEntry(t, anna, arrival, map[string]any{"rating": 7}, http.StatusOK)
	step()
	order("sort=activity", arrival, recall, inception)
	order("sort=added", recall, inception, arrival)

	// The same status or rating again changes nothing, so it is no action.
	patchEntry(t, anna, recall, map[string]any{"status": "watching"}, http.StatusOK)
	patchEntry(t, anna, inception, map[string]any{"status": "watching", "rating": nil}, http.StatusOK)
	step()
	order("sort=activity", arrival, recall, inception)
	// A real change still is.
	patchEntry(t, anna, recall, map[string]any{"rating": 5}, http.StatusOK)
	step()
	order("sort=activity", recall, arrival, inception)
	patchEntry(t, anna, recall, map[string]any{"rating": nil}, http.StatusOK)
	step()

	// A play in Plex is one too (its own time, newer than the rating).
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInception, 0, env.now())
	env.syncNow(t, anna)
	step()
	order("sort=activity", inception, recall, arrival)
	order("sort=activity&status=watching", inception, recall, arrival)

	// A series: ticking an episode moves it to the top.
	for _, id := range []int{severanceID, titanID} {
		resp := anna.do(t, http.MethodPost, "/api/library?lang=en", map[string]any{"id": seriesPid(id), "status": "watching"})
		expectStatus(t, resp, http.StatusCreated)
		step()
	}
	order("type=series&sort=activity", seriesPid(titanID), seriesPid(severanceID))
	resp := anna.do(t, http.MethodPut, "/api/series/"+seriesPid(severanceID)+"/seasons/1/episodes/1/watched", nil)
	expectStatus(t, resp, http.StatusOK)
	order("type=series&sort=activity", seriesPid(severanceID), seriesPid(titanID))

	// Someone else's actions don't count.
	addToLibrary(t, boris, arrivalID, "watching", http.StatusCreated)
	step()
	patchEntry(t, boris, arrival, map[string]any{"rating": 3}, http.StatusOK)
	order("sort=activity", inception, recall, arrival)
}

func TestLibraryCarriesPlexProgressOfMovies(t *testing.T) {
	env, _, anna, boris := serverEnv(t)
	addToLibrary(t, anna, recallID, "watching", http.StatusCreated)
	addToLibrary(t, anna, arrivalID, "watching", http.StatusCreated)
	addToLibrary(t, boris, recallID, "watching", http.StatusCreated)

	// Nothing in progress yet: every movie says null, not a missing field.
	_, items := libraryProgress(t, anna, "status=watching")
	if len(items) != 2 {
		t.Fatalf("items: %d", len(items))
	}
	for _, it := range items {
		if v, ok := it["serverProgress"]; !ok || string(v) != "null" {
			t.Fatalf("before any play: %s", v)
		}
	}

	played := time.Date(2026, 3, 12, 20, 15, 0, 0, time.UTC)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyTotalRecall, 0.4, played)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyArrival, 0, played.Add(time.Hour)) // finished: no progress
	env.syncNow(t, anna)

	b, _ := libraryProgress(t, anna, "status=watching")
	got := map[string]*json.RawMessage{}
	for _, it := range b.Items {
		got[it.ID] = it.ServerProgress
	}
	var p struct {
		Percent  int     `json:"percent"`
		Position int     `json:"position"`
		Duration int     `json:"duration"`
		Server   string  `json:"server"`
		At       *string `json:"at"`
		Season   *int    `json:"season"`
		Rewatch  bool    `json:"rewatch"`
	}
	raw := got[pidOf(recallID)]
	if raw == nil {
		t.Fatalf("Total Recall has no progress: %+v", got)
	}
	if err := json.Unmarshal(*raw, &p); err != nil {
		t.Fatal(err)
	}
	if p.Percent != 40 || p.Position != 48 || p.Duration != 120 || p.Server != "Example Home" || p.At == nil || p.Season != nil || p.Rewatch {
		t.Fatalf("Total Recall's progress: %+v", p)
	}
	if got[pidOf(arrivalID)] != nil {
		t.Fatalf("a finished play has no progress: %s", *got[pidOf(arrivalID)])
	}
	// The same as the movie's page shows.
	if m := movieInfo(t, anna, recallID); m.ServerProgress == nil || m.ServerProgress.Percent != p.Percent {
		t.Fatalf("the movie's page: %+v", m.ServerProgress)
	}

	// Boris has the same movie in his library: Anna's Plex is not his.
	if b, _ := libraryProgress(t, boris, "status=watching"); len(b.Items) != 1 || b.Items[0].ServerProgress != nil {
		t.Fatalf("someone else's progress: %+v", b.Items)
	}

	// A series item has its progress (with the next episode) and no serverProgress.
	resp := anna.do(t, http.MethodPost, "/api/library?lang=en", map[string]any{"id": seriesPid(severanceID), "status": "watching"})
	expectStatus(t, resp, http.StatusCreated)
	sb, sitems := libraryProgress(t, anna, "type=series&status=watching")
	if len(sb.Items) != 1 || sb.Items[0].Progress == nil || sb.Items[0].Progress.UpNext == nil ||
		sb.Items[0].Progress.UpNext.Season != 1 || sb.Items[0].Progress.UpNext.Episode != 1 || sb.Items[0].Progress.UpNext.Name == nil {
		t.Fatalf("the series' next episode: %+v", sb.Items)
	}
	if _, ok := sitems[0]["serverProgress"]; ok {
		t.Fatalf("a series item carries serverProgress: %v", sitems[0])
	}

	// The library reads only the database.
	env.setPlexHook(func(w http.ResponseWriter, r *http.Request) bool {
		t.Errorf("the library asked Plex: %s %s", r.Method, r.URL.Path)
		return false
	})
	defer env.setPlexHook(nil)
	before := tmdbfake.Requests.Load()
	libraryProgress(t, anna, "status=watching")
	libraryProgress(t, anna, "type=series&status=watching")
	if n := tmdbfake.Requests.Load() - before; n != 0 {
		t.Errorf("the library asked TMDB %d times", n)
	}
}
