package plex

import (
	"testing"

	"framepage/internal/mediaserver"
)

func TestParseGUIDs(t *testing.T) {
	cases := []struct {
		name  string
		guid  string
		guids []string
		want  mediaserver.IDs
	}{
		{"matched movie", "plex://movie/5d776cac47dd6e001f6ee059",
			[]string{"imdb://tt1160419", "tmdb://438631", "tvdb://6187"},
			mediaserver.IDs{TMDB: 438631, IMDb: "tt1160419", TVDB: 6187}},
		{"episode", "plex://episode/5d9c0fc37b5c2e001e6a7045", []string{"tmdb://62085", "tvdb://349232"},
			mediaserver.IDs{TMDB: 62085, TVDB: 349232}},
		{"not matched", "local://3", nil, mediaserver.IDs{}},
		{"broken values are left out", "plex://movie/x",
			[]string{"tmdb://abc", "imdb://nm0634240", "tvdb://-5", "tmdb", "unknown://1"}, mediaserver.IDs{}},
		{"old agent, imdb", "com.plexapp.agents.imdb://tt0816692?lang=en", nil, mediaserver.IDs{IMDb: "tt0816692"}},
		{"old agent, tmdb", "com.plexapp.agents.themoviedb://27205?lang=en", nil, mediaserver.IDs{TMDB: 27205}},
		{"old agent, tvdb show", "com.plexapp.agents.thetvdb://81189?lang=en", nil, mediaserver.IDs{TVDB: 81189}},
		{"old agent, tvdb episode names the show", "com.plexapp.agents.thetvdb://81189/1/1?lang=en", nil, mediaserver.IDs{}},
		{"the Guid list wins over the old guid", "com.plexapp.agents.imdb://tt0000001?lang=en", []string{"tmdb://5"},
			mediaserver.IDs{TMDB: 5}},
	}
	for _, c := range cases {
		if got := ParseGUIDs(c.guid, c.guids); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
	if !(mediaserver.IDs{}).Empty() || (mediaserver.IDs{TVDB: 1}).Empty() {
		t.Error("IDs.Empty")
	}
}
