// Package server is the HTTP layer: the REST API under /api and the web app.
package server

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"framepage/internal/config"
	"framepage/internal/store"
	"framepage/internal/tmdb"
)

// DataStore is everything the HTTP layer needs from the database.
// *store.Store implements it; tests may stub parts of it.
type DataStore interface {
	Ping(ctx context.Context) error

	HasUsers(ctx context.Context) (bool, error)
	CreateFirstAdmin(ctx context.Context, email, passwordHash string) (store.User, error)
	UserByEmail(ctx context.Context, email string) (store.User, error)
	RegisterUser(ctx context.Context, email, passwordHash string) (store.User, error)
	UpdateProfile(ctx context.Context, userID int64, p store.Profile) (store.User, error)

	CreateSession(ctx context.Context, tokenHash string, userID int64, now, expires time.Time) error
	UserBySession(ctx context.Context, tokenHash string, now time.Time) (store.User, error)
	DeleteSession(ctx context.Context, tokenHash string) error

	RegistrationOpen(ctx context.Context) (bool, error)
	SetRegistrationOpen(ctx context.Context, open bool) error

	LoginMaxAttempts(ctx context.Context) (int, error)
	SetLoginMaxAttempts(ctx context.Context, n int) error
	LoginLockRemaining(ctx context.Context, now time.Time, keys ...string) (time.Duration, error)
	ReserveLoginAttempt(ctx context.Context, key string, limit int, now time.Time) (bool, error)
	ReleaseLoginAttempt(ctx context.Context, key string, limit int) error
	ClearLoginAttempts(ctx context.Context, key string) error

	GetTMDBKey(ctx context.Context) (store.TMDBKey, bool, error)
	SetTMDBKey(ctx context.Context, k store.TMDBKey) error
	DeleteTMDBKey(ctx context.Context) error
}

// TMDB is what the HTTP layer needs from the TMDB client (*tmdb.Client).
type TMDB interface {
	CheckKey(ctx context.Context, key string) (tmdb.KeyFormat, error)
}

// Sealer encrypts secrets before they are stored (*secret.Box).
type Sealer interface {
	Seal(plaintext string) (string, error)
	Open(sealed string) (string, error)
}

// Deps are the server's dependencies, passed in so tests can swap them.
type Deps struct {
	Config config.Config
	Store  DataStore
	Logger *slog.Logger
	// Web is the built web app (index.html and assets). May be nil in API-only tests.
	Web fs.FS
	// Now returns the current time; tests can pin it. Defaults to time.Now.
	Now func() time.Time
	// TMDB checks the TMDB key (and later searches). Required for the TMDB endpoints.
	TMDB TMDB
	// Secrets encrypts the TMDB key at rest. Required for the TMDB endpoints.
	Secrets Sealer
}

type server struct {
	Deps
}

// New builds the HTTP handler with all routes and middleware.
func New(d Deps) http.Handler {
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	s := &server{Deps: d}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)

	mux.HandleFunc("GET /api/setup", s.handleSetupStatus)
	mux.HandleFunc("POST /api/setup", s.handleSetup)

	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	mux.Handle("GET /api/auth/me", s.requireUser(http.HandlerFunc(s.handleMe)))
	mux.Handle("PATCH /api/me", s.requireUser(http.HandlerFunc(s.handleUpdateMe)))

	mux.HandleFunc("GET /api/registration", s.handleRegistrationStatus)
	mux.HandleFunc("POST /api/register", s.handleRegister)
	mux.Handle("PUT /api/admin/registration", s.requireAdmin(http.HandlerFunc(s.handleSetRegistration)))
	mux.Handle("GET /api/admin/security", s.requireAdmin(http.HandlerFunc(s.handleGetSecurity)))
	mux.Handle("PUT /api/admin/security", s.requireAdmin(http.HandlerFunc(s.handleSetSecurity)))
	mux.Handle("GET /api/admin/tmdb", s.requireAdmin(http.HandlerFunc(s.handleGetTMDBKey)))
	mux.Handle("PUT /api/admin/tmdb", s.requireAdmin(http.HandlerFunc(s.handleSetTMDBKey)))
	mux.Handle("DELETE /api/admin/tmdb", s.requireAdmin(http.HandlerFunc(s.handleDeleteTMDBKey)))

	// Unknown API paths answer with a JSON 404, so API clients always get the same error shape.
	mux.HandleFunc("/api/", s.handleAPINotFound)
	// Everything else is the web app.
	mux.Handle("/", s.spaHandler(d.Web))

	return chain(mux, s.recoverPanics, s.logRequests, s.guardCrossSite, s.loadSession)
}
