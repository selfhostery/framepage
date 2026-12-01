// Package mdblist talks to the MDBList API, which gathers movie ratings from
// IMDb, Rotten Tomatoes and Metacritic. Pages never wait for it: it is only
// used when the administrator saves a key and from a background job.
package mdblist

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Errors callers can check with errors.Is.
var (
	ErrBadFormat   = errors.New("mdblist: not an MDBList key")
	ErrRejected    = errors.New("mdblist: key rejected")
	ErrRateLimited = errors.New("mdblist: too many requests")
	ErrUnavailable = errors.New("mdblist: service unavailable")
)

// RateLimitedError is ErrRateLimited with the wait MDBList asked for (zero
// when it didn't say). errors.Is(err, ErrRateLimited) is true for it.
type RateLimitedError struct {
	RetryAfter time.Duration
}

func (e *RateLimitedError) Error() string { return ErrRateLimited.Error() }

// Is makes a RateLimitedError match ErrRateLimited.
func (e *RateLimitedError) Is(target error) bool { return target == ErrRateLimited }

// MaxBatch is how many movies one request may ask about.
const MaxBatch = 200

// The ratings sources kept, as MDBList names them.
const (
	SourceIMDb           = "imdb"
	SourceTomatoes       = "tomatoes"       // Rotten Tomatoes critics, percent
	SourcePopcorn        = "popcorn"        // Rotten Tomatoes audience, percent
	SourceMetacritic     = "metacritic"     // Metascore, 0 to 100
	SourceMetacriticUser = "metacriticuser" // Metacritic users, 0 to 10
)

var keyShape = regexp.MustCompile(`^[A-Za-z0-9_-]{10,128}$`)

// Rating is one source's rating of a movie.
type Rating struct {
	Source string
	Value  float64
	Votes  *int   // nil when unknown
	URL    string // the movie's page at the source, "" when unknown
}

// Movie is what MDBList knows about one movie.
type Movie struct {
	IMDbID  string // "" when unknown
	Ratings []Rating
}

// Client calls the MDBList API.
type Client struct {
	baseURL string
	http    *http.Client
}

// New returns a client for baseURL (e.g. https://api.mdblist.com).
func New(baseURL string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		http: &http.Client{
			Timeout: 10 * time.Second,
			// The key travels in the address: never follow a redirect to another
			// scheme or host, where it could leak or go out in clear text.
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return errors.New("mdblist: too many redirects")
				}
				if req.URL.Scheme != via[0].URL.Scheme || req.URL.Host != via[0].URL.Host {
					return errors.New("mdblist: redirect to another address refused")
				}
				return nil
			},
		},
	}
}

func (c *Client) request(ctx context.Context, method, path, key string, body []byte) (*http.Request, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, rd)
	if err != nil {
		return nil, ErrUnavailable // never wrap: the address is not for logs
	}
	req.URL.RawQuery = url.Values{"apikey": {key}}.Encode()
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

// statusError turns a non-200 answer into one of the package's errors.
func statusError(resp *http.Response) error {
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrRejected
	case http.StatusTooManyRequests:
		e := &RateLimitedError{}
		if secs, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && secs > 0 {
			e.RetryAfter = time.Duration(secs) * time.Second
		}
		return e
	default:
		return fmt.Errorf("%w (status %d)", ErrUnavailable, resp.StatusCode)
	}
}

// CheckKey asks MDBList whether the key works. It returns ErrBadFormat,
// ErrRejected, ErrRateLimited or ErrUnavailable.
func (c *Client) CheckKey(ctx context.Context, key string) error {
	key = strings.TrimSpace(key)
	if !keyShape.MatchString(key) {
		return ErrBadFormat
	}
	req, err := c.request(ctx, http.MethodGet, "/user", key, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return ErrUnavailable // never wrap err: url.Error would print the key
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return statusError(resp)
	}
	return nil
}

// MovieRatings asks for the ratings of movies by TMDB id (any number; sent
// MaxBatch at a time). Movies MDBList doesn't know, or knows no rating for,
// are missing from the map or have no ratings.
func (c *Client) MovieRatings(ctx context.Context, key string, tmdbIDs []int) (map[int]Movie, error) {
	out := map[int]Movie{}
	for start := 0; start < len(tmdbIDs); start += MaxBatch {
		chunk := tmdbIDs[start:min(start+MaxBatch, len(tmdbIDs))]
		if err := c.batch(ctx, key, chunk, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (c *Client) batch(ctx context.Context, key string, ids []int, out map[int]Movie) error {
	body, _ := json.Marshal(map[string]any{"ids": ids})
	req, err := c.request(ctx, http.MethodPost, "/tmdb/movie/", strings.TrimSpace(key), body)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return ErrUnavailable // never wrap err: url.Error would print the key
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return statusError(resp)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return ErrUnavailable
	}
	items, err := parseItems(raw)
	if err != nil {
		return fmt.Errorf("%w: bad response: %v", ErrUnavailable, err)
	}
	asked := make(map[int]bool, len(ids))
	for _, id := range ids {
		asked[id] = true
	}
	for _, it := range items {
		id, ok := it.tmdbID()
		if !ok || !asked[id] {
			continue
		}
		out[id] = Movie{IMDbID: it.imdbID(), Ratings: it.ratings()}
	}
	return nil
}

// parseItems reads the answer: a JSON list of items, or an object holding the
// list under "movies", "items", "results" or "data".
func parseItems(raw []byte) ([]item, error) {
	var items []item
	if err := json.Unmarshal(raw, &items); err == nil {
		return items, nil
	}
	var wrapped map[string]json.RawMessage
	if err := json.Unmarshal(raw, &wrapped); err != nil {
		return nil, err
	}
	for _, k := range []string{"movies", "items", "results", "data"} {
		if v, ok := wrapped[k]; ok {
			if err := json.Unmarshal(v, &items); err != nil {
				return nil, err
			}
			return items, nil
		}
	}
	return nil, errors.New("no list of movies")
}

// number reads a JSON number, or a number written as a string; anything else
// (null, an object) is "not a number".
type number struct {
	v  float64
	ok bool
}

func (n *number) UnmarshalJSON(b []byte) error {
	s := strings.Trim(strings.TrimSpace(string(b)), `"`)
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		n.v, n.ok = f, true
	}
	return nil
}

// text reads a JSON string; anything else is "".
type text string

func (t *text) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*t = text(strings.TrimSpace(s))
	}
	return nil
}

type item struct {
	IDs struct {
		IMDb text   `json:"imdb"`
		TMDB number `json:"tmdb"`
	} `json:"ids"`
	TMDBID1  number `json:"tmdbid"`
	TMDBID2  number `json:"tmdb_id"`
	IMDbID1  text   `json:"imdbid"`
	IMDbID2  text   `json:"imdb_id"`
	RatingsL []struct {
		Source text   `json:"source"`
		Value  number `json:"value"`
		Votes  number `json:"votes"`
		URL    text   `json:"url"`
	} `json:"ratings"`
}

func (it item) tmdbID() (int, bool) {
	for _, n := range []number{it.IDs.TMDB, it.TMDBID1, it.TMDBID2} {
		if n.ok && n.v > 0 {
			return int(n.v), true
		}
	}
	return 0, false
}

func (it item) imdbID() string {
	for _, t := range []text{it.IDs.IMDb, it.IMDbID1, it.IMDbID2} {
		if t != "" {
			return string(t)
		}
	}
	return ""
}

func (it item) ratings() []Rating {
	var out []Rating
	seen := map[string]bool{}
	for _, r := range it.RatingsL {
		switch string(r.Source) {
		case SourceIMDb, SourceTomatoes, SourcePopcorn, SourceMetacritic, SourceMetacriticUser:
		default:
			continue
		}
		var votes *int
		if r.Votes.ok && r.Votes.v > 0 {
			v := int(r.Votes.v)
			votes = &v
		}
		if !r.Value.ok || (r.Value.v == 0 && votes == nil) || r.Value.v < 0 || seen[string(r.Source)] {
			continue
		}
		seen[string(r.Source)] = true
		out = append(out, Rating{Source: string(r.Source), Value: r.Value.v, Votes: votes, URL: string(r.URL)})
	}
	return out
}
