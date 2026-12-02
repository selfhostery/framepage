package catalog_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"framepage/internal/catalog"
	"framepage/internal/store"
	"framepage/internal/tmdb/tmdbfake"
)

func v(key, lang, typ string, official bool, at string) store.Video {
	return store.Video{Key: key, Lang: lang, Type: typ, Name: key, Official: official, PublishedAt: at}
}

func TestMainTrailerRule(t *testing.T) {
	vs := []store.Video{
		v("enOffOld", "en", "Trailer", true, "2014-01-01"),
		v("enOffNew", "en", "Trailer", true, "2014-06-01"),
		v("enFanNew", "en", "Trailer", false, "2015-01-01"),
		v("enTeaser", "en", "Teaser", true, "2013-01-01"),
		v("ruFan", "ru", "Trailer", false, "2014-02-01"),
		v("ruTeaser", "ru", "Teaser", true, "2014-03-01"),
		v("frOff", "fr", "Trailer", true, "2016-01-01"),
		v("enClip", "en", "Clip", true, "2020-01-01"),
	}
	key := func(lang, original string, list []store.Video) string {
		if m := catalog.MainTrailer(list, lang, original); m != nil {
			return m.Key
		}
		return ""
	}
	// The newest official trailer beats a newer unofficial one.
	if got := key("en", "en", vs); got != "enOffNew" {
		t.Errorf("en: %s", got)
	}
	// In the answer language, an unofficial trailer beats a teaser, and a
	// better trailer in the original language doesn't count.
	if got := key("ru", "en", vs); got != "ruFan" {
		t.Errorf("ru: %s", got)
	}
	// A teaser only when the language has no trailer; the original language's trailer waits.
	if got := key("ru", "en", []store.Video{vs[5], vs[0]}); got != "ruTeaser" {
		t.Errorf("ru teaser: %s", got)
	}
	// Nothing in the answer language: the original language, by the same rule.
	noRu := []store.Video{vs[0], vs[1], vs[2], vs[3], vs[6]}
	if got := key("ru", "en", noRu); got != "enOffNew" {
		t.Errorf("original fallback: %s", got)
	}
	// Never a video in another language, never a clip.
	if got := key("ru", "en", []store.Video{vs[6], v("deTrailer", "de", "Trailer", true, "2020-01-01")}); got != "" {
		t.Errorf("another language: %s", got)
	}
	if got := key("en", "en", []store.Video{vs[7]}); got != "" {
		t.Errorf("a clip: %s", got)
	}
	if got := key("en", "", nil); got != "" {
		t.Errorf("none: %s", got)
	}
	// An unknown original language is no fallback.
	if got := key("ru", "", noRu); got != "" {
		t.Errorf("no original: %s", got)
	}
	if n := len(catalog.VideosIn(vs, "ru", "en")); n != 7 {
		t.Errorf("videos in ru and en = %d, want 7", n)
	}
}

func TestImportStoresTheYouTubeVideos(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	p, err := e.svc.Movie(ctx, e.user.ID, pid(157336))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Videos) != 12 { // 15 listed, minus the Vimeo one, the bad key and the French one TMDB wasn't asked for
		t.Fatalf("%d videos: %+v", len(p.Videos), p.Videos)
	}
	byKey := map[string]store.Video{}
	for _, x := range p.Videos {
		byKey[x.Key] = x
	}
	if _, ok := byKey["vimeo000001"]; ok {
		t.Error("a Vimeo video was stored")
	}
	if _, ok := byKey["frTrailer01"]; ok {
		t.Error("a French video was stored")
	}
	if r := byKey["ruTrailer01"]; r.Lang != "ru" || r.Type != "Trailer" || !r.Official || r.PublishedAt != "2014-10-10T12:00:00.000Z" {
		t.Errorf("ru trailer: %+v", r)
	}
	if m := catalog.MainTrailer(p.Videos, "ru", p.Title.OriginalLanguage); m == nil || m.Key != "ruTrailer01" {
		t.Errorf("main trailer in ru: %+v", m)
	}
	if m := catalog.MainTrailer(p.Videos, "en", p.Title.OriginalLanguage); m == nil || m.Key != "enTrailer01" {
		t.Errorf("main trailer in en: %+v", m)
	}
	// A movie with none is still marked as fetched, and has no trailer.
	none, err := e.svc.Movie(ctx, e.user.ID, pid(496243))
	if err != nil || len(none.Videos) != 0 || catalog.MainTrailer(none.Videos, "en", "ko") != nil {
		t.Fatalf("none: %+v %v", none.Videos, err)
	}
	if _, ok, _ := e.store.NextWithoutVideosCheck(ctx, 0); ok {
		t.Fatal("both are checked")
	}
	// Spirited Away is Japanese: its Japanese trailer comes with one more request.
	ja, err := e.svc.Movie(ctx, e.user.ID, pid(129))
	if err != nil || len(ja.Videos) != 2 {
		t.Fatalf("Spirited Away: %+v %v", ja.Videos, err)
	}
	if m := catalog.MainTrailer(ja.Videos, "ru", "ja"); m == nil || m.Key != "jaTrailer01" {
		t.Errorf("a Russian page of a Japanese movie shows the Japanese trailer: %+v", m)
	}
}

func TestMovieVideosGroupsByTypeAndLanguage(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	if _, err := e.svc.Movie(ctx, e.user.ID, pid(157336)); err != nil {
		t.Fatal(err)
	}
	before := tmdbfake.Requests.Load()
	ru, err := e.svc.MovieVideos(ctx, pid(157336), "ru")
	if err != nil {
		t.Fatal(err)
	}
	if tmdbfake.Requests.Load() != before {
		t.Fatal("listing the videos called TMDB")
	}
	if len(ru.Languages) != 2 || ru.Languages[0] != (catalog.VideoLanguage{Lang: "ru", Count: 2}) || ru.Languages[1] != (catalog.VideoLanguage{Lang: "en", Count: 10}) {
		t.Fatalf("languages: %+v", ru.Languages)
	}
	var keys []string
	for _, x := range ru.Videos {
		keys = append(keys, x.Key)
	}
	// Trailers (newest first, languages mixed), teasers, clips, then the rest.
	got := strings.Join(keys, " ")
	want := "enTrailer02 ruTrailer01 enTrailer01 ruTeaser001 enTeaser001 " + // trailers, teasers
		"noThumb0001 enClipTwo01 enClipOne01 enFeature01 enBehind001 enBloopers1 enOpening01"
	if got != want {
		t.Fatalf("order:\n got %s\nwant %s", got, want)
	}
	// An English answer about an English movie: one language, listed once.
	en, err := e.svc.MovieVideos(ctx, pid(157336), "en")
	if err != nil || len(en.Languages) != 1 || en.Languages[0] != (catalog.VideoLanguage{Lang: "en", Count: 10}) || len(en.Videos) != 10 {
		t.Fatalf("en: %+v %v", en.Languages, err)
	}
	// Inception has only English videos: a Russian page lists just that language.
	if _, err := e.svc.Movie(ctx, e.user.ID, pid(27205)); err != nil {
		t.Fatal(err)
	}
	in, err := e.svc.MovieVideos(ctx, pid(27205), "ru")
	if err != nil || len(in.Languages) != 1 || in.Languages[0] != (catalog.VideoLanguage{Lang: "en", Count: 2}) {
		t.Fatalf("inception: %+v %v", in.Languages, err)
	}
	// It never imports.
	if _, err := e.svc.MovieVideos(ctx, pid(329865), "en"); !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("a movie the catalog lacks: %v", err)
	}
	if _, err := e.svc.MovieVideos(ctx, "nope", "en"); !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("a malformed id: %v", err)
	}
}

func TestBackfillFetchesTheVideosOfOlderMovies(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	ids := map[int]int64{}
	for _, tmdbID := range []int{157336, 1, 129} {
		title, err := e.store.UpsertTitle(ctx, store.Title{Type: store.TitleTypeMovie, TMDBID: tmdbID, OriginalTitle: "Old",
			Texts: map[string]store.TitleText{"en": {Title: "Old"}}}, e.now)
		if err != nil {
			t.Fatal(err)
		}
		ids[tmdbID] = title.ID
	}
	before := tmdbfake.Requests.Load()
	var logs bytes.Buffer
	e.svc.BackfillVideos(ctx, 0, logTo(&logs))
	// One request per movie (the one TMDB doesn't know included), and one more
	// for Spirited Away: its videos in Japanese, its original language.
	if n := tmdbfake.Requests.Load() - before; n != 4 {
		t.Errorf("TMDB requests = %d, want 4", n)
	}
	got, err := e.store.VideosOf(ctx, ids[157336])
	if err != nil || len(got) != 12 {
		t.Fatalf("Interstellar: %d videos, %v", len(got), err)
	}
	ja, _ := e.store.VideosOf(ctx, ids[129])
	if len(ja) != 2 {
		t.Fatalf("Spirited Away: %+v", ja)
	}
	if ref, ok, _ := e.store.NextWithoutVideosCheck(ctx, 0); !ok || ref.TMDBID != 1 {
		t.Fatalf("only the movie TMDB doesn't know is left: %+v %v", ref, ok)
	}
	if !strings.Contains(logs.String(), "videos backfill") {
		t.Fatalf("log: %q", logs.String())
	}
	before = tmdbfake.Requests.Load()
	e.svc.BackfillVideos(ctx, 0, quietLog())
	if n := tmdbfake.Requests.Load() - before; n != 0 {
		t.Errorf("second run: %d requests, want 0", n)
	}
}

func TestVideosBackfillWithoutAKeyDoesNothingAndStopsWhenTMDBIsInTrouble(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, false)
	for _, tmdbID := range []int{157336, 129} {
		if _, err := e.store.UpsertTitle(ctx, store.Title{Type: store.TitleTypeMovie, TMDBID: tmdbID, OriginalTitle: "Old"}, e.now); err != nil {
			t.Fatal(err)
		}
	}
	before := tmdbfake.Requests.Load()
	e.svc.BackfillVideos(ctx, 0, quietLog())
	if tmdbfake.Requests.Load() != before {
		t.Fatal("no key: TMDB was called")
	}
	e.setKey(t, tmdbfake.BusyAPIKey, "api_key")
	var logs bytes.Buffer
	e.svc.BackfillVideos(ctx, 0, logTo(&logs))
	if n := tmdbfake.Requests.Load() - before; n != 1 || !strings.Contains(logs.String(), "stopped") {
		t.Fatalf("%d requests, log %q", n, logs.String())
	}
	e.setKey(t, tmdbfake.ValidToken, "token")
	e.svc.BackfillVideos(ctx, 0, quietLog())
	if _, ok, _ := e.store.NextWithoutVideosCheck(ctx, 0); ok {
		t.Fatal("movies still have no videos")
	}
}
