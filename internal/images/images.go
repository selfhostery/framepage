// Package images keeps local copies of TMDB posters and backdrops. Browsers
// only ever load images from our server: the first request downloads the file
// from TMDB once, every later one is served from disk with a long cache.
package images

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Sizes we use (TMDB names). Anything else is refused.
var Sizes = []string{"w92", "w185", "w342", "w500", "w780", "w1280"}

var fileName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}\.(jpg|jpeg|png|webp)$`)

// ErrBadRequest means the size or file name is not allowed.
var ErrBadRequest = errors.New("images: bad size or file name")

// ErrUnavailable means the image could not be fetched from TMDB.
var ErrUnavailable = errors.New("images: cannot fetch image")

const maxBytes = 10 << 20

// Cache stores images under Dir/<size>/<file>.
type Cache struct {
	dir     string
	baseURL string
	http    *http.Client
}

// New makes a cache in dir that downloads from baseURL (e.g. https://image.tmdb.org/t/p).
func New(dir, baseURL string) *Cache {
	return &Cache{dir: dir, baseURL: strings.TrimRight(baseURL, "/"), http: &http.Client{Timeout: 20 * time.Second}}
}

// Path returns the local file for size/file, downloading it on first use.
func (c *Cache) Path(ctx context.Context, size, file string) (string, error) {
	if !slices.Contains(Sizes, size) || !fileName.MatchString(file) {
		return "", ErrBadRequest
	}
	local := filepath.Join(c.dir, size, file)
	if _, err := os.Stat(local); err == nil {
		return local, nil
	}
	if err := os.MkdirAll(filepath.Dir(local), 0o750); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/"+size+"/"+file, nil)
	if err != nil {
		return "", err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/") {
		return "", fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	// Write to a temp file, then rename: readers never see half a file.
	tmp, err := os.CreateTemp(filepath.Dir(local), ".download-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	n, err := io.Copy(tmp, io.LimitReader(resp.Body, maxBytes+1))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if n > maxBytes {
		return "", fmt.Errorf("%w: image too large", ErrUnavailable)
	}
	if err := os.Rename(tmp.Name(), local); err != nil {
		// Another request may have saved it meanwhile.
		if _, statErr := os.Stat(local); statErr == nil {
			return local, nil
		}
		return "", err
	}
	return local, nil
}
