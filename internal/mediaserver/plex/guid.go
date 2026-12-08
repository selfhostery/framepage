package plex

import (
	"regexp"
	"strconv"
	"strings"

	"framepage/internal/mediaserver"
)

var imdbShape = regexp.MustCompile(`^tt\d{5,12}$`)

// ParseGUIDs reads an item's external ids from its Guid list ("tmdb://438631",
// "imdb://tt1160419", "tvdb://6187"; for an episode tmdb:// is TMDB's id of
// the episode). An item Plex couldn't match ("local://3") has none.
//
// Libraries still on Plex's old agents have no Guid list; their own guid
// names one id ("com.plexapp.agents.imdb://tt0816692?lang=en",
// "com.plexapp.agents.themoviedb://27205?lang=en"). It is used when the list
// is empty and it names a whole title (an old agent's episode guid,
// "…thetvdb://81189/1/1", names the show and is left out). The old agents'
// guids come from python-plexapi, not checked on a server.
func ParseGUIDs(guid string, guids []string) mediaserver.IDs {
	var ids mediaserver.IDs
	for _, g := range guids {
		scheme, value, ok := strings.Cut(g, "://")
		if !ok {
			continue
		}
		setID(&ids, scheme, value)
	}
	if len(guids) == 0 {
		if scheme, value, ok := strings.Cut(guid, "://"); ok {
			value, _, _ = strings.Cut(value, "?")
			if !strings.Contains(value, "/") {
				switch scheme {
				case "com.plexapp.agents.imdb":
					setID(&ids, "imdb", value)
				case "com.plexapp.agents.themoviedb":
					setID(&ids, "tmdb", value)
				case "com.plexapp.agents.thetvdb":
					setID(&ids, "tvdb", value)
				}
			}
		}
	}
	return ids
}

func setID(ids *mediaserver.IDs, scheme, value string) {
	switch scheme {
	case "tmdb":
		if n, err := strconv.Atoi(value); err == nil && n > 0 {
			ids.TMDB = n
		}
	case "tvdb":
		if n, err := strconv.Atoi(value); err == nil && n > 0 {
			ids.TVDB = n
		}
	case "imdb":
		if imdbShape.MatchString(value) {
			ids.IMDb = value
		}
	}
}
