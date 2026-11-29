package store

import (
	"context"
	"strings"
	"time"
)

// SetPosterChoice saves the user's poster for a work in a language
// (replacing the previous one). The caller checks that the work is in the list.
func (s *Store) SetPosterChoice(ctx context.Context, userID, titleID int64, lang, path string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO poster_choices (user_id, title_id, lang, poster_path, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (user_id, title_id, lang) DO UPDATE SET poster_path = excluded.poster_path, updated_at = excluded.updated_at`,
		userID, titleID, lang, path, formatTime(now))
	return err
}

// ClearPosterChoice goes back to the default poster; nothing to clear is fine.
func (s *Store) ClearPosterChoice(ctx context.Context, userID, titleID int64, lang string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM poster_choices WHERE user_id = ? AND title_id = ? AND lang = ?`, userID, titleID, lang)
	return err
}

// ApplyPosterChoices puts the user's own posters into the titles' Texts (and
// sets PosterChoices). It is the one place where choices take effect, and only
// for works that are in the user's list. Titles must have Texts loaded.
func (s *Store) ApplyPosterChoices(ctx context.Context, userID int64, titles []Title) error {
	if len(titles) == 0 {
		return nil
	}
	idx := make(map[int64]int, len(titles))
	args := []any{userID}
	marks := make([]string, 0, len(titles))
	for i, t := range titles {
		if t.ID == 0 {
			continue // not in the catalog yet, so not in a list either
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
		JOIN list_entries e ON e.user_id = c.user_id AND e.title_id = c.title_id
		WHERE c.user_id = ? AND c.title_id IN (`+strings.Join(marks, ",")+`)`, args...)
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
		texts := make(map[string]TitleText, len(t.Texts)+2)
		for l, tx := range t.Texts {
			texts[l] = tx
		}
		// Pin every language's default poster first. Text() falls back from a
		// language with no poster of its own to the others, and without this a
		// choice made for one language would leak into another one's fallback.
		for _, l := range []string{"en", "ru"} {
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
