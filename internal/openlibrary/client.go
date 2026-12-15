// Package openlibrary talks to the Open Library API (openlibrary.org), the
// source of books and their authors. It needs no key. Pages never wait for it,
// except the first open of a book or an author the catalog doesn't have yet
// (docs/books.md).
//
// Open Library asks clients to stay at one request a second unless they send
// a contact e-mail (we don't: it would be personal data), so every request of
// a Client waits its turn on one shared limiter.
package openlibrary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"
)

// DefaultURL is the real Open Library.
const DefaultURL = "https://openlibrary.org"

// DefaultCoversURL is where Open Library serves covers and authors' photos.
const DefaultCoversURL = "https://covers.openlibrary.org"

// Errors callers can check with errors.Is.
var (
	ErrNotFound    = errors.New("openlibrary: not found")
	ErrRateLimited = errors.New("openlibrary: too many requests")
	ErrUnavailable = errors.New("openlibrary: service unavailable")
)

// Client calls the Open Library API.
type Client struct {
	baseURL   string
	userAgent string
	http      *http.Client
	limiter   *rate.Limiter
	pace      time.Duration // between two requests; 0 for no limit (tests)
	// waiting counts the requests of people (not Background ones) waiting
	// for their turn or being sent: background requests hold back meanwhile.
	waiting atomic.Int64
	// background makes a background request's check of the reserve and its taking of a token one step.
	background sync.Mutex
}

// The pace Open Library asks of clients that don't identify themselves with
// an e-mail: one request a second. A burst of three lets a search and a
// book's import (the work, then its year and authors from the search index)
// go at once; after that the pace holds.
const (
	pace  = time.Second
	burst = 3
)

// reserve is how many turns of the burst background requests leave to
// people: the next search or book is never kept waiting by the refresh.
const reserve = burst - 1

type backgroundKey struct{}

// Background marks the requests made with ctx as background work (the
// catalog refresh, an author's record fetched after their book was saved):
// they take only the turns nobody else needs. A request of a person (a search,
// the first open of a book or an author) goes first whenever it waits, and
// the background never takes the last turns of the burst, so it never
// delays one.
func Background(ctx context.Context) context.Context {
	return context.WithValue(ctx, backgroundKey{}, true)
}

func isBackground(ctx context.Context) bool {
	v, _ := ctx.Value(backgroundKey{}).(bool)
	return v
}

// UserAgent is how the server introduces itself to Open Library: the app,
// its version and where it lives (Open Library asks for a contact; the
// project page is ours, no administrator's e-mail is sent).
func UserAgent(version string) string {
	return "Framepage/" + version + " (+https://github.com/selfhostery/framepage)"
}

// New returns a client for baseURL (e.g. https://openlibrary.org) that sends
// userAgent with every request, as Open Library asks.
func New(baseURL, userAgent string) *Client {
	return &Client{
		baseURL:   strings.TrimRight(baseURL, "/"),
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

func (c *Client) get(ctx context.Context, path string, params url.Values, out any) error {
	if err := c.turn(ctx); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if !isBackground(ctx) {
		// Until the answer is in: the background waits for a person's request.
		defer c.waiting.Add(-1)
	}
	u := c.baseURL + path
	if len(params) > 0 {
		u += "?" + params.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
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
		return ErrRateLimited
	default:
		return fmt.Errorf("%w (status %d)", ErrUnavailable, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("%w: bad response: %v", ErrUnavailable, err)
	}
	return nil
}

// WorkKey and AuthorKey turn Open Library's ids into ours and back: a work
// "OL81633W" is 81633, an author "OL19981A" is 19981.
func WorkKey(id int) string   { return "OL" + strconv.Itoa(id) + "W" }
func AuthorKey(id int) string { return "OL" + strconv.Itoa(id) + "A" }

// ParseKey reads the number of an Open Library key of the kind suffix ('W' for
// works, 'A' for authors), with or without its path ("/works/OL81633W").
func ParseKey(key string, suffix byte) (int, bool) {
	key = key[strings.LastIndexByte(key, '/')+1:]
	if len(key) < 4 || !strings.HasPrefix(key, "OL") || key[len(key)-1] != suffix {
		return 0, false
	}
	n, err := strconv.Atoi(key[2 : len(key)-1])
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// text is a field Open Library sends either as a string or as
// {"type": "/type/text", "value": "…"}.
type text string

func (t *text) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*t = text(s)
		return nil
	}
	var v struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*t = text(v.Value)
	return nil
}

// ref is a link to another record: {"key": "/authors/OL1A"} or the bare key.
type ref string

func (r *ref) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*r = ref(s)
		return nil
	}
	var v struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*r = ref(v.Key)
	return nil
}

// Doc is one result of the search: a work with what the search index knows of
// it (its first publication year and the authors' names among them).
type Doc struct {
	ID               int      // the work's number (OL…W)
	Title            string   `json:"title"`
	AuthorNames      []string `json:"author_name"`
	AuthorKeys       []string `json:"author_key"` // in the order of AuthorNames
	FirstPublishYear *int     `json:"first_publish_year"`
	CoverID          int      `json:"cover_i"`
	Key              string   `json:"key"`
	EditionCount     int      `json:"edition_count"` // how many editions it has: how widely it is read
}

const docFields = "key,title,author_name,author_key,first_publish_year,cover_i,edition_count"

// Authors are the doc's authors as numbers with their names, in its order;
// an author whose key can't be read is left out.
func (d Doc) Authors() []DocAuthor {
	var out []DocAuthor
	for i, k := range d.AuthorKeys {
		id, ok := ParseKey(k, 'A')
		if !ok {
			continue
		}
		a := DocAuthor{ID: id}
		if i < len(d.AuthorNames) {
			a.Name = d.AuthorNames[i]
		}
		out = append(out, a)
	}
	return out
}

// DocAuthor is an author as the search index names them.
type DocAuthor struct {
	ID   int
	Name string
}

func (c *Client) search(ctx context.Context, params url.Values) ([]Doc, error) {
	params.Set("fields", docFields)
	var body struct {
		Docs []Doc `json:"docs"`
	}
	if err := c.get(ctx, "/search.json", params, &body); err != nil {
		return nil, err
	}
	out := body.Docs[:0]
	for _, d := range body.Docs {
		if id, ok := ParseKey(d.Key, 'W'); ok {
			d.ID = id
			out = append(out, d)
		}
	}
	return out, nil
}

// Search finds works by title or author, the best matches first (the caller
// tells which matched by what).
func (c *Client) Search(ctx context.Context, query string, limit int) ([]Doc, error) {
	return c.search(ctx, url.Values{"q": {query}, "limit": {strconv.Itoa(limit)}})
}

// SearchWork is the search index's entry of one work: its first publication
// year and its main cover, which the work's own record doesn't have reliably.
// ErrNotFound when the index doesn't have it.
func (c *Client) SearchWork(ctx context.Context, id int) (Doc, error) {
	docs, err := c.search(ctx, url.Values{"q": {`key:"/works/` + WorkKey(id) + `"`}, "limit": {"1"}})
	if err != nil {
		return Doc{}, err
	}
	if len(docs) == 0 || docs[0].ID != id {
		return Doc{}, ErrNotFound
	}
	return docs[0], nil
}

// AuthorWorks lists an author's works, the most published first.
func (c *Client) AuthorWorks(ctx context.Context, authorID, limit int) ([]Doc, error) {
	return c.search(ctx, url.Values{"author": {AuthorKey(authorID)}, "sort": {"editions"}, "limit": {strconv.Itoa(limit)}})
}

// Work is a work's own record: a book, whichever of its editions.
type Work struct {
	ID          int // the work's number; another than asked for when Open Library merged it
	Title       string
	Description string
	Subjects    []string
	Covers      []int // cover ids; the first usable one is the main cover
	AuthorIDs   []int // in Open Library's order
}

type workJSON struct {
	Key         string   `json:"key"`
	Type        ref      `json:"type"`
	Location    string   `json:"location"` // a redirect's target
	Title       string   `json:"title"`
	Description text     `json:"description"`
	Subjects    []string `json:"subjects"`
	Covers      []int    `json:"covers"`
	Authors     []struct {
		Author ref `json:"author"`
	} `json:"authors"`
}

// Work returns a work by its number. A work Open Library merged into another
// answers with the other (one redirect is followed). ErrNotFound when there
// is none.
func (c *Client) Work(ctx context.Context, id int) (Work, error) {
	var w workJSON
	for hop := 0; ; hop++ {
		if err := c.get(ctx, "/works/"+WorkKey(id)+".json", nil, &w); err != nil {
			return Work{}, err
		}
		if w.Type != "/type/redirect" {
			break
		}
		next, ok := ParseKey(w.Location, 'W')
		if !ok || hop > 0 {
			return Work{}, ErrNotFound
		}
		id, w = next, workJSON{}
	}
	if w.Type == "/type/delete" || w.Title == "" {
		return Work{}, ErrNotFound
	}
	out := Work{ID: id, Title: w.Title, Description: string(w.Description), Subjects: w.Subjects}
	for _, c := range w.Covers {
		if c > 0 {
			out.Covers = append(out.Covers, c)
		}
	}
	for _, a := range w.Authors {
		if n, ok := ParseKey(string(a.Author), 'A'); ok {
			out.AuthorIDs = append(out.AuthorIDs, n)
		}
	}
	return out, nil
}

// Author is an author's record.
type Author struct {
	ID        int
	Name      string
	Bio       string
	BirthDate string // as Open Library writes it: "21 September 1947", "1947", …
	DeathDate string
	Photos    []int // photo ids, the first usable one first
	Wikidata  string
	IMDb      string
}

type authorJSON struct {
	Type      ref    `json:"type"`
	Location  string `json:"location"`
	Name      string `json:"name"`
	Bio       text   `json:"bio"`
	BirthDate string `json:"birth_date"`
	DeathDate string `json:"death_date"`
	Photos    []int  `json:"photos"`
	RemoteIDs struct {
		Wikidata string `json:"wikidata"`
		IMDb     string `json:"imdb"`
	} `json:"remote_ids"`
}

// Author returns an author by number (one redirect of a merged author is
// followed); ErrNotFound when there is none.
func (c *Client) Author(ctx context.Context, id int) (Author, error) {
	var a authorJSON
	for hop := 0; ; hop++ {
		if err := c.get(ctx, "/authors/"+AuthorKey(id)+".json", nil, &a); err != nil {
			return Author{}, err
		}
		if a.Type != "/type/redirect" {
			break
		}
		next, ok := ParseKey(a.Location, 'A')
		if !ok || hop > 0 {
			return Author{}, ErrNotFound
		}
		id, a = next, authorJSON{}
	}
	if a.Type == "/type/delete" || a.Name == "" {
		return Author{}, ErrNotFound
	}
	out := Author{ID: id, Name: a.Name, Bio: string(a.Bio), BirthDate: a.BirthDate, DeathDate: a.DeathDate,
		Wikidata: a.RemoteIDs.Wikidata, IMDb: a.RemoteIDs.IMDb}
	for _, p := range a.Photos {
		if p > 0 {
			out.Photos = append(out.Photos, p)
		}
	}
	return out, nil
}

// WorkURL and AuthorURL are the pages on openlibrary.org, for links.
func WorkURL(id int) string   { return DefaultURL + "/works/" + WorkKey(id) }
func AuthorURL(id int) string { return DefaultURL + "/authors/" + AuthorKey(id) }
