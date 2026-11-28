// Command tmdbfake runs the fake TMDB API on its own port for UI (Playwright)
// tests. Not for production.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"framepage/internal/tmdb/tmdbfake"
)

func main() {
	addr := os.Getenv("TMDBFAKE_ADDR")
	if addr == "" {
		addr = "127.0.0.1:18081"
	}
	log.Printf("fake TMDB on http://%s/3", addr)
	srv := &http.Server{Addr: addr, Handler: tmdbfake.Handler(), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
