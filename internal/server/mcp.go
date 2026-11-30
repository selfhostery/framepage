package server

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"framepage/internal/mcptools"
	"framepage/internal/store"
)

// scopeWrite is the token scope that lets an assistant change the user's list.
const scopeWrite = "write"

// farFuture stands in for the expiry of a token that never expires; the SDK's
// bearer check wants an expiry on every token.
var farFuture = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)

// mcpHandler is the MCP endpoint (docs/mcp.md): the SDK's streamable HTTP
// handler, stateless, behind the Origin check and a personal access token.
// Cookies are never read here, so a web page can't use a signed-in browser.
//
// The SDK's own DNS rebinding guard is off: it refuses a request that reaches
// a loopback address with a public Host, which is exactly what a reverse proxy
// on the same machine sends (the default listener is 127.0.0.1). Rebinding
// can't use this endpoint anyway: it needs a bearer token a web page doesn't
// have, never a cookie, and sameOriginOnly refuses a foreign Origin.
func (s *server) mcpHandler() http.Handler {
	h := mcp.NewStreamableHTTPHandler(s.mcpServerFor, &mcp.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, DisableLocalhostProtection: true,
	})
	verify := func(r *http.Request, token string) (*auth.TokenInfo, error) {
		u, t, err := s.userByAccessToken(r.Context(), token)
		if errors.Is(err, store.ErrNotFound) {
			return nil, auth.ErrInvalidToken
		}
		if err != nil {
			return nil, err
		}
		exp := farFuture
		if t.ExpiresAt != nil {
			exp = *t.ExpiresAt
		}
		return &auth.TokenInfo{
			UserID: strconv.FormatInt(u.ID, 10), Scopes: t.Scopes, Expiration: exp,
			Extra: map[string]any{"user": u},
		}, nil
	}
	bearer := auth.RequireBearerToken(func(ctx context.Context, token string, r *http.Request) (*auth.TokenInfo, error) {
		return verify(r, token)
	}, &auth.RequireBearerTokenOptions{})
	return s.sameOriginOnly(challenge(bearer(h)))
}

// mcpServerFor builds the tools for the user behind this request's token.
func (s *server) mcpServerFor(r *http.Request) *mcp.Server {
	info := auth.TokenInfoFromContext(r.Context())
	if info == nil {
		return nil
	}
	u, _ := info.Extra["user"].(store.User)
	scheme := "http"
	if isHTTPS(r) {
		scheme = "https"
	}
	return mcptools.New(s.movies, u, slices.Contains(info.Scopes, scopeWrite), scheme+"://"+r.Host)
}

// sameOriginOnly refuses a request that carries an Origin other than the
// server's own (DNS rebinding). Assistants are not browsers and send none.
func (s *server) sameOriginOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" {
			u, err := url.Parse(o)
			if err != nil || u.Host != r.Host {
				writeError(w, http.StatusForbidden, "forbidden_origin", "requests from another site are not allowed")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// challenge turns the SDK's plain-text errors into the server's JSON error
// with a stable code, keeping their status and headers: a missing, unknown or
// expired token (401 and 403, with WWW-Authenticate: Bearer, which the SDK adds
// only when it has OAuth metadata to point to), and the transport's own
// refusals (wrong method, Content-Type or Accept). JSON answers, the MCP
// protocol's JSON-RPC ones included, pass through untouched.
func challenge(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(&challengeWriter{ResponseWriter: w}, r)
	})
}

type challengeWriter struct {
	http.ResponseWriter
	replaced bool // the SDK's body is dropped: ours was written instead
}

// transportErrors are the codes for the SDK's plain-text refusals.
var transportErrors = map[int][2]string{
	http.StatusUnauthorized:         {"unauthenticated", "a valid access token is required"},
	http.StatusForbidden:            {"forbidden", "this access token can't do that"},
	http.StatusMethodNotAllowed:     {"method_not_allowed", "this method is not supported here"},
	http.StatusNotAcceptable:        {"not_acceptable", "the Accept header must allow application/json and text/event-stream"},
	http.StatusUnsupportedMediaType: {"unsupported_media_type", "the request body must be application/json"},
}

func (c *challengeWriter) WriteHeader(code int) {
	if code < 400 || strings.HasPrefix(c.Header().Get("Content-Type"), "application/json") {
		c.ResponseWriter.WriteHeader(code)
		return
	}
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		if c.Header().Get("WWW-Authenticate") == "" {
			c.Header().Set("WWW-Authenticate", "Bearer")
		}
	}
	e, ok := transportErrors[code]
	switch {
	case ok:
	case code >= 500:
		e = [2]string{"internal", "something went wrong on the server"}
	default:
		e = [2]string{"bad_request", "the request is not a valid MCP request"}
	}
	c.Header().Del("Content-Length")
	c.replaced = true
	writeError(c.ResponseWriter, code, e[0], e[1])
}

func (c *challengeWriter) Write(b []byte) (int, error) {
	if c.replaced {
		return len(b), nil
	}
	return c.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the real writer (streaming, flush).
func (c *challengeWriter) Unwrap() http.ResponseWriter { return c.ResponseWriter }

func (c *challengeWriter) Flush() {
	if f, ok := c.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
