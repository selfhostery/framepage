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
	// The movie service (search, preview, adding, my library) reads the same store.
	catalog.Store
	// The user's media server links read and write the same store.
	media.Store

	Ping(ctx context.Context) error

	HasAccounts(ctx context.Context) (bool, error)
	CreateFirstAdmin(ctx context.Context, email, passwordHash string) (store.Account, error)
	AccountByEmail(ctx context.Context, email string) (store.Account, error)
	RegisterAccount(ctx context.Context, email, passwordHash string) (store.Account, error)
	UpdateProfile(ctx context.Context, accountID int64, p store.Profile) (store.Account, error)

	AccountsPage(ctx context.Context, query string, offset, limit int) ([]store.AccountRow, int, error)
	DeleteAccount(ctx context.Context, id int64) error
	BlockAccount(ctx context.Context, id int64, now time.Time) error
	UnblockAccount(ctx context.Context, id int64) error
	CreatePasswordReset(ctx context.Context, accountID int64, tokenHash string, now, expires time.Time) error
	AccountByPasswordReset(ctx context.Context, tokenHash string, now time.Time) (store.Account, error)
	ResetPassword(ctx context.Context, tokenHash, passwordHash string, now time.Time) (store.Account, error)

	CreateSession(ctx context.Context, tokenHash string, accountID int64, passwordHash string, now, expires time.Time) error
	CreateDeviceSession(ctx context.Context, tokenHash string, accountID int64, passwordHash, device string, now, expires time.Time) error
	ChangePassword(ctx context.Context, accountID int64, oldHash, newHash, keepSession string, now time.Time) error
	AccountBySession(ctx context.Context, tokenHash string, now time.Time) (store.Account, error)
	DeleteSession(ctx context.Context, tokenHash string) error

	CreateAccessToken(ctx context.Context, t store.AccessToken, hash string) (store.AccessToken, error)
	AccessTokens(ctx context.Context, accountID int64) ([]store.AccessToken, error)
	DeleteAccessToken(ctx context.Context, accountID, id int64) error
	AccountByAccessToken(ctx context.Context, hash string, now time.Time) (store.Account, store.AccessToken, error)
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
	// OpenLibrary is where books come from (nil: book requests fail as Open
	// Library being unavailable). Used when Movies is nil.
	OpenLibrary catalog.OpenLibrary
	// AniList is where manga come from (nil: manga requests fail as AniList
	// being unavailable). Used when Movies is nil.
	AniList catalog.AniList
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
		movies = &catalog.Service{Store: d.Store, TMDB: d.TMDB, Secrets: d.Secrets, Now: d.Now, PlexAppURL: d.Config.PlexAppURL,
			OpenLibrary: d.OpenLibrary, AniList: d.AniList}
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
	mux.HandleFunc("POST /api/auth/sessions", s.handleDeviceLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	mux.Handle("GET /api/me", s.requireAccount(http.HandlerFunc(s.handleMe)))
	mux.Handle("PATCH /api/me", s.requireAccount(http.HandlerFunc(s.handleUpdateMe)))
	mux.Handle("POST /api/me/password", s.requireAccount(http.HandlerFunc(s.handleChangePassword)))
	mux.Handle("GET /api/me/tokens", s.requireAccount(http.HandlerFunc(s.handleListTokens)))
	mux.Handle("POST /api/me/tokens", s.requireAccount(http.HandlerFunc(s.handleCreateToken)))
	mux.Handle("DELETE /api/me/tokens/{id}", s.requireAccount(http.HandlerFunc(s.handleDeleteToken)))
	mux.Handle("GET /api/me/media", s.requireAccount(http.HandlerFunc(s.handleMedia)))
	mux.Handle("POST /api/me/media/plex/pin", s.requireAccount(http.HandlerFunc(s.handleStartPlexPIN)))
	mux.Handle("POST /api/me/media/plex/pin/{id}", s.requireAccount(http.HandlerFunc(s.handleCheckPlexPIN)))
	mux.Handle("POST /api/me/media/plex/pin/{id}/profile", s.requireAccount(http.HandlerFunc(s.handleChoosePlexProfile)))
	mux.Handle("POST /api/me/media/sync", s.requireAccount(http.HandlerFunc(s.handleSyncMedia)))
	mux.Handle("GET /api/me/media/unmatched", s.requireAccount(http.HandlerFunc(s.handleUnmatchedMedia)))
	mux.Handle("GET /api/me/media/suggestions", s.requireAccount(http.HandlerFunc(s.handleSuggestions)))
	mux.Handle("POST /api/me/media/suggestions/apply", s.requireAccount(http.HandlerFunc(s.handleApplySuggestions)))
	mux.Handle("GET /api/me/notifications", s.requireAccount(http.HandlerFunc(s.handleNotifications)))
	mux.Handle("POST /api/me/media/server-accounts/{id}/refresh", s.requireAccount(http.HandlerFunc(s.handleRefreshMediaServerAccount)))
	mux.Handle("DELETE /api/me/media/server-accounts/{id}", s.requireAccount(http.HandlerFunc(s.handleDeleteMediaServerAccount)))
	mux.Handle("PUT /api/me/media/server-accounts/{id}/libraries", s.requireAccount(http.HandlerFunc(s.handleChooseMediaLibraries)))
	mux.Handle("GET /api/me/media/server-accounts/{id}/import", s.requireAccount(http.HandlerFunc(s.handlePlexImport)))
	mux.Handle("POST /api/me/media/server-accounts/{id}/import", s.requireAccount(http.HandlerFunc(s.handleApplyPlexImport)))
	mux.Handle("PUT /api/me/media/items/{id}/ignore", s.requireAccount(http.HandlerFunc(s.handleIgnoreMediaItem)))
	mux.Handle("DELETE /api/me/media/items/{id}/ignore", s.requireAccount(http.HandlerFunc(s.handleIgnoreMediaItem)))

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
	mux.Handle("PUT /api/admin/catalog/{id}/categories", s.requireAdmin(http.HandlerFunc(s.handleSetCategories)))
	mux.Handle("DELETE /api/admin/catalog/{id}/categories", s.requireAdmin(http.HandlerFunc(s.handleResetCategories)))
	mux.Handle("POST /api/admin/catalog/{id}/refresh", s.requireAdmin(http.HandlerFunc(s.handleRefreshTitle)))
	mux.Handle("GET /api/admin/refresh", s.requireAdmin(http.HandlerFunc(s.handleRefreshStatus)))
	mux.Handle("POST /api/admin/refresh/run", s.requireAdmin(http.HandlerFunc(s.handleRunRefresh)))
	mux.Handle("GET /api/admin/accounts", s.requireAdmin(http.HandlerFunc(s.handleAdminAccounts)))
	mux.Handle("DELETE /api/admin/accounts/{id}", s.requireAdmin(http.HandlerFunc(s.handleDeleteAccount)))
	mux.Handle("POST /api/admin/accounts/{id}/block", s.requireAdmin(http.HandlerFunc(s.handleBlockAccount)))
	mux.Handle("POST /api/admin/accounts/{id}/unblock", s.requireAdmin(http.HandlerFunc(s.handleUnblockAccount)))
	mux.Handle("POST /api/admin/accounts/{id}/password-reset", s.requireAdmin(http.HandlerFunc(s.handleCreatePasswordReset)))
	mux.Handle("GET /api/admin/people", s.requireAdmin(http.HandlerFunc(s.handleAdminPeople)))

	mux.Handle("GET /api/search/sections", s.requireAccount(http.HandlerFunc(s.handleSearchSections)))
	mux.Handle("GET /api/search/books", s.requireAccount(http.HandlerFunc(s.handleSearchBooks)))
	mux.Handle("GET /api/search/manga", s.requireAccount(http.HandlerFunc(s.handleSearchManga)))
	mux.Handle("GET /api/movies/{id}", s.requireAccount(http.HandlerFunc(s.handleMovie)))
	mux.Handle("GET /api/movies/{id}/credits", s.requireAccount(http.HandlerFunc(s.handleCredits)))
	mux.Handle("GET /api/movies/{id}/videos", s.requireAccount(http.HandlerFunc(s.handleVideos)))
	mux.Handle("GET /api/videos/{key}/thumb", s.requireAccount(http.HandlerFunc(s.handleVideoThumb)))
	mux.Handle("GET /api/series/{id}", s.requireAccount(http.HandlerFunc(s.handleSeries)))
	mux.Handle("GET /api/series/{id}/seasons/{number}", s.requireAccount(http.HandlerFunc(s.handleSeason)))
	mux.Handle("GET /api/series/{id}/credits", s.requireAccount(http.HandlerFunc(s.handleSeriesCredits)))
	mux.Handle("GET /api/series/{id}/seasons/{number}/credits", s.requireAccount(http.HandlerFunc(s.handleSeasonCredits)))
	mux.Handle("GET /api/series/{id}/seasons/{number}/episodes/{episode}/credits", s.requireAccount(http.HandlerFunc(s.handleEpisodeCredits)))
	mux.Handle("GET /api/series/{id}/videos", s.requireAccount(http.HandlerFunc(s.handleSeriesVideos)))
	mux.Handle("PUT /api/series/{id}/seasons/{number}/episodes/{episode}/watched", s.requireAccount(http.HandlerFunc(s.handleEpisodeWatched)))
	mux.Handle("DELETE /api/series/{id}/seasons/{number}/episodes/{episode}/watched", s.requireAccount(http.HandlerFunc(s.handleEpisodeWatched)))
	mux.Handle("PUT /api/series/{id}/seasons/{number}/watched", s.requireAccount(http.HandlerFunc(s.handleSeasonWatched)))
	mux.Handle("DELETE /api/series/{id}/seasons/{number}/watched", s.requireAccount(http.HandlerFunc(s.handleSeasonWatched)))
	mux.Handle("POST /api/series/{id}/watched-up-to", s.requireAccount(http.HandlerFunc(s.handleWatchedUpTo)))
	mux.Handle("GET /api/books/{id}", s.requireAccount(http.HandlerFunc(s.handleBook)))
	mux.Handle("GET /api/manga/{id}", s.requireAccount(http.HandlerFunc(s.handleManga)))
	mux.Handle("GET /api/people/{id}", s.requireAccount(http.HandlerFunc(s.handlePerson)))
	mux.Handle("GET /api/franchises/{id}", s.requireAccount(http.HandlerFunc(s.handleFranchise)))
	mux.Handle("GET /api/library", s.requireAccount(http.HandlerFunc(s.handleLibrary)))
	mux.Handle("POST /api/library", s.requireAccount(http.HandlerFunc(s.handleAddToLibrary)))
	mux.Handle("PATCH /api/library/{id}", s.requireAccount(http.HandlerFunc(s.handleUpdateLibraryEntry)))
	mux.Handle("POST /api/library/{id}/restore", s.requireAccount(http.HandlerFunc(s.handleRestoreLibraryEntry)))
	mux.Handle("DELETE /api/library/{id}", s.requireAccount(http.HandlerFunc(s.handleRemoveLibraryEntry)))
	mux.Handle("GET /api/library/{id}/posters", s.requireAccount(http.HandlerFunc(s.handlePosters)))
	mux.Handle("PUT /api/library/{id}/poster", s.requireAccount(http.HandlerFunc(s.handleSetPoster)))
	mux.Handle("GET /api/images/{size}/{file}", s.requireAccount(http.HandlerFunc(s.handleImage)))

	// MCP is another protocol with its own errors and no cookies, so it sits outside /api.
	mux.Handle("/mcp", s.mcpHandler())

	// Unknown API paths answer with a JSON 404, so API clients always get the same error shape.
	mux.HandleFunc("/api/", s.handleAPINotFound)
	// Everything else is the web app.
	mux.Handle("/", s.spaHandler(d.Web))

	return chain(mux, s.recoverPanics, s.logRequests, s.guardCrossSite, s.loadSession)
}
