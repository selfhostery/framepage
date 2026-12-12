package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"framepage/internal/mediaserver/plex/plexfake"
)

// The daily check and the last loose ends of Plex (docs/media-servers.md,
// "Background jobs"): once a day each account reads everything again and
// finds what the five-minute poll missed, by the same rules; an
// administrator who disconnects their Plex pauses the links on their
// servers until they connect the same account again; the problems that
// last wait in the bell and go by themselves.

// breakCursors moves every poll cursor far into the future, as a cursor
// that went wrong: the five-minute poll then misses what happens.
func (e *testEnv) breakCursors(t *testing.T) {
	t.Helper()
	future := e.now().Add(365 * 24 * time.Hour).UTC().Format(time.RFC3339Nano)
	if _, err := e.db.Exec(`UPDATE media_server_access SET movie_viewed_cursor = ?1, episode_viewed_cursor = ?1,
		movie_rated_cursor = ?1, show_rated_cursor = ?1, history_cursor = ?1`, future); err != nil {
		t.Fatal(err)
	}
}

// viewCount is the stored view count of an item on the home server for the
// user's accounts.
func (e *testEnv) viewCount(t *testing.T, email, key string) int {
	t.Helper()
	var n int
	if err := e.db.QueryRow(`SELECT COALESCE(SUM(st.view_count), 0) FROM media_server_item_states st
		JOIN media_server_items i ON i.id = st.item_id JOIN media_servers sv ON sv.id = i.server_id
		JOIN media_server_accounts a ON a.id = st.media_server_account_id JOIN accounts u ON u.id = a.account_id
		WHERE u.email = ? AND sv.machine_id = ? AND i.external_key = ?`, email, plexfake.HomeMachineID, key).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPlexDailyCheckFindsWhatThePollMissed(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	at0 := env.now().Add(-3 * time.Hour).Truncate(time.Second)
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyTotalRecall, f64(6), at0)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInception, 0, at0)
	env.poll(t)
	if b := movieInfo(t, anna, recallID); b.ServerRating == nil || b.ServerRating.Value != 6 {
		t.Fatalf("Total Recall rated: %+v", b.ServerRating)
	}
	if n := env.viewCount(t, "anna@example.com", plexfake.KeyInception); n != 1 {
		t.Fatalf("Inception's view count: %d", n)
	}

	// The cursors went wrong: a play, a rating, a removed rating and a mark
	// as unwatched happen, and the poll sees none of it.
	env.breakCursors(t)
	at1 := env.now().Add(-time.Hour).Truncate(time.Second)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInterstellar, 0, at1)
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyArrival, f64(8), at1)
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyTotalRecall, nil, at1)
	if err := env.plex.Unwatch(plexfake.Control{Server: plexfake.Home, Account: "owner", Key: plexfake.KeyInception}); err != nil {
		t.Fatal(err)
	}
	env.poll(t)
	if b := movieInfo(t, anna, interstellarID); b.Watches.Count != 0 {
		t.Fatalf("the poll read Interstellar: %+v", b.Watches)
	}
	if b := movieInfo(t, anna, arrivalID); b.ServerRating != nil {
		t.Fatalf("the poll read Arrival's rating: %+v", b.ServerRating)
	}

	// A day after the last check, the poll reads everything again.
	env.advance(DailyCheck)
	env.poll(t)
	if b := movieInfo(t, anna, interstellarID); b.Watches.Count != 1 {
		t.Fatalf("after the daily check, Interstellar: %+v", b.Watches)
	}
	s := only(t, movieSuggestions(t, anna, interstellarID), "library")
	if s.Status != "completed" {
		t.Fatalf("Interstellar's suggestion: %+v", s)
	}
	if b := movieInfo(t, anna, arrivalID); b.ServerRating == nil || b.ServerRating.Value != 8 {
		t.Fatalf("after the daily check, Arrival: %+v", b.ServerRating)
	}
	if b := movieInfo(t, anna, recallID); b.ServerRating != nil {
		t.Fatalf("after the daily check, Total Recall's removed rating: %+v", b.ServerRating)
	}
	// Marked unwatched: the state follows, the play stays in the history.
	if n := env.viewCount(t, "anna@example.com", plexfake.KeyInception); n != 0 {
		t.Fatalf("Inception's view count after the daily check: %d", n)
	}
	if b := movieInfo(t, anna, inceptionID); b.Watches.Count != 1 {
		t.Fatalf("Inception's history: %+v", b.Watches)
	}
	events := env.eventsOf(t, "anna@example.com")

	// Declined, it stays away through the next daily check; the history
	// isn't counted again.
	if r := apply(t, anna, nil, []ref{refOf(s)}); r.Declined != 1 {
		t.Fatalf("declining: %+v", r)
	}
	env.advance(DailyCheck)
	env.poll(t)
	noSuggestions(t, movieSuggestions(t, anna, interstellarID), "declined, after the next daily check")
	if got := env.eventsOf(t, "anna@example.com"); fmt.Sprint(got) != fmt.Sprint(events) {
		t.Fatalf("the plays after another daily check: %v, before %v", got, events)
	}
}

// DailyCheck is how long after a daily check the next one is due.
const DailyCheck = 24 * time.Hour

func TestPlexDailyCheckOnceADayPerAccountAndNotForTheBlocked(t *testing.T) {
	env, _, _, _ := serverEnv(t)
	var mu sync.Mutex
	full := 0
	env.setPlexHook(func(w http.ResponseWriter, r *http.Request) bool {
		// A read of the owner's movies from the beginning.
		q := r.URL.Query()
		if strings.HasPrefix(r.URL.Path, "/plex/home/library/all") && r.Header.Get("X-Plex-Token") == plexfake.KnownTokens().Owner &&
			q.Get("type") == "1" && q.Get("lastViewedAt>") == "0" {
			mu.Lock()
			full++
			mu.Unlock()
		}
		return false
	})
	defer env.setPlexHook(nil)
	fulls := func() int {
		mu.Lock()
		defer mu.Unlock()
		return full
	}

	// The polls of the day read from the cursors (a play moves the movies'
	// cursor on from the beginning).
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInception, 0, env.now().Add(-time.Hour))
	env.poll(t)
	mu.Lock()
	full = 0
	mu.Unlock()
	for range 5 {
		env.poll(t)
	}
	if n := fulls(); n != 0 {
		t.Fatalf("checks within the day: %d", n)
	}
	env.advance(DailyCheck)
	env.poll(t)
	env.poll(t)
	if n := fulls(); n != 1 {
		t.Fatalf("checks after a day: %d", n)
	}

	// A blocked account's media server account is skipped, and checked once unblocked.
	if _, err := env.db.Exec(`UPDATE accounts SET blocked_at = ? WHERE email = 'anna@example.com'`, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	env.advance(DailyCheck)
	env.poll(t)
	if n := fulls(); n != 1 {
		t.Fatalf("checks while blocked: %d", n)
	}
	if _, err := env.db.Exec(`UPDATE accounts SET blocked_at = NULL`); err != nil {
		t.Fatal(err)
	}
	env.poll(t)
	if n := fulls(); n != 2 {
		t.Fatalf("checks after unblocking: %d", n)
	}
}

type problemBody struct {
	Kind    string  `json:"kind"`
	Server  *string `json:"server"`
	Account *string `json:"account"`
}

// bellProblems lists the bell's notifications of media server problems as
// "kind server account" ("-" for none).
func bellProblems(t *testing.T, c *client) []string {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/me/notifications", nil)
	expectStatus(t, resp, http.StatusOK)
	var b struct {
		Notifications []problemBody `json:"notifications"`
	}
	if err := json.Unmarshal(readMediaBody(t, resp), &b); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, n := range b.Notifications {
		if n.Kind == "sync_ready" {
			continue
		}
		s, a := "-", "-"
		if n.Server != nil {
			s = *n.Server
		}
		if n.Account != nil {
			a = *n.Account
		}
		out = append(out, n.Kind+" "+s+" "+a)
	}
	return out
}

// notificationRows counts the user's notifications of a kind, done or not.
func (e *testEnv) notificationRows(t *testing.T, email, kind string) int {
	t.Helper()
	var n int
	if err := e.db.QueryRow(`SELECT COUNT(*) FROM notifications n JOIN accounts u ON u.id = n.account_id WHERE u.email = ? AND n.kind = ?`,
		email, kind).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestARefusedPlexSignInIsInTheBellOnceUntilSignedInAgain(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	env.setPlexHook(func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/plextv/api/v2/resources" || r.Header.Get("X-Plex-Token") != plexfake.KnownTokens().Owner {
			return false
		}
		w.WriteHeader(http.StatusUnauthorized)
		return true
	})
	env.sync(t)
	env.sync(t)
	if p := bellProblems(t, anna); len(p) != 1 || !strings.HasPrefix(p[0], "plex_signin - ") || strings.HasSuffix(p[0], " -") {
		t.Fatalf("Anna's bell: %v", p)
	}
	if n := env.notificationRows(t, "anna@example.com", "plex_signin"); n != 1 {
		t.Fatalf("plex_signin rows: %d", n)
	}

	env.setPlexHook(nil)
	env.plex.SignInAs("owner")
	connectPlex(t, anna)
	if p := bellProblems(t, anna); len(p) != 0 {
		t.Fatalf("Anna's bell after signing in again: %v", p)
	}
	env.sync(t)
	if n := env.notificationRows(t, "anna@example.com", "plex_signin"); n != 1 {
		t.Fatalf("plex_signin rows after signing in again: %d", n)
	}
}

func TestAServerDownForADayIsInTheBellUntilItAnswers(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	closed := httptest.NewServer(http.NotFoundHandler())
	closedURL := closed.URL
	closed.Close()
	env.rewriteResources(t, func(list []map[string]any) []map[string]any {
		for _, sv := range list {
			if sv["clientIdentifier"] != plexfake.HomeMachineID {
				continue
			}
			conns, _ := sv["connections"].([]any)
			for _, c := range conns {
				c.(map[string]any)["uri"] = closedURL
			}
		}
		return list
	})

	// The token was refused there for two days before: that is no time down.
	if _, err := env.db.Exec(`UPDATE media_server_access SET error = 'token_refused', error_since = ?
		WHERE server_id = (SELECT id FROM media_servers WHERE machine_id = ?)`,
		env.now().Add(-48*time.Hour).UTC().Format(time.RFC3339Nano), plexfake.HomeMachineID); err != nil {
		t.Fatal(err)
	}

	// Down for a short while: nothing in the bell.
	env.sync(t) // marks it unreachable
	env.advance(20 * time.Hour)
	env.sync(t)
	if p := bellProblems(t, anna); len(p) != 0 {
		t.Fatalf("after 22 hours: %v", p)
	}
	// More than a day: one notification, however often it is checked.
	env.sync(t)
	env.sync(t)
	if p := bellProblems(t, anna); fmt.Sprint(p) != "[server_down Example Home -]" {
		t.Fatalf("after a day: %v", p)
	}
	if n := env.notificationRows(t, "anna@example.com", "server_down"); n != 1 {
		t.Fatalf("server_down rows: %d", n)
	}

	// It answers again: the notification goes by itself.
	env.setPlexHook(nil)
	env.sync(t)
	if p := bellProblems(t, anna); len(p) != 0 {
		t.Fatalf("after it answers: %v", p)
	}
}

func TestPlexDailyCheckThatRunsOutOfTimeDoesntHoldUpThePoll(t *testing.T) {
	env, _, _, _ := serverEnv(t)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInception, 0, env.now().Add(-time.Hour))
	env.poll(t)
	var mu sync.Mutex
	full, slow := 0, true
	env.setPlexHook(func(w http.ResponseWriter, r *http.Request) bool {
		q := r.URL.Query()
		if strings.HasPrefix(r.URL.Path, "/plex/home/library/all") && r.Header.Get("X-Plex-Token") == plexfake.KnownTokens().Owner &&
			q.Get("type") == "1" && q.Get("lastViewedAt>") == "0" {
			mu.Lock()
			full++
			s := slow
			mu.Unlock()
			if s {
				time.Sleep(300 * time.Millisecond)
			}
		}
		return false
	})
	defer env.setPlexHook(nil)
	env.media.FullCheckTimeout = 100 * time.Millisecond

	// The check runs out of time: it counts as done, the next polls read
	// from the cursors again, and the next check is a day later.
	env.advance(DailyCheck)
	env.poll(t)
	mu.Lock()
	slow = false
	mu.Unlock()
	env.poll(t)
	env.poll(t)
	mu.Lock()
	got := full
	mu.Unlock()
	if got != 1 {
		t.Fatalf("full reads after a check ran out of time: %d", got)
	}
	env.advance(DailyCheck)
	env.poll(t)
	mu.Lock()
	got = full
	mu.Unlock()
	if got != 2 {
		t.Fatalf("full reads a day later: %d", got)
	}
}
