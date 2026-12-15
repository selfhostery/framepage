// Command tmdbfake runs the fake TMDB API on its own port for UI (Playwright)
// tests. Not for production.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"framepage/internal/anilist/anilistfake"
	"framepage/internal/mdblist/mdblistfake"
	"framepage/internal/mediaserver/plex/plexfake"
	"framepage/internal/openlibrary/openlibraryfake"
	"framepage/internal/tmdb/tmdbfake"
)

func main() {
	addr := os.Getenv("TMDBFAKE_ADDR")
	if addr == "" {
		addr = "127.0.0.1:18081"
	}
	log.Printf("fake TMDB on http://%s/3, fake MDBList on http://%s/mdblist, fake Open Library on http://%s/openlibrary, fake AniList on http://%s/anilist, fake Plex on http://%s/plextv and http://%s/plex/home", addr, addr, addr, addr, addr, addr)
	// One process, one port: the fake MDBList sits under /mdblist and the
	// fake Open Library under /openlibrary (covers under /openlibrary-covers),
	// the fake AniList under /anilist (pictures under /anilist-images),
	// the fake Plex (plex.tv, its servers and its test controls) under /plextv,
	// /plex and /fake/plex, so the test stand needs no extra service.
	mux := http.NewServeMux()
	mux.Handle("/mdblist/", http.StripPrefix("/mdblist", mdblistfake.Handler()))
	mux.Handle("/openlibrary/", http.StripPrefix("/openlibrary", openlibraryfake.Handler()))
	mux.Handle("/openlibrary-covers/", http.StripPrefix("/openlibrary-covers", openlibraryfake.Covers()))
	mux.Handle("/anilist/", http.StripPrefix("/anilist", anilistfake.Handler()))
	mux.Handle("/anilist-images/", http.StripPrefix("/anilist-images", anilistfake.Images()))
	plex := plexfake.New().Handler()
	mux.Handle("/plextv/", plex)
	mux.Handle("/plex/", plex)
	mux.Handle("/fake/plex/", plex)
	mux.Handle("/", tmdbfake.Handler())
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
