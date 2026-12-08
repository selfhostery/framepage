package catalog

import (
	"context"
	"log/slog"
	"time"

	"framepage/internal/images"
)

// ImageCacheMinAge is how old a cached file must be to be removed: a file
// written more recently may be a download in progress or one just made for a
// page that the database does not list yet.
const ImageCacheMinAge = 24 * time.Hour

// ImageRefs tells which cached files the database still refers to.
type ImageRefs interface {
	ReferencedImageFiles(ctx context.Context) (map[string]struct{}, error)
	ReferencedVideoThumbs(ctx context.Context) (map[string]struct{}, error)
}

// CleanImageCache deletes the files of the poster cache and the thumbnail
// cache that nothing in the database refers to any more (TMDB changed a
// poster, a title was removed) and that are older than ImageCacheMinAge. It
// logs what it removed.
func CleanImageCache(ctx context.Context, st ImageRefs, posters, thumbs *images.Cache, now time.Time, log *slog.Logger) {
	cutoff := now.Add(-ImageCacheMinAge)
	var total images.PruneResult
	run := func(what string, c *images.Cache, refs func(context.Context) (map[string]struct{}, error)) {
		if c == nil {
			return
		}
		keep, err := refs(ctx)
		if err != nil {
			if ctx.Err() == nil {
				log.Error("image cache cleanup", "cache", what, "err", err)
			}
			return
		}
		res, err := c.Prune(ctx, keep, cutoff)
		total.Files += res.Files
		total.Bytes += res.Bytes
		if err != nil && ctx.Err() == nil {
			log.Error("image cache cleanup", "cache", what, "err", err)
		}
	}
	run("images", posters, st.ReferencedImageFiles)
	run("video-thumbs", thumbs, st.ReferencedVideoThumbs)
	if total.Files > 0 {
		log.Info("image cache cleanup", "removed_files", total.Files, "removed_bytes", total.Bytes)
	}
}

// ImageCleanupLoop cleans the image caches first after startDelay (not at
// start, and short enough for a server that is restarted often) and then every
// interval, until ctx ends.
func ImageCleanupLoop(ctx context.Context, st ImageRefs, posters, thumbs *images.Cache, startDelay, interval time.Duration, log *slog.Logger) {
	timer := time.NewTimer(startDelay)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			CleanImageCache(ctx, st, posters, thumbs, time.Now(), log)
			timer.Reset(interval)
		}
	}
}
