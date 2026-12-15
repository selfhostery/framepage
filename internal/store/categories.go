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

// The categories of a title (docs/title-categories.md): what sort of title it
// is within its type, an axis apart from the type and the genres. Each title
// type has its own set, and a title has one or more categories of its type's
// set. Movies and series share one: what sort of picture they are.
const (
	CategoryLiveAction  = "live_action"
	CategoryAnimation   = "animation"
	CategoryAnime       = "anime"
	CategoryDocumentary = "documentary"
	// Books.
	CategoryFiction    = "fiction"
	CategoryNonFiction = "non_fiction"
	CategoryLightNovel = "light_novel"
	// Manga.
	CategoryManga    = "manga"
	CategoryManhwa   = "manhwa"
	CategoryManhua   = "manhua"
	CategoryManfra   = "manfra"
	CategoryOELManga = "oel_manga"
)

// screenCategories is the set of movies and series, in the order it is listed everywhere.
var screenCategories = []string{CategoryLiveAction, CategoryAnimation, CategoryAnime, CategoryDocumentary}

// categoriesOfType is each title type's set of categories. A new title type
// adds its own set here (and its codes to the CHECK of title_categories).
var categoriesOfType = map[string][]string{
	TitleTypeMovie:  screenCategories,
	TitleTypeSeries: screenCategories,
	TitleTypeBook:   {CategoryFiction, CategoryNonFiction, CategoryLightNovel},
	TitleTypeManga:  {CategoryManga, CategoryManhwa, CategoryManhua, CategoryManfra, CategoryOELManga},
}

// CategoriesOf returns the categories of a title type in the order they are
// listed everywhere; nil for a type that has none.
func CategoriesOf(typ string) []string {
	return categoriesOfType[typ]
}

// AutoCategories is the automatic rule of movies and series: the English genre
// Animation makes a title anime when its original language is Japanese, else
// animation; the genre Documentary adds documentary; a title with neither is
// live action. The migration 0019_title_kinds.sql applied the same rule in SQL
// to the titles that were in the catalog before.
func AutoCategories(genresEN []string, originalLanguage string) []string {
	var out []string
	if slices.Contains(genresEN, "Animation") {
		if originalLanguage == "ja" {
			out = append(out, CategoryAnime)
		} else {
			out = append(out, CategoryAnimation)
		}
	}
	if slices.Contains(genresEN, "Documentary") {
		out = append(out, CategoryDocumentary)
	}
	if len(out) == 0 {
		out = []string{CategoryLiveAction}
	}
	return out
}

// BookCategories is the automatic rule of books, over Open Library's
// subjects (docs/title-categories.md): a subject that says "light novel" makes
// it a light novel; else a sign of fiction (a subject with "fiction" in it but
// not "non-fiction", or novels, short stories, poetry, drama, fairy tales,
// comics, graphic novels, manga) makes it fiction; else it is non-fiction,
// which Open Library seldom marks as such.
func BookCategories(subjects []string) []string {
	fiction := false
	for _, s := range subjects {
		s = strings.ToLower(s)
		if strings.Contains(s, "light novel") || strings.Contains(s, "ライトノベル") {
			return []string{CategoryLightNovel}
		}
		if bookFiction(s) {
			fiction = true
		}
	}
	if fiction {
		return []string{CategoryFiction}
	}
	return []string{CategoryNonFiction}
}

// MangaCategories is the automatic rule of manga (docs/title-categories.md),
// by the country AniList says it comes from: Japan makes it manga, Korea
// manhwa, China and Taiwan manhua, France manfra, any other (or none) OEL
// manga.
func MangaCategories(country string) []string {
	switch strings.ToUpper(country) {
	case "JP":
		return []string{CategoryManga}
	case "KR":
		return []string{CategoryManhwa}
	case "CN", "TW":
		return []string{CategoryManhua}
	case "FR":
		return []string{CategoryManfra}
	}
	return []string{CategoryOELManga}
}

// fictionSubjects are whole subjects (lower case) that mark a book as fiction.
var fictionSubjects = []string{"novels", "novel", "short stories", "poetry", "drama", "fairy tales"}

func bookFiction(s string) bool {
	for _, not := range []string{"nonfiction", "non-fiction", "non fiction"} {
		s = strings.ReplaceAll(s, not, "")
	}
	for _, part := range []string{"fiction", "comics", "graphic novel", "manga"} {
		if strings.Contains(s, part) {
			return true
		}
	}
	return slices.Contains(fictionSubjects, strings.TrimSpace(s))
}

// SortCategories puts categories in the order of the type's set, dropping
// repeats and codes the type doesn't have.
func SortCategories(typ string, categories []string) []string {
	out := make([]string, 0, len(categories))
	for _, k := range CategoriesOf(typ) {
		if slices.Contains(categories, k) {
			out = append(out, k)
		}
	}
	return out
}

// applyAutoCategories sets a title's categories by the rule from its stored data (its
// English genres and original language), unless an administrator set them by
// hand. Run in the transaction that writes the title.
func applyAutoCategories(ctx context.Context, tx *sql.Tx, titleID int64) error {
	var typ, lang string
	var setAt sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT type, original_language, categories_set_at FROM titles WHERE id = ?`, titleID).
		Scan(&typ, &lang, &setAt); err != nil {
		return fmt.Errorf("title categories: %w", err)
	}
	if setAt.Valid {
		return nil
	}
	if typ == TitleTypeManga {
		var raw string
		if err := tx.QueryRowContext(ctx, `SELECT countries FROM titles WHERE id = ?`, titleID).Scan(&raw); err != nil {
			return fmt.Errorf("manga categories: %w", err)
		}
		var countries []string
		if err := json.Unmarshal([]byte(raw), &countries); err != nil {
			return fmt.Errorf("manga %d countries: %w", titleID, err)
		}
		country := ""
		if len(countries) > 0 {
			country = countries[0]
		}
		return replaceCategories(ctx, tx, titleID, MangaCategories(country))
	}
	if typ == TitleTypeBook {
		var raw string
		err := tx.QueryRowContext(ctx, `SELECT subjects FROM books WHERE title_id = ?`, titleID).Scan(&raw)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("book categories: %w", err)
		}
		var subjects []string
		if raw != "" {
			if err := json.Unmarshal([]byte(raw), &subjects); err != nil {
				return fmt.Errorf("book %d subjects: %w", titleID, err)
			}
		}
		return replaceCategories(ctx, tx, titleID, BookCategories(subjects))
	}
	var genresJSON string
	err := tx.QueryRowContext(ctx, `SELECT genres FROM title_texts WHERE title_id = ? AND lang = 'en'`, titleID).Scan(&genresJSON)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("title categories: %w", err)
	}
	var genres []string
	if genresJSON != "" {
		if err := json.Unmarshal([]byte(genresJSON), &genres); err != nil {
			return fmt.Errorf("title %d genres: %w", titleID, err)
		}
	}
	return replaceCategories(ctx, tx, titleID, AutoCategories(genres, lang))
}

func replaceCategories(ctx context.Context, tx *sql.Tx, titleID int64, categories []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM title_categories WHERE title_id = ?`, titleID); err != nil {
		return err
	}
	for _, k := range categories {
		if _, err := tx.ExecContext(ctx, `INSERT INTO title_categories (title_id, category) VALUES (?, ?)`, titleID, k); err != nil {
			return fmt.Errorf("save title category: %w", err)
		}
	}
	return nil
}

// SetCategories sets a title's categories by hand (an administrator's choice): from now
// on imports and refreshes leave them alone. The caller checks that categories is
// a non-empty set of distinct codes of the title's type (reading sorts them).
func (s *Store) SetCategories(ctx context.Context, titleID int64, categories []string, now time.Time) error {
	return s.changeCategories(ctx, titleID, formatTime(now), func(tx *sql.Tx) error {
		return replaceCategories(ctx, tx, titleID, categories)
	})
}

// ResetCategories drops the manual choice: the rule sets the categories again at once,
// from the stored data.
func (s *Store) ResetCategories(ctx context.Context, titleID int64) error {
	return s.changeCategories(ctx, titleID, nil, func(tx *sql.Tx) error {
		return applyAutoCategories(ctx, tx, titleID)
	})
}

// changeCategories writes categories_set_at first (see upsertTitle on why the write
// comes first), then the categories.
func (s *Store) changeCategories(ctx context.Context, titleID int64, setAt any, write func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE titles SET categories_set_at = ? WHERE id = ?`, setAt, titleID)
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

// loadCategories fills Categories for the given titles.
func (s *Store) loadCategories(ctx context.Context, titles []Title) error {
	if len(titles) == 0 {
		return nil
	}
	idx := make(map[int64]int, len(titles))
	args := make([]any, len(titles))
	marks := make([]string, len(titles))
	for i, t := range titles {
		idx[t.ID] = i
		titles[i].Categories = nil
		args[i] = t.ID
		marks[i] = "?"
	}
	rows, err := s.db.QueryContext(ctx, `SELECT title_id, category FROM title_categories WHERE title_id IN (`+strings.Join(marks, ",")+`)`, args...)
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
		titles[idx[id]].Categories = append(titles[idx[id]].Categories, k)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range titles {
		titles[i].Categories = SortCategories(titles[i].Type, titles[i].Categories)
	}
	return nil
}
