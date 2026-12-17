// Package plex talks to a Plex Media Server: its identity, libraries, items
// with their external ids, the watch state of the account whose token it
// uses, the watch history and the accounts. It implements
// mediaserver.Source. The requests are the ones checked on a test server
// (docs/media-servers.md, "What Plex offers"). Framepage never writes to Plex.
//
// The token goes only in the X-Plex-Token header, never in an address, a log
// line or an error.
package plex

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"framepage/internal/mediaserver"
)

// DefaultAppURL is Plex's web app, where ItemURL points.
const DefaultAppURL = "https://app.plex.tv"

// DefaultPageSize is the page size when a Page doesn't say.
const DefaultPageSize = 500

// maxKeysPerRequest is how many items one ItemsByKey request reads.
const maxKeysPerRequest = 100

// maxBody caps an answer: a page of 500 items with all their metadata is a
// couple of megabytes.
const maxBody = 32 << 20

// ClientInfo describes Framepage to Plex and plex.tv (the X-Plex-* headers).
// ID is the client identifier: one per Framepage server, kept, since plex.tv
// lists every identifier as a device of the account.
type ClientInfo struct {
	ID      string // X-Plex-Client-Identifier
	Product string // X-Plex-Product, "Framepage"
	Device  string // X-Plex-Device-Name
	Version string // X-Plex-Version; optional
}

// SetHeaders sets the X-Plex-* headers of the client (not the token).
func (ci ClientInfo) SetHeaders(h http.Header) {
	h.Set("X-Plex-Client-Identifier", ci.ID)
	h.Set("X-Plex-Product", ci.Product)
	h.Set("X-Plex-Device-Name", ci.Device)
	if ci.Version != "" {
		h.Set("X-Plex-Version", ci.Version)
	}
}

// Options of a client.
type Options struct {
	Info ClientInfo
	// MachineID is the server's machineIdentifier, for ItemURL. Identity
	// tells it. Required for a plain http address with a token: every new
	// connection there first asks /identity (without the token) and is used
	// only when this id answers.
	MachineID string
	// AppURL is Plex's web app; DefaultAppURL when empty.
	AppURL string
}

// Client asks one Plex server with one account's token.
type Client struct {
	base  string
	token string
	opt   Options
	http  *http.Client
}

var _ mediaserver.Source = (*Client)(nil)

// New returns a client for the server at baseURL (one of its connections,
// e.g. https://192-168-1-5.abc.plex.direct:32400) with an account's token
// ("" for a server that lets the network in without one). The address must
// pass mediaserver.AllowedURL; a plain http address with a token needs
// opt.MachineID (ErrAddressNotAllowed without it).
func New(baseURL, token string, opt Options) (*Client, error) {
	if err := mediaserver.AllowedURL(baseURL); err != nil {
		return nil, err
	}
	u, _ := url.Parse(baseURL)
	if u.Scheme == "http" && token != "" && opt.MachineID == "" {
		return nil, mediaserver.ErrAddressNotAllowed
	}
	if opt.AppURL == "" {
		opt.AppURL = DefaultAppURL
	}
	base := strings.TrimRight(baseURL, "/")
	// Always the media server client: it keeps the address rule when it
	// connects and follows no redirects.
	var verify mediaserver.VerifyConn
	if opt.MachineID != "" {
		verify = identityCheck(strings.TrimRight(u.Path, "/")+"/identity", opt)
	}
	hc := mediaserver.NewHTTPClientVerified(30*time.Second, verify)
	return &Client{base: base, token: token, opt: opt, http: hc}, nil
}

// identityTimeout bounds the check of a new plain http connection.
const identityTimeout = 5 * time.Second

// identityResponseBytes bounds the whole identity answer, headers included,
// before it is parsed (the body keeps its own 1 MiB limit).
const identityResponseBytes = 1<<20 + 64<<10

// identityCheck asks path (the server's /identity) over a new plain http
// connection, without the token, and lets the connection be used only when
// the expected machine id answers and the connection stays open.
func identityCheck(path string, opt Options) mediaserver.VerifyConn {
	return func(ctx context.Context, conn net.Conn, address string) error {
		deadline := time.Now().Add(identityTimeout)
		if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
			deadline = d
		}
		if err := conn.SetDeadline(deadline); err != nil {
			return mediaserver.ErrUnavailable
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+address+path, nil)
		if err != nil {
			return mediaserver.ErrUnavailable
		}
		req.Header.Set("Accept", "application/json")
		opt.Info.SetHeaders(req.Header)
		if err := req.Write(conn); err != nil {
			return mediaserver.ErrUnavailable
		}
		br := bufio.NewReader(io.LimitReader(conn, identityResponseBytes))
		resp, err := http.ReadResponse(br, req)
		if err != nil {
			return mediaserver.ErrUnavailable
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK || resp.Close || br.Buffered() > 0 {
			return mediaserver.ErrUnavailable
		}
		var env struct {
			MediaContainer struct {
				MachineID string `json:"machineIdentifier"`
			} `json:"MediaContainer"`
		}
		if json.Unmarshal(body, &env) != nil || env.MediaContainer.MachineID != opt.MachineID {
			return mediaserver.ErrWrongServer
		}
		return conn.SetDeadline(time.Time{})
	}
}

// get asks path with query, with the token, and decodes the MediaContainer
// of the answer.
func (c *Client) get(ctx context.Context, path string, query url.Values, out *container) error {
	return c.request(ctx, path, query, c.token, out)
}

func (c *Client) request(ctx context.Context, path string, query url.Values, token string, out *container) error {
	u := c.base + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return mediaserver.ErrUnavailable // never wrap: the address is not for logs
	}
	req.Header.Set("Accept", "application/json")
	c.opt.Info.SetHeaders(req.Header)
	if token != "" {
		req.Header.Set("X-Plex-Token", token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return mediaserver.RequestError(ctx, err)
	}
	defer resp.Body.Close()
	if err := statusError(resp.StatusCode); err != nil {
		return err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return mediaserver.RequestError(ctx, err)
	}
	var env struct {
		MediaContainer *container `json:"MediaContainer"`
	}
	if err := json.Unmarshal(body, &env); err != nil || env.MediaContainer == nil {
		return fmt.Errorf("%w (unreadable answer)", mediaserver.ErrUnavailable)
	}
	*out = *env.MediaContainer
	return nil
}

func statusError(status int) error {
	switch {
	case status == http.StatusOK:
		return nil
	case status == http.StatusUnauthorized:
		return mediaserver.ErrUnauthorized
	case status == http.StatusForbidden:
		return mediaserver.ErrForbidden
	case status == http.StatusNotFound:
		return mediaserver.ErrNotFound
	}
	return fmt.Errorf("%w (status %d)", mediaserver.ErrUnavailable, status)
}

// container is Plex's MediaContainer, with the fields Framepage reads.
type container struct {
	TotalSize        *int     `json:"totalSize"`
	Size             int      `json:"size"`
	LibrarySectionID flexStr  `json:"librarySectionID"`
	Claimed          bool     `json:"claimed"`
	MachineID        string   `json:"machineIdentifier"`
	Version          string   `json:"version"`
	Directory        []dir    `json:"Directory"`
	Metadata         []meta   `json:"Metadata"`
	Account          []acctJS `json:"Account"`
}

func (c container) total() int {
	if c.TotalSize != nil {
		return *c.TotalSize
	}
	return c.Size
}

type dir struct {
	Key              flexStr `json:"key"`
	UUID             string  `json:"uuid"`
	Type             string  `json:"type"`
	Title            string  `json:"title"`
	ScannedAt        int64   `json:"scannedAt"`
	ContentChangedAt int64   `json:"contentChangedAt"`
}

type meta struct {
	RatingKey            flexStr  `json:"ratingKey"`
	Type                 string   `json:"type"`
	Title                string   `json:"title"`
	Year                 int      `json:"year"`
	GUID                 string   `json:"guid"`
	Guids                []guidJS `json:"Guid"`
	LibrarySectionID     flexStr  `json:"librarySectionID"`
	Duration             int64    `json:"duration"`
	AddedAt              int64    `json:"addedAt"`
	UpdatedAt            int64    `json:"updatedAt"`
	ViewCount            int      `json:"viewCount"`
	LastViewedAt         int64    `json:"lastViewedAt"`
	ViewOffset           int64    `json:"viewOffset"`
	UserRating           *float64 `json:"userRating"`
	LastRatedAt          int64    `json:"lastRatedAt"`
	LeafCount            int      `json:"leafCount"`
	ViewedLeafCount      int      `json:"viewedLeafCount"`
	GrandparentRatingKey flexStr  `json:"grandparentRatingKey"`
	GrandparentTitle     string   `json:"grandparentTitle"`
	ParentIndex          int      `json:"parentIndex"`
	Index                int      `json:"index"`
	HistoryKey           string   `json:"historyKey"`
	ViewedAt             int64    `json:"viewedAt"`
	AccountID            flexStr  `json:"accountID"`
	Media                []media  `json:"Media"`
}

// media is one version of a movie with its files.
type media struct {
	Part []struct {
		File string `json:"file"`
	} `json:"Part"`
}

type guidJS struct {
	ID string `json:"id"`
}

type acctJS struct {
	ID   flexStr `json:"id"`
	Name string  `json:"name"`
}

// flexStr reads a JSON string or number (Plex sends librarySectionID as
// either, depending on the request) or null.
type flexStr string

func (f *flexStr) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if bytes.Equal(b, []byte("null")) {
		*f = ""
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = flexStr(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*f = flexStr(n.String())
	return nil
}

func unix(s int64) time.Time {
	if s <= 0 {
		return time.Time{}
	}
	return time.Unix(s, 0).UTC()
}

// Plex's numbers of the item types (the type parameter of /library/…/all).
var typeNumbers = map[mediaserver.ItemType]string{
	mediaserver.TypeMovie:   "1",
	mediaserver.TypeShow:    "2",
	mediaserver.TypeEpisode: "4",
}

func typeNumber(t mediaserver.ItemType) (string, error) {
	n, ok := typeNumbers[t]
	if !ok {
		return "", fmt.Errorf("plex: unknown item type %q", t)
	}
	return n, nil
}

func pageQuery(q url.Values, p mediaserver.Page) {
	size := p.Size
	if size <= 0 {
		size = DefaultPageSize
	}
	start := max(p.Start, 0)
	q.Set("X-Plex-Container-Start", strconv.Itoa(start))
	q.Set("X-Plex-Container-Size", strconv.Itoa(size))
}

// Identity is what a server says about itself.
type Identity struct {
	MachineID string // stable; the id plex.tv and app.plex.tv use
	Version   string
	Claimed   bool
}

// Identity asks the server who it is. It goes without the token (Plex
// answers /identity to anyone), so an address can be checked against the
// expected machine id before the token is sent there.
func (c *Client) Identity(ctx context.Context) (Identity, error) {
	var mc container
	if err := c.request(ctx, "/identity", nil, "", &mc); err != nil {
		return Identity{}, err
	}
	if mc.MachineID == "" {
		return Identity{}, fmt.Errorf("%w (no machine id)", mediaserver.ErrUnavailable)
	}
	return Identity{MachineID: mc.MachineID, Version: mc.Version, Claimed: mc.Claimed}, nil
}

// Libraries lists the movie and show libraries the token can open (others,
// like music and photos, are left out).
func (c *Client) Libraries(ctx context.Context) ([]mediaserver.Library, error) {
	var mc container
	if err := c.get(ctx, "/library/sections", nil, &mc); err != nil {
		return nil, err
	}
	var out []mediaserver.Library
	for _, d := range mc.Directory {
		t := mediaserver.ItemType(d.Type)
		if t == "" {
			continue
		}
		out = append(out, mediaserver.Library{
			Key: string(d.Key), UUID: d.UUID, Title: d.Title, Type: t,
			ScannedAt: unix(d.ScannedAt), Changed: d.ContentChangedAt,
		})
	}
	return out, nil
}

// sizeTypes are Plex's numbers of what a library of each kind is counted
// in: movies; series, then their episodes; tracks; photos.
var sizeTypes = map[mediaserver.ItemType][]string{
	mediaserver.TypeMovie: {"1"},
	mediaserver.TypeShow:  {"2", "4"},
	"artist":              {"10"},
	"photo":               {"13"},
}

// LibrarySize asks how big a library is, before anything of it is read:
// how many movies, series, tracks or photos it has, and for a library of
// series how many episodes (one request per count, none of its items read).
// A kind Framepage doesn't know is 0.
func (c *Client) LibrarySize(ctx context.Context, l mediaserver.Library) (size, episodes int, err error) {
	if !isKey(l.Key) {
		return 0, 0, mediaserver.ErrNotFound
	}
	for i, n := range sizeTypes[l.Type] {
		q := url.Values{"type": {n}}
		pageQuery(q, mediaserver.Page{Start: 0, Size: 1})
		var mc container
		if err := c.get(ctx, "/library/sections/"+l.Key+"/all", q, &mc); err != nil {
			return 0, 0, err
		}
		if i == 0 {
			size = mc.total()
		} else {
			episodes = mc.total()
		}
	}
	return size, episodes, nil
}

// LibraryItems lists a page of a library's movies, shows or episodes.
func (c *Client) LibraryItems(ctx context.Context, libraryKey string, typ mediaserver.ItemType, page mediaserver.Page) ([]mediaserver.Item, int, error) {
	n, err := typeNumber(typ)
	if err != nil {
		return nil, 0, err
	}
	if !isKey(libraryKey) {
		return nil, 0, mediaserver.ErrNotFound
	}
	q := url.Values{"type": {n}, "includeGuids": {"1"}}
	pageQuery(q, page)
	var mc container
	if err := c.get(ctx, "/library/sections/"+libraryKey+"/all", q, &mc); err != nil {
		return nil, 0, err
	}
	return items(mc, libraryKey), mc.total(), nil
}

// ItemsByKey reads items again, many in one request; the ones that are gone
// are left out.
func (c *Client) ItemsByKey(ctx context.Context, keys []string) ([]mediaserver.Item, error) {
	var out []mediaserver.Item
	for len(keys) > 0 {
		batch := keys[:min(len(keys), maxKeysPerRequest)]
		keys = keys[len(batch):]
		for _, k := range batch {
			if !isKey(k) {
				return nil, fmt.Errorf("plex: not an item key: %q", k)
			}
		}
		var mc container
		err := c.get(ctx, "/library/metadata/"+strings.Join(batch, ","), url.Values{"includeGuids": {"1"}}, &mc)
		if errors.Is(err, mediaserver.ErrNotFound) { // none of them is there any more
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, items(mc, "")...)
	}
	return out, nil
}

// ChangedSince lists a page of the items (over every library) this account
// started, finished or marked watched (ChangeViewed), or rated (ChangeRated),
// at or after since, oldest first (by that time). A show is never "viewed"
// itself: its episodes are.
func (c *Client) ChangedSince(ctx context.Context, change mediaserver.Change, typ mediaserver.ItemType, since time.Time, page mediaserver.Page) ([]mediaserver.Item, int, error) {
	n, err := typeNumber(typ)
	if err != nil {
		return nil, 0, err
	}
	var field string
	switch change {
	case mediaserver.ChangeViewed:
		field = "lastViewedAt"
	case mediaserver.ChangeRated:
		field = "lastRatedAt"
	default:
		return nil, 0, fmt.Errorf("plex: unknown change %q", change)
	}
	// "field>=value" is the key "field>" with the value; it includes the
	// value, and leaves out items where the field is unset.
	q := url.Values{"type": {n}, "includeGuids": {"1"}, field + ">": {strconv.FormatInt(max(since.Unix(), 0), 10)},
		"sort": {field + ":asc"}}
	pageQuery(q, page)
	var mc container
	if err := c.get(ctx, "/library/all", q, &mc); err != nil {
		return nil, 0, err
	}
	return items(mc, ""), mc.total(), nil
}

// PlaysSince lists a page of the watch history at or after since, oldest
// first. The server owner's token sees every account (accountID filters
// them); others are refused (ErrForbidden). Manual marks are not in it.
func (c *Client) PlaysSince(ctx context.Context, since time.Time, accountID string, page mediaserver.Page) ([]mediaserver.Play, int, error) {
	q := url.Values{"sort": {"viewedAt:asc"}, "viewedAt>": {strconv.FormatInt(max(since.Unix(), 0), 10)}}
	if accountID != "" {
		if !isKey(accountID) {
			return nil, 0, fmt.Errorf("plex: not an account id: %q", accountID)
		}
		q.Set("accountID", accountID)
	}
	pageQuery(q, page)
	var mc container
	if err := c.get(ctx, "/status/sessions/history/all", q, &mc); err != nil {
		return nil, 0, err
	}
	plays := make([]mediaserver.Play, 0, len(mc.Metadata))
	for _, m := range mc.Metadata {
		id := m.HistoryKey[strings.LastIndexByte(m.HistoryKey, '/')+1:]
		plays = append(plays, mediaserver.Play{
			ID: id, ItemKey: string(m.RatingKey), LibraryKey: string(m.LibrarySectionID),
			Type: mediaserver.ItemType(m.Type), Title: m.Title, ShowTitle: m.GrandparentTitle,
			Season: m.ParentIndex, Number: m.Index, ViewedAt: unix(m.ViewedAt), AccountID: string(m.AccountID),
		})
	}
	return plays, mc.total(), nil
}

// Account is an account of the server, as its history names them: 1 is the
// owner, the others are plex.tv user ids.
type Account struct {
	ID   string
	Name string
}

// Accounts lists the server's accounts (the owner's token only).
func (c *Client) Accounts(ctx context.Context) ([]Account, error) {
	var mc container
	if err := c.get(ctx, "/accounts", nil, &mc); err != nil {
		return nil, err
	}
	out := make([]Account, 0, len(mc.Account))
	for _, a := range mc.Account {
		out = append(out, Account{ID: string(a.ID), Name: a.Name})
	}
	return out, nil
}

// ItemURL opens the item in Plex's web app on this server.
func (c *Client) ItemURL(itemKey string) string {
	return WebURL(c.opt.AppURL, c.opt.MachineID, itemKey)
}

// WebURL is the address of an item in Plex's web app (appURL is
// https://app.plex.tv): it works for anyone who can open that server.
func WebURL(appURL, machineID, itemKey string) string {
	return strings.TrimRight(appURL, "/") + "/desktop/#!/server/" + url.PathEscape(machineID) +
		"/details?key=" + url.QueryEscape("/library/metadata/"+itemKey)
}

// isKey: Plex's keys and ids are numbers; anything else must not reach a
// path.
func isKey(s string) bool {
	if s == "" || len(s) > 20 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func items(mc container, libraryKey string) []mediaserver.Item {
	out := make([]mediaserver.Item, 0, len(mc.Metadata))
	for _, m := range mc.Metadata {
		t := mediaserver.ItemType(m.Type)
		if t != mediaserver.TypeMovie && t != mediaserver.TypeShow && t != mediaserver.TypeEpisode {
			continue
		}
		lib := string(m.LibrarySectionID)
		if lib == "" {
			lib = string(mc.LibrarySectionID)
		}
		if lib == "" {
			lib = libraryKey
		}
		guids := make([]string, 0, len(m.Guids))
		for _, g := range m.Guids {
			guids = append(guids, g.ID)
		}
		it := mediaserver.Item{
			Key: string(m.RatingKey), LibraryKey: lib, Type: t, Title: m.Title, Year: m.Year,
			GUID: m.GUID, IDs: ParseGUIDs(m.GUID, guids), Duration: time.Duration(m.Duration) * time.Millisecond,
			AddedAt: unix(m.AddedAt), UpdatedAt: unix(m.UpdatedAt),
			State: mediaserver.State{
				ViewCount: m.ViewCount, LastViewedAt: unix(m.LastViewedAt),
				ViewOffset: time.Duration(max(m.ViewOffset, 0)) * time.Millisecond,
				Rating:     m.UserRating, LastRatedAt: unix(m.LastRatedAt),
				Leaves: m.LeafCount, ViewedLeaves: m.ViewedLeafCount,
			},
		}
		if t == mediaserver.TypeMovie && len(m.Media) > 0 && len(m.Media[0].Part) > 0 {
			it.File = m.Media[0].Part[0].File
		}
		if t == mediaserver.TypeEpisode {
			it.ShowKey, it.Season, it.Number = string(m.GrandparentRatingKey), m.ParentIndex, m.Index
		}
		out = append(out, it)
	}
	return out
}
