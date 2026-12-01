package catalog

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"framepage/internal/mdblist"
	"framepage/internal/store"
)

// RatingsStaleAfter is how old a movie's ratings may get before the job asks
// again. A free MDBList key allows 1,000 requests a day and one request covers
// 200 movies, so a weekly refresh is cheap.
const RatingsStaleAfter = 7 * 24 * time.Hour

// MDBList is what the service needs from MDBList (*mdblist.Client).
type MDBList interface {
	MovieRatings(ctx context.Context, key string, tmdbIDs []int) (map[int]mdblist.Movie, error)
}

// RatingValue is one source's rating. Votes is nil when unknown.
type RatingValue struct {
	Value float64
	Votes *int
}

// Ratings are a movie's ratings from outside, by source; nil is "no value".
// TMDB's own vote stays on the title.
type Ratings struct {
	IMDb       *RatingValue
	RTCritics  *RatingValue // Rotten Tomatoes, percent
	RTAudience *RatingValue // Rotten Tomatoes, percent
	MCCritics  *RatingValue // Metascore, 0 to 100
	MCUsers    *RatingValue // 0 to 10
	// The movie's pages at Rotten Tomatoes and Metacritic, nil when unknown.
	RottenTomatoesURL *string
	MetacriticURL     *string
}

// SummarizeRatings arranges a title's stored ratings by source.
func SummarizeRatings(rows []store.TitleRating) Ratings {
	var out Ratings
	byCritics := func(r store.TitleRating, url **string) *RatingValue {
		if *url == nil {
			*url = sourceURL(r.Source, r.URL)
		}
		return &RatingValue{Value: r.Value, Votes: r.Votes}
	}
	// The critics' page is preferred over the audience's, whatever the row order.
	for _, r := range rows {
		switch r.Source {
		case store.RatingIMDb:
			out.IMDb = &RatingValue{Value: r.Value, Votes: r.Votes}
		case store.RatingTomatoes:
			out.RTCritics = byCritics(r, &out.RottenTomatoesURL)
		case store.RatingMetacritic:
			out.MCCritics = byCritics(r, &out.MetacriticURL)
		}
	}
	for _, r := range rows {
		switch r.Source {
		case store.RatingPopcorn:
			out.RTAudience = byCritics(r, &out.RottenTomatoesURL)
		case store.RatingMetacriticUser:
			out.MCUsers = byCritics(r, &out.MetacriticURL)
		}
	}
	return out
}

// RatingsNudge asks the ratings job to run soon (a movie was imported, a key
// saved). It never blocks and never queues more than one run.
// sourceSites are where a source's movie pages live. MDBList gives Rotten
// Tomatoes and Metacritic pages as paths ("/m/barbarian_2022", "/barbarian").
var sourceSites = map[string]struct{ base, host string }{
	store.RatingTomatoes:       {"https://www.rottentomatoes.com", "www.rottentomatoes.com"},
	store.RatingPopcorn:        {"https://www.rottentomatoes.com", "www.rottentomatoes.com"},
	store.RatingMetacritic:     {"https://www.metacritic.com/movie", "www.metacritic.com"},
	store.RatingMetacriticUser: {"https://www.metacritic.com/movie", "www.metacritic.com"},
}

// sourceURL turns a stored link into the movie's page at the source: a path
// is put on the source's site; a full address is kept only when it is an
// https page of that site. Anything else gives nil (no link).
func sourceURL(source string, stored *string) *string {
	site, ok := sourceSites[source]
	if !ok || stored == nil {
		return nil
	}
	raw := strings.TrimSpace(*stored)
	var full string
	switch {
	case strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//"):
		full = site.base + raw
	default:
		full = raw
	}
	u, err := url.Parse(full)
	if err != nil || u.Scheme != "https" || u.Host != site.host || u.User != nil {
		return nil
	}
	s := u.String()
	return &s
}

func (s *Service) RatingsNudge() {
	s.nudgeOnce.Do(func() { s.nudge = make(chan struct{}, 1) })
	select {
	case s.nudge <- struct{}{}:
	default:
	}
}

func (s *Service) nudged() <-chan struct{} {
	s.nudgeOnce.Do(func() { s.nudge = make(chan struct{}, 1) })
	return s.nudge
}

// RatingsLoop runs RefreshRatings at start, then every interval and whenever
// RatingsNudge is called, until ctx ends.
func (s *Service) RatingsLoop(ctx context.Context, log *slog.Logger, interval time.Duration) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		s.RefreshRatings(ctx, log)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-s.nudged():
		}
	}
}

// ratingsBatch is how many movies one MDBList request asks about.
const ratingsBatch = mdblist.MaxBatch

// RefreshRatings fetches the ratings of the movies that have none yet or whose
// ratings are stale, 200 movies per request, until none is due. It does
// nothing without an MDBList key. Rate limits and other trouble end this run
// quietly (the next one tries again); it never logs the key.
func (s *Service) RefreshRatings(ctx context.Context, log *slog.Logger) {
	if s.MDBList == nil {
		return
	}
	k, ok, err := s.Store.GetMDBListKey(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Error("ratings: read the MDBList key", "err", err)
		}
		return
	}
	if !ok {
		return
	}
	key, err := s.Secrets.Open(k.Sealed)
	if err != nil {
		log.Warn("ratings: the stored MDBList key can't be read (was data/secret.key replaced?)")
		return
	}
	staleBefore := s.Now().Add(-RatingsStaleAfter)
	updated := 0
	for ctx.Err() == nil {
		// The administrator may delete or replace the key while a long run
		// goes on: check it before every batch, and stop when it changed.
		if now, ok, err := s.Store.GetMDBListKey(ctx); err != nil || !ok || now.Sealed != k.Sealed {
			if updated > 0 {
				log.Info("ratings updated", "movies", updated)
			}
			return
		}
		targets, err := s.Store.TitlesNeedingRatings(ctx, staleBefore, ratingsBatch)
		if err != nil {
			if ctx.Err() == nil {
				log.Error("ratings: movies due", "err", err)
			}
			return
		}
		if len(targets) == 0 {
			break
		}
		ids := make([]int, len(targets))
		for i, t := range targets {
			ids[i] = t.TMDBID
		}
		found, err := s.MDBList.MovieRatings(ctx, key, ids)
		switch {
		case ctx.Err() != nil:
			return
		case errors.Is(err, mdblist.ErrRateLimited):
			log.Info("ratings: MDBList asks to slow down, trying again later", "updated", updated)
			return
		case err != nil:
			log.Warn("ratings: MDBList failed, trying again later", "err", err) // err never holds the key
			return
		}
		fetchedAt := s.Now()
		for _, t := range targets {
			m := found[t.TMDBID]
			if err := s.Store.SaveTitleRatings(ctx, t.TitleID, m.IMDbID, toTitleRatings(m.Ratings), fetchedAt); err != nil {
				if ctx.Err() == nil {
					log.Error("ratings: save", "title_id", t.TitleID, "err", err)
				}
				return
			}
			updated++
		}
	}
	if updated > 0 {
		log.Info("ratings updated", "movies", updated)
	}
}

func toTitleRatings(in []mdblist.Rating) []store.TitleRating {
	out := make([]store.TitleRating, 0, len(in))
	for _, r := range in {
		row := store.TitleRating{Source: r.Source, Value: r.Value, Votes: r.Votes}
		if r.URL != "" {
			u := r.URL
			row.URL = &u
		}
		out = append(out, row)
	}
	return out
}
