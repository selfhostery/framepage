package server

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"framepage/internal/tmdb/tmdbfake"
)

type trailerBody struct {
	Key         string  `json:"key"`
	Name        string  `json:"name"`
	Type        string  `json:"type"`
	Lang        string  `json:"lang"`
	PublishedAt *string `json:"publishedAt"`
}

type trailerAnswer struct {
	Trailer    *trailerBody `json:"trailer"`
	VideoCount int          `json:"videoCount"`
}

func movieTrailer(t *testing.T, c *client, tmdbID int, lang string) trailerAnswer {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/movies/"+pidOf(tmdbID)+"?lang="+lang, nil)
	expectStatus(t, resp, http.StatusOK)
	var out trailerAnswer
	decode(t, resp, &out)
	return out
}

func TestMovieAnswerHasItsTrailerAndVideoCount(t *testing.T) {
	_, _, account := movieEnv(t)
	ru := movieTrailer(t, account, 157336, "ru")
	if ru.Trailer == nil || ru.Trailer.Key != "ruTrailer01" || ru.Trailer.Lang != "ru" || ru.Trailer.Type != "Trailer" ||
		ru.Trailer.Name != "Интерстеллар - Официальный трейлер" || ru.Trailer.PublishedAt == nil || *ru.Trailer.PublishedAt != "2014-10-10T12:00:00.000Z" {
		t.Fatalf("ru: %+v", ru.Trailer)
	}
	// Russian and English (the original language): 2 + 10.
	if ru.VideoCount != 12 {
		t.Fatalf("ru videoCount = %d", ru.VideoCount)
	}
	en := movieTrailer(t, account, 157336, "en")
	if en.Trailer == nil || en.Trailer.Key != "enTrailer01" || en.Trailer.Lang != "en" || en.VideoCount != 10 {
		t.Fatalf("en: %+v %d", en.Trailer, en.VideoCount)
	}
	// Inception has English videos only: the Russian page falls back to them.
	if in := movieTrailer(t, account, 27205, "ru"); in.Trailer == nil || in.Trailer.Key != "inTrailer01" || in.VideoCount != 2 {
		t.Fatalf("inception ru: %+v %d", in.Trailer, in.VideoCount)
	}
	// A movie with no videos: null and 0, in both languages.
	for _, lang := range []string{"en", "ru"} {
		if none := movieTrailer(t, account, 496243, lang); none.Trailer != nil || none.VideoCount != 0 {
			t.Fatalf("%s: %+v", lang, none)
		}
	}
}

type videosBody struct {
	Languages []struct {
		Lang  string `json:"lang"`
		Count int    `json:"count"`
	} `json:"languages"`
	Videos []struct {
		trailerBody
		Official bool `json:"official"`
	} `json:"videos"`
}

func movieVideos(t *testing.T, c *client, tmdbID int, lang string) videosBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/movies/"+pidOf(tmdbID)+"/videos?lang="+lang, nil)
	expectStatus(t, resp, http.StatusOK)
	var out videosBody
	decode(t, resp, &out)
	return out
}

func TestVideosEndpointGroupsByTypeAndLanguage(t *testing.T) {
	_, _, account := movieEnv(t)
	preview(t, account, "157336", "en") // imports it
	before := tmdbfake.Requests.Load()
	ru := movieVideos(t, account, 157336, "ru")
	if tmdbfake.Requests.Load() != before {
		t.Fatal("the videos endpoint called TMDB")
	}
	if len(ru.Languages) != 2 || ru.Languages[0].Lang != "ru" || ru.Languages[0].Count != 2 || ru.Languages[1].Lang != "en" || ru.Languages[1].Count != 10 {
		t.Fatalf("languages: %+v", ru.Languages)
	}
	if len(ru.Videos) != 12 {
		t.Fatalf("%d videos", len(ru.Videos))
	}
	var types []string
	for _, v := range ru.Videos {
		if v.Lang != "ru" && v.Lang != "en" {
			t.Fatalf("a video in %q", v.Lang)
		}
		if len(types) == 0 || types[len(types)-1] != v.Type {
			types = append(types, v.Type)
		}
	}
	if got := strings.Join(types, ","); got != "Trailer,Teaser,Clip,Featurette,Behind the Scenes,Bloopers,Opening Credits" {
		t.Fatalf("type order: %s", got)
	}
	if first := ru.Videos[0]; first.Key != "enTrailer02" || first.Official || first.PublishedAt == nil {
		t.Fatalf("newest trailer first: %+v", first)
	}
	if second := ru.Videos[1]; second.Key != "ruTrailer01" || !second.Official {
		t.Fatalf("second: %+v", second)
	}
	// No videos: empty lists, not nulls.
	preview(t, account, "496243", "en")
	if none := movieVideos(t, account, 496243, "en"); none.Languages == nil || none.Videos == nil || len(none.Videos) != 0 {
		t.Fatalf("none: %+v", none)
	}
}

func TestVideosEndpointDoesNotImportAndKnowsOnlyTheCatalog(t *testing.T) {
	_, _, account := movieEnv(t)
	before := tmdbfake.Requests.Load()
	expectError(t, account.do(t, http.MethodGet, "/api/movies/"+pidOf(157336)+"/videos", nil), http.StatusNotFound, "movie_not_found")
	expectError(t, account.do(t, http.MethodGet, "/api/movies/nope/videos", nil), http.StatusNotFound, "movie_not_found")
	if tmdbfake.Requests.Load() != before {
		t.Fatal("it called TMDB")
	}
}

func TestVideoThumbIsDownloadedOnceAndOnlyForKnownVideos(t *testing.T) {
	env, _, account := movieEnv(t)
	preview(t, account, "157336", "en")
	before := tmdbfake.ThumbRequests.Load()
	for i := 0; i < 3; i++ {
		resp := account.do(t, http.MethodGet, "/api/videos/ruTrailer01/thumb", nil)
		expectStatus(t, resp, http.StatusOK)
		if cc := resp.Header.Get("Cache-Control"); cc != "private, max-age=31536000, immutable" {
			t.Fatalf("Cache-Control = %q", cc)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if string(b) != string(tmdbfake.PNG) {
			t.Fatalf("body: %d bytes", len(b))
		}
	}
	if n := tmdbfake.ThumbRequests.Load() - before; n != 1 {
		t.Fatalf("downloads = %d, want 1", n)
	}
	if _, err := os.Stat(filepath.Join(env.dataDir, "video-thumbs", "ruTrailer01.jpg")); err != nil {
		t.Fatal(err)
	}
	// A key no movie has, a key of the wrong shape and the Vimeo one: 404, and nothing is fetched.
	for _, key := range []string{"zzzzzzzzzzz", "short", "vimeo000001", "frTrailer01", "..%2Fsecret"} {
		expectError(t, account.do(t, http.MethodGet, "/api/videos/"+key+"/thumb", nil), http.StatusNotFound, "video_not_found")
	}
	if n := tmdbfake.ThumbRequests.Load() - before; n != 1 {
		t.Fatalf("downloads after refusals = %d, want 1", n)
	}
	// YouTube without the thumbnail: 502, nothing kept.
	expectError(t, account.do(t, http.MethodGet, "/api/videos/"+tmdbfake.ThumbMissing+"/thumb", nil), http.StatusBadGateway, "image_unavailable")
	if _, err := os.Stat(filepath.Join(env.dataDir, "video-thumbs", tmdbfake.ThumbMissing+".jpg")); err == nil {
		t.Fatal("a failed download must leave nothing behind")
	}
}
