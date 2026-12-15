// Command framepage runs the Framepage server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"framepage/internal/anilist"
	"framepage/internal/catalog"
	"framepage/internal/config"
	"framepage/internal/images"
	"framepage/internal/mdblist"
	"framepage/internal/media"
	"framepage/internal/openlibrary"
	"framepage/internal/secret"
	"framepage/internal/server"
	"framepage/internal/store"
	"framepage/internal/tmdb"
	"framepage/internal/version"
	"framepage/web"
)

func main() {
	// `framepage healthcheck`: the Docker image's HEALTHCHECK (healthcheck.go).
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(runHealthcheck())
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "framepage:", err)
		os.Exit(1)
	}
}

// refreshPause is the wait between two titles of the catalog refresh, so a
// long queue stays far below TMDB's rate limit (docs/catalog-refresh.md).
const refreshPause = 2 * time.Second

// refreshInterval is how often the catalog refresh looks for titles that are
// due (it also runs when the administrator asks, or a page opens an overdue
// title).
const refreshInterval = 10 * time.Minute

// ratingsInterval is how often the ratings job looks for movies whose ratings
// are missing or stale (it also runs when a movie is imported or a key saved).
const ratingsInterval = 10 * time.Minute

// The media server sync (docs/media-servers.md, "Background jobs"): every
// account is synced when its last sync is an hour old, looked for every five
// minutes, when every account's watch state is polled too; "Sync now" wakes
// it at once.
const (
	mediaSyncInterval = time.Hour
	mediaSyncCheck    = 5 * time.Minute
)

// cleanupInterval is how often expired sessions and sign-in counters are deleted.
const cleanupInterval = time.Hour

// imageCleanupInterval is how often files that nothing refers to any more are
// removed from the image caches, and when the first time comes after start.
const (
	imageCleanupInterval = 24 * time.Hour
	imageCleanupDelay    = 10 * time.Minute
)

// cleanupLoop deletes expired sessions and expired sign-in attempt rows once
// at start and then every interval, until ctx ends. It logs (INFO) only when
// something was deleted.
func cleanupLoop(ctx context.Context, st *store.Store, log *slog.Logger, interval time.Duration) {
	clean := func() {
		now := time.Now()
		sessions, err := st.DeleteExpiredSessions(ctx, now)
		if err != nil && ctx.Err() == nil {
			log.Error("cleanup: expired sessions", "err", err)
		}
		attempts, err := st.DeleteExpiredLoginAttempts(ctx, now)
		if err != nil && ctx.Err() == nil {
			log.Error("cleanup: expired sign-in attempts", "err", err)
		}
		resets, err := st.DeleteExpiredPasswordResets(ctx, now)
		if err != nil && ctx.Err() == nil {
			log.Error("cleanup: expired password reset links", "err", err)
		}
		if sessions > 0 || attempts > 0 || resets > 0 {
			log.Info("cleanup", "sessions_deleted", sessions, "login_attempts_deleted", attempts, "password_resets_deleted", resets)
		}
	}
	clean()
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			clean()
		}
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))

	// Stop cleanly on Ctrl+C or when the system asks the process to end.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// The database lives in the data folder; migrations run on open.
	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	st, err := store.Open(ctx, filepath.Join(cfg.DataDir, "framepage.db"))
	if err != nil {
		return err
	}
	defer st.Close()

	// Encrypts the TMDB key in the database. Created on first start, next to
	// the database; it must be backed up with it and never replaced or deleted,
	// or the stored key can't be read any more (the administrator then enters
	// it again).
	box, err := secret.LoadOrCreate(filepath.Join(cfg.DataDir, "secret.key"))
	if err != nil {
		return err
	}

	// Regular cleanup of expired sessions and sign-in counters. Stopped (and
	// waited for) before the database closes.
	cleanCtx, stopCleanup := context.WithCancel(ctx)
	cleanDone := make(chan struct{})
	go func() {
		defer close(cleanDone)
		cleanupLoop(cleanCtx, st, log, cleanupInterval)
	}()
	defer func() {
		stopCleanup()
		<-cleanDone
	}()

	// Brings the catalog's movies and series up to date with TMDB, one title
	// at a time in the background, each when its time comes (and fills in
	// what titles imported by older versions lack): at start, every ten
	// minutes and when asked. Stopped, and waited for, before the database
	// closes.
	tmdbClient := tmdb.New(cfg.TMDBAPIURL)
	mdblistClient := mdblist.New(cfg.MDBListAPIURL)
	// One movie service for the web server and the background jobs, so a movie
	// imported or a key saved while serving a request can wake the ratings job.
	olClient := openlibrary.New(cfg.OpenLibraryURL, openlibrary.UserAgent(version.Version))
	alClient := anilist.New(cfg.AniListURL, openlibrary.UserAgent(version.Version))
	svc := &catalog.Service{Store: st, TMDB: tmdbClient, Secrets: box, Now: time.Now, MDBList: mdblistClient, PlexAppURL: cfg.PlexAppURL,
		OpenLibrary: olClient, AniList: alClient}
	refreshCtx, stopRefresh := context.WithCancel(ctx)
	refreshDone := make(chan struct{})
	go func() {
		defer close(refreshDone)
		svc.RefreshLoop(refreshCtx, log, refreshInterval, refreshPause)
	}()
	defer func() {
		stopRefresh()
		<-refreshDone
	}()

	// Fetches the ratings (IMDb, Rotten Tomatoes, Metacritic) of movies that
	// have none yet or whose ratings are a week old, from MDBList, in batches:
	// at start, every ten minutes, and whenever a movie is imported or the
	// administrator saves a key. Pages never wait for it. Stopped, and waited
	// for, before the database closes.
	ratingsCtx, stopRatings := context.WithCancel(ctx)
	ratingsDone := make(chan struct{})
	go func() {
		defer close(ratingsDone)
		svc.RatingsLoop(ratingsCtx, log, ratingsInterval)
	}()
	defer func() {
		stopRatings()
		<-ratingsDone
	}()

	posters := images.New(filepath.Join(cfg.DataDir, "images"), cfg.TMDBImageURL).WithCovers(cfg.OpenLibraryCoversURL).WithAniList(cfg.AniListImagesURL)
	videoThumbs := images.NewThumbs(filepath.Join(cfg.DataDir, "video-thumbs"), cfg.YouTubeThumbURL)

	// Removes cached pictures that nothing in the database refers to any more
	// (e.g. after TMDB changed a poster). Stopped, and waited for, before the
	// database closes.
	imgCleanCtx, stopImgClean := context.WithCancel(ctx)
	imgCleanDone := make(chan struct{})
	go func() {
		defer close(imgCleanDone)
		catalog.ImageCleanupLoop(imgCleanCtx, st, posters, videoThumbs, imageCleanupDelay, imageCleanupInterval, log)
	}()
	defer func() {
		stopImgClean()
		<-imgCleanDone
	}()

	// Reads the users' media servers and libraries and matches what is on
	// them to TMDB, in the background (one account and one server at a time).
	// Stopped, and waited for, before the database closes.
	mediaSvc := &media.Service{Store: st, Secrets: box, PlexTVURL: cfg.PlexTVURL, PlexAppURL: cfg.PlexAppURL,
		Now: time.Now, Matcher: svc, Suggester: svc, PollEvery: mediaSyncCheck}
	syncCtx, stopSync := context.WithCancel(ctx)
	syncDone := make(chan struct{})
	go func() {
		defer close(syncDone)
		mediaSvc.SyncLoop(syncCtx, log, mediaSyncCheck, mediaSyncInterval)
	}()
	defer func() {
		stopSync()
		<-syncDone
	}()
	// Imports the titles the media servers have something new for and the
	// catalog lacks, then makes their suggestions, so the poll never waits
	// for TMDB. Stopped, and waited for, before the database closes.
	importCtx, stopImports := context.WithCancel(ctx)
	importsDone := make(chan struct{})
	go func() {
		defer close(importsDone)
		svc.SuggestImportLoop(importCtx, log)
	}()
	defer func() {
		stopImports()
		<-importsDone
	}()

	srv := &http.Server{
		Addr: cfg.Addr,
		Handler: server.New(server.Deps{
			Config: cfg, Store: st, Logger: log, Web: web.Dist(),
			TMDB: tmdbClient, Secrets: box, MDBList: mdblistClient, Movies: svc,
			Images:      posters,
			VideoThumbs: videoThumbs,
			Media:       mediaSvc,
		}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	errc := make(chan error, 1)
	go func() {
		log.Info("framepage started", "addr", "http://"+cfg.Addr, "version", version.Version, "log_level", cfg.LogLevel, "data", cfg.DataDir)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
	}
	return nil
}
