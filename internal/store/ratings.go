package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// The sources a title's ratings come from (the MDBList names).
const (
	RatingIMDb           = "imdb"
	RatingTomatoes       = "tomatoes"       // Rotten Tomatoes critics, percent
	RatingPopcorn        = "popcorn"        // Rotten Tomatoes audience, percent
	RatingMetacritic     = "metacritic"     // Metascore, 0 to 100
	RatingMetacriticUser = "metacriticuser" // Metacritic users, 0 to 10
)

// TitleRating is one source's rating of a title.
type TitleRating struct {
	Source string
	Value  float64
	Votes  *int    // nil when unknown
	URL    *string // the title's page at the source, nil when unknown
}

// RatingsTarget is a movie whose ratings are due.
type RatingsTarget struct {
	TitleID int64
	TMDBID  int
}

// TitlesNeedingRatings lists up to limit movies whose ratings were never
// fetched (first), then those fetched before staleBefore, oldest first.
func (s *Store) TitlesNeedingRatings(ctx context.Context, staleBefore time.Time, limit int) ([]RatingsTarget, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, tmdb_id FROM titles
		WHERE type = ? AND (ratings_fetched_at IS NULL OR ratings_fetched_at < ?)
		ORDER BY ratings_fetched_at IS NOT NULL, ratings_fetched_at, id
		LIMIT ?`, TitleTypeMovie, formatTime(staleBefore), limit)
	if err != nil {
		return nil, fmt.Errorf("titles needing ratings: %w", err)
	}
	defer rows.Close()
	var out []RatingsTarget
	for rows.Next() {
		var t RatingsTarget
		if err := rows.Scan(&t.TitleID, &t.TMDBID); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SaveTitleRatings replaces a title's ratings with the given ones (possibly
// none) and marks them fetched, in one transaction. imdbID fills the title's
// IMDb id only when it has none (TMDB's wins).
func (s *Store) SaveTitleRatings(ctx context.Context, titleID int64, imdbID string, ratings []TitleRating, fetchedAt time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// The write comes first, so the transaction never holds an old snapshot.
	var imdb any
	if imdbID != "" {
		imdb = imdbID
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE titles SET ratings_fetched_at = ?, imdb_id = COALESCE(NULLIF(imdb_id, ''), ?) WHERE id = ?`,
		formatTime(fetchedAt), imdb, titleID)
	if err != nil {
		return fmt.Errorf("save ratings: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM title_ratings WHERE title_id = ?`, titleID); err != nil {
		return err
	}
	for _, r := range ratings {
		if _, err := tx.ExecContext(ctx, `INSERT INTO title_ratings (title_id, source, value, votes, url) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (title_id, source) DO UPDATE SET value = excluded.value, votes = excluded.votes, url = excluded.url`,
			titleID, r.Source, r.Value, r.Votes, r.URL); err != nil {
			return fmt.Errorf("save rating %s: %w", r.Source, err)
		}
	}
	return tx.Commit()
}

// TitleRatings returns a title's stored ratings, in the order of the sources.
func (s *Store) TitleRatings(ctx context.Context, titleID int64) ([]TitleRating, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT source, value, votes, url FROM title_ratings WHERE title_id = ? ORDER BY source`, titleID)
	if err != nil {
		return nil, fmt.Errorf("title ratings: %w", err)
	}
	defer rows.Close()
	var out []TitleRating
	for rows.Next() {
		var r TitleRating
		var votes sql.NullInt64
		var url sql.NullString
		if err := rows.Scan(&r.Source, &r.Value, &votes, &url); err != nil {
			return nil, err
		}
		if votes.Valid {
			v := int(votes.Int64)
			r.Votes = &v
		}
		if url.Valid && url.String != "" {
			r.URL = &url.String
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
