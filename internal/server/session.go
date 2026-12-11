package server

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"framepage/internal/auth"
	"framepage/internal/store"
)

const (
	sessionCookie   = "framepage_session"
	sessionLifetime = 30 * 24 * time.Hour
)

type ctxKey int

const (
	userKey ctxKey = iota
	// sessionKey holds the hash of the session the request came with: the
	// one a password change keeps and a sign-out ends.
	sessionKey
)

// currentUser returns the signed-in user, if any. Use it in handlers behind
// requireUser; the role in it comes from the database, read on every request.
func currentUser(r *http.Request) (store.User, bool) {
	u, ok := r.Context().Value(userKey).(store.User)
	return u, ok
}

// currentSession returns the hash of the session that let the request in.
func currentSession(r *http.Request) (string, bool) {
	h, ok := r.Context().Value(sessionKey).(string)
	return h, ok
}

// bearerToken returns the key of an "Authorization: Bearer" header, if the
// request has one. An app sends its device session's key that way.
func bearerToken(r *http.Request) (string, bool) {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	return token, token != ""
}

// loadSession attaches the signed-in user to API requests: from the
// "Authorization: Bearer" header when there is one (an app's device session),
// otherwise from the session cookie. A request with a Bearer key is judged by
// it alone: its cookie is not looked at, and a wrong key leaves it signed out.
// Access tokens are not sessions: they start with auth.AccessTokenPrefix and
// live in their own table, so one sent here signs no one in (they work only
// on /mcp).
func (s *server) loadSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		token, bearer := bearerToken(r)
		if !bearer {
			c, err := r.Cookie(sessionCookie)
			if err != nil || c.Value == "" {
				next.ServeHTTP(w, r)
				return
			}
			token = c.Value
		} else if strings.HasPrefix(token, auth.AccessTokenPrefix) {
			next.ServeHTTP(w, r)
			return
		}
		hash := auth.HashToken(token)
		u, err := s.Store.UserBySession(r.Context(), hash, s.Now())
		switch {
		case err == nil:
			ctx := context.WithValue(r.Context(), userKey, u)
			r = r.WithContext(context.WithValue(ctx, sessionKey, hash))
		case errors.Is(err, store.ErrNotFound):
			if !bearer {
				clearSessionCookie(w, r) // expired or signed out elsewhere
			}
		default:
			s.internalError(w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireUser answers 401 unless someone is signed in. Wrap every endpoint
// that needs an account with it.
func (s *server) requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := currentUser(r); !ok {
			writeError(w, http.StatusUnauthorized, "unauthenticated", "sign in first")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireAdmin answers 401 when signed out and 403 for non-administrators.
// The role is the one just read from the database.
func (s *server) requireAdmin(next http.Handler) http.Handler {
	return s.requireUser(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, _ := currentUser(r); u.Role != store.RoleAdmin {
			writeError(w, http.StatusForbidden, "forbidden", "administrators only")
			return
		}
		next.ServeHTTP(w, r)
	}))
}

// guardCrossSite blocks state-changing API requests coming from other sites
// (CSRF). Together with SameSite=Lax cookies: such requests must be JSON
// (a plain HTML form can't send that) and, when the browser says where they
// come from, come from this same host.
func (s *server) guardCrossSite(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		if !bearerOnly(r) {
			if site := r.Header.Get("Sec-Fetch-Site"); site == "cross-site" || site == "same-site" {
				writeError(w, http.StatusForbidden, "cross_site", "cross-site request refused")
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" {
				if u, err := url.Parse(origin); err != nil || u.Host != r.Host {
					writeError(w, http.StatusForbidden, "cross_site", "cross-site request refused")
					return
				}
			}
		}
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			writeError(w, http.StatusUnsupportedMediaType, "json_required", "send Content-Type: application/json")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// bearerOnly is true for a request with an "Authorization: Bearer" header and
// no session cookie. Such a request can't be a cross-site forgery: a browser
// never adds that header by itself, and a page on another site can't set it
// without a CORS preflight, which the server doesn't answer. So the
// cross-site checks don't apply to it (an app may send an Origin of its own);
// JSON is still required. With a cookie the checks stay as they are.
func bearerOnly(r *http.Request) bool {
	if _, ok := bearerToken(r); !ok {
		return false
	}
	c, err := r.Cookie(sessionCookie)
	return err != nil || c.Value == ""
}

// startSession signs the user in on this browser. The session this browser
// came with (if any) is deleted once the new one exists: a new sign-in
// replaces it rather than piling up next to it, and a failure on the way
// leaves the old one as it was.
func (s *server) startSession(w http.ResponseWriter, r *http.Request, u store.User) error {
	token, hash, err := auth.NewSessionToken()
	if err != nil {
		return err
	}
	now := s.Now()
	expires := now.Add(sessionLifetime)
	if err := s.Store.CreateSession(r.Context(), hash, u.ID, u.PasswordHash, now, expires); err != nil {
		return err
	}
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		if err := s.Store.DeleteSession(r.Context(), auth.HashToken(c.Value)); err != nil {
			return err
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		MaxAge:   int(sessionLifetime / time.Second),
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

// startDeviceSession signs the user in on an app: the same session as a
// browser's, with the device's name, but its key is returned instead of set
// as a cookie. The session the app came with (its Bearer key), if any, is
// deleted once the new one exists, as in startSession.
func (s *server) startDeviceSession(r *http.Request, u store.User, device string) (token string, expires time.Time, err error) {
	token, hash, err := auth.NewSessionToken()
	if err != nil {
		return "", time.Time{}, err
	}
	now := s.Now()
	expires = now.Add(sessionLifetime)
	if err := s.Store.CreateDeviceSession(r.Context(), hash, u.ID, u.PasswordHash, device, now, expires); err != nil {
		return "", time.Time{}, err
	}
	if old, ok := bearerToken(r); ok && !strings.HasPrefix(old, auth.AccessTokenPrefix) {
		if err := s.Store.DeleteSession(r.Context(), auth.HashToken(old)); err != nil {
			return "", time.Time{}, err
		}
	}
	return token, expires, nil
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: isHTTPS(r), SameSite: http.SameSiteLaxMode,
	})
}

// isHTTPS is true for direct TLS or behind a TLS-terminating proxy
// (tailscale serve, nginx) that sets X-Forwarded-Proto.
func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}
