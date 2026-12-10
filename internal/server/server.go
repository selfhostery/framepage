// Package server is the HTTP layer: the REST API under /api and the web app.
package server

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"framepage/internal/catalog"
	"framepage/internal/config"
	"framepage/internal/images"
	"framepage/internal/media"
	"framepage/internal/store"
	"framepage/internal/tmdb"
)

// DataStore is everything the HTTP layer needs from the database.
// *store.Store implements it; tests may stub parts of it.
type DataStore interface {
	// The movie service (search, preview, adding, my list) reads the same store.
	catalog.Store
	// The user's media server links read and write the same store.
	media.Store

	Ping(ctx context.Context) error
	// The users an administrator may offer a Plex link to.
	OfferableUsers(ctx context.Context) ([]store.OfferableUser, error)

	HasUsers(ctx context.Context) (bool, error)
	CreateFirstAdmin(ctx context.Context, email, passwordHash string) (store.User, error)
	UserByEmail(ctx context.Context, email string) (store.User, error)
	RegisterUser(ctx context.Context, email, passwordHash string) (store.User, error)
	UpdateProfile(ctx context.Context, userID int64, p store.Profile) (store.User, error)

	UsersPage(ctx context.Context, query string, offset, limit int) ([]store.UserRow, int, error)
	DeleteUser(ctx context.Context, id int64) error
	BlockUser(ctx context.Context, id int64, now time.Time) error
	UnblockUser(ctx context.Context, id int64) error
	CreatePasswordReset(ctx context.Context, userID int64, tokenHash string, now, expires time.Time) error
	UserByPasswordReset(ctx context.Context, tokenHash string, now time.Time) (store.User, error)
	ResetPassword(ctx context.Context, tokenHash, passwordHash string, now time.Time) (store.User, error)

	CreateSession(ctx context.Context, tokenHash string, userID int64, passwordHash string, now, expires time.Time) error
	ChangePassword(ctx context.Context, userID int64, oldHash, newHash, keepSession string, now time.Time) error
	UserBySession(ctx context.Context, tokenHash string, now time.Time) (store.User, error)
	DeleteSession(ctx context.Context, tokenHash string) error

	CreateAccessToken(ctx context.Context, t store.AccessToken, hash string) (store.AccessToken, error)
	AccessTokens(ctx context.Context, userID int64) ([]store.AccessToken, error)
	DeleteAccessToken(ctx context.Context, userID, id int64) error
	UserByAccessToken(ctx context.Context, hash string, now time.Time) (store.User, store.AccessToken, error)
	TouchAccessToken(ctx context.Context, id int64, now time.Time) error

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

	SetMDBListKey(ctx context.Context, k store.MDBListKey) error
	DeleteMDBListKey(ctx context.Context) error
}

// MDBList is what the HTTP layer needs from the MDBList client
// (*mdblist.Client): the key check (the ratings themselves are fetched by the
// background job, never while serving a request).
type MDBList interface {
	CheckKey(ctx context.Context, key string) error
}

// TMDB is what the HTTP layer needs from the TMDB client (*tmdb.Client): the
// key check, and searching and fetching movies for the movie service.
type TMDB interface {
	catalog.TMDB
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
	// TMDB checks the TMDB key, searches and fetches movies. Required for the TMDB endpoints.
	TMDB TMDB
	// Secrets encrypts the TMDB key at rest. Required for the TMDB endpoints.
	Secrets Sealer
	// MDBList checks the MDBList key when the administrator saves it. Required
	// for the MDBList endpoint.
	MDBList MDBList
	// Movies is the movie service; main shares it with the background jobs so a
	// new movie or key can wake the ratings job. Built from the other fields
	// when nil (tests).
	Movies *catalog.Service
	// Images keeps local copies of posters; browsers never talk to TMDB.
	// Required for GET /api/images.
	Images *images.Cache
	// VideoThumbs keeps local copies of YouTube thumbnails. Required for
	// GET /api/videos/{key}/thumb.
	VideoThumbs *images.Cache
	// Media links users' Plex accounts (it keeps sign-ins in progress, so
	// one per process). Built from the other fields when nil.
	Media *media.Service
}

type server struct {
	Deps
	// movies is the movie service, built from the same store, TMDB client and clock.
	movies *catalog.Service
	media  *media.Service
}

// New builds the HTTP handler with all routes and middleware.
func New(d Deps) http.Handler {
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	movies := d.Movies
	if movies == nil {
		movies = &catalog.Service{Store: d.Store, TMDB: d.TMDB, Secrets: d.Secrets, Now: d.Now, PlexAppURL: d.Config.PlexAppURL}
	}
	ms := d.Media
	if ms == nil {
		ms = &media.Service{Store: d.Store, Secrets: d.Secrets, PlexTVURL: d.Config.PlexTVURL, PlexAppURL: d.Config.PlexAppURL, Now: d.Now,
			Matcher: movies, Suggester: movies}
	}
	s := &server{Deps: d, movies: movies, media: ms}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)

	mux.HandleFunc("GET /api/setup", s.handleSetupStatus)
	mux.HandleFunc("POST /api/setup", s.handleSetup)

	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	mux.Handle("GET /api/me", s.requireUser(http.HandlerFunc(s.handleMe)))
	mux.Handle("PATCH /api/me", s.requireUser(http.HandlerFunc(s.handleUpdateMe)))
	mux.Handle("POST /api/me/password", s.requireUser(http.HandlerFunc(s.handleChangePassword)))
	mux.Handle("GET /api/me/tokens", s.requireUser(http.HandlerFunc(s.handleListTokens)))
	mux.Handle("POST /api/me/tokens", s.requireUser(http.HandlerFunc(s.handleCreateToken)))
	mux.Handle("DELETE /api/me/tokens/{id}", s.requireUser(http.HandlerFunc(s.handleDeleteToken)))
	mux.Handle("GET /api/me/media", s.requireUser(http.HandlerFunc(s.handleMedia)))
	mux.Handle("POST /api/me/media/plex/pin", s.requireUser(http.HandlerFunc(s.handleStartPlexPIN)))
	mux.Handle("POST /api/me/media/plex/pin/{id}", s.requireUser(http.HandlerFunc(s.handleCheckPlexPIN)))
	mux.Handle("POST /api/me/media/sync", s.requireUser(http.HandlerFunc(s.handleSyncMedia)))
	mux.Handle("GET /api/me/media/unmatched", s.requireUser(http.HandlerFunc(s.handleUnmatchedMedia)))
	mux.Handle("GET /api/me/media/suggestions", s.requireUser(http.HandlerFunc(s.handleSuggestions)))
	mux.Handle("POST /api/me/media/suggestions/apply", s.requireUser(http.HandlerFunc(s.handleApplySuggestions)))
	mux.Handle("GET /api/me/notifications", s.requireUser(http.HandlerFunc(s.handleNotifications)))
	mux.Handle("POST /api/me/media/accounts/{id}/refresh", s.requireUser(http.HandlerFunc(s.handleRefreshMediaAccount)))
	mux.Handle("DELETE /api/me/media/accounts/{id}", s.requireUser(http.HandlerFunc(s.handleDeleteMediaAccount)))
	mux.Handle("POST /api/me/media/accounts/{id}/accept", s.requireUser(http.HandlerFunc(s.handleAcceptMediaOffer)))
	mux.Handle("POST /api/me/media/accounts/{id}/decline", s.requireUser(http.HandlerFunc(s.handleDeclineMediaOffer)))

	mux.HandleFunc("POST /api/password-reset/check", s.handleCheckPasswordReset)
	mux.HandleFunc("POST /api/password-reset", s.handleResetPassword)

	mux.HandleFunc("GET /api/registration", s.handleRegistrationStatus)
	mux.HandleFunc("POST /api/register", s.handleRegister)
	mux.Handle("PUT /api/admin/registration", s.requireAdmin(http.HandlerFunc(s.handleSetRegistration)))
	mux.Handle("GET /api/admin/security", s.requireAdmin(http.HandlerFunc(s.handleGetSecurity)))
	mux.Handle("PUT /api/admin/security", s.requireAdmin(http.HandlerFunc(s.handleSetSecurity)))
	mux.Handle("GET /api/admin/tmdb", s.requireAdmin(http.HandlerFunc(s.handleGetTMDBKey)))
	mux.Handle("PUT /api/admin/tmdb", s.requireAdmin(http.HandlerFunc(s.handleSetTMDBKey)))
	mux.Handle("DELETE /api/admin/tmdb", s.requireAdmin(http.HandlerFunc(s.handleDeleteTMDBKey)))
	mux.Handle("GET /api/admin/mdblist", s.requireAdmin(http.HandlerFunc(s.handleGetMDBListKey)))
	mux.Handle("PUT /api/admin/mdblist", s.requireAdmin(http.HandlerFunc(s.handleSetMDBListKey)))
	mux.Handle("DELETE /api/admin/mdblist", s.requireAdmin(http.HandlerFunc(s.handleDeleteMDBListKey)))
	mux.Handle("GET /api/admin/catalog", s.requireAdmin(http.HandlerFunc(s.handleAdminCatalog)))
	mux.Handle("PUT /api/admin/catalog/{id}/kinds", s.requireAdmin(http.HandlerFunc(s.handleSetKinds)))
	mux.Handle("DELETE /api/admin/catalog/{id}/kinds", s.requireAdmin(http.HandlerFunc(s.handleResetKinds)))
	mux.Handle("POST /api/admin/catalog/{id}/refresh", s.requireAdmin(http.HandlerFunc(s.handleRefreshTitle)))
	mux.Handle("GET /api/admin/refresh", s.requireAdmin(http.HandlerFunc(s.handleRefreshStatus)))
	mux.Handle("POST /api/admin/refresh/run", s.requireAdmin(http.HandlerFunc(s.handleRunRefresh)))
	mux.Handle("GET /api/admin/users", s.requireAdmin(http.HandlerFunc(s.handleAdminUsers)))
	mux.Handle("DELETE /api/admin/users/{id}", s.requireAdmin(http.HandlerFunc(s.handleDeleteUser)))
	mux.Handle("POST /api/admin/users/{id}/block", s.requireAdmin(http.HandlerFunc(s.handleBlockUser)))
	mux.Handle("POST /api/admin/users/{id}/unblock", s.requireAdmin(http.HandlerFunc(s.handleUnblockUser)))
	mux.Handle("POST /api/admin/users/{id}/password-reset", s.requireAdmin(http.HandlerFunc(s.handleCreatePasswordReset)))
	mux.Handle("GET /api/admin/people", s.requireAdmin(http.HandlerFunc(s.handleAdminPeople)))
	mux.Handle("GET /api/admin/media/servers", s.requireAdmin(http.HandlerFunc(s.handleAdminMediaServers)))
	mux.Handle("POST /api/admin/media/servers/{id}/sync", s.requireAdmin(http.HandlerFunc(s.handleAdminMediaSync)))
	mux.Handle("PUT /api/admin/media/servers/{id}/accounts/{accountId}", s.requireAdmin(http.HandlerFunc(s.handleOfferMediaLink)))
	mux.Handle("DELETE /api/admin/media/servers/{id}/accounts/{accountId}", s.requireAdmin(http.HandlerFunc(s.handleWithdrawMediaOffer)))
	mux.Handle("GET /api/admin/media/unmatched", s.requireAdmin(http.HandlerFunc(s.handleAdminUnmatchedMedia)))

	mux.Handle("GET /api/search", s.requireUser(http.HandlerFunc(s.handleSearchLocal)))
	mux.Handle("GET /api/search/tmdb", s.requireUser(http.HandlerFunc(s.handleSearchTMDB)))
	mux.Handle("GET /api/movies/{id}", s.requireUser(http.HandlerFunc(s.handleMovie)))
	mux.Handle("GET /api/movies/{id}/credits", s.requireUser(http.HandlerFunc(s.handleCredits)))
	mux.Handle("GET /api/movies/{id}/videos", s.requireUser(http.HandlerFunc(s.handleVideos)))
	mux.Handle("GET /api/videos/{key}/thumb", s.requireUser(http.HandlerFunc(s.handleVideoThumb)))
	mux.Handle("GET /api/series/{id}", s.requireUser(http.HandlerFunc(s.handleSeries)))
	mux.Handle("GET /api/series/{id}/seasons/{number}", s.requireUser(http.HandlerFunc(s.handleSeason)))
	mux.Handle("GET /api/series/{id}/credits", s.requireUser(http.HandlerFunc(s.handleSeriesCredits)))
	mux.Handle("GET /api/series/{id}/videos", s.requireUser(http.HandlerFunc(s.handleSeriesVideos)))
	mux.Handle("PUT /api/series/{id}/seasons/{number}/episodes/{episode}/watched", s.requireUser(http.HandlerFunc(s.handleEpisodeWatched)))
	mux.Handle("DELETE /api/series/{id}/seasons/{number}/episodes/{episode}/watched", s.requireUser(http.HandlerFunc(s.handleEpisodeWatched)))
	mux.Handle("PUT /api/series/{id}/seasons/{number}/watched", s.requireUser(http.HandlerFunc(s.handleSeasonWatched)))
	mux.Handle("DELETE /api/series/{id}/seasons/{number}/watched", s.requireUser(http.HandlerFunc(s.handleSeasonWatched)))
	mux.Handle("POST /api/series/{id}/watched-up-to", s.requireUser(http.HandlerFunc(s.handleWatchedUpTo)))
	mux.Handle("GET /api/people/{id}", s.requireUser(http.HandlerFunc(s.handlePerson)))
	mux.Handle("GET /api/franchises/{id}", s.requireUser(http.HandlerFunc(s.handleFranchise)))
	mux.Handle("GET /api/list", s.requireUser(http.HandlerFunc(s.handleList)))
	mux.Handle("POST /api/list", s.requireUser(http.HandlerFunc(s.handleAddToList)))
	mux.Handle("PATCH /api/list/{id}", s.requireUser(http.HandlerFunc(s.handleUpdateEntry)))
	mux.Handle("POST /api/list/{id}/restore", s.requireUser(http.HandlerFunc(s.handleRestoreEntry)))
	mux.Handle("DELETE /api/list/{id}", s.requireUser(http.HandlerFunc(s.handleRemoveEntry)))
	mux.Handle("GET /api/list/{id}/posters", s.requireUser(http.HandlerFunc(s.handlePosters)))
	mux.Handle("PUT /api/list/{id}/poster", s.requireUser(http.HandlerFunc(s.handleSetPoster)))
	mux.Handle("GET /api/images/{size}/{file}", s.requireUser(http.HandlerFunc(s.handleImage)))

	// MCP is another protocol with its own errors and no cookies, so it sits outside /api.
	mux.Handle("/mcp", s.mcpHandler())

	// Unknown API paths answer with a JSON 404, so API clients always get the same error shape.
	mux.HandleFunc("/api/", s.handleAPINotFound)
	// Everything else is the web app.
	mux.Handle("/", s.spaHandler(d.Web))

	return chain(mux, s.recoverPanics, s.logRequests, s.guardCrossSite, s.loadSession)
}
