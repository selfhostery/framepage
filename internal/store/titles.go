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

	"framepage/internal/publicid"
)

// TitleTypeMovie is a movie (TitleTypeSeries, in series.go, a TV series).
const TitleTypeMovie = "movie"

// Title is a movie, a series, a book or a manga in the shared catalog.
type Title struct {
	ID               int64
	PublicID         string // the id addresses use (internal/publicid)
	Type             string
	TMDBID           int // movies and series; 0 for a book or a manga
	OpenLibraryID    int // books: the number of the Open Library work; 0 otherwise
	AniListID        int // manga: its id on AniList; 0 otherwise
	OriginalTitle    string
	OriginalLanguage string
	ReleaseDate      string // YYYY-MM-DD or ""
	Year             *int
	Runtime          *int // minutes
	PosterPath       string
	BackdropPath     string
	VoteAverage      *float64
	VoteCount        *int
	Countries        []string // ISO 3166-1 codes
	IMDbID           *string  // "tt…", nil when unknown
	// The facts shown beside the movie (see SaveFacts). FactsChecked is false
	// until the movie was fetched with them.
	Budget, Revenue *int64 // US dollars, nil when unknown
	Companies       []string
	Releases        map[string]Release // by country code
	FactsChecked    bool
	// Videos are saved with the movie (replacing the stored ones) only when
	// VideosChecked is true: the movie was fetched with them. Reading a title
	// never fills them (VideosOf does).
	Videos        []Video
	VideosChecked bool
	// Series is saved with a series (its facts, seasons and episodes) when it
	// is not nil. Reading a title never fills it (SeriesInfoOf, SeasonsOf and
	// EpisodesOf do).
	Series *SeriesInput
	// Book is saved with a book by SaveBook (its subjects and authors).
	// Reading a title never fills it (BookInfoOf and CreditsOf do).
	Book *BookInput
	// Manga is saved with a manga by SaveManga (what only a manga has and
	// its people). Reading a title never fills it (MangaInfoOf and CreditsOf do).
	Manga *MangaInput
	// Categories are the title's categories in the order of their type's set (store.CategoriesOf),
	// filled whenever a title is read; CategoriesManual is true when an
	// administrator set them by hand. Saving a title never takes them from
	// here: the rule sets them, SetCategories and ResetCategories change them.
	Categories       []string
	CategoriesManual bool
	CreatedAt        time.Time
	RefreshedAt      time.Time
	// RefreshDueAt is when the catalog refresh brings the title up to date
	// next (docs/catalog-refresh.md). Saving a title writes it as given and
	// clears RefreshError: the zero time means "due at once".
	RefreshDueAt time.Time
	// RefreshError is why the last refresh of this title failed ("" when it
	// worked, see RefreshNotFound), RefreshFailedAt when; only
	// RecordRefreshFailure sets them.
	RefreshError    string
	RefreshFailedAt *time.Time
	// Texts by language (Languages).
	Texts map[string]TitleText
	// PosterChoices (language → poster path) are the viewing user's own
	// posters, already applied to Texts. Only ApplyPosterChoices sets it.
	PosterChoices map[string]string
}

// Release is a movie's release in one country: either part may be empty.
type Release struct {
	Date          string `json:"date,omitempty"`          // YYYY-MM-DD
	Certification string `json:"certification,omitempty"` // the age rating, "16+", "PG-13"
}

// TitleText is the language-dependent part of a title. TMDB localizes not
// only titles but also people's names and the poster/backdrop it picks.
type TitleText struct {
	Title        string
	Overview     string
	Genres       []string
	PosterPath   string
	BackdropPath string
}

// Text returns everything language-dependent in lang. Missing pieces fall
// back in the order of TextLangs (English, then the other languages), then
// to the title-level values (original title, fallback poster/backdrop).
func (t Title) Text(lang string) TitleText {
	var out TitleText
	for _, l := range TextLangs(lang) {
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
	return out
}

// NormalizeSearch prepares text for the search index and for queries:
// lower case and ё→е (so "елка" finds "Ёлки"). Diacritics are removed by the
// FTS tokenizer itself.
func NormalizeSearch(s string) string {
	s = strings.ToLower(s)
	return strings.NewReplacer("ё", "е").Replace(s)
}

const titleColumns = `t.id, COALESCE(t.public_id, ''), t.type, COALESCE(t.tmdb_id, 0), COALESCE(t.openlibrary_id, 0), COALESCE(t.anilist_id, 0), t.original_title, t.original_language, t.release_date, t.year,
	t.runtime, t.poster_path, t.backdrop_path, t.vote_average, t.vote_count, t.countries,
	t.created_at, t.refreshed_at, t.imdb_id,
	t.budget, t.revenue, t.companies, t.releases, t.facts_checked_at, t.categories_set_at IS NOT NULL,
	t.refresh_due_at, t.refresh_error, t.refresh_failed_at`

func scanTitle(row interface{ Scan(...any) error }, extra ...any) (Title, error) {
	var t Title
	var year, runtime, votes sql.NullInt64
	var avg sql.NullFloat64
	var countries, created, refreshed string
	var imdb sql.NullString
	var budget, revenue sql.NullInt64
	var companies, releases string
	var factsAt sql.NullString
	var due string
	var failedAt sql.NullString
	dest := []any{&t.ID, &t.PublicID, &t.Type, &t.TMDBID, &t.OpenLibraryID, &t.AniListID, &t.OriginalTitle, &t.OriginalLanguage, &t.ReleaseDate, &year,
		&runtime, &t.PosterPath, &t.BackdropPath, &avg, &votes, &countries, &created, &refreshed, &imdb,
		&budget, &revenue, &companies, &releases, &factsAt, &t.CategoriesManual,
		&due, &t.RefreshError, &failedAt}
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
	if imdb.Valid && imdb.String != "" {
		t.IMDbID = &imdb.String
	}
	if err := json.Unmarshal([]byte(countries), &t.Countries); err != nil {
		return Title{}, fmt.Errorf("title %d countries: %w", t.ID, err)
	}
	if budget.Valid {
		t.Budget = &budget.Int64
	}
	if revenue.Valid {
		t.Revenue = &revenue.Int64
	}
	t.FactsChecked = factsAt.Valid
	if err := json.Unmarshal([]byte(companies), &t.Companies); err != nil {
		return Title{}, fmt.Errorf("title %d companies: %w", t.ID, err)
	}
	if err := json.Unmarshal([]byte(releases), &t.Releases); err != nil {
		return Title{}, fmt.Errorf("title %d releases: %w", t.ID, err)
	}
	var err error
	if t.CreatedAt, err = parseTime(created); err != nil {
		return Title{}, err
	}
	if t.RefreshedAt, err = parseTime(refreshed); err != nil {
		return Title{}, err
	}
	if due != "" { // '' (the column's default) = due at once
		if t.RefreshDueAt, err = parseTime(due); err != nil {
			return Title{}, err
		}
	}
	if failedAt.Valid {
		at, err := parseTime(failedAt.String)
		if err != nil {
			return Title{}, err
		}
		t.RefreshFailedAt = &at
	}
	return t, nil
}

// loadTexts fills Texts (and Categories) for the given titles.
func (s *Store) loadTexts(ctx context.Context, titles []Title) error {
	if len(titles) == 0 {
		return nil
	}
	if err := s.loadCategories(ctx, titles); err != nil {
		return err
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
	rows, err := s.db.QueryContext(ctx, `SELECT title_id, lang, title, overview, genres, poster_path, backdrop_path
		FROM title_texts WHERE title_id IN (`+strings.Join(marks, ",")+`)`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var lang, genres string
		var tx TitleText
		if err := rows.Scan(&id, &lang, &tx.Title, &tx.Overview, &genres, &tx.PosterPath, &tx.BackdropPath); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(genres), &tx.Genres); err != nil {
			return fmt.Errorf("title %d genres: %w", id, err)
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

func jsonReleases(v map[string]Release) string {
	if v == nil {
		v = map[string]Release{}
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// Facts are the fields that come with a movie's TMDB details (see Title).
type Facts struct {
	Budget, Revenue *int64
	Companies       []string
	Releases        map[string]Release
}

// titlePublicID is the public id of a TMDB title (see internal/publicid).
func titlePublicID(typ string, tmdbID int) string {
	return publicid.MustFor(publicid.Kind{Source: "tmdb", Type: typ}, tmdbID)
}

// UpsertTitle saves a title from TMDB (insert, or refresh if it exists) with
// its texts and search index entry, in one transaction. Its credits stay as
// they are; ImportTitle replaces them too.
func (s *Store) UpsertTitle(ctx context.Context, t Title, now time.Time) (Title, error) {
	return s.upsertTitle(ctx, t, nil, now)
}

// ImportTitle is UpsertTitle plus the movie's credits, replaced as a whole in
// the same transaction (an empty, non-nil list removes them all).
func (s *Store) ImportTitle(ctx context.Context, t Title, credits []CreditInput, now time.Time) (Title, error) {
	if credits == nil {
		credits = []CreditInput{}
	}
	return s.upsertTitle(ctx, t, credits, now)
}

// upsertTitle: credits == nil leaves the movie's credits alone.
func (s *Store) upsertTitle(ctx context.Context, t Title, credits []CreditInput, now time.Time) (Title, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Title{}, err
	}
	defer tx.Rollback()

	// The write comes first: a transaction that starts with a read would hold an
	// old snapshot, and its write would fail if another import committed
	// meanwhile (SQLITE_BUSY_SNAPSHOT). The public id is derived from the TMDB
	// id, so it is written with the row and never changes.
	var factsAt any // NULL: the facts were not fetched, the stored ones stay
	if t.FactsChecked {
		factsAt = formatTime(now)
	}
	var id int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO titles (public_id, type, tmdb_id, original_title, original_language, release_date, year, runtime,
			poster_path, backdrop_path, vote_average, vote_count, countries, created_at, refreshed_at, imdb_id,
			budget, revenue, companies, releases, facts_checked_at, refresh_due_at, refresh_error, refresh_failed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', NULL)
		ON CONFLICT (type, tmdb_id) DO UPDATE SET
			original_title = excluded.original_title, original_language = excluded.original_language,
			release_date = excluded.release_date, year = excluded.year, runtime = excluded.runtime,
			poster_path = excluded.poster_path, backdrop_path = excluded.backdrop_path,
			vote_average = excluded.vote_average, vote_count = excluded.vote_count,
			countries = excluded.countries, refreshed_at = excluded.refreshed_at,
			imdb_id = COALESCE(excluded.imdb_id, titles.imdb_id),
			budget = CASE WHEN excluded.facts_checked_at IS NULL THEN titles.budget ELSE excluded.budget END,
			revenue = CASE WHEN excluded.facts_checked_at IS NULL THEN titles.revenue ELSE excluded.revenue END,
			companies = CASE WHEN excluded.facts_checked_at IS NULL THEN titles.companies ELSE excluded.companies END,
			releases = CASE WHEN excluded.facts_checked_at IS NULL THEN titles.releases ELSE excluded.releases END,
			facts_checked_at = COALESCE(excluded.facts_checked_at, titles.facts_checked_at),
			refresh_due_at = excluded.refresh_due_at, refresh_error = '', refresh_failed_at = NULL
		RETURNING id`,
		titlePublicID(t.Type, t.TMDBID), t.Type, t.TMDBID, t.OriginalTitle, t.OriginalLanguage, t.ReleaseDate, t.Year, t.Runtime,
		t.PosterPath, t.BackdropPath, t.VoteAverage, t.VoteCount, jsonList(t.Countries),
		formatTime(now), formatTime(now), t.IMDbID,
		t.Budget, t.Revenue, jsonList(t.Companies), jsonReleases(t.Releases), factsAt, formatTime(t.RefreshDueAt)).Scan(&id)
	if err != nil {
		return Title{}, fmt.Errorf("upsert title: %w", err)
	}

	names := []string{t.OriginalTitle}
	for lang, text := range t.Texts {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO title_texts (title_id, lang, title, overview, genres, poster_path, backdrop_path)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (title_id, lang) DO UPDATE SET title = excluded.title, overview = excluded.overview,
				genres = excluded.genres, poster_path = excluded.poster_path, backdrop_path = excluded.backdrop_path`,
			id, lang, text.Title, text.Overview, jsonList(text.Genres), text.PosterPath, text.BackdropPath); err != nil {
			return Title{}, fmt.Errorf("upsert title text: %w", err)
		}
		names = append(names, text.Title)
	}
	if err := applyAutoCategories(ctx, tx, id); err != nil {
		return Title{}, err
	}
	people := importedPeople{}
	if credits != nil {
		if err := replaceCredits(ctx, tx, id, credits, now, people); err != nil {
			return Title{}, err
		}
	}
	if t.VideosChecked {
		if err := replaceVideos(ctx, tx, id, t.Videos, now); err != nil {
			return Title{}, err
		}
	}
	if t.Series != nil {
		if err := saveSeries(ctx, tx, id, *t.Series, now, people); err != nil {
			return Title{}, err
		}
	}
	// A title is found by its own names only: a director's name finds the person.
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

// TitleByID loads a title with its texts.
func (s *Store) TitleByID(ctx context.Context, id int64) (Title, error) {
	t, err := scanTitle(s.db.QueryRowContext(ctx, `SELECT `+titleColumns+` FROM titles t WHERE t.id = ?`, id))
	if err != nil {
		return Title{}, err
	}
	ts := []Title{t}
	err = s.loadTexts(ctx, ts)
	return ts[0], err
}

// TitleByPublicID loads a title by its public id (the one addresses use).
func (s *Store) TitleByPublicID(ctx context.Context, publicID string) (Title, error) {
	t, err := scanTitle(s.db.QueryRowContext(ctx, `SELECT `+titleColumns+` FROM titles t WHERE t.public_id = ?`, publicID))
	if err != nil {
		return Title{}, err
	}
	ts := []Title{t}
	err = s.loadTexts(ctx, ts)
	return ts[0], err
}

// TitleByTMDB loads a title by its TMDB id.
func (s *Store) TitleByTMDB(ctx context.Context, typ string, tmdbID int) (Title, error) {
	t, err := scanTitle(s.db.QueryRowContext(ctx, `SELECT `+titleColumns+` FROM titles t WHERE t.type = ? AND t.tmdb_id = ?`, typ, tmdbID))
	if err != nil {
		return Title{}, err
	}
	ts := []Title{t}
	err = s.loadTexts(ctx, ts)
	return ts[0], err
}

// SearchHit is a catalog match; Entry is the searching user's entry, nil if the
// movie is not in their library.
type SearchHit struct {
	Title
	Entry *LibraryEntry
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

// SearchTitles finds titles of the type in the catalog by any of their names
// (typ "": every type). Titles in the user's library come first.
func (s *Store) SearchTitles(ctx context.Context, accountID int64, query string, limit int, typ string) ([]SearchHit, error) {
	q := ftsQuery(query)
	if q == "" {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+titleColumns+`, `+optEntryColumns+`
		FROM titles_fts f
		JOIN titles t ON t.id = f.rowid
		LEFT JOIN library_entries e ON e.title_id = t.id AND e.account_id = ?
		WHERE titles_fts MATCH ? AND (? = '' OR t.type = ?)
		ORDER BY e.status IS NULL, bm25(titles_fts), t.vote_count DESC
		LIMIT ?`, accountID, q, typ, typ, limit)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	defer rows.Close()
	var hits []SearchHit
	for rows.Next() {
		var h SearchHit
		var ne nullLibraryEntry
		t, err := scanTitle(rows, ne.dest()...)
		if err != nil {
			return nil, err
		}
		h.Title = t
		if h.Entry, err = ne.entry(accountID, t.ID); err != nil {
			return nil, err
		}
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
	if err := s.ApplyPosterChoices(ctx, accountID, titles); err != nil {
		return nil, err
	}
	for i := range hits {
		hits[i].Title = titles[i]
	}
	return hits, nil
}

// KnownTMDB tells, for TMDB ids, which are already in the catalog and the
// user's entry for them (nil if not in their library).
type KnownTMDB struct {
	TitleID  int64
	PublicID string
	Entry    *LibraryEntry
}

// LookupTMDB returns catalog info for the given TMDB ids of one type.
func (s *Store) LookupTMDB(ctx context.Context, accountID int64, typ string, tmdbIDs []int) (map[int]KnownTMDB, error) {
	out := map[int]KnownTMDB{}
	if len(tmdbIDs) == 0 {
		return out, nil
	}
	args := []any{accountID, typ}
	marks := make([]string, len(tmdbIDs))
	for i, id := range tmdbIDs {
		args = append(args, id)
		marks[i] = "?"
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.tmdb_id, t.id, COALESCE(t.public_id, ''), `+optEntryColumns+`
		FROM titles t LEFT JOIN library_entries e ON e.title_id = t.id AND e.account_id = ?
		WHERE t.type = ? AND t.tmdb_id IN (`+strings.Join(marks, ",")+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var tmdbID int
		var k KnownTMDB
		var ne nullLibraryEntry
		if err := rows.Scan(append([]any{&tmdbID, &k.TitleID, &k.PublicID}, ne.dest()...)...); err != nil {
			return nil, err
		}
		var err error
		if k.Entry, err = ne.entry(accountID, k.TitleID); err != nil {
			return nil, err
		}
		out[tmdbID] = k
	}
	return out, rows.Err()
}

// CatalogPage is one page of the catalog's titles of one type (the
// administrator's view): newest first, optionally narrowed by a title search.
// A category ("" = any) keeps only the titles of that category. Total counts every
// match, not only this page. Nothing about lists or users is read.
func (s *Store) CatalogPage(ctx context.Context, typ, category, query string, offset, limit int) (titles []Title, total int, err error) {
	from, args := `FROM titles t WHERE t.type = ?`, []any{typ}
	if strings.TrimSpace(query) != "" {
		q := ftsQuery(query)
		if q == "" {
			return nil, 0, nil
		}
		from, args = `FROM titles_fts f JOIN titles t ON t.id = f.rowid WHERE titles_fts MATCH ? AND t.type = ?`, []any{q, typ}
	}
	if category != "" {
		from += ` AND EXISTS (SELECT 1 FROM title_categories k WHERE k.title_id = t.id AND k.category = ?)`
		args = append(args, category)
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
