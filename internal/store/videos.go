package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Video is one YouTube video of a movie. Lang is its language (ISO 639-1), ""
// when it has none; Type is TMDB's ("Trailer", "Teaser", "Clip", ...).
type Video struct {
	Key         string
	Lang        string
	Type        string
	Name        string
	Official    bool
	PublishedAt string // TMDB's timestamp, "" when unknown
}

// replaceVideos swaps a movie's videos for the given ones and marks it as
// fetched with them.
func replaceVideos(ctx context.Context, tx *sql.Tx, titleID int64, videos []Video, now time.Time) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM title_videos WHERE title_id = ?`, titleID); err != nil {
		return fmt.Errorf("replace videos: %w", err)
	}
	for _, v := range videos {
		// A key listed twice keeps its first entry.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO title_videos (title_id, key, lang, type, name, official, published_at)
			VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT (title_id, key) DO NOTHING`,
			titleID, v.Key, v.Lang, v.Type, v.Name, v.Official, v.PublishedAt); err != nil {
			return fmt.Errorf("replace videos: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE titles SET videos_checked_at = ? WHERE id = ?`, formatTime(now), titleID); err != nil {
		return fmt.Errorf("replace videos: %w", err)
	}
	return nil
}

// VideosOf lists a movie's videos, newest first (the order within a type and
// language is for the caller to keep).
func (s *Store) VideosOf(ctx context.Context, titleID int64) ([]Video, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT key, lang, type, name, official, published_at FROM title_videos
		WHERE title_id = ? ORDER BY published_at DESC, key`, titleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Video{}
	for rows.Next() {
		var v Video
		if err := rows.Scan(&v.Key, &v.Lang, &v.Type, &v.Name, &v.Official, &v.PublishedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// HasVideo reports whether some movie in the catalog has a video with this
// key: the thumbnail endpoint serves only those.
func (s *Store) HasVideo(ctx context.Context, key string) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM title_videos WHERE key = ? LIMIT 1`, key).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}
