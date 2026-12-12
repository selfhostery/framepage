package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"framepage/internal/mediaserver/plex/plexfake"
	"framepage/internal/tmdb/tmdbfake"
)

// What users did in Plex, as information (docs/media-servers.md, "Sync
// rules"): the poll every five minutes and with every sync, Plex's rating
// and progress and the watch history on the movie and series pages, each
// play once, and the hourly check of what disappeared. Nothing of it
// changes the user's library.

const recallID = 861 // Total Recall (1990)

type serverInfoBody struct {
	Entry *struct {
		Status string   `json:"status"`
		Rating *float64 `json:"rating"`
	} `json:"entry"`
	ServerRating *struct {
		Value   float64 `json:"value"`
		Server  string  `json:"server"`
		RatedAt *string `json:"ratedAt"`
	} `json:"serverRating"`
	ServerProgress *struct {
		Percent  int    `json:"percent"`
		Position int    `json:"position"`
		Duration int    `json:"duration"`
		Server   string `json:"server"`
		Season   *int   `json:"season"`
		Episode  *int   `json:"episode"`
		Rewatch  bool   `json:"rewatch"`
	} `json:"serverProgress"`
	Watches struct {
		Count      int     `json:"count"`
		LastAt     *string `json:"lastAt"`
		LastServer *string `json:"lastServer"`
		Plays      []struct {
			At      string `json:"at"`
			Server  string `json:"server"`
			Season  *int   `json:"season"`
			Episode *int   `json:"episode"`
		} `json:"plays"`
	} `json:"watches"`
}

// serverInfo reads a movie's or a series' page (an API path) as c, and
// fails when the answer carries a Plex token.
func serverInfo(t *testing.T, c *client, path string) serverInfoBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, path, nil)
	expectStatus(t, resp, http.StatusOK)
	var b serverInfoBody
	if err := json.Unmarshal(readMediaBody(t, resp), &b); err != nil {
		t.Fatal(err)
	}
	return b
}

func movieInfo(t *testing.T, c *client, tmdbID int) serverInfoBody {
	t.Helper()
	return serverInfo(t, c, "/api/movies/"+pidOf(tmdbID))
}

// plexPlay plays an item on a fake server as an account; progress 0 is a
// finished play.
func (e *testEnv) plexPlay(t *testing.T, server, account, key string, progress float64, at time.Time) {
	t.Helper()
	if err := e.plex.Play(plexfake.Control{Server: server, Account: account, Key: key, Progress: progress, At: at.Unix()}); err != nil {
		t.Fatal(err)
	}
}

func (e *testEnv) plexRate(t *testing.T, server, account, key string, rating *float64, at time.Time) {
	t.Helper()
	if err := e.plex.Rate(plexfake.Control{Server: server, Account: account, Key: key, Rating: rating, At: at.Unix()}); err != nil {
		t.Fatal(err)
	}
}

// syncNow presses "Sync now" as c and runs the round the loop would.
func (e *testEnv) syncNow(t *testing.T, c *client) {
	t.Helper()
	resp := c.do(t, http.MethodPost, "/api/me/media/sync", nil)
	expectStatus(t, resp, http.StatusAccepted)
	resp.Body.Close()
	e.media.SyncDue(context.Background(), slog.New(slog.DiscardHandler), time.Hour)
	e.movies.ImportForSuggestions(context.Background(), slog.New(slog.DiscardHandler))
}

// suggestPending makes a user's suggestions as the poll and the import job do.
func (e *testEnv) suggestPending(accountID int64) {
	e.movies.SuggestPending(context.Background(), slog.New(slog.DiscardHandler), accountID)
	e.movies.ImportForSuggestions(context.Background(), slog.New(slog.DiscardHandler))
}

// poll runs the five-minute poll, as if five minutes had passed.
func (e *testEnv) poll(t *testing.T) {
	t.Helper()
	e.advance(5 * time.Minute)
	e.media.PollDue(context.Background(), slog.New(slog.DiscardHandler))
	e.movies.ImportForSuggestions(context.Background(), slog.New(slog.DiscardHandler))
}

func f64(v float64) *float64 { return &v }

// eventsOf lists a user's stored plays as "key@unix".
func (e *testEnv) eventsOf(t *testing.T, email string) []string {
	t.Helper()
	rows, err := e.db.Query(`SELECT w.external_key, w.watched_at FROM watch_events w JOIN accounts u ON u.id = w.account_id
		WHERE u.email = ? ORDER BY w.watched_at, w.id`, email)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var key, at string
		if err := rows.Scan(&key, &at); err != nil {
			t.Fatal(err)
		}
		ts, err := time.Parse(time.RFC3339Nano, at)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, key[:strings.IndexByte(key, ':')]+"@"+ts.Format(time.DateTime))
	}
	return out
}

func TestPlexPlaysRatingAndProgressShowOnTheMoviePage(t *testing.T) {
	env, _, anna, boris := serverEnv(t)
	// Anna has Arrival in her library, rated 6 here.
	addToLibrary(t, anna, arrivalID, "completed", http.StatusCreated)
	patchEntry(t, anna, pidOf(arrivalID), map[string]any{"rating": 6}, http.StatusOK)

	// Nothing from Plex yet.
	if b := movieInfo(t, anna, arrivalID); b.ServerRating != nil || b.ServerProgress != nil || b.Watches.Count != 0 ||
		b.Watches.Plays == nil || b.Watches.LastAt != nil {
		t.Fatalf("before any play: %+v", b)
	}

	played := time.Date(2026, 3, 12, 20, 15, 0, 0, time.UTC)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyArrival, 0, played)
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyArrival, f64(7.5), played.Add(time.Minute))
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyTotalRecall, 0.4, played.Add(time.Hour))
	// "Sync now" polls at once.
	env.syncNow(t, anna)

	b := movieInfo(t, anna, arrivalID)
	if b.ServerRating == nil || b.ServerRating.Value != 7.5 || b.ServerRating.Server != "Example Home" || b.ServerRating.RatedAt == nil {
		t.Fatalf("Plex's rating: %+v", b.ServerRating)
	}
	if b.Watches.Count != 1 || b.Watches.LastServer == nil || *b.Watches.LastServer != "Example Home" ||
		len(b.Watches.Plays) != 1 || !sameTime(t, b.Watches.Plays[0].At, played.Format(time.RFC3339)) || b.Watches.Plays[0].Season != nil {
		t.Fatalf("watches: %+v", b.Watches)
	}
	if b.ServerProgress != nil {
		t.Fatalf("a finished play has no progress: %+v", b.ServerProgress)
	}
	// Her own rating and status are as they were.
	if b.Entry == nil || b.Entry.Status != "completed" || b.Entry.Rating == nil || *b.Entry.Rating != 6 {
		t.Fatalf("the entry changed: %+v", b.Entry)
	}

	// Total Recall is not in her library: the progress shows anyway.
	d := movieInfo(t, anna, recallID)
	if d.Entry != nil {
		t.Fatalf("Total Recall was added: %+v", d.Entry)
	}
	p := d.ServerProgress
	if p == nil || p.Percent != 40 || p.Position != 48 || p.Duration != 120 || p.Server != "Example Home" || p.Rewatch || p.Season != nil {
		t.Fatalf("Total Recall's progress: %+v", p)
	}
	if d.Watches.Count != 0 {
		t.Fatalf("a play in progress is no play yet: %+v", d.Watches)
	}

	// Boris, the friend, sees none of it on the same pages.
	if b := movieInfo(t, boris, arrivalID); b.ServerRating != nil || b.Watches.Count != 0 {
		t.Fatalf("someone else's Plex: %+v", b)
	}

	// The pages read only the database.
	env.setPlexHook(func(w http.ResponseWriter, r *http.Request) bool {
		t.Errorf("a page read asked Plex: %s %s", r.Method, r.URL.Path)
		return false
	})
	defer env.setPlexHook(nil)
	before := tmdbfake.Requests.Load()
	movieInfo(t, anna, arrivalID)
	if n := tmdbfake.Requests.Load() - before; n != 0 {
		t.Errorf("the page asked TMDB %d times", n)
	}
}

func TestPlexPollEveryFiveMinutesFromItsCursors(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	var mu sync.Mutex
	var asked []string
	env.setPlexHook(func(w http.ResponseWriter, r *http.Request) bool {
		// The owner's polls of her movies.
		if strings.HasPrefix(r.URL.Path, "/plex/home/library/all") && r.Header.Get("X-Plex-Token") == plexfake.KnownTokens().Owner &&
			r.URL.Query().Has("lastViewedAt>") && r.URL.Query().Get("type") == "1" {
			mu.Lock()
			asked = append(asked, r.URL.Query().Get("lastViewedAt>"))
			mu.Unlock()
		}
		return false
	})
	defer env.setPlexHook(nil)

	played := env.now().Add(-time.Hour).Truncate(time.Second)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInception, 0, played)
	env.poll(t)
	if b := movieInfo(t, anna, inceptionID); b.Watches.Count != 1 {
		t.Fatalf("after the poll: %+v", b.Watches)
	}
	// A poll right after is not due yet.
	env.media.PollDue(context.Background(), slog.New(slog.DiscardHandler))
	// Five minutes later it asks from the newest time it saw.
	env.poll(t)
	mu.Lock()
	got := strings.Join(asked, ",")
	mu.Unlock()
	if want := "0," + itoa(played.Unix()); got != want {
		t.Fatalf("the owner's polls asked from %s, want %s", got, want)
	}
	// Read again, the play is still one.
	if b := movieInfo(t, anna, inceptionID); b.Watches.Count != 1 {
		t.Fatalf("after the second poll: %+v", b.Watches)
	}
}

func TestPlexPlaysAreCountedOnce(t *testing.T) {
	env, _, anna, boris := serverEnv(t)
	t0 := env.now().Add(-48 * time.Hour).Truncate(time.Second)

	// The owner: two real plays (history rows and viewCount 2), then a
	// manual mark (viewCount 3, no history row).
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInterstellar, 0, t0)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInterstellar, 0, t0.Add(3*time.Hour))
	env.poll(t)
	env.poll(t)
	if got := env.eventsOf(t, "anna@example.com"); strings.Join(got, ",") != "h@"+t0.Format(time.DateTime)+",h@"+t0.Add(3*time.Hour).Format(time.DateTime) {
		t.Fatalf("anna's plays: %v", got)
	}
	if err := env.plex.Play(plexfake.Control{Server: plexfake.Home, Account: "owner", Key: plexfake.KeyInterstellar, Manual: true, At: t0.Add(5 * time.Hour).Unix()}); err != nil {
		t.Fatal(err)
	}
	env.poll(t)
	if b := movieInfo(t, anna, 157336); b.Watches.Count != 3 {
		t.Fatalf("with the manual mark: %+v", b.Watches)
	}

	// The friend plays Arrival on the owner's server: the friend's state
	// counts it, and the owner's history lists it. Read in either order, it
	// is one play, at the history's time.
	friendPlay := t0.Add(24 * time.Hour)
	env.plexPlay(t, plexfake.Home, "friend", plexfake.KeyArrival, 0, friendPlay)
	env.syncNow(t, boris) // boris's own state first
	if got := env.eventsOf(t, "boris@example.com"); len(got) != 1 || got[0] != "rk@"+friendPlay.Format(time.DateTime) {
		t.Fatalf("boris's plays from his state: %v", got)
	}
	env.poll(t) // then the owner's history: the same play
	if got := env.eventsOf(t, "boris@example.com"); len(got) != 1 || got[0] != "h@"+friendPlay.Format(time.DateTime) {
		t.Fatalf("boris's plays with the history: %v", got)
	}
	// The other way round: the history first.
	second := friendPlay.Add(2 * time.Hour)
	env.plexPlay(t, plexfake.Home, "friend", plexfake.KeyArrival, 0, second)
	env.syncNow(t, anna)
	env.poll(t)
	env.poll(t)
	if b := movieInfo(t, boris, arrivalID); b.Watches.Count != 2 || !sameTime(t, *b.Watches.LastAt, second.Format(time.RFC3339)) {
		t.Fatalf("boris's Arrival: %+v", b.Watches)
	}
	if b := movieInfo(t, anna, arrivalID); b.Watches.Count != 0 {
		t.Fatalf("the friend's plays went to the owner: %+v", b.Watches)
	}

	// Marking unwatched and watched again is not a new play.
	if err := env.plex.Unwatch(plexfake.Control{Server: plexfake.Other, Account: "friend", Key: plexfake.KeyParasite}); err != nil {
		t.Fatal(err)
	}
	env.plexPlay(t, plexfake.Other, "friend", plexfake.KeyParasite, 0, t0)
	env.poll(t)
	if err := env.plex.Unwatch(plexfake.Control{Server: plexfake.Other, Account: "friend", Key: plexfake.KeyParasite}); err != nil {
		t.Fatal(err)
	}
	env.sync(t) // the hourly sync reads it as unwatched
	if err := env.plex.Play(plexfake.Control{Server: plexfake.Other, Account: "friend", Key: plexfake.KeyParasite, Manual: true, At: t0.Add(time.Hour).Unix()}); err != nil {
		t.Fatal(err)
	}
	env.poll(t)
	if b := movieInfo(t, boris, parasiteID); b.Watches.Count != 1 {
		t.Fatalf("Parasite marked again: %+v", b.Watches)
	}
}

func TestPlexHourlyCheckClearsRemovedRatingAndProgress(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	at := env.now().Add(-time.Hour).Truncate(time.Second)
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyArrival, f64(8), at)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyTotalRecall, 0.5, at)
	env.poll(t)
	if b := movieInfo(t, anna, arrivalID); b.ServerRating == nil || b.ServerRating.Value != 8 {
		t.Fatalf("rating: %+v", b.ServerRating)
	}
	if b := movieInfo(t, anna, recallID); b.ServerProgress == nil || b.ServerProgress.Percent != 50 {
		t.Fatalf("progress: %+v", b.ServerProgress)
	}

	// Removed in Plex: the rating loses its time and the play its last
	// view, so the poll can't see it…
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyArrival, nil, at)
	if err := env.plex.Unwatch(plexfake.Control{Server: plexfake.Home, Account: "owner", Key: plexfake.KeyTotalRecall}); err != nil {
		t.Fatal(err)
	}
	env.poll(t)
	if b := movieInfo(t, anna, arrivalID); b.ServerRating == nil {
		t.Fatal("the poll saw the removed rating")
	}
	// …the hourly check does.
	env.sync(t)
	if b := movieInfo(t, anna, arrivalID); b.ServerRating != nil {
		t.Fatalf("after the hourly check: %+v", b.ServerRating)
	}
	if b := movieInfo(t, anna, recallID); b.ServerProgress != nil {
		t.Fatalf("after the hourly check: %+v", b.ServerProgress)
	}

	// A rating changed in Plex follows it; the newest over the servers shows.
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyArrival, f64(4), at.Add(time.Minute))
	env.poll(t)
	if b := movieInfo(t, anna, arrivalID); b.ServerRating == nil || b.ServerRating.Value != 4 {
		t.Fatalf("rated again: %+v", b.ServerRating)
	}
}

func TestPlexFirstSyncTakesTheWholeHistory(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	withMovieKey(t, admin)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	old := time.Date(2021, 11, 20, 21, 0, 0, 0, time.UTC)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInterstellar, 0, old)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInterstellar, 0, old.AddDate(1, 0, 0))
	// Inception was watched three times, but the history was cleared since:
	// only its count and last date are known.
	for i := range 3 {
		env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInception, 0, old.AddDate(0, i, 0))
	}
	if err := env.plex.ClearHistory(plexfake.Control{Server: plexfake.Home}); err != nil {
		t.Fatal(err)
	}
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInterstellar, 0, old.AddDate(2, 0, 0))
	connectPlex(t, anna)
	env.sync(t)

	b := movieInfo(t, anna, 157336)
	if b.Watches.Count != 3 {
		t.Fatalf("Interstellar: %+v", b.Watches)
	}
	b = movieInfo(t, anna, inceptionID)
	if b.Watches.Count != 3 {
		t.Fatalf("Inception: %+v", b.Watches)
	}
	for _, p := range b.Watches.Plays {
		if !sameTime(t, p.At, old.AddDate(0, 2, 0).Format(time.RFC3339)) {
			t.Fatalf("a play of a cleared history is at the last date: %+v", b.Watches.Plays)
		}
	}
}

func TestPlexSeriesProgressRatingAndPlays(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	at := env.now().Add(-2 * time.Hour).Truncate(time.Second)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeySev101, 0, at)
	env.plexPlay(t, plexfake.Home, "owner", "19", 0.25, at.Add(time.Hour))
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeySeverance, f64(9), at)
	env.syncNow(t, anna)

	b := serverInfo(t, anna, "/api/series/"+seriesPid(severanceID))
	if b.ServerRating == nil || b.ServerRating.Value != 9 {
		t.Fatalf("rating: %+v", b.ServerRating)
	}
	p := b.ServerProgress
	if p == nil || p.Percent != 25 || p.Season == nil || *p.Season != 1 || p.Episode == nil || *p.Episode != 2 {
		t.Fatalf("progress: %+v", p)
	}
	if b.Watches.Count != 1 || len(b.Watches.Plays) != 1 || *b.Watches.Plays[0].Season != 1 || *b.Watches.Plays[0].Episode != 1 {
		t.Fatalf("plays: %+v", b.Watches)
	}
	if b.Entry != nil {
		t.Fatalf("the series was added: %+v", b.Entry)
	}
	// The season lists the episode's progress.
	resp := anna.do(t, http.MethodGet, "/api/series/"+seriesPid(severanceID)+"/seasons/1", nil)
	expectStatus(t, resp, http.StatusOK)
	var season struct {
		Episodes []struct {
			Number         int  `json:"number"`
			WatchedAt      *any `json:"watchedAt"`
			ServerProgress *struct {
				Percent int `json:"percent"`
			} `json:"serverProgress"`
		} `json:"episodes"`
	}
	if err := json.Unmarshal(readMediaBody(t, resp), &season); err != nil {
		t.Fatal(err)
	}
	for _, e := range season.Episodes {
		switch {
		case e.Number == 2 && (e.ServerProgress == nil || e.ServerProgress.Percent != 25):
			t.Fatalf("episode 2: %+v", e.ServerProgress)
		case e.Number != 2 && e.ServerProgress != nil:
			t.Fatalf("episode %d: %+v", e.Number, e.ServerProgress)
		case e.WatchedAt != nil:
			t.Fatalf("an episode was ticked: %d", e.Number)
		}
	}
}

func TestPlexPlaysOfAnItemMatchedLater(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	// Arrival only with its IMDb id, and no TMDB key yet: it waits.
	env.fixMatch(t, plexfake.KeyArrival, "com.plexapp.agents.imdb://tt2543164?lang=en", nil, nil)
	at := env.now().Add(-time.Hour).Truncate(time.Second)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyArrival, 0, at)
	connectPlex(t, anna)
	env.sync(t)
	var unmatchedPlays int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM watch_events WHERE tmdb_id IS NULL`).Scan(&unmatchedPlays); err != nil || unmatchedPlays != 1 {
		t.Fatalf("plays waiting for a match: %d (%v)", unmatchedPlays, err)
	}
	// Disconnected and connected again before the match: the play is the
	// same one, and it still gets its title (by the server's machine id).
	for _, acc := range myMedia(t, anna) {
		resp := anna.do(t, http.MethodDelete, "/api/me/media/server-accounts/"+itoa(acc.ID), nil)
		expectStatus(t, resp, http.StatusNoContent)
		resp.Body.Close()
	}
	env.plex.SignInAs("owner")
	connectPlex(t, anna)
	withMovieKey(t, admin)
	env.syncNow(t, anna)
	if b := movieInfo(t, anna, arrivalID); b.Watches.Count != 1 {
		t.Fatalf("after the match: %+v", b.Watches)
	}
}

// Something played or marked between two library scans is on an item the
// scan hasn't stored yet: the poll stores the item (an episode with its
// show) and keeps the play with its own time.
func TestPlexPollStoresItemsAddedSinceTheScan(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	// As if Arrival and Severance had been added after the last scan.
	if _, err := env.db.Exec(`DELETE FROM media_server_items WHERE external_key IN (?, ?) AND type IN ('movie', 'show')
		AND server_id = (SELECT id FROM media_servers WHERE name = 'Example Home')`, plexfake.KeyArrival, plexfake.KeySeverance); err != nil {
		t.Fatal(err)
	}
	at := env.now().Add(-time.Hour).Truncate(time.Second)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyArrival, 0, at)
	// Marked by hand: no history row, only the state tells it.
	if err := env.plex.Play(plexfake.Control{Server: plexfake.Home, Account: "owner", Key: plexfake.KeySev101, Manual: true, At: at.Unix()}); err != nil {
		t.Fatal(err)
	}
	env.poll(t)
	if got := env.eventsOf(t, "anna@example.com"); strings.Join(got, ",") != "h@"+at.UTC().Format(time.DateTime)+",rk@"+at.UTC().Format(time.DateTime) {
		t.Fatalf("plays: %v", got)
	}
	if b := movieInfo(t, anna, arrivalID); b.Watches.Count != 1 {
		t.Fatalf("Arrival: %+v", b.Watches)
	}
	if b := serverInfo(t, anna, "/api/series/"+seriesPid(severanceID)); b.Watches.Count != 1 {
		t.Fatalf("Severance: %+v", b.Watches)
	}
}

// Plex's rating and progress are shown only while the account can read the
// server; the plays stay.
func TestPlexRatingAndProgressGoWhenTheServerRefusesTheToken(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	at := env.now().Add(-time.Hour).Truncate(time.Second)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyArrival, 0, at)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyArrival, 0.5, at.Add(time.Minute))
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyArrival, f64(8), at)
	env.poll(t)
	if b := movieInfo(t, anna, arrivalID); b.ServerRating == nil || b.ServerProgress == nil {
		t.Fatalf("before: %+v %+v", b.ServerRating, b.ServerProgress)
	}
	if _, err := env.db.Exec(`UPDATE media_server_access SET error = 'token_refused'`); err != nil {
		t.Fatal(err)
	}
	b := movieInfo(t, anna, arrivalID)
	if b.ServerRating != nil || b.ServerProgress != nil {
		t.Fatalf("a server that refused the token still shows: %+v %+v", b.ServerRating, b.ServerProgress)
	}
	if b.Watches.Count != 1 {
		t.Fatalf("plays: %+v", b.Watches)
	}
}

func TestPlexPollSkipsBlockedAccounts(t *testing.T) {
	env, _, _, _ := serverEnv(t)
	if _, err := env.db.Exec(`UPDATE accounts SET blocked_at = ? WHERE email = 'boris@example.com'`, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	at := env.now().Add(-time.Hour).Truncate(time.Second)
	// On his own server (only his state) and on the owner's (the owner's
	// history lists it too).
	env.plexPlay(t, plexfake.Other, "friend", plexfake.KeyParasite, 0, at)
	env.plexPlay(t, plexfake.Home, "friend", plexfake.KeyArrival, 0, at)
	env.plexRate(t, plexfake.Other, "friend", plexfake.KeyParasite, f64(10), at)
	env.sync(t)
	env.poll(t)
	var n int
	if err := env.db.QueryRow(`SELECT (SELECT COUNT(*) FROM watch_events w JOIN accounts u ON u.id = w.account_id WHERE u.email = 'boris@example.com')
		+ (SELECT COUNT(*) FROM media_server_item_states st JOIN media_server_accounts a ON a.id = st.media_server_account_id JOIN accounts u ON u.id = a.account_id
			WHERE u.email = 'boris@example.com')`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("a blocked user's Plex was read: %d rows (%v)", n, err)
	}

	// Unblocked, the next round reads it.
	if _, err := env.db.Exec(`UPDATE accounts SET blocked_at = NULL`); err != nil {
		t.Fatal(err)
	}
	env.poll(t)
	var plays, rated int
	if err := env.db.QueryRow(`SELECT (SELECT COUNT(*) FROM watch_events w JOIN accounts u ON u.id = w.account_id WHERE u.email = 'boris@example.com'),
		(SELECT COUNT(*) FROM media_server_item_states st JOIN media_server_accounts a ON a.id = st.media_server_account_id JOIN accounts u ON u.id = a.account_id
			WHERE u.email = 'boris@example.com' AND st.rating = 10)`).Scan(&plays, &rated); err != nil || plays != 2 || rated != 1 {
		t.Fatalf("after unblocking: %d plays, %d rated (%v)", plays, rated, err)
	}
}

// A play is stored with the server's name and stays after the server is
// gone; the history never holds a token.
func TestPlexPlaysStayAfterDisconnecting(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	at := env.now().Add(-time.Hour).Truncate(time.Second)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyArrival, 0, at)
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyArrival, f64(7), at)
	env.poll(t)
	for _, acc := range myMedia(t, anna) {
		resp := anna.do(t, http.MethodDelete, "/api/me/media/server-accounts/"+itoa(acc.ID), nil)
		expectStatus(t, resp, http.StatusNoContent)
		resp.Body.Close()
	}
	b := movieInfo(t, anna, arrivalID)
	if b.Watches.Count != 1 || *b.Watches.LastServer != "Example Home" {
		t.Fatalf("plays after disconnecting: %+v", b.Watches)
	}
	if b.ServerRating != nil {
		t.Fatalf("Plex's rating stays only while linked: %+v", b.ServerRating)
	}
	// Connected again, the same plays are not counted twice.
	env.plex.SignInAs("owner")
	connectPlex(t, anna)
	env.sync(t)
	if b := movieInfo(t, anna, arrivalID); b.Watches.Count != 1 {
		t.Fatalf("after connecting again: %+v", b.Watches)
	}
	var stored string
	rows, err := env.db.Query(`SELECT external_key || server_machine_id || server_name || COALESCE(item_key, '') FROM watch_events`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := rows.Scan(&stored); err != nil {
			t.Fatal(err)
		}
		for _, s := range plexSecrets() {
			if strings.Contains(stored, s) {
				t.Fatal("a token is stored with a play")
			}
		}
	}
}

// A rating on an item of a library Framepage hasn't stored yet (it was added
// on the server since the last sync) is read again once the library is: the
// cursor doesn't move past it.
func TestPlexPollWaitsForALibraryNotStoredYet(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	if _, err := env.db.Exec(`DELETE FROM media_libraries WHERE title = 'Movies'
		AND server_id = (SELECT id FROM media_servers WHERE name = 'Example Home')`); err != nil {
		t.Fatal(err)
	}
	at := env.now().Add(-2 * time.Hour).Truncate(time.Second)
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyArrival, f64(8), at)
	// A later rating in a library that is stored moves the read on.
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyPaddington, f64(6), at.Add(time.Hour))
	env.poll(t)
	if b := movieInfo(t, anna, arrivalID); b.ServerRating != nil {
		t.Fatalf("a rating without its library: %+v", b.ServerRating)
	}
	env.syncNow(t, anna) // the library is read again, then the poll
	if b := movieInfo(t, anna, arrivalID); b.ServerRating == nil || b.ServerRating.Value != 8 {
		t.Fatalf("after the library is stored: %+v", b.ServerRating)
	}
}
