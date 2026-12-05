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

	"framepage/internal/catalog"
	"framepage/internal/config"
	"framepage/internal/images"
	"framepage/internal/mdblist"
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

// backfillPause is the wait between two movies of the credits backfill, so
// filling a big catalog never floods TMDB.
const backfillPause = 2 * time.Second

// backfillInterval is how often the credits backfill looks for movies still
// without credits.
const backfillInterval = time.Hour

// ratingsInterval is how often the ratings job looks for movies whose ratings
// are missing or stale (it also runs when a movie is imported or a key saved).
const ratingsInterval = 10 * time.Minute

// cleanupInterval is how often expired sessions and sign-in counters are deleted.
const cleanupInterval = time.Hour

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

	// Fills in the credits, the franchises and the facts of movies imported before they
	// were kept, one
	// at a time in the background: at start, then every hour (a TMDB key set
	// later, or TMDB back after an outage; a run with nothing to do is one
	// query). Stopped, and waited for, before the database closes.
	tmdbClient := tmdb.New(cfg.TMDBAPIURL)
	mdblistClient := mdblist.New(cfg.MDBListAPIURL)
	// One movie service for the web server and the background jobs, so a movie
	// imported or a key saved while serving a request can wake the ratings job.
	svc := &catalog.Service{Store: st, TMDB: tmdbClient, Secrets: box, Now: time.Now, MDBList: mdblistClient}
	backfillCtx, stopBackfill := context.WithCancel(ctx)
	backfillDone := make(chan struct{})
	go func() {
		defer close(backfillDone)
		tick := time.NewTicker(backfillInterval)
		defer tick.Stop()
		for {
			svc.BackfillCredits(backfillCtx, backfillPause, log)
			svc.BackfillFranchises(backfillCtx, backfillPause, log)
			svc.BackfillFacts(backfillCtx, backfillPause, log)
			svc.BackfillVideos(backfillCtx, backfillPause, log)
			select {
			case <-backfillCtx.Done():
				return
			case <-tick.C:
			}
		}
	}()
	defer func() {
		stopBackfill()
		<-backfillDone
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

	srv := &http.Server{
		Addr: cfg.Addr,
		Handler: server.New(server.Deps{
			Config: cfg, Store: st, Logger: log, Web: web.Dist(),
			TMDB: tmdbClient, Secrets: box, MDBList: mdblistClient, Movies: svc,
			Images:      images.New(filepath.Join(cfg.DataDir, "images"), cfg.TMDBImageURL),
			VideoThumbs: images.NewThumbs(filepath.Join(cfg.DataDir, "video-thumbs"), cfg.YouTubeThumbURL),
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
