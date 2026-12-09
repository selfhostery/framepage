package server

import (
	"strings"
	"testing"
	"time"

	"framepage/internal/mediaserver/plex"
	"framepage/internal/mediaserver/plex/plexfake"
)

func TestMCPGetMovieTellsWhereItIsOnMyServers(t *testing.T) {
	env, _, anna, boris := serverEnv(t)
	type out struct {
		OnMyServers []onServerBody `json:"on_my_servers"`
	}
	get := func(c *client, tmdbID int) (out, string) {
		t.Helper()
		s := connectMCP(t, env, newMCPToken(t, c, "read"))
		var o out
		res := call(t, s, "get_movie", map[string]any{"id": pidOf(tmdbID)}, &o)
		if res.IsError {
			t.Fatalf("get_movie: %s", resultText(res))
		}
		return o, resultText(res)
	}
	o, text := get(anna, arrivalID)
	want := plex.WebURL(env.plexSrv.URL+"/plexapp", plexfake.HomeMachineID, plexfake.KeyArrival)
	if len(o.OnMyServers) != 1 || o.OnMyServers[0].Name != "Example Home" || o.OnMyServers[0].URL != want || !strings.Contains(text, "On the user's server: Example Home") {
		t.Fatalf("anna: %+v %q", o.OnMyServers, text)
	}
	// Only what the token's user can open, and [] (not null) when nothing.
	if o, text := get(boris, spiritedID); o.OnMyServers == nil || len(o.OnMyServers) != 0 || strings.Contains(text, "On the user's server") {
		t.Fatalf("boris: %+v %q", o.OnMyServers, text)
	}
}

func TestMCPGetMovieTellsWhatPlexSays(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	type out struct {
		ServerRating  *float64 `json:"server_rating"`
		TimesWatched  int      `json:"times_watched"`
		LastWatchedAt *string  `json:"last_watched_at"`
	}
	get := func(tmdbID int) (out, string) {
		t.Helper()
		s := connectMCP(t, env, newMCPToken(t, anna, "read"))
		var o out
		res := call(t, s, "get_movie", map[string]any{"id": pidOf(tmdbID)}, &o)
		if res.IsError {
			t.Fatalf("get_movie: %s", resultText(res))
		}
		return o, resultText(res)
	}
	if o, text := get(arrivalID); o.ServerRating != nil || o.TimesWatched != 0 || o.LastWatchedAt != nil || strings.Contains(text, "Plex") {
		t.Fatalf("before any play: %+v %q", o, text)
	}
	played := time.Date(2026, 3, 12, 20, 15, 0, 0, time.UTC)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyArrival, 0, played)
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyArrival, f64(8.5), played)
	env.poll(t)
	o, text := get(arrivalID)
	if o.ServerRating == nil || *o.ServerRating != 8.5 || o.TimesWatched != 1 || o.LastWatchedAt == nil || *o.LastWatchedAt != "2026-03-12T20:15:00Z" ||
		!strings.Contains(text, "Rated 8.5 in Plex.") || !strings.Contains(text, "Watched 1 time(s)") {
		t.Fatalf("after a play: %+v %q", o, text)
	}
}
