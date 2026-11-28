// Package server is the HTTP layer: REST API under /api and the web UI.
package server

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"

	"framepage/internal/config"
)

// Pinger is what the health check needs from the data layer.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps are the server's dependencies, passed in so tests can swap them.
type Deps struct {
	Config config.Config
	Store  Pinger
	Logger *slog.Logger
	// Web is the built web UI (index.html + assets). May be nil in API-only tests.
	Web fs.FS
}

type server struct {
	Deps
}

// New builds the HTTP handler with all routes and middleware.
func New(d Deps) http.Handler {
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	s := &server{Deps: d}

	mux := http.NewServeMux()
	// API. Every new endpoint goes here and gets an API test.
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("/api/", s.handleAPINotFound)
	// Everything else is the single-page web app.
	mux.Handle("/", spaHandler(d.Web))

	return chain(mux, s.recoverPanics, s.logRequests)
}
