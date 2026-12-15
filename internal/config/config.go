// Package config loads server settings from environment variables.
package config

import (
	"errors"
	"log/slog"
	"net/url"
	"os"
	"strings"

	"framepage/internal/version"
)

// DefaultAddr is used when FRAMEPAGE_ADDR is empty.
// Port 4080, not 8080: Windows often reserves 7xxx–8xxx blocks for
// Hyper-V/WSL/Docker, which makes 8080 fail with "access forbidden".
const DefaultAddr = "127.0.0.1:4080"

// DefaultDataDir is used when FRAMEPAGE_DATA_DIR is empty: a "data" folder
// next to where the server is started.
const DefaultDataDir = "data"

// DefaultTMDBAPIURL is the real TMDB API, used when FRAMEPAGE_TMDB_API_URL is empty.
const DefaultTMDBAPIURL = "https://api.themoviedb.org/3"

// DefaultTMDBImageURL is where TMDB serves posters and backdrops, used when
// FRAMEPAGE_TMDB_IMAGE_URL is empty.
const DefaultTMDBImageURL = "https://image.tmdb.org/t/p"

// DefaultYouTubeThumbURL is where YouTube serves video thumbnails, used when
// FRAMEPAGE_YOUTUBE_THUMB_URL is empty. The server downloads each thumbnail
// once; browsers never talk to YouTube until a video is played.
const DefaultYouTubeThumbURL = "https://i.ytimg.com/vi"

// DefaultMDBListAPIURL is the real MDBList API, used when
// FRAMEPAGE_MDBLIST_API_URL is empty.
const DefaultMDBListAPIURL = "https://api.mdblist.com"

// DefaultOpenLibraryURL is the Open Library API, used when
// FRAMEPAGE_OPENLIBRARY_URL is empty.
const DefaultOpenLibraryURL = "https://openlibrary.org"

// DefaultOpenLibraryCoversURL is where Open Library serves covers and authors'
// photos, used when FRAMEPAGE_OPENLIBRARY_COVERS_URL is empty.
const DefaultOpenLibraryCoversURL = "https://covers.openlibrary.org"

// DefaultAniListURL is AniList's GraphQL API, used when FRAMEPAGE_ANILIST_URL
// is empty.
const DefaultAniListURL = "https://graphql.anilist.co"

// DefaultAniListImagesURL is where AniList serves covers and people's
// pictures, used when FRAMEPAGE_ANILIST_IMAGES_URL is empty.
const DefaultAniListImagesURL = "https://s4.anilist.co/file/anilistcdn"

// ErrAniListNotHTTPS: like TMDB's, the AniList addresses must use HTTPS;
// plain HTTP only for tests, with FRAMEPAGE_TMDB_ALLOW_HTTP=1.
var ErrAniListNotHTTPS = errors.New("config: FRAMEPAGE_ANILIST_URL and FRAMEPAGE_ANILIST_IMAGES_URL must be https:// addresses (plain http only for tests, with FRAMEPAGE_TMDB_ALLOW_HTTP=1)")

// ErrOpenLibraryNotHTTPS: like TMDB's, the Open Library addresses must use
// HTTPS; plain HTTP only for tests, with FRAMEPAGE_TMDB_ALLOW_HTTP=1.
var ErrOpenLibraryNotHTTPS = errors.New("config: FRAMEPAGE_OPENLIBRARY_URL and FRAMEPAGE_OPENLIBRARY_COVERS_URL must be https:// addresses (plain http only for tests, with FRAMEPAGE_TMDB_ALLOW_HTTP=1)")

// DefaultPlexTVURL is plex.tv (sign-in, an account's servers), used when
// FRAMEPAGE_PLEX_TV_URL is empty.
const DefaultPlexTVURL = "https://plex.tv"

// DefaultPlexAppURL is Plex's web app (links to items),
// used when FRAMEPAGE_PLEX_APP_URL is empty.
const DefaultPlexAppURL = "https://app.plex.tv"

// ErrPlexNotHTTPS: like TMDB's, the plex.tv addresses must use HTTPS (Plex
// tokens travel there); plain HTTP only for the fake Plex in tests, with
// FRAMEPAGE_TMDB_ALLOW_HTTP=1.
var ErrPlexNotHTTPS = errors.New("config: FRAMEPAGE_PLEX_TV_URL and FRAMEPAGE_PLEX_APP_URL must be https:// addresses (plain http only for tests, with FRAMEPAGE_TMDB_ALLOW_HTTP=1)")

// ErrTMDBNotHTTPS: the TMDB addresses must use HTTPS: the TMDB key
// travels with every API request, and posters should not be swappable on the way. Plain HTTP is only for the fake TMDB in tests,
// and only with FRAMEPAGE_TMDB_ALLOW_HTTP=1.
var ErrTMDBNotHTTPS = errors.New("config: FRAMEPAGE_TMDB_API_URL and FRAMEPAGE_TMDB_IMAGE_URL must be https:// addresses (plain http only for tests, with FRAMEPAGE_TMDB_ALLOW_HTTP=1)")

// ErrMDBListNotHTTPS: like TMDB's, the MDBList address must use HTTPS because
// the key travels in every request; plain HTTP only for tests, with the same
// FRAMEPAGE_TMDB_ALLOW_HTTP=1.
var ErrMDBListNotHTTPS = errors.New("config: FRAMEPAGE_MDBLIST_API_URL must be an https:// address (plain http only for tests, with FRAMEPAGE_TMDB_ALLOW_HTTP=1)")

// ErrYouTubeThumbNotHTTPS: like the TMDB image address, the thumbnail address
// must use HTTPS; plain HTTP only for tests, with FRAMEPAGE_TMDB_ALLOW_HTTP=1.
var ErrYouTubeThumbNotHTTPS = errors.New("config: FRAMEPAGE_YOUTUBE_THUMB_URL must be an https:// address (plain http only for tests, with FRAMEPAGE_TMDB_ALLOW_HTTP=1)")

// Config holds everything the server needs to start.
type Config struct {
	// Addr is the host:port the HTTP server listens on (FRAMEPAGE_ADDR).
	Addr string
	// DataDir holds the SQLite database, the key file that encrypts the
	// server's secrets and the downloaded posters (FRAMEPAGE_DATA_DIR).
	DataDir string
	// TMDBAPIURL is the TMDB API (v3) base address (FRAMEPAGE_TMDB_API_URL).
	// Only tests point it elsewhere, at a fake.
	TMDBAPIURL string
	// TMDBImageURL is where posters and backdrops are downloaded from, once
	// (FRAMEPAGE_TMDB_IMAGE_URL). Only tests point it elsewhere, at the fake.
	TMDBImageURL string
	// MDBListAPIURL is the MDBList API base address (FRAMEPAGE_MDBLIST_API_URL).
	// Only tests point it elsewhere, at a fake.
	MDBListAPIURL string
	// YouTubeThumbURL is where video thumbnails are downloaded from, once
	// (FRAMEPAGE_YOUTUBE_THUMB_URL). Only tests point it elsewhere, at the fake.
	YouTubeThumbURL string
	// PlexTVURL is plex.tv (FRAMEPAGE_PLEX_TV_URL) and PlexAppURL Plex's web
	// app (FRAMEPAGE_PLEX_APP_URL). Only tests point them elsewhere, at the
	// fake Plex.
	PlexTVURL, PlexAppURL string
	// OpenLibraryURL is the Open Library API (FRAMEPAGE_OPENLIBRARY_URL) and
	// OpenLibraryCoversURL where its covers and authors' photos are
	// downloaded from, once (FRAMEPAGE_OPENLIBRARY_COVERS_URL). Only tests
	// point them elsewhere, at the fake.
	OpenLibraryURL, OpenLibraryCoversURL string
	// AniListURL is AniList's GraphQL API (FRAMEPAGE_ANILIST_URL) and
	// AniListImagesURL where its covers and people's pictures are downloaded
	// from, once (FRAMEPAGE_ANILIST_IMAGES_URL). Only tests point them
	// elsewhere, at the fake.
	AniListURL, AniListImagesURL string
	// LogLevel follows the build: development builds log everything,
	// release builds only what matters (see logLevelFor).
	LogLevel slog.Level
}

// Load reads the configuration from the process environment.
func Load() (Config, error) {
	return LoadFrom(os.Getenv)
}

// LoadFrom reads the configuration using getenv, which makes it easy to test.
func LoadFrom(getenv func(string) string) (Config, error) {
	cfg := Config{
		Addr:         valueOr(getenv("FRAMEPAGE_ADDR"), DefaultAddr),
		DataDir:      valueOr(getenv("FRAMEPAGE_DATA_DIR"), DefaultDataDir),
		TMDBAPIURL:   valueOr(getenv("FRAMEPAGE_TMDB_API_URL"), DefaultTMDBAPIURL),
		TMDBImageURL: valueOr(getenv("FRAMEPAGE_TMDB_IMAGE_URL"), DefaultTMDBImageURL),
		LogLevel:     logLevelFor(version.Version),

		MDBListAPIURL: valueOr(getenv("FRAMEPAGE_MDBLIST_API_URL"), DefaultMDBListAPIURL),

		YouTubeThumbURL: valueOr(getenv("FRAMEPAGE_YOUTUBE_THUMB_URL"), DefaultYouTubeThumbURL),

		PlexTVURL:  valueOr(getenv("FRAMEPAGE_PLEX_TV_URL"), DefaultPlexTVURL),
		PlexAppURL: valueOr(getenv("FRAMEPAGE_PLEX_APP_URL"), DefaultPlexAppURL),

		OpenLibraryURL:       valueOr(getenv("FRAMEPAGE_OPENLIBRARY_URL"), DefaultOpenLibraryURL),
		OpenLibraryCoversURL: valueOr(getenv("FRAMEPAGE_OPENLIBRARY_COVERS_URL"), DefaultOpenLibraryCoversURL),
		AniListURL:           valueOr(getenv("FRAMEPAGE_ANILIST_URL"), DefaultAniListURL),
		AniListImagesURL:     valueOr(getenv("FRAMEPAGE_ANILIST_IMAGES_URL"), DefaultAniListImagesURL),
	}
	allowHTTP := strings.TrimSpace(getenv("FRAMEPAGE_TMDB_ALLOW_HTTP")) == "1"
	for _, raw := range []string{cfg.TMDBAPIURL, cfg.TMDBImageURL} {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || !(u.Scheme == "https" || (u.Scheme == "http" && allowHTTP)) {
			return Config{}, ErrTMDBNotHTTPS
		}
	}
	if u, err := url.Parse(cfg.MDBListAPIURL); err != nil || u.Host == "" || !(u.Scheme == "https" || (u.Scheme == "http" && allowHTTP)) {
		return Config{}, ErrMDBListNotHTTPS
	}
	if u, err := url.Parse(cfg.YouTubeThumbURL); err != nil || u.Host == "" || !(u.Scheme == "https" || (u.Scheme == "http" && allowHTTP)) {
		return Config{}, ErrYouTubeThumbNotHTTPS
	}
	for _, raw := range []string{cfg.PlexTVURL, cfg.PlexAppURL} {
		if u, err := url.Parse(raw); err != nil || u.Host == "" || !(u.Scheme == "https" || (u.Scheme == "http" && allowHTTP)) {
			return Config{}, ErrPlexNotHTTPS
		}
	}
	for _, raw := range []string{cfg.OpenLibraryURL, cfg.OpenLibraryCoversURL} {
		if u, err := url.Parse(raw); err != nil || u.Host == "" || !(u.Scheme == "https" || (u.Scheme == "http" && allowHTTP)) {
			return Config{}, ErrOpenLibraryNotHTTPS
		}
	}
	for _, raw := range []string{cfg.AniListURL, cfg.AniListImagesURL} {
		if u, err := url.Parse(raw); err != nil || u.Host == "" || !(u.Scheme == "https" || (u.Scheme == "http" && allowHTTP)) {
			return Config{}, ErrAniListNotHTTPS
		}
	}
	return cfg, nil
}

// logLevelFor picks the log level from the build version. `go run` and plain
// `go build` leave the version at "dev": that's development, where every
// request is worth seeing (debug). Release builds (the Docker image) set a real
// version and log at info.
func logLevelFor(v string) slog.Level {
	if v == version.Dev {
		return slog.LevelDebug
	}
	return slog.LevelInfo
}

func valueOr(v, fallback string) string {
	if v = strings.TrimSpace(v); v != "" {
		return v
	}
	return fallback
}
