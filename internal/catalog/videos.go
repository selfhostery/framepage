package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"framepage/internal/store"
	"framepage/internal/tmdb"
)

// videoTypes is the order of the kinds of videos in the full list; every
// other kind follows.
var videoTypes = []string{"Trailer", "Teaser", "Clip", "Featurette", "Behind the Scenes", "Bloopers"}

func videoTypeRank(t string) int {
	if i := slices.Index(videoTypes, t); i >= 0 {
		return i
	}
	return len(videoTypes)
}

// videoFromTMDB turns TMDB's video into the stored one.
func videoFromTMDB(v tmdb.Video) store.Video {
	return store.Video{Key: v.Key, Lang: v.Language, Type: v.Type, Name: v.Name, Official: v.Official, PublishedAt: v.PublishedAt}
}

// videosFromTMDB collects a movie's videos from the answers of the movie
// request (one per language: they carry Russian, English and language-less
// videos alike) and, when the movie's original language is another one, from
// one more request for that language. YouTube videos only, each key once.
// A failed extra request is logged, not returned: ok is false and the movie
// stays "not looked up" for the backfill.
func (s *Service) videosFromTMDB(ctx context.Context, key tmdb.Key, tmdbID int, original string, answers map[string]tmdb.Movie) (videos []store.Video, ok bool) {
	var all []tmdb.Video
	for _, lang := range Languages {
		all = append(all, answers[lang].Videos.Results...)
	}
	if original != "" && !slices.Contains(Languages, original) {
		more, err := s.TMDB.Videos(ctx, key, tmdbID, original)
		if err != nil {
			slog.Warn("videos in the original language not imported with a movie", "tmdbId", tmdbID, "err", err)
			return nil, false
		}
		all = append(all, more...)
	}
	return storedVideos(all), true
}

// storedVideos keeps the YouTube videos, each key once (the first listing).
func storedVideos(all []tmdb.Video) []store.Video {
	out := []store.Video{}
	seen := map[string]bool{}
	for _, v := range tmdb.YouTubeVideos(all) {
		if !seen[v.Key] {
			seen[v.Key] = true
			out = append(out, videoFromTMDB(v))
		}
	}
	return out
}

// newerFirst orders videos newest first; the key keeps ties stable.
func newerFirst(a, b store.Video) int {
	if c := strings.Compare(b.PublishedAt, a.PublishedAt); c != 0 {
		return c
	}
	return strings.Compare(a.Key, b.Key)
}

// languagesOf is the answer language, then the movie's original one when it
// is another: the only languages videos are shown in.
func languagesOf(lang, original string) []string {
	langs := []string{lang}
	if original != "" && original != lang {
		langs = append(langs, original)
	}
	return langs
}

// VideosIn keeps the videos in the answer language or the original one.
func VideosIn(videos []store.Video, lang, original string) []store.Video {
	langs := languagesOf(lang, original)
	out := []store.Video{}
	for _, v := range videos {
		if v.Lang != "" && slices.Contains(langs, v.Lang) {
			out = append(out, v)
		}
	}
	return out
}

// MainTrailer is the video the movie page's trailer button plays, nil when
// there is none. In the answer language: the newest official trailer, else
// the newest trailer, else the newest teaser; the same in the original
// language when the first language has none. A video in any other language
// is never the trailer.
func MainTrailer(videos []store.Video, lang, original string) *store.Video {
	for _, l := range languagesOf(lang, original) {
		var inLang []store.Video
		for _, v := range videos {
			if v.Lang == l {
				inLang = append(inLang, v)
			}
		}
		slices.SortFunc(inLang, newerFirst)
		for _, pick := range []func(store.Video) bool{
			func(v store.Video) bool { return v.Type == "Trailer" && v.Official },
			func(v store.Video) bool { return v.Type == "Trailer" },
			func(v store.Video) bool { return v.Type == "Teaser" },
		} {
			if i := slices.IndexFunc(inLang, pick); i >= 0 {
				return &inLang[i]
			}
		}
	}
	return nil
}

// VideoLanguage is one language's number of videos.
type VideoLanguage struct {
	Lang  string
	Count int
}

// VideoList is a movie's videos as the videos page shows them.
type VideoList struct {
	Languages []VideoLanguage // the answer language, then the original; only those with videos
	Videos    []store.Video   // by type, newest first within a type
}

// MovieVideos lists the movie's videos in the answer language and the
// original one. It reads the catalog only and never imports: the movie page
// has already. ErrNotFound for a malformed id or a movie the catalog lacks.
func (s *Service) MovieVideos(ctx context.Context, publicID, lang string) (VideoList, error) {
	return s.videoList(ctx, publicID, lang, store.TitleTypeMovie)
}

// SeriesVideos is MovieVideos for a series.
func (s *Service) SeriesVideos(ctx context.Context, publicID, lang string) (VideoList, error) {
	return s.videoList(ctx, publicID, lang, store.TitleTypeSeries)
}

func (s *Service) videoList(ctx context.Context, publicID, lang, typ string) (VideoList, error) {
	id, err := s.titleIDOf(ctx, publicID, typ)
	if err != nil {
		return VideoList{}, err
	}
	t, err := s.Store.TitleByID(ctx, id)
	if err != nil {
		return VideoList{}, err
	}
	all, err := s.Store.VideosOf(ctx, id)
	if err != nil {
		return VideoList{}, err
	}
	out := VideoList{Languages: []VideoLanguage{}, Videos: VideosIn(all, lang, t.OriginalLanguage)}
	slices.SortStableFunc(out.Videos, func(a, b store.Video) int {
		if c := videoTypeRank(a.Type) - videoTypeRank(b.Type); c != 0 {
			return c
		}
		return newerFirst(a, b)
	})
	for _, l := range languagesOf(lang, t.OriginalLanguage) {
		n := 0
		for _, v := range out.Videos {
			if v.Lang == l {
				n++
			}
		}
		if n > 0 {
			out.Languages = append(out.Languages, VideoLanguage{Lang: l, Count: n})
		}
	}
	return out, nil
}

// HasVideo reports whether a video with this key is in the catalog.
func (s *Service) HasVideo(ctx context.Context, key string) (bool, error) {
	if !tmdb.ValidVideoKey(key) {
		return false, nil
	}
	return s.Store.HasVideo(ctx, key)
}

// BackfillVideos fetches the videos of catalog movies imported before they
// were kept (videos_checked_at is empty): like BackfillFacts, one movie at a
// time with a pause, until none is left. A movie that was looked up, or that
// TMDB can't give (movieOnly), is not tried again until the server restarts; a
// service failure (no key, TMDB down) leaves it for the next hourly run.
func (s *Service) BackfillVideos(ctx context.Context, pause time.Duration, log *slog.Logger) {
	if ok, err := s.HasKey(ctx); err != nil {
		if ctx.Err() == nil {
			log.Error("videos backfill", "err", err)
		}
		return
	} else if !ok {
		return
	}
	s.videosMu.Lock()
	defer s.videosMu.Unlock()
	if s.videosTried == nil {
		s.videosTried = map[int64]bool{}
	}
	next := func(ctx context.Context, after int64) (store.TitleRef, bool, error) {
		for {
			ref, ok, err := s.Store.NextWithoutVideosCheck(ctx, after)
			if err != nil || !ok || !s.videosTried[ref.ID] {
				return ref, ok, err
			}
			after = ref.ID
		}
	}
	backfillLoop(ctx, "videos backfill", pause, log, next, func(ctx context.Context, ref store.TitleRef) error {
		err := s.lookUpVideos(ctx, ref)
		if err == nil || movieOnly(err) {
			s.videosTried[ref.ID] = true
		}
		return err
	})
}

// lookUpVideos reads the movie's videos from TMDB (one request, two when its
// original language is neither Russian nor English) and stores them.
func (s *Service) lookUpVideos(ctx context.Context, ref store.TitleRef) error {
	key, err := s.key(ctx)
	if err != nil {
		return err
	}
	m, err := s.TMDB.Movie(ctx, key, ref.TMDBID, "en")
	if err != nil {
		return err
	}
	if m.ID != ref.TMDBID {
		return fmt.Errorf("tmdb answered for movie %d with id %d: %w %w", ref.TMDBID, m.ID, errWrongAnswer, tmdb.ErrUnavailable)
	}
	all := m.Videos.Results
	if o := m.OriginalLanguage; o != "" && !slices.Contains(Languages, o) {
		more, err := s.TMDB.Videos(ctx, key, ref.TMDBID, o)
		if err != nil {
			return err
		}
		all = append(all, more...)
	}
	return s.Store.SaveVideos(ctx, ref.ID, storedVideos(all), s.Now())
}
