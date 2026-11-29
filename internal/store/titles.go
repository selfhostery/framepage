package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// TitleTypeMovie is the only type in the MVP; series, books… come later.
const TitleTypeMovie = "movie"

// Title is a work in the shared catalog.
type Title struct {
	ID               int64
	PublicID         string // the id addresses use (internal/publicid)
	Type             string
	TMDBID           int
	OriginalTitle    string
	OriginalLanguage string
	ReleaseDate      string // YYYY-MM-DD or ""
	Year             *int
	Runtime          *int // minutes
	PosterPath       string
	BackdropPath     string
	VoteAverage      *float64
	VoteCount        *int
	Directors        []string
	Countries        []string // ISO 3166-1 codes
	CreatedAt        time.Time
	RefreshedAt      time.Time
	// Texts by language ("ru", "en").
	Texts map[string]TitleText
	// PosterChoices (language → poster path) are the viewing user's own
	// posters, already applied to Texts. Only ApplyPosterChoices sets it.
	PosterChoices map[string]string
}

// TitleText is the language-dependent part of a title. TMDB localizes not
// only titles but also people's names and the poster/backdrop it picks.
type TitleText struct {
	Title        string
	Overview     string
	Genres       []string
	PosterPath   string
	BackdropPath string
	Directors    []string
}

// Text returns everything language-dependent in lang. Missing pieces fall
// back to English, then Russian, then the title-level values (original title,
// fallback poster/backdrop/directors).
func (t Title) Text(lang string) TitleText {
	var out TitleText
	for _, l := range []string{lang, "en", "ru"} {
		tx, ok := t.Texts[l]
		if !ok {
			continue
		}
		if out.Title == "" {
			out.Title = tx.Title
		}
		if out.Overview == "" {
			out.Overview = tx.Overview
		}
		if len(out.Genres) == 0 {
			out.Genres = tx.Genres
		}
		if out.PosterPath == "" {
			out.PosterPath = tx.PosterPath
		}
		if out.BackdropPath == "" {
			out.BackdropPath = tx.BackdropPath
		}
		if len(out.Directors) == 0 {
			out.Directors = tx.Directors
		}
	}
	if out.Title == "" {
		out.Title = t.OriginalTitle
	}
	if out.PosterPath == "" {
		out.PosterPath = t.PosterPath
	}
	if out.BackdropPath == "" {
		out.BackdropPath = t.BackdropPath
	}
	if len(out.Directors) == 0 {
		out.Directors = t.Directors
	}
	return out
}

// NormalizeSearch prepares text for the search index and for queries:
// lower case and ё→е (so "елка" finds "Ёлки"). Diacritics are removed by the
// FTS tokenizer itself.
func NormalizeSearch(s string) string {
	s = strings.ToLower(s)
	return strings.NewReplacer("ё", "е").Replace(s)
}

const titleColumns = `t.id, COALESCE(t.public_id, ''), t.type, t.tmdb_id, t.original_title, t.original_language, t.release_date, t.year,
	t.runtime, t.poster_path, t.backdrop_path, t.vote_average, t.vote_count, t.directors, t.countries,
	t.created_at, t.refreshed_at`

func scanTitle(row interface{ Scan(...any) error }, extra ...any) (Title, error) {
	var t Title
	var year, runtime, votes sql.NullInt64
	var avg sql.NullFloat64
	var directors, countries, created, refreshed string
	dest := []any{&t.ID, &t.PublicID, &t.Type, &t.TMDBID, &t.OriginalTitle, &t.OriginalLanguage, &t.ReleaseDate, &year,
		&runtime, &t.PosterPath, &t.BackdropPath, &avg, &votes, &directors, &countries, &created, &refreshed}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Title{}, ErrNotFound
		}
		return Title{}, err
	}
	if year.Valid {
		v := int(year.Int64)
		t.Year = &v
	}
	if runtime.Valid {
		v := int(runtime.Int64)
		t.Runtime = &v
	}
	if votes.Valid {
		v := int(votes.Int64)
		t.VoteCount = &v
	}
	if avg.Valid {
		t.VoteAverage = &avg.Float64
	}
	if err := json.Unmarshal([]byte(directors), &t.Directors); err != nil {
		return Title{}, fmt.Errorf("title %d directors: %w", t.ID, err)
	}
	if err := json.Unmarshal([]byte(countries), &t.Countries); err != nil {
		return Title{}, fmt.Errorf("title %d countries: %w", t.ID, err)
	}
	var err error
	if t.CreatedAt, err = parseTime(created); err != nil {
		return Title{}, err
	}
	if t.RefreshedAt, err = parseTime(refreshed); err != nil {
		return Title{}, err
	}
	return t, nil
}

// loadTexts fills Texts for the given titles.
func (s *Store) loadTexts(ctx context.Context, titles []Title) error {
	if len(titles) == 0 {
		return nil
	}
	idx := make(map[int64]int, len(titles))
	args := make([]any, len(titles))
	marks := make([]string, len(titles))
	for i, t := range titles {
		idx[t.ID] = i
		titles[i].Texts = map[string]TitleText{}
		args[i] = t.ID
		marks[i] = "?"
	}
	rows, err := s.db.QueryContext(ctx, `SELECT title_id, lang, title, overview, genres, poster_path, backdrop_path, directors
		FROM title_texts WHERE title_id IN (`+strings.Join(marks, ",")+`)`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var lang, genres, directors string
		var tx TitleText
		if err := rows.Scan(&id, &lang, &tx.Title, &tx.Overview, &genres, &tx.PosterPath, &tx.BackdropPath, &directors); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(genres), &tx.Genres); err != nil {
			return fmt.Errorf("title %d genres: %w", id, err)
		}
		if err := json.Unmarshal([]byte(directors), &tx.Directors); err != nil {
			return fmt.Errorf("title %d directors: %w", id, err)
		}
		titles[idx[id]].Texts[lang] = tx
	}
	return rows.Err()
}

func jsonList(v []string) string {
	if v == nil {
		v = []string{}
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// UpsertTitle saves a work from TMDB (insert, or refresh if it exists) with
// its texts and search index entry, in one transaction.
func (s *Store) UpsertTitle(ctx context.Context, t Title, now time.Time) (Title, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Title{}, err
	}
	defer tx.Rollback()

	// The write comes first: a transaction that starts with a read would hold an
	// old snapshot, and its write would fail if another import committed
	// meanwhile (SQLITE_BUSY_SNAPSHOT). The public id is chosen after, under the
	// write lock, once per title (ON CONFLICT never changes it).
	var id int64
	var pid sql.NullString
	err = tx.QueryRowContext(ctx, `
		INSERT INTO titles (type, tmdb_id, original_title, original_language, release_date, year, runtime,
			poster_path, backdrop_path, vote_average, vote_count, directors, countries, created_at, refreshed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (type, tmdb_id) DO UPDATE SET
			original_title = excluded.original_title, original_language = excluded.original_language,
			release_date = excluded.release_date, year = excluded.year, runtime = excluded.runtime,
			poster_path = excluded.poster_path, backdrop_path = excluded.backdrop_path,
			vote_average = excluded.vote_average, vote_count = excluded.vote_count,
			directors = excluded.directors, countries = excluded.countries, refreshed_at = excluded.refreshed_at
		RETURNING id, public_id`,
		t.Type, t.TMDBID, t.OriginalTitle, t.OriginalLanguage, t.ReleaseDate, t.Year, t.Runtime,
		t.PosterPath, t.BackdropPath, t.VoteAverage, t.VoteCount, jsonList(t.Directors), jsonList(t.Countries),
		formatTime(now), formatTime(now)).Scan(&id, &pid)
	if err != nil {
		return Title{}, fmt.Errorf("upsert title: %w", err)
	}
	// A new title, or one that somehow has none yet (written by an older version).
	if !pid.Valid {
		p, err := freePublicID(ctx, tx, t.Type, t.TMDBID)
		if err != nil {
			return Title{}, fmt.Errorf("public id: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE titles SET public_id = ? WHERE id = ?`, p, id); err != nil {
			return Title{}, fmt.Errorf("public id: %w", err)
		}
	}

	names := []string{t.OriginalTitle}
	for lang, text := range t.Texts {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO title_texts (title_id, lang, title, overview, genres, poster_path, backdrop_path, directors)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (title_id, lang) DO UPDATE SET title = excluded.title, overview = excluded.overview,
				genres = excluded.genres, poster_path = excluded.poster_path, backdrop_path = excluded.backdrop_path,
				directors = excluded.directors`,
			id, lang, text.Title, text.Overview, jsonList(text.Genres), text.PosterPath, text.BackdropPath, jsonList(text.Directors)); err != nil {
			return Title{}, fmt.Errorf("upsert title text: %w", err)
		}
		names = append(names, text.Title)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM titles_fts WHERE rowid = ?`, id); err != nil {
		return Title{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO titles_fts (rowid, names) VALUES (?, ?)`,
		id, NormalizeSearch(strings.Join(names, " \n "))); err != nil {
		return Title{}, fmt.Errorf("index title: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Title{}, err
	}
	return s.TitleByID(ctx, id)
}

// TitleByID loads a work with its texts.
func (s *Store) TitleByID(ctx context.Context, id int64) (Title, error) {
	t, err := scanTitle(s.db.QueryRowContext(ctx, `SELECT `+titleColumns+` FROM titles t WHERE t.id = ?`, id))
	if err != nil {
		return Title{}, err
	}
	ts := []Title{t}
	err = s.loadTexts(ctx, ts)
	return ts[0], err
}

// TitleByPublicID loads a work by its public id (the one addresses use).
func (s *Store) TitleByPublicID(ctx context.Context, publicID string) (Title, error) {
	t, err := scanTitle(s.db.QueryRowContext(ctx, `SELECT `+titleColumns+` FROM titles t WHERE t.public_id = ?`, publicID))
	if err != nil {
		return Title{}, err
	}
	ts := []Title{t}
	err = s.loadTexts(ctx, ts)
	return ts[0], err
}

// TitleByTMDB loads a work by its TMDB id.
func (s *Store) TitleByTMDB(ctx context.Context, typ string, tmdbID int) (Title, error) {
	t, err := scanTitle(s.db.QueryRowContext(ctx, `SELECT `+titleColumns+` FROM titles t WHERE t.type = ? AND t.tmdb_id = ?`, typ, tmdbID))
	if err != nil {
		return Title{}, err
	}
	ts := []Title{t}
	err = s.loadTexts(ctx, ts)
	return ts[0], err
}

// SearchHit is a catalog match; Status is the searching user's status, or "".
type SearchHit struct {
	Title
	Status string
}

// ftsQuery turns user input into an FTS5 query: every word must match the
// start of a word in a title ("интерст" finds "Интерстеллар").
func ftsQuery(q string) string {
	// NFC first: "e" + combining accent is one letter for the user, and the
	// tokenizer treats the accent as part of the word (marks are kept).
	words := strings.FieldsFunc(NormalizeSearch(norm.NFC.String(q)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r)
	})
	parts := make([]string, 0, len(words))
	for _, w := range words {
		parts = append(parts, `"`+strings.ReplaceAll(w, `"`, `""`)+`"*`)
	}
	return strings.Join(parts, " ")
}

// SearchTitles finds works in the catalog by any of their titles. Works in the
// user's list come first.
func (s *Store) SearchTitles(ctx context.Context, userID int64, query string, limit int) ([]SearchHit, error) {
	q := ftsQuery(query)
	if q == "" {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+titleColumns+`, COALESCE(e.status, '')
		FROM titles_fts f
		JOIN titles t ON t.id = f.rowid
		LEFT JOIN list_entries e ON e.title_id = t.id AND e.user_id = ?
		WHERE titles_fts MATCH ?
		ORDER BY e.status IS NULL, bm25(titles_fts), t.vote_count DESC
		LIMIT ?`, userID, q, limit)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	defer rows.Close()
	var hits []SearchHit
	for rows.Next() {
		var h SearchHit
		t, err := scanTitle(rows, &h.Status)
		if err != nil {
			return nil, err
		}
		h.Title = t
		hits = append(hits, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	titles := make([]Title, len(hits))
	for i := range hits {
		titles[i] = hits[i].Title
	}
	if err := s.loadTexts(ctx, titles); err != nil {
		return nil, err
	}
	if err := s.ApplyPosterChoices(ctx, userID, titles); err != nil {
		return nil, err
	}
	for i := range hits {
		hits[i].Title = titles[i]
	}
	return hits, nil
}

// KnownTMDB tells, for TMDB ids, which are already in the catalog and the
// user's status for them.
type KnownTMDB struct {
	TitleID  int64
	PublicID string
	Status   string
}

// LookupTMDB returns catalog info for the given TMDB ids of one type.
func (s *Store) LookupTMDB(ctx context.Context, userID int64, typ string, tmdbIDs []int) (map[int]KnownTMDB, error) {
	out := map[int]KnownTMDB{}
	if len(tmdbIDs) == 0 {
		return out, nil
	}
	args := []any{userID, typ}
	marks := make([]string, len(tmdbIDs))
	for i, id := range tmdbIDs {
		args = append(args, id)
		marks[i] = "?"
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.tmdb_id, t.id, COALESCE(t.public_id, ''), COALESCE(e.status, '')
		FROM titles t LEFT JOIN list_entries e ON e.title_id = t.id AND e.user_id = ?
		WHERE t.type = ? AND t.tmdb_id IN (`+strings.Join(marks, ",")+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var tmdbID int
		var k KnownTMDB
		if err := rows.Scan(&tmdbID, &k.TitleID, &k.PublicID, &k.Status); err != nil {
			return nil, err
		}
		out[tmdbID] = k
	}
	return out, rows.Err()
}

// CatalogPage is one page of the whole catalog (the administrator's view):
// newest first, optionally narrowed by a title search. Total counts every
// match, not only this page. Nothing about lists or users is read.
func (s *Store) CatalogPage(ctx context.Context, query string, offset, limit int) (titles []Title, total int, err error) {
	from, args := `FROM titles t`, []any{}
	if strings.TrimSpace(query) != "" {
		q := ftsQuery(query)
		if q == "" {
			return nil, 0, nil
		}
		from, args = `FROM titles_fts f JOIN titles t ON t.id = f.rowid WHERE titles_fts MATCH ?`, []any{q}
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) `+from, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("catalog count: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+titleColumns+` `+from+` ORDER BY t.created_at DESC, t.id DESC LIMIT ? OFFSET ?`,
		append(args, limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("catalog page: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		t, err := scanTitle(rows)
		if err != nil {
			return nil, 0, err
		}
		titles = append(titles, t)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := s.loadTexts(ctx, titles); err != nil {
		return nil, 0, err
	}
	return titles, total, nil
}
