package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// SetPosterChoice saves the user's poster for a title in a language
// (replacing the previous one) and returns the choice it replaced as stored
// immediately before this write ("" when there was none, i.e. the default).
// The caller checks that the title is in the library.
func (s *Store) SetPosterChoice(ctx context.Context, accountID, titleID int64, lang, path string, now time.Time) (string, error) {
	return s.changePosterChoice(ctx, accountID, titleID, lang, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO poster_choices (account_id, title_id, lang, poster_path, updated_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (account_id, title_id, lang) DO UPDATE SET poster_path = excluded.poster_path, updated_at = excluded.updated_at`,
			accountID, titleID, lang, path, formatTime(now))
		return err
	})
}

// ClearPosterChoice goes back to the default poster; nothing to clear is fine.
// It returns the choice it removed ("" when there was none).
func (s *Store) ClearPosterChoice(ctx context.Context, accountID, titleID int64, lang string) (string, error) {
	return s.changePosterChoice(ctx, accountID, titleID, lang, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM poster_choices WHERE account_id = ? AND title_id = ? AND lang = ?`, accountID, titleID, lang)
		return err
	})
}

// changePosterChoice reads the stored choice and applies write in one
// transaction. A no-op write first takes the write lock, so the read cannot
// be overtaken by another writer between the read and the write.
func (s *Store) changePosterChoice(ctx context.Context, accountID, titleID int64, lang string, write func(*sql.Tx) error) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE poster_choices SET updated_at = updated_at WHERE account_id = ? AND title_id = ? AND lang = ?`, accountID, titleID, lang); err != nil {
		return "", err
	}
	var previous string
	err = tx.QueryRowContext(ctx, `SELECT poster_path FROM poster_choices WHERE account_id = ? AND title_id = ? AND lang = ?`, accountID, titleID, lang).Scan(&previous)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if err := write(tx); err != nil {
		return "", err
	}
	return previous, tx.Commit()
}

// ApplyPosterChoices puts the user's own posters into the titles' Texts (and
// sets PosterChoices). It is the one place where choices take effect, and only
// for titles that are in the user's library. Titles must have Texts loaded.
func (s *Store) ApplyPosterChoices(ctx context.Context, accountID int64, titles []Title) error {
	if len(titles) == 0 {
		return nil
	}
	idx := make(map[int64]int, len(titles))
	args := []any{accountID}
	marks := make([]string, 0, len(titles))
	for i, t := range titles {
		if t.ID == 0 {
			continue // not in the catalog yet, so not in a library either
		}
		idx[t.ID] = i
		args = append(args, t.ID)
		marks = append(marks, "?")
	}
	if len(marks) == 0 {
		return nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.title_id, c.lang, c.poster_path
		FROM poster_choices c
		JOIN library_entries e ON e.account_id = c.account_id AND e.title_id = c.title_id
		WHERE c.account_id = ? AND c.title_id IN (`+strings.Join(marks, ",")+`)`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	found := map[int64]map[string]string{}
	for rows.Next() {
		var id int64
		var lang, path string
		if err := rows.Scan(&id, &lang, &path); err != nil {
			return err
		}
		if found[id] == nil {
			found[id] = map[string]string{}
		}
		found[id][lang] = path
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for id, chosen := range found {
		t := &titles[idx[id]]
		// Copy the maps: titles may share them with other copies of the same title.
		texts := make(map[string]TitleText, len(t.Texts)+len(Languages))
		for l, tx := range t.Texts {
			texts[l] = tx
		}
		// Pin every language's default poster first. Text() falls back from a
		// language with no poster of its own to the others, and without this a
		// choice made for one language would leak into another one's fallback.
		for _, l := range Languages {
			tx := texts[l]
			tx.PosterPath = t.Text(l).PosterPath
			texts[l] = tx
		}
		choices := make(map[string]string, len(t.PosterChoices)+len(chosen))
		for l, p := range t.PosterChoices {
			choices[l] = p
		}
		for lang, path := range chosen {
			tx := texts[lang]
			tx.PosterPath = path
			texts[lang] = tx
			choices[lang] = path
		}
		t.Texts = texts
		t.PosterChoices = choices
	}
	return nil
}
