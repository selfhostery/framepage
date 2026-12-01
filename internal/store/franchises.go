package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"framepage/internal/publicid"
)

// FranchisePart is one movie of a franchise in the snapshot kept per language.
// The movie may not be in the catalog.
type FranchisePart struct {
	TMDBID        int    `json:"tmdbId"`
	Title         string `json:"title"`
	OriginalTitle string `json:"originalTitle"`
	ReleaseDate   string `json:"releaseDate"` // YYYY-MM-DD, "" when unknown
	Year          *int   `json:"year"`
	PosterPath    string `json:"posterPath"`
}

// FranchiseText is a franchise's name, overview and parts in one language.
type FranchiseText struct {
	Name     string
	Overview string
	Parts    []FranchisePart
}

// FranchiseInput is what the import of a movie's collection brings from TMDB.
type FranchiseInput struct {
	TMDBID       int
	PosterPath   string
	BackdropPath string
	Texts        map[string]FranchiseText
}

// Franchise is a franchise of the catalog with its texts.
type Franchise struct {
	ID           int64
	PublicID     string
	TMDBID       int
	PosterPath   string
	BackdropPath string
	FetchedAt    time.Time
	Texts        map[string]FranchiseText
}

// SaveFranchise stores a franchise with its texts (found by TMDB id, so a
// second movie of it updates the same row), links the movie to it and marks
// the movie's franchise as looked up.
func (s *Store) SaveFranchise(ctx context.Context, titleID int64, f FranchiseInput, now time.Time) error {
	pub, ok := publicid.For(publicid.TMDBCollection, f.TMDBID)
	if !ok {
		return fmt.Errorf("franchise with TMDB id %d has no public id", f.TMDBID)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// The write comes first (see upsertTitle).
	var id int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO franchises (public_id, tmdb_id, poster_path, backdrop_path, fetched_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (tmdb_id) DO UPDATE SET
			poster_path = excluded.poster_path, backdrop_path = excluded.backdrop_path, fetched_at = excluded.fetched_at
		RETURNING id`, pub, f.TMDBID, f.PosterPath, f.BackdropPath, formatTime(now)).Scan(&id)
	if err != nil {
		return fmt.Errorf("save franchise: %w", err)
	}
	for lang, t := range f.Texts {
		parts := t.Parts
		if parts == nil {
			parts = []FranchisePart{}
		}
		raw, err := json.Marshal(parts)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO franchise_texts (franchise_id, lang, name, overview, parts) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (franchise_id, lang) DO UPDATE SET name = excluded.name, overview = excluded.overview, parts = excluded.parts`,
			id, lang, t.Name, t.Overview, string(raw)); err != nil {
			return fmt.Errorf("save franchise text: %w", err)
		}
	}
	res, err := tx.ExecContext(ctx, `UPDATE titles SET franchise_id = ?, franchise_checked_at = ? WHERE id = ?`,
		id, formatTime(now), titleID)
	if err != nil {
		return fmt.Errorf("link franchise: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// ClearFranchise records that the movie is in no franchise (and was looked
// up), also when it used to be in one.
func (s *Store) ClearFranchise(ctx context.Context, titleID int64, now time.Time) error {
	res, err := s.db.ExecContext(ctx, `UPDATE titles SET franchise_id = NULL, franchise_checked_at = ? WHERE id = ?`,
		formatTime(now), titleID)
	if err != nil {
		return fmt.Errorf("clear franchise: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// FranchiseOfTitle loads the movie's franchise; nil when it has none (or was
// never looked up).
func (s *Store) FranchiseOfTitle(ctx context.Context, titleID int64) (*Franchise, error) {
	var id sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT franchise_id FROM titles WHERE id = ?`, titleID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !id.Valid {
		return nil, nil
	}
	f, err := s.franchiseWhere(ctx, `id = ?`, id.Int64)
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// FranchiseByPublicID loads a franchise with its texts; ErrNotFound when the
// catalog doesn't have it.
func (s *Store) FranchiseByPublicID(ctx context.Context, publicID string) (Franchise, error) {
	return s.franchiseWhere(ctx, `public_id = ?`, publicID)
}

func (s *Store) franchiseWhere(ctx context.Context, cond string, arg any) (Franchise, error) {
	var f Franchise
	var fetched string
	err := s.db.QueryRowContext(ctx, `
		SELECT id, public_id, tmdb_id, poster_path, backdrop_path, fetched_at FROM franchises WHERE `+cond, arg).Scan(
		&f.ID, &f.PublicID, &f.TMDBID, &f.PosterPath, &f.BackdropPath, &fetched)
	if errors.Is(err, sql.ErrNoRows) {
		return Franchise{}, ErrNotFound
	}
	if err != nil {
		return Franchise{}, err
	}
	if f.FetchedAt, err = parseTime(fetched); err != nil {
		return Franchise{}, fmt.Errorf("franchises.fetched_at: %w", err)
	}
	f.Texts = map[string]FranchiseText{}
	rows, err := s.db.QueryContext(ctx, `SELECT lang, name, overview, parts FROM franchise_texts WHERE franchise_id = ?`, f.ID)
	if err != nil {
		return Franchise{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var lang, raw string
		var t FranchiseText
		if err := rows.Scan(&lang, &t.Name, &t.Overview, &raw); err != nil {
			return Franchise{}, err
		}
		if err := json.Unmarshal([]byte(raw), &t.Parts); err != nil {
			return Franchise{}, fmt.Errorf("franchise_texts.parts: %w", err)
		}
		f.Texts[lang] = t
	}
	return f, rows.Err()
}

// NextWithoutFranchiseCheck finds the first movie with an id above afterID
// whose franchise was never looked up; ok is false when there is none.
func (s *Store) NextWithoutFranchiseCheck(ctx context.Context, afterID int64) (ref TitleRef, ok bool, err error) {
	err = s.db.QueryRowContext(ctx, `
		SELECT id, tmdb_id FROM titles
		WHERE type = ? AND id > ? AND franchise_checked_at IS NULL
		ORDER BY id LIMIT 1`, TitleTypeMovie, afterID).Scan(&ref.ID, &ref.TMDBID)
	if errors.Is(err, sql.ErrNoRows) {
		return TitleRef{}, false, nil
	}
	if err != nil {
		return TitleRef{}, false, err
	}
	return ref, true, nil
}
