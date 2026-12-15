package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"modernc.org/sqlite"

	"framepage/internal/publicid"
)

// TitleCredit is one line of a person's filmography snapshot: a movie or a
// series TMDB lists for them and what they did on it. The title may not be in
// the catalog.
type TitleCredit struct {
	Type          string `json:"type"` // TitleTypeMovie or TitleTypeSeries
	TMDBID        int    `json:"tmdbId"`
	Title         string `json:"title"`
	OriginalTitle string `json:"originalTitle"`
	ReleaseDate   string `json:"releaseDate"` // YYYY-MM-DD (a series' first air date), "" when unknown
	PosterPath    string `json:"posterPath"`
	Kind          string `json:"kind"` // CreditCast or CreditCrew
	Department    string `json:"department"`
	Job           string `json:"job"`
	Character     string `json:"character"`          // cast only
	Episodes      *int   `json:"episodes,omitempty"` // series only: how many episodes, as TMDB counts them
}

// PersonText is a person's name and biography in one language.
type PersonText struct {
	Name      string
	Biography string
}

// PersonDetails is what the first open of a person's page brings from TMDB:
// the language-neutral facts, the texts and the filmography per language.
type PersonDetails struct {
	TMDBID       int
	ProfilePath  string
	KnownFor     string
	Birthday     string
	Deathday     string
	PlaceOfBirth string
	IMDbID       string
	WikidataID   string // ties the person to an author from Open Library
	Texts        map[string]PersonText
	Filmography  map[string][]TitleCredit
}

// Person is a person of the catalog with everything their page needs.
type Person struct {
	ID            int64
	PublicID      string
	TMDBID        int // 0 for an author TMDB doesn't know
	OpenLibraryID int // 0 for a person who is no author on Open Library
	AniListID     int // 0 for a person who is not on AniList (no manga)
	WikidataID    string
	ProfilePath   string
	KnownFor      string
	Birthday      string
	Deathday      string
	PlaceOfBirth  string
	IMDbID        string
	DetailsAt     *time.Time // nil until the page was first opened (TMDB's details)
	BooksAt       *time.Time // nil until an author's page was first opened (Open Library's details and books)
	MangaAt       *time.Time // nil until the page of a person from AniList was first opened (their details and manga)
	Texts         map[string]PersonText
	Filmography   map[string][]TitleCredit
	Books         []PersonBook  // an author's books from Open Library, nil when none were fetched
	Manga         []PersonManga // a person's manga from AniList, nil when none were fetched
}

// SavePerson stores a person's details, texts and filmography: the person is
// found by TMDB id (a movie's credits may have brought them already) and
// details_at is set, so later opens read the database. A photo, department,
// date or biography TMDB leaves out now does not wipe the one already known
// (an author's from Open Library, say). An author from Open Library with the
// person's Wikidata or IMDb id becomes one person with them.
func (s *Store) SavePerson(ctx context.Context, d PersonDetails, now time.Time) error {
	pub, ok := publicid.For(publicid.TMDBPerson, d.TMDBID)
	if !ok {
		return fmt.Errorf("person with TMDB id %d has no public id", d.TMDBID)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// The write comes first (see upsertTitle).
	var id int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO people (public_id, tmdb_id, profile_path, known_for, birthday, deathday, place_of_birth, imdb_id, wikidata_id, details_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (tmdb_id) DO UPDATE SET
			profile_path = CASE WHEN excluded.profile_path <> '' THEN excluded.profile_path ELSE people.profile_path END,
			known_for = CASE WHEN excluded.known_for <> '' THEN excluded.known_for ELSE people.known_for END,
			birthday = CASE WHEN excluded.birthday <> '' THEN excluded.birthday ELSE people.birthday END,
			deathday = CASE WHEN excluded.deathday <> '' THEN excluded.deathday ELSE people.deathday END,
			place_of_birth = excluded.place_of_birth,
			imdb_id = CASE WHEN excluded.imdb_id <> '' THEN excluded.imdb_id ELSE people.imdb_id END,
			wikidata_id = CASE WHEN excluded.wikidata_id <> '' THEN excluded.wikidata_id ELSE people.wikidata_id END,
			details_at = excluded.details_at
		RETURNING id`,
		pub, d.TMDBID, d.ProfilePath, d.KnownFor, d.Birthday, d.Deathday, d.PlaceOfBirth, d.IMDbID, d.WikidataID,
		formatTime(now), formatTime(now)).Scan(&id)
	if err != nil {
		return fmt.Errorf("save person: %w", err)
	}
	for lang, t := range d.Texts {
		// A language TMDB has no name for keeps the name a movie's credits gave.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO person_texts (person_id, lang, name, biography) VALUES (?, ?, ?, ?)
			ON CONFLICT (person_id, lang) DO UPDATE SET
				name = CASE WHEN excluded.name <> '' THEN excluded.name ELSE person_texts.name END,
				biography = CASE WHEN excluded.biography <> '' THEN excluded.biography ELSE person_texts.biography END`,
			id, lang, t.Name, t.Biography); err != nil {
			return fmt.Errorf("save person text: %w", err)
		}
	}
	for lang, items := range d.Filmography {
		if items == nil {
			items = []TitleCredit{}
		}
		raw, err := json.Marshal(items)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO person_filmography (person_id, lang, items, fetched_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (person_id, lang) DO UPDATE SET items = excluded.items, fetched_at = excluded.fetched_at`,
			id, lang, string(raw), formatTime(now)); err != nil {
			return fmt.Errorf("save filmography: %w", err)
		}
	}
	if err := linkAuthorOf(ctx, tx, id); err != nil {
		return fmt.Errorf("link person to author: %w", err)
	}
	return tx.Commit()
}

// PersonSeasons counts, per series (by TMDB id), the regular seasons a
// person acts in: in the season's cast or as a guest star of one of its
// episodes. Only series in the catalog are known.
func (s *Store) PersonSeasons(ctx context.Context, personID int64) (map[int]int, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.tmdb_id, COUNT(DISTINCT COALESCE(se.number, e.season_number))
		FROM credits c
		JOIN titles t ON t.id = c.title_id
		LEFT JOIN seasons se ON se.id = c.season_id
		LEFT JOIN episodes e ON e.id = c.episode_id
		WHERE c.person_id = ? AND c.kind = 'cast' AND t.type = 'series'
			AND (c.season_id IS NOT NULL OR c.episode_id IS NOT NULL)
			AND COALESCE(se.number, e.season_number) > 0
		GROUP BY t.tmdb_id`, personID)
	if err != nil {
		return nil, fmt.Errorf("person seasons: %w", err)
	}
	defer rows.Close()
	out := map[int]int{}
	for rows.Next() {
		var id, n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// PersonByPublicID loads a person with their texts, filmography and books;
// ErrNotFound when the catalog doesn't have them. A person is found by the
// source and the source's id their public id encodes, so a person who is on
// TMDB and an author on Open Library opens by either id (their stored public
// id is the one of the source that brought them first). DetailsAt is nil for
// a person who is in the catalog only from a movie's credits, BooksAt for an
// author known only from a book.
func (s *Store) PersonByPublicID(ctx context.Context, publicID string) (Person, error) {
	k, sourceID, ok := publicid.Parse(publicID)
	var where string
	switch {
	case ok && k == publicid.TMDBPerson:
		where = `tmdb_id = ?`
	case ok && k == publicid.OpenLibraryAuthor:
		where = `openlibrary_id = ?`
	case ok && k == publicid.AniListStaff:
		where = `anilist_id = ?`
	default:
		return Person{}, ErrNotFound
	}
	var p Person
	var details, books, manga sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT id, public_id, COALESCE(tmdb_id, 0), COALESCE(openlibrary_id, 0), COALESCE(anilist_id, 0), wikidata_id, profile_path, known_for,
			birthday, deathday, place_of_birth, imdb_id, details_at, books_at, manga_at
		FROM people WHERE `+where, sourceID).Scan(
		&p.ID, &p.PublicID, &p.TMDBID, &p.OpenLibraryID, &p.AniListID, &p.WikidataID, &p.ProfilePath, &p.KnownFor,
		&p.Birthday, &p.Deathday, &p.PlaceOfBirth, &p.IMDbID, &details, &books, &manga)
	if errors.Is(err, sql.ErrNoRows) {
		return Person{}, ErrNotFound
	}
	if err != nil {
		return Person{}, err
	}
	for _, f := range []struct {
		v   sql.NullString
		dst **time.Time
	}{{details, &p.DetailsAt}, {books, &p.BooksAt}, {manga, &p.MangaAt}} {
		if f.v.Valid {
			t, err := parseTime(f.v.String)
			if err != nil {
				return Person{}, fmt.Errorf("people times: %w", err)
			}
			*f.dst = &t
		}
	}
	var rawBooks string
	err = s.db.QueryRowContext(ctx, `SELECT items FROM person_books WHERE person_id = ?`, p.ID).Scan(&rawBooks)
	switch {
	case err == nil:
		p.Books = []PersonBook{}
		if err := json.Unmarshal([]byte(rawBooks), &p.Books); err != nil {
			return Person{}, fmt.Errorf("person_books.items: %w", err)
		}
	case !errors.Is(err, sql.ErrNoRows):
		return Person{}, err
	}
	var rawManga string
	err = s.db.QueryRowContext(ctx, `SELECT items FROM person_manga WHERE person_id = ?`, p.ID).Scan(&rawManga)
	switch {
	case err == nil:
		p.Manga = []PersonManga{}
		if err := json.Unmarshal([]byte(rawManga), &p.Manga); err != nil {
			return Person{}, fmt.Errorf("person_manga.items: %w", err)
		}
	case !errors.Is(err, sql.ErrNoRows):
		return Person{}, err
	}

	p.Texts = map[string]PersonText{}
	rows, err := s.db.QueryContext(ctx, `SELECT lang, name, biography FROM person_texts WHERE person_id = ?`, p.ID)
	if err != nil {
		return Person{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var lang string
		var t PersonText
		if err := rows.Scan(&lang, &t.Name, &t.Biography); err != nil {
			return Person{}, err
		}
		p.Texts[lang] = t
	}
	if err := rows.Err(); err != nil {
		return Person{}, err
	}

	p.Filmography = map[string][]TitleCredit{}
	frows, err := s.db.QueryContext(ctx, `SELECT lang, items FROM person_filmography WHERE person_id = ?`, p.ID)
	if err != nil {
		return Person{}, err
	}
	defer frows.Close()
	for frows.Next() {
		var lang, raw string
		if err := frows.Scan(&lang, &raw); err != nil {
			return Person{}, err
		}
		var items []TitleCredit
		if err := json.Unmarshal([]byte(raw), &items); err != nil {
			return Person{}, fmt.Errorf("person_filmography.items: %w", err)
		}
		p.Filmography[lang] = items
	}
	return p, frows.Err()
}

func init() {
	// fp_fold(text) is the text as the search sees it (lower case, ё→е): SQLite's
	// own LIKE and lower() fold only ASCII, and names come in Russian too.
	err := sqlite.RegisterDeterministicScalarFunction("fp_fold", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		s, _ := args[0].(string)
		return NormalizeSearch(s), nil
	})
	if err != nil {
		panic(err)
	}
}

// PersonRow is a person as the administrator's list shows them.
type PersonRow struct {
	PublicID    string
	ProfilePath string
	KnownFor    string
	Names       map[string]string // per language; a language without a name is absent
	Movies      int               // distinct catalog movies and series with a credit of theirs
	Books       int               // distinct catalog books they wrote
	Manga       int               // distinct catalog manga they made
	PageLoaded  bool              // the person's own page was opened (details_at, books_at or manga_at is set)
	CreatedAt   time.Time
}

// likeEscape makes s a literal LIKE pattern body (with ESCAPE '\').
func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// PeoplePage is one page of the whole people catalog (the administrator's
// view): newest first, optionally narrowed by a substring of a name in any
// language, case-insensitive. total counts every match; loaded counts people
// overall whose page was opened. The movies count and the names come in the
// same query as the page.
func (s *Store) PeoplePage(ctx context.Context, query string, offset, limit int) (people []PersonRow, total, loaded int, err error) {
	where, args := ``, []any{}
	if q := strings.TrimSpace(query); q != "" {
		where = ` WHERE EXISTS (SELECT 1 FROM person_texts x WHERE x.person_id = p.id AND fp_fold(x.name) LIKE ? ESCAPE '\')`
		args = append(args, "%"+likeEscape(NormalizeSearch(q))+"%")
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM people p`+where, args...).Scan(&total); err != nil {
		return nil, 0, 0, fmt.Errorf("people count: %w", err)
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM people WHERE details_at IS NOT NULL OR books_at IS NOT NULL OR manga_at IS NOT NULL`).Scan(&loaded); err != nil {
		return nil, 0, 0, fmt.Errorf("people loaded count: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.public_id, p.profile_path, p.known_for, p.details_at IS NOT NULL OR p.books_at IS NOT NULL OR p.manga_at IS NOT NULL, p.created_at,
			(SELECT COUNT(DISTINCT c.title_id) FROM credits c JOIN titles t ON t.id = c.title_id WHERE c.person_id = p.id AND t.type IN ('movie', 'series')),
			(SELECT COUNT(DISTINCT c.title_id) FROM credits c JOIN titles t ON t.id = c.title_id WHERE c.person_id = p.id AND t.type = 'book'),
			(SELECT COUNT(DISTINCT c.title_id) FROM credits c JOIN titles t ON t.id = c.title_id WHERE c.person_id = p.id AND t.type = 'manga'),
			COALESCE((SELECT name FROM person_texts WHERE person_id = p.id AND lang = 'ru'), ''),
			COALESCE((SELECT name FROM person_texts WHERE person_id = p.id AND lang = 'en'), '')
		FROM people p`+where+` ORDER BY p.created_at DESC, p.id DESC LIMIT ? OFFSET ?`,
		append(args, limit, offset)...)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("people page: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var p PersonRow
		var created, ru, en string
		if err := rows.Scan(&p.PublicID, &p.ProfilePath, &p.KnownFor, &p.PageLoaded, &created, &p.Movies, &p.Books, &p.Manga, &ru, &en); err != nil {
			return nil, 0, 0, err
		}
		if p.CreatedAt, err = parseTime(created); err != nil {
			return nil, 0, 0, fmt.Errorf("people.created_at: %w", err)
		}
		p.Names = map[string]string{}
		for lang, name := range map[string]string{"ru": ru, "en": en} {
			if name != "" {
				p.Names[lang] = name
			}
		}
		people = append(people, p)
	}
	return people, total, loaded, rows.Err()
}
