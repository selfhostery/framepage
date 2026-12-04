package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

// healthServer answers /api/health with status and counts the calls.
func healthServer(t *testing.T, status int) (*httptest.Server, *int) {
	t.Helper()
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/health" {
			http.NotFound(w, r)
			return
		}
		calls++
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func TestCheckHealthOK(t *testing.T) {
	srv, calls := healthServer(t, http.StatusOK)
	addr := srv.Listener.Addr().String()
	if err := checkHealth(context.Background(), srv.Client(), addr); err != nil {
		t.Fatalf("checkHealth: %v", err)
	}
	if *calls != 1 {
		t.Fatalf("calls = %d, want 1", *calls)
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
	if *calls != 2 {
		t.Fatalf("calls = %d, want 2", *calls)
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
