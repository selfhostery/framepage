package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// healthServer answers /api/health with status and counts the calls.
// The handler runs on the server's goroutine, so the count is atomic.
func healthServer(t *testing.T, status int) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	calls := new(atomic.Int32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/health" {
			http.NotFound(w, r)
			return
		}
		calls.Add(1)
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv, calls
}

func TestCheckHealthOK(t *testing.T) {
	srv, calls := healthServer(t, http.StatusOK)
	addr := srv.Listener.Addr().String()
	if err := checkHealth(context.Background(), srv.Client(), addr); err != nil {
		t.Fatalf("checkHealth: %v", err)
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("calls = %d, want 1", n)
	}
}

// The container listens on 0.0.0.0 (or no host at all); the check must reach
// it on the loopback address.
func TestCheckHealthAllInterfaces(t *testing.T) {
	srv, calls := healthServer(t, http.StatusOK)
	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	for _, addr := range []string{"0.0.0.0:" + port, ":" + port} {
		if err := checkHealth(context.Background(), srv.Client(), addr); err != nil {
			t.Fatalf("checkHealth(%q): %v", addr, err)
		}
	}
	if n := calls.Load(); n != 2 {
		t.Fatalf("calls = %d, want 2", n)
	}
}

func TestCheckHealthUnhealthy(t *testing.T) {
	srv, _ := healthServer(t, http.StatusServiceUnavailable)
	if err := checkHealth(context.Background(), srv.Client(), srv.Listener.Addr().String()); err == nil {
		t.Fatal("checkHealth: want an error for 503")
	}
}

func TestCheckHealthNoServer(t *testing.T) {
	srv, _ := healthServer(t, http.StatusOK)
	addr := srv.Listener.Addr().String()
	srv.Close()
	if err := checkHealth(context.Background(), http.DefaultClient, addr); err == nil {
		t.Fatal("checkHealth: want an error when nothing listens")
	}
	if err := checkHealth(context.Background(), http.DefaultClient, "no-port"); err == nil {
		t.Fatal("checkHealth: want an error for an address without a port")
	}
}
