package images_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"framepage/internal/images"
)

var png = []byte("\x89PNG\r\n\x1a\n pretend this is a picture")

// source is a fake image server that counts the downloads.
func source(t *testing.T, h func(w http.ResponseWriter, r *http.Request)) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var n atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, &n
}

func serveImage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = w.Write(png)
}

func TestPathDownloadsOnceThenServesFromDisk(t *testing.T) {
	srv, downloads := source(t, serveImage)
	dir := t.TempDir()
	c := images.New(dir, srv.URL+"/t/p/") // a trailing slash is fine
	for i := 0; i < 3; i++ {
		path, err := c.Path(context.Background(), "w342", "poster.jpg")
		if err != nil || path != filepath.Join(dir, "w342", "poster.jpg") {
			t.Fatalf("Path = %q, %v", path, err)
		}
		if got, _ := os.ReadFile(path); string(got) != string(png) {
			t.Fatalf("file content: %q", got)
		}
	}
	if downloads.Load() != 1 {
		t.Fatalf("downloads = %d, want 1", downloads.Load())
	}
	// Nothing but the picture is left in the folder.
	entries, _ := os.ReadDir(filepath.Join(dir, "w342"))
	if len(entries) != 1 {
		t.Fatalf("folder holds %d files, want 1", len(entries))
	}
}

func TestPathAsksTMDBForTheRightAddress(t *testing.T) {
	var asked string
	srv, _ := source(t, func(w http.ResponseWriter, r *http.Request) { asked = r.URL.Path; serveImage(w, r) })
	if _, err := images.New(t.TempDir(), srv.URL+"/t/p").Path(context.Background(), "w92", "a_b-C1.webp"); err != nil {
		t.Fatal(err)
	}
	if asked != "/t/p/w92/a_b-C1.webp" {
		t.Fatalf("asked %q", asked)
	}
}

func TestPathRefusesWhatIsNotAnImageOfOurs(t *testing.T) {
	srv, downloads := source(t, serveImage)
	dir := t.TempDir()
	c := images.New(dir, srv.URL)
	cases := [][2]string{
		{"w9999", "a.jpg"}, {"original", "a.jpg"}, {"", "a.jpg"}, {"..", "a.jpg"},
		{"w92", ""}, {"w92", "a"}, {"w92", "a.exe"}, {"w92", "a.jpg.exe"}, {"w92", "../a.jpg"},
		{"w92", "a/b.jpg"}, {"w92", `a\b.jpg`}, {"w92", ".jpg"}, {"w92", strings.Repeat("a", 101) + ".jpg"},
	}
	for _, tc := range cases {
		if _, err := c.Path(context.Background(), tc[0], tc[1]); !errors.Is(err, images.ErrBadRequest) {
			t.Errorf("%q %q: err = %v, want ErrBadRequest", tc[0], tc[1], err)
		}
	}
	if downloads.Load() != 0 {
		t.Fatal("a refused request must not reach TMDB")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("a refused request must not create anything: %v", entries)
	}
}

func TestPathWhenTMDBCannotHelp(t *testing.T) {
	for name, h := range map[string]func(w http.ResponseWriter, r *http.Request){
		"404":       func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
		"500":       func(w http.ResponseWriter, r *http.Request) { http.Error(w, "boom", 500) },
		"not image": func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("<html>")) },
		"too large": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(make([]byte, 10<<20+10))
		},
		"empty":      func(w http.ResponseWriter, r *http.Request) { w.Header().Set("Content-Type", "image/jpeg") },
		"disconnect": func(w http.ResponseWriter, r *http.Request) { panic(http.ErrAbortHandler) },
	} {
		t.Run(name, func(t *testing.T) {
			srv, _ := source(t, h)
			dir := t.TempDir()
			if _, err := images.New(dir, srv.URL).Path(context.Background(), "w92", "a.jpg"); !errors.Is(err, images.ErrUnavailable) {
				t.Fatalf("err = %v, want ErrUnavailable", err)
			}
			// Nothing half-written stays behind, and the next try may succeed.
			if entries, _ := os.ReadDir(filepath.Join(dir, "w92")); len(entries) != 0 {
				t.Fatalf("left behind: %v", entries)
			}
		})
	}
}

func TestPathWhenTMDBIsUnreachable(t *testing.T) {
	srv, _ := source(t, serveImage)
	url := srv.URL
	srv.Close()
	if _, err := images.New(t.TempDir(), url).Path(context.Background(), "w92", "a.jpg"); !errors.Is(err, images.ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
}

func TestPathWhenTheFolderCannotBeMade(t *testing.T) {
	srv, _ := source(t, serveImage)
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	// "images" is a file, so w92 can't be made inside it.
	_, err := images.New(blocker, srv.URL).Path(context.Background(), "w92", "a.jpg")
	if err == nil || errors.Is(err, images.ErrUnavailable) || errors.Is(err, images.ErrBadRequest) {
		t.Fatalf("err = %v, want a plain file system error", err)
	}
}

func TestPathStopsWhenTheRequestIsCancelled(t *testing.T) {
	srv, _ := source(t, serveImage)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := images.New(t.TempDir(), srv.URL).Path(ctx, "w92", "a.jpg"); !errors.Is(err, images.ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
}

// Many people open the same new poster at once: all get it, whole.
func TestPathConcurrentRequests(t *testing.T) {
	srv, _ := source(t, serveImage)
	c := images.New(t.TempDir(), srv.URL)
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			path, err := c.Path(context.Background(), "w185", "same.png")
			if err != nil {
				t.Error(err)
				return
			}
			if got, _ := os.ReadFile(path); string(got) != string(png) {
				t.Errorf("incomplete file: %q", got)
			}
		}()
	}
	wg.Wait()
}

// A redirect to another server (or from HTTPS to HTTP) is not followed.
func TestPathRefusesRedirectsToAnotherOrigin(t *testing.T) {
	other, otherHits := source(t, serveImage)
	srv, _ := source(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	})
	if _, err := images.New(t.TempDir(), srv.URL).Path(context.Background(), "w92", "a.jpg"); !errors.Is(err, images.ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
	if otherHits.Load() != 0 {
		t.Fatal("the redirect target must not be asked")
	}
}

// A redirect inside the same server still works.
func TestPathFollowsRedirectsOnTheSameServer(t *testing.T) {
	srv, _ := source(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/old/") {
			http.Redirect(w, r, "/new/"+strings.TrimPrefix(r.URL.Path, "/old/"), http.StatusFound)
			return
		}
		serveImage(w, r)
	})
	if _, err := images.New(t.TempDir(), srv.URL+"/old").Path(context.Background(), "w92", "a.jpg"); err != nil {
		t.Fatal(err)
	}
}

func TestThumbDownloadsOnceFromTheRightAddress(t *testing.T) {
	var path atomic.Value
	srv, downloads := source(t, func(w http.ResponseWriter, r *http.Request) {
		path.Store(r.URL.Path)
		serveImage(w, r)
	})
	dir := t.TempDir()
	c := images.NewThumbs(dir, srv.URL+"/vi/")
	for i := 0; i < 3; i++ {
		got, err := c.Thumb(context.Background(), "aB-_1234567")
		if err != nil || got != filepath.Join(dir, "aB-_1234567.jpg") {
			t.Fatalf("Thumb = %q, %v", got, err)
		}
	}
	if downloads.Load() != 1 || path.Load() != "/vi/aB-_1234567/hqdefault.jpg" {
		t.Fatalf("downloads = %d from %v", downloads.Load(), path.Load())
	}
	// Only the shape of a video id is accepted.
	for _, key := range []string{"", "short", "../../etc/pw", "aB-_12345678", "aB-_123456."} {
		if _, err := c.Thumb(context.Background(), key); !errors.Is(err, images.ErrBadRequest) {
			t.Errorf("%q: %v", key, err)
		}
	}
	// A missing thumbnail is not kept.
	gone, _ := source(t, func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	if _, err := images.NewThumbs(t.TempDir(), gone.URL).Thumb(context.Background(), "aB-_1234567"); !errors.Is(err, images.ErrUnavailable) {
		t.Fatalf("missing: %v", err)
	}
}
