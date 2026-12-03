package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// The kinds of a title (docs/title-kinds.md): what sort of picture it is, an
// axis apart from the type and the genres. A title has one or more.
const (
	KindLiveAction  = "live_action"
	KindAnimation   = "animation"
	KindAnime       = "anime"
	KindDocumentary = "documentary"
)

// Kinds are all kinds, in the order they are listed everywhere.
var Kinds = []string{KindLiveAction, KindAnimation, KindAnime, KindDocumentary}

// AutoKinds is the automatic rule: the English genre Animation makes a title
// anime when its original language is Japanese, else animation; the genre
// Documentary adds documentary; a title with neither is live action. The
// migration 0019_title_kinds.sql applies the same rule in SQL to the titles
// that were in the catalog before.
func AutoKinds(genresEN []string, originalLanguage string) []string {
	var out []string
	if slices.Contains(genresEN, "Animation") {
		if originalLanguage == "ja" {
			out = append(out, KindAnime)
		} else {
			out = append(out, KindAnimation)
		}
	}
	if slices.Contains(genresEN, "Documentary") {
		out = append(out, KindDocumentary)
	}
	if len(out) == 0 {
		out = []string{KindLiveAction}
	}
	return out
}

// SortKinds puts kinds in the order of Kinds, dropping repeats and unknown codes.
func SortKinds(kinds []string) []string {
	out := make([]string, 0, len(kinds))
	for _, k := range Kinds {
		if slices.Contains(kinds, k) {
			out = append(out, k)
		}
	}
	return out
}

// applyAutoKinds sets a title's kinds by the rule from its stored data (its
// English genres and original language), unless an administrator set them by
// hand. Run in the transaction that writes the title.
func applyAutoKinds(ctx context.Context, tx *sql.Tx, titleID int64) error {
	var lang string
	var setAt sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT original_language, kinds_set_at FROM titles WHERE id = ?`, titleID).
		Scan(&lang, &setAt); err != nil {
		return fmt.Errorf("title kinds: %w", err)
	}
	if setAt.Valid {
		return nil
	}
	var genresJSON string
	err := tx.QueryRowContext(ctx, `SELECT genres FROM title_texts WHERE title_id = ? AND lang = 'en'`, titleID).Scan(&genresJSON)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("title kinds: %w", err)
	}
	var genres []string
	if genresJSON != "" {
		if err := json.Unmarshal([]byte(genresJSON), &genres); err != nil {
			return fmt.Errorf("title %d genres: %w", titleID, err)
		}
	}
	return replaceKinds(ctx, tx, titleID, AutoKinds(genres, lang))
}

func replaceKinds(ctx context.Context, tx *sql.Tx, titleID int64, kinds []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM title_kinds WHERE title_id = ?`, titleID); err != nil {
		return err
	}
	for _, k := range kinds {
		if _, err := tx.ExecContext(ctx, `INSERT INTO title_kinds (title_id, kind) VALUES (?, ?)`, titleID, k); err != nil {
			return fmt.Errorf("save title kind: %w", err)
		}
	}
	return nil
}

// SetKinds sets a title's kinds by hand (an administrator's choice): from now
// on imports and refreshes leave them alone. The caller checks that kinds is
// a non-empty set of known codes.
func (s *Store) SetKinds(ctx context.Context, titleID int64, kinds []string, now time.Time) error {
	return s.changeKinds(ctx, titleID, formatTime(now), func(tx *sql.Tx) error {
		return replaceKinds(ctx, tx, titleID, SortKinds(kinds))
	})
}

// ResetKinds drops the manual choice: the rule sets the kinds again at once,
// from the stored data.
func (s *Store) ResetKinds(ctx context.Context, titleID int64) error {
	return s.changeKinds(ctx, titleID, nil, func(tx *sql.Tx) error {
		return applyAutoKinds(ctx, tx, titleID)
	})
}

// changeKinds writes kinds_set_at first (see upsertTitle on why the write
// comes first), then the kinds.
func (s *Store) changeKinds(ctx context.Context, titleID int64, setAt any, write func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE titles SET kinds_set_at = ? WHERE id = ?`, setAt, titleID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	if err := write(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// loadKinds fills Kinds for the given titles.
func (s *Store) loadKinds(ctx context.Context, titles []Title) error {
	if len(titles) == 0 {
		return nil
	}
	idx := make(map[int64]int, len(titles))
	args := make([]any, len(titles))
	marks := make([]string, len(titles))
	for i, t := range titles {
		idx[t.ID] = i
		titles[i].Kinds = nil
		args[i] = t.ID
		marks[i] = "?"
	}
	rows, err := s.db.QueryContext(ctx, `SELECT title_id, kind FROM title_kinds WHERE title_id IN (`+strings.Join(marks, ",")+`)`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var k string
		if err := rows.Scan(&id, &k); err != nil {
			return err
		}
		titles[idx[id]].Kinds = append(titles[idx[id]].Kinds, k)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range titles {
		titles[i].Kinds = SortKinds(titles[i].Kinds)
	}
	return nil
}
