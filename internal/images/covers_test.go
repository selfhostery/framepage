package images_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"framepage/internal/images"
)

func TestCoversComeFromOpenLibraryInTwoSizes(t *testing.T) {
	var asked []string
	srv, _ := source(t, func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		serveImage(w, r)
	})
	c := images.New(t.TempDir(), "http://tmdb.invalid/t/p").WithCovers(srv.URL)
	for _, q := range []struct{ size, file string }{
		{"w185", "olcover-123.jpg"}, {"w500", "olcover-123.jpg"}, {"w185", "olphoto-7.jpg"}, {"h632", "olphoto-7.jpg"},
	} {
		if _, err := c.Path(context.Background(), q.size, q.file); err != nil {
			t.Fatalf("%s/%s: %v", q.size, q.file, err)
		}
	}
	want := []string{"/b/id/123-M.jpg", "/b/id/123-L.jpg", "/a/id/7-M.jpg", "/a/id/7-L.jpg"}
	if len(asked) != len(want) {
		t.Fatalf("asked %v, want %v", asked, want)
	}
	for i := range want {
		if asked[i] != want[i] {
			t.Fatalf("asked %v, want %v", asked, want)
		}
	}
	if images.CoverPath(0) != "" || images.CoverPath(123) != "/olcover-123.jpg" || images.PhotoPath(7) != "/olphoto-7.jpg" {
		t.Fatal("paths")
	}
}

// Open Library sends covers on to the Internet Archive; a redirect anywhere
// else is not followed.
func TestCoverRedirectElsewhereIsRefused(t *testing.T) {
	other, _ := source(t, serveImage)
	srv, _ := source(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/x.jpg", http.StatusFound)
	})
	c := images.New(t.TempDir(), "http://tmdb.invalid/t/p").WithCovers(srv.URL)
	if _, err := c.Path(context.Background(), "w185", "olcover-1.jpg"); !errors.Is(err, images.ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
}

func TestCoversWithoutOpenLibrary(t *testing.T) {
	c := images.New(t.TempDir(), "http://tmdb.invalid/t/p")
	if _, err := c.Path(context.Background(), "w185", "olcover-1.jpg"); !errors.Is(err, images.ErrBadRequest) {
		t.Fatalf("err = %v, want ErrBadRequest", err)
	}
}
