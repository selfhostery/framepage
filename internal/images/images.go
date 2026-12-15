// Package images keeps local copies of TMDB posters and backdrops, and of
// Open Library's book covers and authors' photos (WithCovers). Browsers only
// ever load images from our server: the first request downloads the file from
// the source once, every later one is served from disk with a long cache.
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

// Sizes we use (TMDB names): w185 serves posters and the photos on cards, h632
// the photo on a person's page. Anything else is refused.
var Sizes = []string{"w92", "w185", "w342", "w500", "w780", "w1280", "h632"}

var videoKey = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// thumbFile is the one name Thumb makes: a YouTube key and .jpg.
var thumbFile = regexp.MustCompile(`^[A-Za-z0-9_-]{11}\.jpg$`)

var fileName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}\.(jpg|jpeg|png|webp)$`)

// ValidFileName reports whether file is a name the cache accepts (and so a
// TMDB image file name the app may store): one name, no folders, no dots but
// the extension's.
func ValidFileName(file string) bool { return fileName.MatchString(file) }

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
	flat    bool // files straight in dir (thumbnails), not in a folder per size
	// covers is where Open Library's covers and authors' photos come from
	// (see WithCovers); "" = none.
	covers     string
	coversHTTP *http.Client
	// anilist is where AniList's covers and people's pictures come from
	// (see WithAniList); "" = none.
	anilist string
}

// The names of Open Library's pictures in the cache: a book's cover
// "olcover-<id>.jpg", an author's photo "olphoto-<id>.jpg". The catalog keeps
// them as poster and photo paths like TMDB's, so clients ask for them the
// same way.
const (
	CoverPrefix = "olcover-"
	PhotoPrefix = "olphoto-"
)

var olPicture = regexp.MustCompile(`^(olcover|olphoto)-([1-9][0-9]{0,11})\.jpg$`)

// CoverPath and PhotoPath are the stored paths of an Open Library cover and
// author's photo ("" for an id <= 0).
func CoverPath(id int) string { return olPath(CoverPrefix, id) }
func PhotoPath(id int) string { return olPath(PhotoPrefix, id) }

func olPath(prefix string, id int) string {
	if id <= 0 {
		return ""
	}
	return fmt.Sprintf("/%s%d.jpg", prefix, id)
}

// The names of AniList's pictures in the cache: a manga's cover
// "alcover-<AniList's file name>", a person's picture "alstaff-<…>". AniList
// names its files itself (bx30013-tZQDjZBwUoG1.jpg), the same at every size.
const (
	AniListCoverPrefix = "alcover-"
	AniListStaffPrefix = "alstaff-"
)

var (
	alPicture  = regexp.MustCompile(`^(alcover|alstaff)-([A-Za-z0-9_-]{1,80}\.(?:jpg|jpeg|png|webp))$`)
	alCoverURL = regexp.MustCompile(`/media/manga/cover/(?:large|medium|small)/([A-Za-z0-9_-]{1,80}\.(?:jpg|jpeg|png|webp))$`)
	alStaffURL = regexp.MustCompile(`/staff/(?:large|medium)/([A-Za-z0-9_-]{1,80}\.(?:jpg|jpeg|png|webp))$`)
)

// AniListCoverPath and AniListStaffPath are the stored paths of a picture
// AniList gives by its address ("" for none, an address of another shape,
// or AniList's placeholder picture).
func AniListCoverPath(url string) string { return alPath(alCoverURL, AniListCoverPrefix, url) }
func AniListStaffPath(url string) string { return alPath(alStaffURL, AniListStaffPrefix, url) }

func alPath(re *regexp.Regexp, prefix, url string) string {
	m := re.FindStringSubmatch(url)
	if m == nil || strings.HasPrefix(m[1], "default.") {
		return ""
	}
	return "/" + prefix + m[1]
}

// WithAniList makes the cache take AniList's pictures (AniListCoverPrefix,
// AniListStaffPrefix) from imagesURL (e.g. https://s4.anilist.co/file/anilistcdn).
func (c *Cache) WithAniList(imagesURL string) *Cache {
	c.anilist = strings.TrimRight(imagesURL, "/")
	return c
}

// WithCovers makes the cache take Open Library's pictures (CoverPrefix,
// PhotoPrefix) from coversURL (e.g. https://covers.openlibrary.org). Open
// Library answers with a redirect to the Internet Archive, which is followed
// over HTTPS only.
func (c *Cache) WithCovers(coversURL string) *Cache {
	c.covers = strings.TrimRight(coversURL, "/")
	c.coversHTTP = &http.Client{Timeout: 20 * time.Second, CheckRedirect: toArchive}
	return c
}

// toArchive follows a redirect within the first request's origin or to the
// Internet Archive over HTTPS, where Open Library keeps its covers.
func toArchive(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	first := via[0].URL
	host := req.URL.Hostname()
	if (req.URL.Scheme == first.Scheme && req.URL.Host == first.Host) ||
		(req.URL.Scheme == "https" && (host == "archive.org" || strings.HasSuffix(host, ".archive.org"))) {
		return nil
	}
	return fmt.Errorf("redirect to %s://%s refused", req.URL.Scheme, req.URL.Host)
}

// NewThumbs makes a cache of video thumbnails in dir that downloads from
// baseURL (e.g. https://i.ytimg.com/vi); only Thumb works on it.
func NewThumbs(dir, baseURL string) *Cache {
	c := New(dir, baseURL)
	c.flat = true
	return c
}

// New makes a cache in dir that downloads from baseURL (e.g. https://image.tmdb.org/t/p).
func New(dir, baseURL string) *Cache {
	return &Cache{dir: dir, baseURL: strings.TrimRight(baseURL, "/"), http: &http.Client{Timeout: 20 * time.Second, CheckRedirect: sameOrigin}}
}

// sameOrigin follows redirects only within the first request's scheme and
// host: a download must not be downgraded from HTTPS to HTTP or sent to
// another server. The image server does not redirect in normal operation.
func sameOrigin(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	first := via[0].URL
	if req.URL.Scheme != first.Scheme || req.URL.Host != first.Host {
		return fmt.Errorf("redirect to %s://%s refused", req.URL.Scheme, req.URL.Host)
	}
	return nil
}

// Path returns the local file for size/file, downloading it on first use.
func (c *Cache) Path(ctx context.Context, size, file string) (string, error) {
	if !slices.Contains(Sizes, size) || !fileName.MatchString(file) {
		return "", ErrBadRequest
	}
	if m := olPicture.FindStringSubmatch(file); m != nil {
		if c.covers == "" {
			return "", ErrBadRequest
		}
		// Open Library has three sizes: S (too small for any of ours), M
		// (180 wide) for cards and lists, L for the rest.
		olSize := "L"
		if size == "w92" || size == "w185" {
			olSize = "M"
		}
		kind := "b"
		if m[1] == "olphoto" {
			kind = "a"
		}
		return c.fetchWith(ctx, c.coversHTTP, filepath.Join(c.dir, size, file), c.covers+"/"+kind+"/id/"+m[2]+"-"+olSize+".jpg")
	}
	if m := alPicture.FindStringSubmatch(file); m != nil {
		if c.anilist == "" {
			return "", ErrBadRequest
		}
		local := filepath.Join(c.dir, size, file)
		if m[1] == "alstaff" {
			return c.fetch(ctx, local, c.anilist+"/staff/large/"+m[2])
		}
		// AniList's folders are named one size down from its fields: the
		// folder medium holds the size it calls large (about 230 wide), for
		// cards and lists; the folder large its extra large, for the rest.
		folder := "large"
		if size == "w92" || size == "w185" {
			folder = "medium"
		}
		return c.fetch(ctx, local, c.anilist+"/media/manga/cover/"+folder+"/"+m[2])
	}
	return c.fetch(ctx, filepath.Join(c.dir, size, file), c.baseURL+"/"+size+"/"+file)
}

// Thumb returns the local file of a YouTube video's thumbnail (480×360),
// downloading it on first use. The caller has checked that the key is one the
// catalog knows; here it only has to be the shape of a key.
func (c *Cache) Thumb(ctx context.Context, key string) (string, error) {
	if !videoKey.MatchString(key) {
		return "", ErrBadRequest
	}
	return c.fetch(ctx, filepath.Join(c.dir, key+".jpg"), c.baseURL+"/"+key+"/hqdefault.jpg")
}

// fetch returns the local file, downloading it from url when there is none.
func (c *Cache) fetch(ctx context.Context, local, url string) (string, error) {
	return c.fetchWith(ctx, c.http, local, url)
}

func (c *Cache) fetchWith(ctx context.Context, client *http.Client, local, url string) (string, error) {
	if _, err := os.Stat(local); err == nil {
		return local, nil
	}
	if err := os.MkdirAll(filepath.Dir(local), 0o750); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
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
	if n == 0 {
		// An empty "image" must not be cached: the next request tries again.
		return "", fmt.Errorf("%w: empty image", ErrUnavailable)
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

// PruneResult is what Prune removed.
type PruneResult struct {
	Files int
	Bytes int64
}

// Prune deletes the cached files that are not in keep (file names, e.g.
// "abc.jpg"; for a thumbnail cache, "<key>.jpg") and were last written before
// olderThan, so a file that is being downloaded or has just arrived is never
// touched. It looks only at the files that Path or Thumb could have made:
// regular files with a name it makes (any valid image name in a folder of a
// known size; for thumbnails only a YouTube key and .jpg, straight in the folder). Anything else in the folder is left alone. It stops when ctx
// ends; the result counts what was removed by then.
func (c *Cache) Prune(ctx context.Context, keep map[string]struct{}, olderThan time.Time) (PruneResult, error) {
	var res PruneResult
	dirs := []string{c.dir}
	if !c.flat {
		dirs = dirs[:0]
		for _, size := range Sizes {
			dirs = append(dirs, filepath.Join(c.dir, size))
		}
	}
	var firstErr error
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) && firstErr == nil {
				firstErr = err
			}
			continue
		}
		for _, e := range entries {
			if ctx.Err() != nil {
				return res, ctx.Err()
			}
			if !e.Type().IsRegular() {
				continue
			}
			if c.flat && !thumbFile.MatchString(e.Name()) || !c.flat && !fileName.MatchString(e.Name()) {
				continue
			}
			if _, ok := keep[e.Name()]; ok {
				continue
			}
			info, err := e.Info()
			if err != nil || !info.ModTime().Before(olderThan) {
				continue
			}
			if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
				if !errors.Is(err, os.ErrNotExist) && firstErr == nil {
					firstErr = err
				}
				continue
			}
			res.Files++
			res.Bytes += info.Size()
		}
	}
	return res, firstErr
}
