// Command tmdbfake runs the fake TMDB API on its own port for UI (Playwright)
// tests. Not for production.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"framepage/internal/mdblist/mdblistfake"
	"framepage/internal/tmdb/tmdbfake"
)

func main() {
	addr := os.Getenv("TMDBFAKE_ADDR")
	if addr == "" {
		addr = "127.0.0.1:18081"
	}
	log.Printf("fake TMDB on http://%s/3, fake MDBList on http://%s/mdblist", addr, addr)
	// One process, one port: the fake MDBList sits under /mdblist, so the test
	// stand needs no extra service.
	mux := http.NewServeMux()
	mux.Handle("/mdblist/", http.StripPrefix("/mdblist", mdblistfake.Handler()))
	mux.Handle("/", tmdbfake.Handler())
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
