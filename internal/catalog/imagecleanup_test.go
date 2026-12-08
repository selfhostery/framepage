package catalog_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"framepage/internal/catalog"
	"framepage/internal/images"
)

type fakeRefs struct {
	images, thumbs map[string]struct{}
	err            error
}

func (f fakeRefs) ReferencedImageFiles(context.Context) (map[string]struct{}, error) {
	return f.images, f.err
}

func (f fakeRefs) ReferencedVideoThumbs(context.Context) (map[string]struct{}, error) {
	return f.thumbs, f.err
}

func put(t *testing.T, path string, age time.Duration) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	when := time.Now().Add(-age)
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
}

func has(path string) bool { _, err := os.Stat(path); return err == nil }

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestCleanImageCacheRemovesOrphansOfBothCaches(t *testing.T) {
	posters, thumbs := t.TempDir(), t.TempDir()
	put(t, filepath.Join(posters, "w185", "used.jpg"), 48*time.Hour)
	put(t, filepath.Join(posters, "w185", "orphan.jpg"), 48*time.Hour)
	put(t, filepath.Join(posters, "w185", "fresh.jpg"), time.Hour)
	put(t, filepath.Join(thumbs, "usedusedus1.jpg"), 48*time.Hour)
	put(t, filepath.Join(thumbs, "orphanorph1.jpg"), 48*time.Hour)
	refs := fakeRefs{images: map[string]struct{}{"used.jpg": {}}, thumbs: map[string]struct{}{"usedusedus1.jpg": {}}}

	catalog.CleanImageCache(context.Background(), refs, images.New(posters, "http://x"), images.NewThumbs(thumbs, "http://x"), time.Now(), quiet)

	for p, want := range map[string]bool{
		filepath.Join(posters, "w185", "used.jpg"):   true,
		filepath.Join(posters, "w185", "orphan.jpg"): false,
		filepath.Join(posters, "w185", "fresh.jpg"):  true,
		filepath.Join(thumbs, "usedusedus1.jpg"):     true,
		filepath.Join(thumbs, "orphanorph1.jpg"):     false,
	} {
		if has(p) != want {
			t.Errorf("%s exists = %v, want %v", p, !want, want)
		}
	}
}

func TestCleanImageCacheDeletesNothingWhenTheDatabaseFails(t *testing.T) {
	posters := t.TempDir()
	put(t, filepath.Join(posters, "w185", "orphan.jpg"), 48*time.Hour)
	refs := fakeRefs{err: errors.New("database is locked")}
	catalog.CleanImageCache(context.Background(), refs, images.New(posters, "http://x"), nil, time.Now(), quiet)
	if !has(filepath.Join(posters, "w185", "orphan.jpg")) {
		t.Error("a file was removed without knowing what is in use")
	}
}
