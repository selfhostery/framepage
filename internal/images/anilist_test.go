package images_test

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"framepage/internal/images"
)

func TestAniListPicturesInTwoSizes(t *testing.T) {
	var asked []string
	srv, _ := source(t, func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		serveImage(w, r)
	})
	c := images.New(t.TempDir(), "http://tmdb.invalid/t/p").WithAniList(srv.URL)
	for _, q := range []struct{ size, file string }{
		{"w185", "alcover-bx1-Ab.jpg"}, {"w500", "alcover-bx1-Ab.jpg"}, {"h632", "alstaff-n2-Cd.png"},
	} {
		if _, err := c.Path(context.Background(), q.size, q.file); err != nil {
			t.Fatalf("%s/%s: %v", q.size, q.file, err)
		}
	}
	want := []string{"/media/manga/cover/medium/bx1-Ab.jpg", "/media/manga/cover/large/bx1-Ab.jpg", "/staff/large/n2-Cd.png"}
	if !slices.Equal(asked, want) {
		t.Fatalf("asked %v, want %v", asked, want)
	}
}

func TestAniListPaths(t *testing.T) {
	for in, want := range map[string]string{
		"https://s4.anilist.co/file/anilistcdn/media/manga/cover/large/bx30002-7EzO7o21jzeF.jpg": "/alcover-bx30002-7EzO7o21jzeF.jpg",
		"https://s4.anilist.co/file/anilistcdn/media/manga/cover/large/default.jpg":              "",
		"": "",
	} {
		if got := images.AniListCoverPath(in); got != want {
			t.Errorf("cover %q: %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"https://s4.anilist.co/file/anilistcdn/staff/large/n96879-PxhFvYJuOVmE.png": "/alstaff-n96879-PxhFvYJuOVmE.png",
		"https://s4.anilist.co/file/anilistcdn/staff/large/default.jpg":             "",
		"https://example.com/x.png": "",
	} {
		if got := images.AniListStaffPath(in); got != want {
			t.Errorf("staff %q: %q, want %q", in, got, want)
		}
	}
}
