// Package plextv talks to plex.tv, Plex's account service: signing in with a
// PIN, checking and keeping a token alive, the servers an account can open
// (with their tokens and addresses), what the owner of a server shares with
// whom, and Plex Home users.
//
// None of it is checked on a real account yet: the requests follow Plex's
// forum post "Authenticating with Plex" and python-plexapi (myplex.py)
// (docs/media-servers.md, "From documentation, not checked yet"). Tokens go
// only in the X-Plex-Token header, never in an address, a log line or an
// error.
package plextv

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"framepage/internal/mediaserver"
	"framepage/internal/mediaserver/plex"
)

// Default addresses.
const (
	DefaultURL    = "https://plex.tv"
	DefaultAppURL = plex.DefaultAppURL
)

// Errors callers can check with errors.Is.
var (
	// ErrUnauthorized: plex.tv refused the token (401); the account must sign
	// in again.
	ErrUnauthorized = errors.New("plextv: token refused")
	// ErrForbidden: the token is valid but may not ask that (403), like
	// someone who doesn't own a server asking for its sharing.
	ErrForbidden = errors.New("plextv: not allowed for this account")
	// ErrPINExpired: the PIN is gone (it lives a few minutes).
	ErrPINExpired = errors.New("plextv: PIN expired")
	// ErrNotFound: plex.tv doesn't know what was asked (a server, a user).
	ErrNotFound = errors.New("plextv: not found")
	// ErrUnavailable: plex.tv did not answer, or answered something else.
	ErrUnavailable = errors.New("plextv: plex.tv unavailable")
)

const maxBody = 8 << 20

// Client calls plex.tv.
type Client struct {
	base, app string
	info      plex.ClientInfo
	http      *http.Client
}

// New returns a client for plex.tv at baseURL (DefaultURL) whose sign-in
// pages are at appURL (DefaultAppURL). Empty addresses mean the defaults.
func New(baseURL, appURL string, info plex.ClientInfo) *Client {
	if baseURL == "" {
		baseURL = DefaultURL
	}
	if appURL == "" {
		appURL = DefaultAppURL
	}
	return &Client{
		base: strings.TrimRight(baseURL, "/"), app: strings.TrimRight(appURL, "/"), info: info,
		http: mediaserver.NewHTTPClient(20 * time.Second),
	}
}

// do sends a request and reads the answer into out (JSON, or XML for the old
// /api endpoints); out nil drops it.
func (c *Client) do(ctx context.Context, method, path string, query url.Values, token string, out any) error {
	u := c.base + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, nil)
	if err != nil {
		return ErrUnavailable
	}
	req.Header.Set("Accept", "application/json")
	c.info.SetHeaders(req.Header)
	if token != "" {
		req.Header.Set("X-Plex-Token", token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		// The address rule's error, the context's or ErrUnavailable: never
		// the address.
		if err := mediaserver.RequestError(ctx, err); !errors.Is(err, mediaserver.ErrUnavailable) {
			return err
		}
		return ErrUnavailable
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return ErrUnauthorized
	case resp.StatusCode == http.StatusForbidden:
		return ErrForbidden
	case resp.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return fmt.Errorf("%w (status %d)", ErrUnavailable, resp.StatusCode)
	}
	if out == nil {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return ErrUnavailable
	}
	// The old /api endpoints answer XML whatever Accept says.
	if strings.HasPrefix(strings.TrimSpace(string(body)), "<") {
		err = xml.Unmarshal(body, out)
	} else {
		err = json.Unmarshal(body, out)
	}
	if err != nil {
		return fmt.Errorf("%w (unreadable answer)", ErrUnavailable)
	}
	return nil
}

// PIN is a sign-in in progress.
type PIN struct {
	ID        int
	Code      string
	ExpiresAt time.Time // zero when plex.tv didn't say
}

type pinJS struct {
	ID        int     `json:"id"`
	Code      string  `json:"code"`
	ExpiresAt string  `json:"expiresAt"`
	AuthToken *string `json:"authToken"`
}

// CreatePIN starts a sign-in: the user opens AuthURL, signs in to Plex and
// allows Framepage; CheckPIN then gets the token.
func (c *Client) CreatePIN(ctx context.Context) (PIN, error) {
	var p pinJS
	if err := c.do(ctx, http.MethodPost, "/api/v2/pins", url.Values{"strong": {"true"}}, "", &p); err != nil {
		return PIN{}, err
	}
	if p.ID == 0 || p.Code == "" {
		return PIN{}, fmt.Errorf("%w (no PIN)", ErrUnavailable)
	}
	exp, _ := time.Parse(time.RFC3339, p.ExpiresAt)
	return PIN{ID: p.ID, Code: p.Code, ExpiresAt: exp}, nil
}

// AuthURL is the plex.tv page where the user allows the PIN; forwardURL
// ("" for none) is where Plex sends them afterwards.
func (c *Client) AuthURL(pin PIN, forwardURL string) string {
	// The parameters live after the "#", in Plex's own order.
	s := c.app + "/auth#?clientID=" + url.QueryEscape(c.info.ID) + "&code=" + url.QueryEscape(pin.Code) +
		"&" + url.QueryEscape("context[device][product]") + "=" + url.QueryEscape(c.info.Product)
	if forwardURL != "" {
		s += "&forwardUrl=" + url.QueryEscape(forwardURL)
	}
	return s
}

// CheckPIN asks whether the user allowed the PIN: the account's token once
// they did, "" before. ErrPINExpired when the PIN is gone.
func (c *Client) CheckPIN(ctx context.Context, pin PIN) (string, error) {
	var p pinJS
	err := c.do(ctx, http.MethodGet, "/api/v2/pins/"+strconv.Itoa(pin.ID), url.Values{"code": {pin.Code}}, "", &p)
	if errors.Is(err, ErrNotFound) {
		return "", ErrPINExpired
	}
	if err != nil {
		return "", err
	}
	if p.AuthToken == nil {
		return "", nil
	}
	return *p.AuthToken, nil
}

// User is a plex.tv account.
type User struct {
	ID       int // the plex.tv user id (a server's history calls it accountID)
	UUID     string
	Username string
	Title    string // the name shown
}

// User checks the token and says whose it is (ErrUnauthorized when refused).
func (c *Client) User(ctx context.Context, token string) (User, error) {
	var u struct {
		ID       int    `json:"id"`
		UUID     string `json:"uuid"`
		Username string `json:"username"`
		Title    string `json:"title"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/v2/user", nil, token, &u); err != nil {
		return User{}, err
	}
	if u.ID == 0 {
		return User{}, fmt.Errorf("%w (no user)", ErrUnavailable)
	}
	return User{ID: u.ID, UUID: u.UUID, Username: u.Username, Title: u.Title}, nil
}

// Ping keeps the token alive (plex.tv forgets a token unused for a while).
func (c *Client) Ping(ctx context.Context, token string) error {
	return c.do(ctx, http.MethodGet, "/api/v2/ping", nil, token, nil)
}

// Server is a Plex Media Server the account can open.
type Server struct {
	Name      string
	MachineID string // clientIdentifier = the server's machineIdentifier
	Owned     bool
	Home      bool
	OwnerID   int // plex.tv id of the owner (0 when the account owns it)
	// AccessToken is the token for this server: for a shared server it is
	// not the account's own.
	AccessToken string
	Connections []plex.Connection
}

// Resources lists the servers the account can open, with their tokens and
// addresses (devices that are not servers are left out).
func (c *Client) Resources(ctx context.Context, token string) ([]Server, error) {
	var res []struct {
		Name             string `json:"name"`
		ClientIdentifier string `json:"clientIdentifier"`
		Provides         string `json:"provides"`
		Owned            bool   `json:"owned"`
		Home             bool   `json:"home"`
		OwnerID          *int   `json:"ownerId"`
		AccessToken      string `json:"accessToken"`
		Connections      []struct {
			Protocol string `json:"protocol"`
			Address  string `json:"address"`
			Port     int    `json:"port"`
			URI      string `json:"uri"`
			Local    bool   `json:"local"`
			Relay    bool   `json:"relay"`
			IPv6     bool   `json:"IPv6"`
		} `json:"connections"`
	}
	q := url.Values{"includeHttps": {"1"}, "includeRelay": {"1"}}
	if err := c.do(ctx, http.MethodGet, "/api/v2/resources", q, token, &res); err != nil {
		return nil, err
	}
	var out []Server
	for _, r := range res {
		if !hasWord(r.Provides, "server") || r.ClientIdentifier == "" {
			continue
		}
		s := Server{Name: r.Name, MachineID: r.ClientIdentifier, Owned: r.Owned, Home: r.Home, AccessToken: r.AccessToken}
		if r.OwnerID != nil {
			s.OwnerID = *r.OwnerID
		}
		for _, cn := range r.Connections {
			s.Connections = append(s.Connections, plex.Connection{
				URI: cn.URI, Protocol: cn.Protocol, Address: cn.Address, Port: cn.Port,
				Local: cn.Local, Relay: cn.Relay, IPv6: cn.IPv6,
			})
		}
		out = append(out, s)
	}
	return out, nil
}

func hasWord(list, word string) bool {
	for _, w := range strings.Split(list, ",") {
		if strings.TrimSpace(w) == word {
			return true
		}
	}
	return false
}

// Share is what the owner of a server shares with one friend.
type Share struct {
	UserID      int // the friend's plex.tv id
	Username    string
	AccessToken string // the friend's token for this server
	// LibraryKeys are the keys of the libraries shared with them.
	LibraryKeys []string
}

// SharedServers lists, for the owner of a server, every friend it is shared
// with and the libraries they can open (an old XML endpoint).
func (c *Client) SharedServers(ctx context.Context, token, machineID string) ([]Share, error) {
	var mc struct {
		Shared []struct {
			UserID      int    `xml:"userID,attr"`
			Username    string `xml:"username,attr"`
			AccessToken string `xml:"accessToken,attr"`
			Sections    []struct {
				Key    string `xml:"key,attr"`
				Shared string `xml:"shared,attr"`
			} `xml:"Section"`
		} `xml:"SharedServer"`
	}
	path := "/api/servers/" + url.PathEscape(machineID) + "/shared_servers"
	if err := c.do(ctx, http.MethodGet, path, nil, token, &mc); err != nil {
		return nil, err
	}
	out := make([]Share, 0, len(mc.Shared))
	for _, s := range mc.Shared {
		sh := Share{UserID: s.UserID, Username: s.Username, AccessToken: s.AccessToken}
		for _, sec := range s.Sections {
			if sec.Shared == "1" {
				sh.LibraryKeys = append(sh.LibraryKeys, sec.Key)
			}
		}
		out = append(out, sh)
	}
	return out, nil
}

// HomeUser is a member of the account's Plex Home.
type HomeUser struct {
	ID         int
	UUID       string
	Title      string
	Admin      bool
	Restricted bool // a managed user
	Protected  bool // switching needs their PIN
}

// HomeUsers lists the account's Plex Home (an old XML endpoint).
func (c *Client) HomeUsers(ctx context.Context, token string) ([]HomeUser, error) {
	var mc struct {
		Users []struct {
			ID         int    `xml:"id,attr"`
			UUID       string `xml:"uuid,attr"`
			Title      string `xml:"title,attr"`
			Admin      string `xml:"admin,attr"`
			Restricted string `xml:"restricted,attr"`
			Protected  string `xml:"protected,attr"`
		} `xml:"User"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/home/users", nil, token, &mc); err != nil {
		return nil, err
	}
	out := make([]HomeUser, 0, len(mc.Users))
	for _, u := range mc.Users {
		out = append(out, HomeUser{ID: u.ID, UUID: u.UUID, Title: u.Title,
			Admin: u.Admin == "1", Restricted: u.Restricted == "1", Protected: u.Protected == "1"})
	}
	return out, nil
}

// SwitchHomeUser gets the token of a Home user (pin "" when they have none);
// it then works like any account's token.
func (c *Client) SwitchHomeUser(ctx context.Context, token string, userID int, pin string) (string, error) {
	var q url.Values
	if pin != "" {
		q = url.Values{"pin": {pin}}
	}
	var u struct {
		Token string `xml:"authenticationToken,attr" json:"authenticationToken"`
	}
	if err := c.do(ctx, http.MethodPost, "/api/home/users/"+strconv.Itoa(userID)+"/switch", q, token, &u); err != nil {
		return "", err
	}
	if u.Token == "" {
		return "", fmt.Errorf("%w (no token)", ErrUnavailable)
	}
	return u.Token, nil
}
