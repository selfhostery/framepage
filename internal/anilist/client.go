// Package anilist talks to AniList's GraphQL API (anilist.co), the source of
// manga and of the people who make it. It needs no key. Pages never wait for
// it, except the first open of a manga or a person the catalog doesn't have
// yet (docs/manga.md).
//
// AniList allows 90 requests a minute and, while its API runs degraded, 30;
// going over it locks the client out for a minute. Every request of a Client
// waits its turn on one shared limiter at the lower pace, and people's
// requests go before the background's, like Open Library's.
package anilist

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"
)

// DefaultURL is AniList's GraphQL API.
const DefaultURL = "https://graphql.anilist.co"

// DefaultImagesURL is where AniList serves covers and people's pictures.
const DefaultImagesURL = "https://s4.anilist.co/file/anilistcdn"

// Errors callers can check with errors.Is.
var (
	ErrNotFound    = errors.New("anilist: not found")
	ErrRateLimited = errors.New("anilist: too many requests")
	ErrUnavailable = errors.New("anilist: service unavailable")
)

// The pace: 30 requests a minute, AniList's limit while it runs degraded
// (90 otherwise). A burst of three lets a search and a manga's first open
// go at once; after that the pace holds.
const (
	pace  = 2 * time.Second
	burst = 3
)

// reserve is how many turns of the burst background requests leave to
// people: the next search or first open is never kept waiting by the refresh.
const reserve = burst - 1

// Client calls AniList.
type Client struct {
	url       string
	userAgent string
	http      *http.Client
	limiter   *rate.Limiter
	pace      time.Duration // 0 for no limit (tests)
	// waiting counts the requests of people (not Background ones) waiting
	// for their turn or being sent: background requests hold back meanwhile.
	waiting    atomic.Int64
	background sync.Mutex
	// lockedUntil: AniList answered 429; until then nothing is sent.
	mu          sync.Mutex
	lockedUntil time.Time
}

type backgroundKey struct{}

// Background marks the requests made with ctx as background work (the
// catalog refresh): they take only the turns nobody else needs.
func Background(ctx context.Context) context.Context {
	return context.WithValue(ctx, backgroundKey{}, true)
}

func isBackground(ctx context.Context) bool {
	v, _ := ctx.Value(backgroundKey{}).(bool)
	return v
}

// New returns a client for the GraphQL endpoint url that sends userAgent
// with every request.
func New(url, userAgent string) *Client {
	return &Client{
		url:       strings.TrimRight(url, "/"),
		userAgent: userAgent,
		http:      &http.Client{Timeout: 15 * time.Second},
		limiter:   rate.NewLimiter(rate.Every(pace), burst),
		pace:      pace,
	}
}

// Unlimited drops the pace, for tests against the fake.
func (c *Client) Unlimited() *Client {
	c.limiter, c.pace = rate.NewLimiter(rate.Inf, 0), 0
	return c
}

// Paced sets another pace (with the same burst), for tests of the turns.
func (c *Client) Paced(every time.Duration) *Client {
	c.limiter, c.pace = rate.NewLimiter(rate.Every(every), burst), every
	return c
}

// turn waits until the request may go (see Background).
func (c *Client) turn(ctx context.Context) error {
	if !isBackground(ctx) {
		c.waiting.Add(1)
		err := c.limiter.Wait(ctx)
		if err != nil {
			c.waiting.Add(-1)
		}
		return err
	}
	if c.pace == 0 {
		return nil
	}
	tick := time.NewTicker(c.pace / 4)
	defer tick.Stop()
	for {
		c.background.Lock()
		ok := c.waiting.Load() == 0 && c.limiter.Tokens() >= reserve+1 && c.limiter.Allow()
		c.background.Unlock()
		if ok {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

func (c *Client) locked() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Before(c.lockedUntil)
}

// lock keeps every request back after a 429 for as long as AniList asks
// (Retry-After, else its one-minute timeout).
func (c *Client) lock(retryAfter string) {
	wait := time.Minute
	if n, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && n > 0 && n <= 600 {
		wait = time.Duration(n) * time.Second
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lockedUntil = time.Now().Add(wait)
}

type gqlError struct {
	Message string `json:"message"`
	Status  int    `json:"status"`
}

// query sends one GraphQL request and decodes its data into out.
func (c *Client) query(ctx context.Context, q string, vars map[string]any, out any) error {
	if c.locked() {
		return ErrRateLimited
	}
	if err := c.turn(ctx); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if !isBackground(ctx) {
		// Until the answer is in: the background waits for a person's request.
		defer c.waiting.Add(-1)
	}
	body, err := json.Marshal(map[string]any{"query": q, "variables": vars})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusTooManyRequests:
		c.lock(resp.Header.Get("Retry-After"))
		return ErrRateLimited
	default:
		return fmt.Errorf("%w (status %d)", ErrUnavailable, resp.StatusCode)
	}
	var env struct {
		Data   json.RawMessage `json:"data"`
		Errors []gqlError      `json:"errors"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		return fmt.Errorf("%w: bad response: %v", ErrUnavailable, err)
	}
	for _, e := range env.Errors {
		if e.Status == http.StatusNotFound {
			return ErrNotFound
		}
	}
	if len(env.Errors) > 0 {
		return fmt.Errorf("%w: %s", ErrUnavailable, env.Errors[0].Message)
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		return fmt.Errorf("%w: bad response: %v", ErrUnavailable, err)
	}
	return nil
}

// Formats AniList gives manga; light novels (NOVEL) are books, not manga.
const (
	FormatManga   = "MANGA"
	FormatOneShot = "ONE_SHOT"
)

// IsManga reports whether a format is one the catalog takes as manga.
func IsManga(format string) bool { return format == FormatManga || format == FormatOneShot }

// Title is a manga's names.
type Title struct {
	Romaji  string `json:"romaji"`
	English string `json:"english"`
	Native  string `json:"native"`
}

// Date is AniList's FuzzyDate: any part may be missing.
type Date struct {
	Year  *int `json:"year"`
	Month *int `json:"month"`
	Day   *int `json:"day"`
}

// String is the date as YYYY-MM-DD, "" unless it is whole.
func (d Date) String() string {
	if d.Year == nil || d.Month == nil || d.Day == nil {
		return ""
	}
	t := time.Date(*d.Year, time.Month(*d.Month), *d.Day, 0, 0, 0, 0, time.UTC)
	if t.Day() != *d.Day || int(t.Month()) != *d.Month {
		return ""
	}
	return t.Format("2006-01-02")
}

// Tag is one of a manga's tags.
type Tag struct {
	Name             string `json:"name"`
	Rank             int    `json:"rank"` // how much it fits, 0 to 100
	IsGeneralSpoiler bool   `json:"isGeneralSpoiler"`
	IsMediaSpoiler   bool   `json:"isMediaSpoiler"`
}

// Image is a picture's addresses at AniList's sizes.
type Image struct {
	ExtraLarge string `json:"extraLarge"`
	Large      string `json:"large"`
	Medium     string `json:"medium"`
}

// Name is a person's name.
type Name struct {
	Full   string `json:"full"`
	Native string `json:"native"`
}

// StaffRole is a person on a manga with their role ("Story & Art", "Story",
// "Art", "Original Story", "Assistant", "Translator (English)", …).
type StaffRole struct {
	Role  string `json:"role"`
	Staff Staff  `json:"node"`
}

// Media is a manga as AniList gives it.
type Media struct {
	ID          int      `json:"id"`
	Format      string   `json:"format"`
	Status      string   `json:"status"` // FINISHED, RELEASING, NOT_YET_RELEASED, CANCELLED, HIATUS
	Chapters    *int     `json:"chapters"`
	Volumes     *int     `json:"volumes"`
	Country     string   `json:"countryOfOrigin"`
	Title       Title    `json:"title"`
	StartDate   Date     `json:"startDate"`
	EndDate     Date     `json:"endDate"`
	Description string   `json:"description"`
	Genres      []string `json:"genres"`
	Tags        []Tag    `json:"tags"`
	Cover       Image    `json:"coverImage"`
	Popularity  int      `json:"popularity"` // how many users have it on their lists
	Staff       struct {
		Edges []StaffRole `json:"edges"`
	} `json:"staff"`
}

// Staff is a person on AniList.
type Staff struct {
	ID          int    `json:"id"`
	Name        Name   `json:"name"`
	Image       Image  `json:"image"`
	Description string `json:"description"`
	DateOfBirth Date   `json:"dateOfBirth"`
	DateOfDeath Date   `json:"dateOfDeath"`
	Favourites  int    `json:"favourites"`
	// Manga is the manga they worked on, newest first (Staff and Search).
	Manga struct {
		Edges []struct {
			Role  string `json:"staffRole"`
			Media Media  `json:"node"`
		} `json:"edges"`
	} `json:"staffMedia"`
}

const mediaFields = `id format status chapters volumes countryOfOrigin
	title { romaji english native }
	startDate { year month day } endDate { year month day }
	coverImage { extraLarge large medium }
	popularity`

const mangaQuery = `query ($id: Int) {
  Media(id: $id, type: MANGA) {
    ` + mediaFields + `
    description(asHtml: false)
    genres
    tags { name rank isGeneralSpoiler isMediaSpoiler }
    staff(perPage: 25, sort: [RELEVANCE, ID]) { edges { role node { id name { full native } image { large medium } } } }
  }
}`

// Manga returns a manga by its AniList id: ErrNotFound when there is none,
// or when it is not a manga (a light novel is a book).
func (c *Client) Manga(ctx context.Context, id int) (Media, error) {
	var out struct {
		Media *Media `json:"Media"`
	}
	if err := c.query(ctx, mangaQuery, map[string]any{"id": id}, &out); err != nil {
		return Media{}, err
	}
	if out.Media == nil || out.Media.ID != id || !IsManga(out.Media.Format) {
		return Media{}, ErrNotFound
	}
	return *out.Media, nil
}

const staffQuery = `query ($id: Int) {
  Staff(id: $id) {
    id name { full native } image { large medium }
    description(asHtml: false)
    dateOfBirth { year month day } dateOfDeath { year month day }
    favourites
    staffMedia(type: MANGA, perPage: 50, sort: [POPULARITY_DESC]) { edges { staffRole node { ` + mediaFields + ` } } }
  }
}`

// Staff returns a person with the manga they worked on (at most 50, the most
// popular; light novels left out); ErrNotFound when there is none.
func (c *Client) Staff(ctx context.Context, id int) (Staff, error) {
	var out struct {
		Staff *Staff `json:"Staff"`
	}
	if err := c.query(ctx, staffQuery, map[string]any{"id": id}, &out); err != nil {
		return Staff{}, err
	}
	if out.Staff == nil || out.Staff.ID != id {
		return Staff{}, ErrNotFound
	}
	onlyManga(out.Staff)
	return *out.Staff, nil
}

// onlyManga drops a person's light novels.
func onlyManga(s *Staff) {
	edges := s.Manga.Edges[:0]
	for _, e := range s.Manga.Edges {
		if IsManga(e.Media.Format) {
			edges = append(edges, e)
		}
	}
	s.Manga.Edges = edges
}

const searchQuery = `query ($q: String, $perPage: Int) {
  manga: Page(perPage: $perPage) {
    media(search: $q, type: MANGA, format_in: [MANGA, ONE_SHOT], sort: [SEARCH_MATCH, POPULARITY_DESC]) {
      ` + mediaFields + `
      staff(perPage: 4, sort: [RELEVANCE, ID]) { edges { role node { id name { full native } } } }
    }
  }
  people: Page(perPage: 10) {
    staff(search: $q, sort: [SEARCH_MATCH, FAVOURITES_DESC]) {
      id name { full native } image { large medium } favourites
      staffMedia(type: MANGA, perPage: 4, sort: [POPULARITY_DESC]) { edges { staffRole node { id format title { romaji english native } } } }
    }
  }
}`

// SearchResult is what a search finds: manga by title, people by name.
type SearchResult struct {
	Manga  []Media
	People []Staff // only those who worked on manga (not light novels only)
}

// Search finds manga (at most limit, best matches first) and the people
// whose name matches, in one request.
func (c *Client) Search(ctx context.Context, query string, limit int) (SearchResult, error) {
	var out struct {
		Manga struct {
			Media []Media `json:"media"`
		} `json:"manga"`
		People struct {
			Staff []Staff `json:"staff"`
		} `json:"people"`
	}
	if err := c.query(ctx, searchQuery, map[string]any{"q": query, "perPage": limit}, &out); err != nil {
		return SearchResult{}, err
	}
	res := SearchResult{Manga: []Media{}, People: []Staff{}}
	for _, m := range out.Manga.Media {
		if IsManga(m.Format) {
			res.Manga = append(res.Manga, m)
		}
	}
	for _, s := range out.People.Staff {
		onlyManga(&s)
		if len(s.Manga.Edges) > 0 {
			res.People = append(res.People, s)
		}
	}
	return res, nil
}

// MangaURL and StaffURL are the pages on anilist.co, for links.
func MangaURL(id int) string { return "https://anilist.co/manga/" + strconv.Itoa(id) }
func StaffURL(id int) string { return "https://anilist.co/staff/" + strconv.Itoa(id) }
