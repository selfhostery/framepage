// Package server is the HTTP layer: the REST API under /api.
package server

import (
	"context"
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
	mux.HandleFunc("GET /api/health", s.handleHealth)
	// Anything else answers with a JSON 404, so clients always get the same error shape.
	mux.HandleFunc("/", s.handleNotFound)

	return chain(mux, s.recoverPanics, s.logRequests)
}
