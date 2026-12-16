package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sync/errgroup"
)

// MaxAppend is how many items TMDB takes in one append_to_response; every
// season/N is one of them.
const MaxAppend = 20

// seriesExtras are appended to the first request of a series in each
// language; the rest of that request's room goes to seasons.
var seriesExtras = []string{"aggregate_credits", "content_ratings", "external_ids", "videos"}

// Series is /tv/{id} with its cast and crew over all seasons, age ratings,
// external ids, videos and every season with its episodes (Client.Series).
type Series struct {
	ID               int     `json:"id"`
	Name             string  `json:"name"`
	OriginalName     string  `json:"original_name"`
	OriginalLanguage string  `json:"original_language"`
	FirstAirDate     string  `json:"first_air_date"`
	LastAirDate      string  `json:"last_air_date"`
	Status           string  `json:"status"` // Returning Series, Ended, Canceled, In Production, Planned, Pilot
	Type             string  `json:"type"`   // Scripted, Miniseries, Documentary, Reality, …
	Overview         string  `json:"overview"`
	PosterPath       string  `json:"poster_path"`
	BackdropPath     string  `json:"backdrop_path"`
	VoteAverage      float64 `json:"vote_average"`
	VoteCount        int     `json:"vote_count"`
	NumberOfSeasons  int     `json:"number_of_seasons"`
	NumberOfEpisodes int     `json:"number_of_episodes"`
	EpisodeRunTime   []int   `json:"episode_run_time"`
	Genres           []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"genres"`
	OriginCountry       []string `json:"origin_country"`
	ProductionCompanies []struct {
		Name string `json:"name"`
	} `json:"production_companies"`
	Networks []struct {
		Name string `json:"name"`
	} `json:"networks"`
	CreatedBy []struct {
		ID          int    `json:"id"`
		Name        string `json:"name"`
		ProfilePath string `json:"profile_path"`
	} `json:"created_by"`
	// Seasons is TMDB's short list of the seasons; SeasonDetails has them in full.
	Seasons          []SeasonSummary `json:"seasons"`
	NextEpisodeToAir *struct {
		AirDate string `json:"air_date"`
	} `json:"next_episode_to_air"`
	AggregateCredits AggregateCredits `json:"aggregate_credits"`
	ContentRatings   struct {
		Results []struct {
			Country string `json:"iso_3166_1"`
			Rating  string `json:"rating"`
		} `json:"results"`
	} `json:"content_ratings"`
	ExternalIDs struct {
		IMDbID string `json:"imdb_id"`
	} `json:"external_ids"`
	// Videos are only the languages the request asked for (VideoLanguages).
	Videos struct {
		Results []Video `json:"results"`
	} `json:"videos"`
	// SeasonDetails are the seasons with their episodes, by season number.
	SeasonDetails map[int]Season `json:"-"`
}

// SeasonSummary is one season in a series' short list.
type SeasonSummary struct {
	SeasonNumber int    `json:"season_number"`
	EpisodeCount int    `json:"episode_count"`
	Name         string `json:"name"`
	AirDate      string `json:"air_date"`
}

// Season is /tv/{id}/season/{n}: a season with its episodes.
type Season struct {
	ID           int       `json:"id"`
	SeasonNumber int       `json:"season_number"`
	Name         string    `json:"name"`
	Overview     string    `json:"overview"`
	PosterPath   string    `json:"poster_path"`
	AirDate      string    `json:"air_date"`
	VoteAverage  float64   `json:"vote_average"`
	Episodes     []Episode `json:"episodes"`
	// AggregateCredits are the season's cast and crew over its episodes:
	// /tv/{id}/season/{n}/aggregate_credits, a request of its own (TMDB
	// can't append it to the series' request), see Client.Series.
	AggregateCredits AggregateCredits `json:"-"`
}

// AggregateCredits is the cast and crew of a series or a season over its
// episodes, with how many episodes each person is in.
type AggregateCredits struct {
	Cast []AggregateCast `json:"cast"`
	Crew []AggregateCrew `json:"crew"`
}

// Episode is one episode of a season with its crew and guest stars (the
// season's regular cast is in the season's AggregateCredits).
type Episode struct {
	ID            int           `json:"id"`
	SeasonNumber  int           `json:"season_number"`
	EpisodeNumber int           `json:"episode_number"`
	Name          string        `json:"name"`
	Overview      string        `json:"overview"`
	AirDate       string        `json:"air_date"` // "" or null when not known yet
	Runtime       int           `json:"runtime"`
	StillPath     string        `json:"still_path"`
	VoteAverage   float64       `json:"vote_average"`
	VoteCount     int           `json:"vote_count"`
	EpisodeType   string        `json:"episode_type"` // standard, finale, mid_season
	Crew          []EpisodeCrew `json:"crew"`
	GuestStars    []GuestStar   `json:"guest_stars"`
}

// EpisodeCrew is one job of a person on an episode.
type EpisodeCrew struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	ProfilePath string `json:"profile_path"`
	KnownFor    string `json:"known_for_department"`
	Department  string `json:"department"`
	Job         string `json:"job"`
}

// GuestStar is an actor who is in one episode only, not the season's cast.
type GuestStar struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	ProfilePath string `json:"profile_path"`
	KnownFor    string `json:"known_for_department"`
	Character   string `json:"character"`
	Order       int    `json:"order"`
}

// AggregateCast is an actor over all seasons with every character they played.
type AggregateCast struct {
	ID                int    `json:"id"`
	Name              string `json:"name"`
	ProfilePath       string `json:"profile_path"`
	KnownFor          string `json:"known_for_department"`
	Order             int    `json:"order"`
	TotalEpisodeCount int    `json:"total_episode_count"`
	Roles             []Role `json:"roles"`
}

// Role is a character an actor played in a series, in how many episodes.
type Role struct {
	Character    string `json:"character"`
	EpisodeCount int    `json:"episode_count"`
}

// AggregateCrew is a crew member over all seasons with every job they did.
type AggregateCrew struct {
	ID                int    `json:"id"`
	Name              string `json:"name"`
	ProfilePath       string `json:"profile_path"`
	KnownFor          string `json:"known_for_department"`
	Department        string `json:"department"`
	TotalEpisodeCount int    `json:"total_episode_count"`
	Jobs              []struct {
		Job          string `json:"job"`
		EpisodeCount int    `json:"episode_count"`
	} `json:"jobs"`
}

// GenreNames lists genre names in the language the series was fetched in.
func (s Series) GenreNames() []string {
	out := make([]string, 0, len(s.Genres))
	for _, g := range s.Genres {
		out = append(out, g.Name)
	}
	return out
}

// CompanyNames lists the production companies' names in TMDB order.
func (s Series) CompanyNames() []string {
	out := make([]string, 0, len(s.ProductionCompanies))
	for _, c := range s.ProductionCompanies {
		if c.Name != "" {
			out = append(out, c.Name)
		}
	}
	return out
}

// NetworkNames lists the networks' names in TMDB order.
func (s Series) NetworkNames() []string {
	out := make([]string, 0, len(s.Networks))
	for _, n := range s.Networks {
		if n.Name != "" {
			out = append(out, n.Name)
		}
	}
	return out
}

// seasonKey is how an appended season is named in TMDB's answer.
func seasonKey(n int) string { return "season/" + strconv.Itoa(n) }

// decodeSeries reads a /tv/{id} answer with its appended seasons.
func decodeSeries(raw json.RawMessage) (Series, error) {
	var s Series
	if err := json.Unmarshal(raw, &s); err != nil {
		return Series{}, fmt.Errorf("%w: bad response: %v", ErrUnavailable, err)
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(raw, &all); err != nil {
		return Series{}, fmt.Errorf("%w: bad response: %v", ErrUnavailable, err)
	}
	s.SeasonDetails = map[int]Season{}
	for k, v := range all {
		n, ok := strings.CutPrefix(k, "season/")
		if !ok {
			continue
		}
		num, err := strconv.Atoi(n)
		if err != nil {
			continue
		}
		var season Season
		if err := json.Unmarshal(v, &season); err != nil {
			return Series{}, fmt.Errorf("%w: bad season %d: %v", ErrUnavailable, num, err)
		}
		s.SeasonDetails[num] = season
	}
	return s, nil
}

// SeasonCreditsAtOnce is how many seasons' credits Client.Series asks for at
// the same time.
const SeasonCreditsAtOnce = 4

// Series returns a series in lang ("ru"/"en"/"de") with everything Framepage keeps:
// the details, cast and crew, age ratings, the IMDb id, videos (Russian, German,
// English and with no language) and every season with its episodes and its
// own cast and crew.
//
// The first request carries the extras and the seasons 0 to 15 (TMDB leaves
// out the ones a series doesn't have); the seasons it didn't bring, as its
// season list shows, follow in requests of MaxAppend seasons. Then each
// season's cast and crew is one more request (TMDB has no way to append it),
// SeasonCreditsAtOnce at a time.
func (c *Client) Series(ctx context.Context, key Key, id int, lang string) (Series, error) {
	first := slices.Clone(seriesExtras)
	for n := 0; len(first) < MaxAppend; n++ {
		first = append(first, seasonKey(n))
	}
	var raw json.RawMessage
	if err := c.get(ctx, key, "/tv/"+strconv.Itoa(id), map[string]string{
		"language": tmdbLanguage(lang), "append_to_response": strings.Join(first, ","),
		"include_video_language": VideoLanguages,
	}, &raw); err != nil {
		return Series{}, err
	}
	s, err := decodeSeries(raw)
	if err != nil {
		return Series{}, err
	}
	var missing []string
	for _, sum := range s.Seasons {
		if _, ok := s.SeasonDetails[sum.SeasonNumber]; !ok {
			missing = append(missing, seasonKey(sum.SeasonNumber))
		}
	}
	for len(missing) > 0 {
		batch := missing[:min(MaxAppend, len(missing))]
		missing = missing[len(batch):]
		var more json.RawMessage
		if err := c.get(ctx, key, "/tv/"+strconv.Itoa(id), map[string]string{
			"language": tmdbLanguage(lang), "append_to_response": strings.Join(batch, ","),
		}, &more); err != nil {
			return Series{}, err
		}
		next, err := decodeSeries(more)
		if err != nil {
			return Series{}, err
		}
		for n, season := range next.SeasonDetails {
			s.SeasonDetails[n] = season
		}
	}
	// A season TMDB lists but didn't send would be stored with no episodes,
	// and a later open never asks again: refuse the answer instead.
	for _, sum := range s.Seasons {
		if _, ok := s.SeasonDetails[sum.SeasonNumber]; !ok {
			return Series{}, fmt.Errorf("%w: season %d of series %d missing from the answer", ErrUnavailable, sum.SeasonNumber, id)
		}
	}
	if err := c.seasonCredits(ctx, key, id, lang, s.SeasonDetails); err != nil {
		return Series{}, err
	}
	return s, nil
}

// seasonCredits fills in the cast and crew of every season. A season TMDB
// has no credits for (404) keeps none; any other failure fails the series,
// so an import never stores a season without its people.
func (c *Client) seasonCredits(ctx context.Context, key Key, id int, lang string, seasons map[int]Season) error {
	numbers := make([]int, 0, len(seasons))
	for n := range seasons {
		numbers = append(numbers, n)
	}
	got := make([]AggregateCredits, len(numbers))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(SeasonCreditsAtOnce)
	for i, n := range numbers {
		g.Go(func() error {
			err := c.get(gctx, key, "/tv/"+strconv.Itoa(id)+"/season/"+strconv.Itoa(n)+"/aggregate_credits",
				map[string]string{"language": tmdbLanguage(lang)}, &got[i])
			if errors.Is(err, ErrNotFound) {
				return nil
			}
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return err
	}
	for i, n := range numbers {
		se := seasons[n]
		se.AggregateCredits = got[i]
		seasons[n] = se
	}
	return nil
}

// SeriesVideos returns the series' videos in the given languages (ISO 639-1
// codes), YouTube ones only.
func (c *Client) SeriesVideos(ctx context.Context, key Key, id int, langs ...string) ([]Video, error) {
	var body struct {
		Results []Video `json:"results"`
	}
	err := c.get(ctx, key, "/tv/"+strconv.Itoa(id)+"/videos", map[string]string{
		"include_video_language": strings.Join(langs, ","),
	}, &body)
	if err != nil {
		return nil, err
	}
	return YouTubeVideos(body.Results), nil
}

// Media types of search results.
const (
	MediaMovie  = "movie"
	MediaTV     = "tv"
	MediaPerson = "person"
)

// asMovieFields copies a series' own fields to the movie ones, so callers read
// one set.
func (r *SearchResult) asMovieFields() {
	if r.MediaType != MediaTV {
		return
	}
	r.Title, r.OriginalTitle, r.ReleaseDate = r.Name, r.OriginalName, r.FirstAirDate
}

// SearchSeries returns the first page of TMDB's series search in lang.
func (c *Client) SearchSeries(ctx context.Context, key Key, query, lang string) ([]SearchResult, error) {
	var body struct {
		Results []SearchResult `json:"results"`
	}
	err := c.get(ctx, key, "/search/tv", map[string]string{
		"query": query, "language": tmdbLanguage(lang), "include_adult": "false", "page": "1",
	}, &body)
	for i := range body.Results {
		body.Results[i].MediaType = MediaTV
		body.Results[i].asMovieFields()
	}
	return body.Results, err
}

// SearchMulti returns the first page of TMDB's search over movies and series
// together, in TMDB's own order; people are left out.
func (c *Client) SearchMulti(ctx context.Context, key Key, query, lang string) ([]SearchResult, error) {
	titles, _, err := c.SearchEverything(ctx, key, query, lang)
	return titles, err
}

// PersonResult is one person of TMDB's search (/search/person, or among
// /search/multi's results): what they are known for and a few titles they
// are known by (movies and series, their fields made the movie's).
type PersonResult struct {
	ID          int            `json:"id"`
	Name        string         `json:"name"`
	ProfilePath string         `json:"profile_path"`
	KnownFor    string         `json:"known_for_department"`
	Popularity  float64        `json:"popularity"`
	KnownTitles []SearchResult `json:"known_for"`
}

func (p *PersonResult) asMovieFields() {
	for i := range p.KnownTitles {
		p.KnownTitles[i].asMovieFields()
	}
}

// SearchEverything returns the first page of TMDB's search over movies,
// series and people together, in TMDB's own order: the titles and the people
// apart.
func (c *Client) SearchEverything(ctx context.Context, key Key, query, lang string) ([]SearchResult, []PersonResult, error) {
	var body struct {
		Results []json.RawMessage `json:"results"`
	}
	err := c.get(ctx, key, "/search/multi", map[string]string{
		"query": query, "language": tmdbLanguage(lang), "include_adult": "false", "page": "1",
	}, &body)
	if err != nil {
		return nil, nil, err
	}
	titles := make([]SearchResult, 0, len(body.Results))
	var people []PersonResult
	for _, raw := range body.Results {
		var kind struct {
			MediaType string `json:"media_type"`
		}
		if json.Unmarshal(raw, &kind) != nil {
			continue
		}
		switch kind.MediaType {
		case MediaMovie, MediaTV:
			var r SearchResult
			if json.Unmarshal(raw, &r) != nil {
				continue
			}
			r.asMovieFields()
			titles = append(titles, r)
		case MediaPerson:
			var p PersonResult
			if json.Unmarshal(raw, &p) != nil {
				continue
			}
			p.asMovieFields()
			people = append(people, p)
		}
	}
	return titles, people, nil
}

// SearchPeople returns the first page of TMDB's search for people in lang.
func (c *Client) SearchPeople(ctx context.Context, key Key, query, lang string) ([]PersonResult, error) {
	var body struct {
		Results []PersonResult `json:"results"`
	}
	err := c.get(ctx, key, "/search/person", map[string]string{
		"query": query, "language": tmdbLanguage(lang), "include_adult": "false", "page": "1",
	}, &body)
	for i := range body.Results {
		body.Results[i].asMovieFields()
	}
	return body.Results, err
}
