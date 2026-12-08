package images_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"framepage/internal/images"
)

func writeAged(t *testing.T, path string, age time.Duration) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, png, 0o600); err != nil {
		t.Fatal(err)
	}
	when := time.Now().Add(-age)
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func TestPruneRemovesOnlyOldFilesNothingRefersTo(t *testing.T) {
	dir := t.TempDir()
	c := images.New(dir, "http://unused")
	old := 48 * time.Hour
	writeAged(t, filepath.Join(dir, "w185", "used.jpg"), old)
	writeAged(t, filepath.Join(dir, "w342", "used.jpg"), old) // the same name in another size stays too
	writeAged(t, filepath.Join(dir, "w185", "orphan.jpg"), old)
	writeAged(t, filepath.Join(dir, "h632", "orphan.jpg"), old)
	writeAged(t, filepath.Join(dir, "w185", "fresh.jpg"), time.Hour)
	writeAged(t, filepath.Join(dir, "w185", ".download-123"), old)
	writeAged(t, filepath.Join(dir, "w185", "notes.txt"), old)
	writeAged(t, filepath.Join(dir, "unknown-size", "orphan.jpg"), old)
	writeAged(t, filepath.Join(dir, "orphan.jpg"), old)

	res, err := c.Prune(context.Background(), map[string]struct{}{"used.jpg": {}}, time.Now().Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 2 || res.Bytes != 2*int64(len(png)) {
		t.Errorf("result = %+v", res)
	}
	for _, gone := range []string{"w185/orphan.jpg", "h632/orphan.jpg"} {
		if exists(filepath.Join(dir, gone)) {
			t.Errorf("%s was not removed", gone)
		}
	}
	for _, kept := range []string{"w185/used.jpg", "w342/used.jpg", "w185/fresh.jpg", "w185/.download-123", "w185/notes.txt", "unknown-size/orphan.jpg", "orphan.jpg"} {
		if !exists(filepath.Join(dir, kept)) {
			t.Errorf("%s was removed", kept)
		}
	}
}

func TestPruneThumbnailsAreFlat(t *testing.T) {
	dir := t.TempDir()
	c := images.NewThumbs(dir, "http://unused")
	writeAged(t, filepath.Join(dir, "abcdefghijk.jpg"), 48*time.Hour)
	writeAged(t, filepath.Join(dir, "orphanorph1.jpg"), 48*time.Hour)
	writeAged(t, filepath.Join(dir, "personal.png"), 48*time.Hour) // not a name Thumb makes
	writeAged(t, filepath.Join(dir, "personal.jpg"), 48*time.Hour) // neither (not 11 characters)
	res, err := c.Prune(context.Background(), map[string]struct{}{"abcdefghijk.jpg": {}}, time.Now().Add(-24*time.Hour))
	if err != nil || res.Files != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if !exists(filepath.Join(dir, "abcdefghijk.jpg")) || exists(filepath.Join(dir, "orphanorph1.jpg")) {
		t.Error("wrong files removed")
	}
	for _, kept := range []string{"personal.png", "personal.jpg"} {
		if !exists(filepath.Join(dir, kept)) {
			t.Errorf("%s was removed", kept)
		}
	}
}

func TestPruneWithoutFolderIsFine(t *testing.T) {
	c := images.New(filepath.Join(t.TempDir(), "missing"), "http://unused")
	if res, err := c.Prune(context.Background(), nil, time.Now()); err != nil || res.Files != 0 {
		t.Fatalf("%+v %v", res, err)
	}
}
