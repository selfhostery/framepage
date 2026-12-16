package tmdbfake

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
)

// Video is one video a movie has on TMDB. Lang is ISO 639-1, "" for none.
type Video struct {
	Key, Site, Type, Name string
	Official              bool
	Published             string
	Lang                  string
}

// ThumbRequests counts the thumbnails the fake YouTube served, so tests can
// check that each one is downloaded once.
var ThumbRequests atomic.Int64

// ThumbMissing is a video key whose thumbnail the fake answers 404 for.
const ThumbMissing = "noThumb0001"

// The videos of the movies the fake knows; the others have none. Interstellar
// has many in English, two in Russian (one official trailer), a French one
// that must never show, and one on Vimeo the client must drop. Inception has
// English videos only; Spirited Away has one Japanese trailer, its original
// language, which TMDB gives only when that language is asked for.
var videosOf = map[int][]Video{
	157336: {
		{"enTrailer01", "YouTube", "Trailer", "Interstellar - Official Trailer", true, "2014-10-01T15:00:07.000Z", "en"},
		{"enTrailer02", "YouTube", "Trailer", "Interstellar - Fan Trailer", false, "2014-12-01T10:00:00.000Z", "en"},
		{"enTeaser001", "YouTube", "Teaser", "Interstellar - Teaser", true, "2014-06-01T09:00:00.000Z", "en"},
		{"enClipOne01", "YouTube", "Clip", "Docking scene", true, "2014-11-10T09:00:00.000Z", "en"},
		{"enClipTwo01", "YouTube", "Clip", "Tesseract scene", true, "2014-11-20T09:00:00.000Z", "en"},
		{"enFeature01", "YouTube", "Featurette", "Inside the wormhole", true, "2014-11-01T09:00:00.000Z", "en"},
		{"enBehind001", "YouTube", "Behind the Scenes", "Making of the ship", false, "2014-11-02T09:00:00.000Z", "en"},
		{"enBloopers1", "YouTube", "Bloopers", "Gag reel", false, "2015-03-01T09:00:00.000Z", "en"},
		{"enOpening01", "YouTube", "Opening Credits", "Opening credits", false, "2014-11-03T09:00:00.000Z", "en"},
		{"vimeo000001", "Vimeo", "Trailer", "A trailer on Vimeo", true, "2014-10-02T09:00:00.000Z", "en"},
		{"bad key!!!!", "YouTube", "Trailer", "A key of the wrong shape", true, "2014-10-02T09:00:00.000Z", "en"},
		{"ruTrailer01", "YouTube", "Trailer", "Интерстеллар - Официальный трейлер", true, "2014-10-10T12:00:00.000Z", "ru"},
		{"ruTeaser001", "YouTube", "Teaser", "Интерстеллар - Тизер", false, "2014-06-10T12:00:00.000Z", "ru"},
		{"deTrailer01", "YouTube", "Trailer", "Interstellar - Trailer (Deutsch)", true, "2014-10-12T12:00:00.000Z", "de"},
		{"frTrailer01", "YouTube", "Trailer", "Interstellar - Bande-annonce", true, "2014-10-20T12:00:00.000Z", "fr"},
		{ThumbMissing, "YouTube", "Clip", "A clip whose thumbnail is gone", false, "2014-11-21T09:00:00.000Z", "en"},
	},
	27205: {
		{"inTrailer01", "YouTube", "Trailer", "Inception - Trailer", false, "2010-05-01T09:00:00.000Z", "en"},
		{"inClipOne01", "YouTube", "Clip", "The hallway fight", true, "2010-07-20T09:00:00.000Z", "en"},
	},
	129: {
		{"jaTrailer01", "YouTube", "Trailer", "千と千尋の神隠し 予告編", true, "2001-06-01T09:00:00.000Z", "ja"},
		{"enTrailer0S", "YouTube", "Trailer", "Spirited Away - Trailer", true, "2002-09-01T09:00:00.000Z", "en"},
	},
}

// videosJSON answers like TMDB: only the videos in the asked languages
// ("null" is the ones with no language); with none asked, the request's own.
func videosJSON(id int, asked, requestLang string) []map[string]any {
	var want []string
	if asked != "" {
		want = strings.Split(asked, ",")
	} else {
		want = []string{strings.SplitN(requestLang, "-", 2)[0]}
	}
	out := []map[string]any{}
	for _, v := range videosOf[id] {
		lang := v.Lang
		if lang == "" {
			lang = "null"
		}
		if !slices.Contains(want, lang) {
			continue
		}
		out = append(out, map[string]any{
			"iso_639_1": nullable(v.Lang), "iso_3166_1": "US", "name": v.Name, "key": v.Key, "site": v.Site,
			"size": 1080, "type": v.Type, "official": v.Official, "published_at": v.Published, "id": "v-" + v.Key,
		})
	}
	return out
}

func registerVideos(mux *http.ServeMux) {
	mux.HandleFunc("GET /3/movie/{id}/videos", func(w http.ResponseWriter, r *http.Request) {
		Requests.Add(1)
		if !authorize(w, r) {
			return
		}
		id, _ := strconv.Atoi(r.PathValue("id"))
		if _, ok := movieByID(id); !ok {
			notFound(w)
			return
		}
		q := r.URL.Query()
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "results": videosJSON(id, q.Get("include_video_language"), q.Get("language"))})
	})
	// The fake YouTube thumbnails: https://i.ytimg.com/vi/{key}/hqdefault.jpg.
	mux.HandleFunc("GET /yt/vi/{key}/hqdefault.jpg", func(w http.ResponseWriter, r *http.Request) {
		ThumbRequests.Add(1)
		if r.PathValue("key") == ThumbMissing {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(PNG)
	})
}
