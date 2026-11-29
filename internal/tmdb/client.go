// Package tmdb talks to The Movie Database API (v3).
// Pages never wait for it: it is only used from explicit actions (such as
// checking a key) and, later, from background jobs.
package tmdb

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// KeyFormat is how a TMDB key is sent.
type KeyFormat string

const (
	// FormatToken is the v4 "API Read Access Token" (a JWT), sent as Authorization: Bearer.
	FormatToken KeyFormat = "token"
	// FormatAPIKey is the v3 "API Key" (32 hex characters), sent as ?api_key=.
	FormatAPIKey KeyFormat = "api_key"
)

// Errors callers can check with errors.Is.
var (
	ErrBadFormat   = errors.New("tmdb: not a TMDB key")
	ErrRejected    = errors.New("tmdb: key rejected")
	ErrRateLimited = errors.New("tmdb: too many requests")
	ErrUnavailable = errors.New("tmdb: service unavailable")
)

var (
	jwtShape    = regexp.MustCompile(`^eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$`)
	apiKeyShape = regexp.MustCompile(`^[0-9a-fA-F]{32}$`)
)

// DetectFormat tells a Read Access Token from an API Key by its shape.
func DetectFormat(key string) (KeyFormat, error) {
	switch k := strings.TrimSpace(key); {
	case jwtShape.MatchString(k):
		return FormatToken, nil
	case apiKeyShape.MatchString(k):
		return FormatAPIKey, nil
	default:
		return "", ErrBadFormat
	}
}

// Client calls the TMDB API.
type Client struct {
	baseURL string
	http    *http.Client
}

// New returns a client for baseURL (e.g. https://api.themoviedb.org/3).
func New(baseURL string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		http: &http.Client{
			Timeout: 10 * time.Second,
			// The key travels with the request (header or query): never follow a
			// redirect to another scheme or host, where it could leak or go out
			// in clear text.
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return errors.New("tmdb: too many redirects")
				}
				if req.URL.Scheme != via[0].URL.Scheme || req.URL.Host != via[0].URL.Host {
					return errors.New("tmdb: redirect to another address refused")
				}
				return nil
			},
		},
	}
}

// request builds an authenticated GET. The key never appears in logs: callers
// log only the path, not the URL.
func (c *Client) request(ctx context.Context, key string, format KeyFormat, path string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	switch format {
	case FormatToken:
		req.Header.Set("Authorization", "Bearer "+key)
	case FormatAPIKey:
		q := url.Values{"api_key": {key}}
		req.URL.RawQuery = q.Encode()
	default:
		return nil, ErrBadFormat
	}
	return req, nil
}

// CheckKey detects the key's format and asks TMDB whether it works.
// It returns ErrBadFormat, ErrRejected, ErrRateLimited or ErrUnavailable.
func (c *Client) CheckKey(ctx context.Context, key string) (KeyFormat, error) {
	key = strings.TrimSpace(key)
	format, err := DetectFormat(key)
	if err != nil {
		return "", err
	}
	req, err := c.request(ctx, key, format, "/authentication")
	if err != nil {
		return "", err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		// Never wrap err: url.Error would print the URL with ?api_key=.
		return "", ErrUnavailable
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusOK:
		return format, nil
	case resp.StatusCode == http.StatusUnauthorized:
		return "", ErrRejected
	case resp.StatusCode == http.StatusTooManyRequests:
		return "", ErrRateLimited
	default:
		return "", fmt.Errorf("%w (status %d)", ErrUnavailable, resp.StatusCode)
	}
}
