package server

import (
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// The web app is embedded when the Go binary is built, so building it alone
// isn't enough: the server has to be rebuilt and restarted too.
const notBuilt = "the web app is not built yet: run `npm run build` in web/, then rebuild and restart the server (see docs/development.md)"

// spaHandler serves the built web app. Real files (JS, CSS, fonts, icons)
// are served as they are; any other path gets index.html, so the app's own
// routing works for every page address. Errors are JSON like the API's.
func (s *server) spaHandler(web fs.FS) http.Handler {
	if web == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeError(w, http.StatusNotFound, "web_not_built", notBuilt)
		})
	}
	files := http.FileServerFS(web)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only GET and HEAD are allowed here")
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name != "" && name != "index.html" {
			if st, err := fs.Stat(web, name); err == nil && !st.IsDir() {
				// Vite puts content-hashed files in assets/: safe to cache forever.
				if strings.HasPrefix(name, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		index, err := fs.ReadFile(web, "index.html")
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				writeError(w, http.StatusNotFound, "web_not_built", notBuilt)
				return
			}
			s.Logger.Error("web app: read index.html", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", "cannot read the web app")
			return
		}
		// index.html names the current asset files, so browsers must always ask for a fresh copy.
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		if r.Method == http.MethodGet {
			_, _ = w.Write(index)
		}
	})
}
