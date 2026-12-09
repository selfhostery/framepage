package server

import (
	"strings"
	"testing"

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
