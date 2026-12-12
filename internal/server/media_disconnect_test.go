package server

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"framepage/internal/mediaserver/plex/plexfake"
)

// Disconnecting the user's last media server account drops their open
// suggestions; the decided ones stay (docs/media-servers.md, "Disconnecting").
func TestDisconnectingTheLastAccountDropsOpenSuggestionsOnly(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	withMovieKey(t, admin)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	env.plex.SignInAs("owner")
	connectPlex(t, anna)
	env.sync(t)
	at := time.Date(2026, 5, 1, 20, 0, 0, 0, time.UTC)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInception, 0, at)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyArrival, 0, at.Add(time.Hour))
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeySpirited, 0, at.Add(2*time.Hour))
	env.syncNow(t, anna)
	declined := only(t, movieSuggestions(t, anna, inceptionID), "library")
	accepted := only(t, movieSuggestions(t, anna, arrivalID), "library")
	apply(t, anna, []ref{refOf(accepted)}, []ref{refOf(declined)})
	only(t, movieSuggestions(t, anna, spiritedID), "library")
	if b := bell(t, anna); b.Count == 0 || b.Suggestions.Titles != 1 {
		t.Fatalf("bell before: %+v", b)
	}
	states := func() string {
		var out []string
		rows, err := env.db.Query(`SELECT state FROM media_suggestions ORDER BY state`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		return strings.Join(out, ",")
	}
	disconnect := func(id int64) {
		t.Helper()
		expectStatus(t, anna.do(t, http.MethodDelete, "/api/me/media/server-accounts/"+strconv.FormatInt(id, 10), nil), http.StatusNoContent)
	}

	// A second account of Anna's: disconnecting one of two changes nothing.
	first := myMedia(t, anna)[0].ID
	env.plex.SignInAs("friend")
	second := connectPlex(t, anna)
	disconnect(second)
	if b := bell(t, anna); b.Suggestions.Titles != 1 {
		t.Fatalf("bell with an account left: %+v", b)
	}
	if got := states(); got != "accepted,declined,open" {
		t.Fatalf("states with an account left: %q", got)
	}

	// The last one: the open suggestion goes, the decided ones stay.
	disconnect(first)
	noSuggestions(t, movieSuggestions(t, anna, spiritedID), "after disconnecting")
	if b := bell(t, anna); b.Count != 0 || b.Suggestions.Titles != 0 {
		t.Fatalf("bell after: %+v", b)
	}
	if got := states(); got != "accepted,declined" {
		t.Fatalf("states after: %q", got)
	}

	// Connected anew: what was declined is not offered again.
	env.plex.SignInAs("owner")
	connectPlex(t, anna)
	env.syncNow(t, anna)
	noSuggestions(t, movieSuggestions(t, anna, inceptionID), "declined, after connecting anew")
}
