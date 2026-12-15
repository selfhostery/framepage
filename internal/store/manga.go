package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"framepage/internal/publicid"
)

// TitleTypeManga is a manga (or manhwa, manhua, …): a manga on AniList
// (docs/manga.md).
const TitleTypeManga = "manga"

// A manga's makers: crew with one of these jobs, in AniList's order. Story
// is the department Writing, Art the department Art; one person who does
// both has one credit, Story & Art.
const (
	MangaJobStory    = "Story"
	MangaJobArt      = "Art"
	MangaJobStoryArt = "Story & Art"
	DepartmentArt    = "Art"
)

// MangaJobs are the jobs of a manga's makers.
var MangaJobs = []string{MangaJobStory, MangaJobArt, MangaJobStoryArt}

// MangaInfo is what only a manga has, as stored.
type MangaInfo struct {
	Format      string // "manga" or "one_shot"
	Publication string // "finished", "releasing", "not_yet_released", "cancelled", "hiatus" or ""
	Chapters    *int
	Volumes     *int
	Romaji      string
	English     string
	Native      string
	EndYear     *int
	Genres      []string
	Tags        []string // the best fitting first, without spoilers
	Popularity  int      // AniList's count of users who have it on a list
}

// MangaInput is what only a manga has, saved with it by SaveManga.
type MangaInput struct {
	MangaInfo
	Creators []CreatorInput // in AniList's order
}

// CreatorInput is a manga's author or artist as AniList gives them.
type CreatorInput struct {
	AniListID int
	Name      string
	PhotoPath string // "/alstaff-….jpg", "" when AniList has none
	Job       string // MangaJobStory, MangaJobArt or MangaJobStoryArt
}

func mangaPublicID(aniListID int) (string, error) {
	pub, ok := publicid.For(publicid.AniListManga, aniListID)
	if !ok {
		return "", fmt.Errorf("manga with AniList id %d has no public id", aniListID)
	}
	return pub, nil
}

func optInt(v *int) any {
	if v == nil {
		return nil
	}
	return *v
}

// SaveManga saves a manga from AniList (insert, or refresh if it exists)
// with its texts, what only a manga has, its makers and its search index
// entry, in one transaction. t.Manga must be set; the makers replace the
// manga's credits.
func (s *Store) SaveManga(ctx context.Context, t Title, now time.Time) (Title, error) {
	if t.Manga == nil {
		return Title{}, errors.New("save manga: no manga data")
	}
	pub, err := mangaPublicID(t.AniListID)
	if err != nil {
		return Title{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Title{}, err
	}
	defer tx.Rollback()

	// The write comes first (see upsertTitle).
	var id int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO titles (public_id, type, anilist_id, original_title, release_date, year, poster_path, countries,
			created_at, refreshed_at, refresh_due_at, refresh_error, refresh_failed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', NULL)
		ON CONFLICT (type, anilist_id) DO UPDATE SET
			original_title = excluded.original_title, release_date = excluded.release_date, year = excluded.year,
			poster_path = excluded.poster_path, countries = excluded.countries,
			refreshed_at = excluded.refreshed_at, refresh_due_at = excluded.refresh_due_at,
			refresh_error = '', refresh_failed_at = NULL
		RETURNING id`,
		pub, TitleTypeManga, t.AniListID, t.OriginalTitle, t.ReleaseDate, optInt(t.Year), t.PosterPath, jsonList(t.Countries),
		formatTime(now), formatTime(now), formatTime(t.RefreshDueAt)).Scan(&id)
	if err != nil {
		return Title{}, fmt.Errorf("save manga: %w", err)
	}
	// AniList has English and the original only: one language, the others
	// fall back to it (Title.Text).
	if _, err := tx.ExecContext(ctx, `DELETE FROM title_texts WHERE title_id = ?`, id); err != nil {
		return Title{}, err
	}
	for lang, text := range t.Texts {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO title_texts (title_id, lang, title, overview, genres, poster_path, backdrop_path)
			VALUES (?, ?, ?, ?, '[]', ?, '')`, id, lang, text.Title, text.Overview, text.PosterPath); err != nil {
			return Title{}, fmt.Errorf("save manga text: %w", err)
		}
	}
	m := t.Manga.MangaInfo
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO manga (title_id, format, publication, chapters, volumes, title_romaji, title_english, title_native,
			end_year, genres, tags, popularity)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (title_id) DO UPDATE SET
			format = excluded.format, publication = excluded.publication, chapters = excluded.chapters,
			volumes = excluded.volumes, title_romaji = excluded.title_romaji, title_english = excluded.title_english,
			title_native = excluded.title_native, end_year = excluded.end_year, genres = excluded.genres,
			tags = excluded.tags, popularity = excluded.popularity`,
		id, m.Format, m.Publication, optInt(m.Chapters), optInt(m.Volumes), m.Romaji, m.English, m.Native,
		optInt(m.EndYear), jsonList(m.Genres), jsonList(m.Tags), m.Popularity); err != nil {
		return Title{}, fmt.Errorf("save manga info: %w", err)
	}
	if err := applyAutoCategories(ctx, tx, id); err != nil {
		return Title{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM credits WHERE title_id = ?`, id); err != nil {
		return Title{}, fmt.Errorf("delete credits: %w", err)
	}
	for i, c := range t.Manga.Creators {
		pid, err := upsertStaff(ctx, tx, c, now)
		if err != nil {
			return Title{}, err
		}
		dept := AuthorDepartment
		if c.Job == MangaJobArt {
			dept = DepartmentArt
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO credits (title_id, person_id, kind, department, job, position) VALUES (?, ?, ?, ?, ?, ?)`,
			id, pid, CreditCrew, dept, c.Job, i); err != nil {
			return Title{}, fmt.Errorf("insert manga maker: %w", err)
		}
	}
	// A manga is found by its names (English, romaji and the original):
	// its makers' names find the person.
	names := []string{t.OriginalTitle, m.Romaji, m.English, m.Native}
	for _, text := range t.Texts {
		names = append(names, text.Title)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM titles_fts WHERE rowid = ?`, id); err != nil {
		return Title{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO titles_fts (rowid, names) VALUES (?, ?)`,
		id, NormalizeSearch(strings.Join(names, " \n "))); err != nil {
		return Title{}, fmt.Errorf("index manga: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Title{}, err
	}
	return s.TitleByID(ctx, id)
}

// TitleByAniList loads a manga by its AniList id.
func (s *Store) TitleByAniList(ctx context.Context, aniListID int) (Title, error) {
	t, err := scanTitle(s.db.QueryRowContext(ctx, `SELECT `+titleColumns+` FROM titles t WHERE t.type = ? AND t.anilist_id = ?`,
		TitleTypeManga, aniListID))
	if err != nil {
		return Title{}, err
	}
	ts := []Title{t}
	err = s.loadTexts(ctx, ts)
	return ts[0], err
}

// MangaInfoOf returns what only a manga has; ErrNotFound for a title that isn't one.
func (s *Store) MangaInfoOf(ctx context.Context, titleID int64) (MangaInfo, error) {
	all, err := s.MangaInfos(ctx, []int64{titleID})
	if err != nil {
		return MangaInfo{}, err
	}
	m, ok := all[titleID]
	if !ok {
		return MangaInfo{}, ErrNotFound
	}
	return m, nil
}

// MangaInfos returns what only a manga has for the given titles, by title
// id; titles that aren't manga are left out.
func (s *Store) MangaInfos(ctx context.Context, titleIDs []int64) (map[int64]MangaInfo, error) {
	out := map[int64]MangaInfo{}
	if len(titleIDs) == 0 {
		return out, nil
	}
	args := make([]any, len(titleIDs))
	marks := make([]string, len(titleIDs))
	for i, id := range titleIDs {
		args[i] = id
		marks[i] = "?"
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT title_id, format, publication, chapters, volumes, title_romaji, title_english, title_native, end_year,
			genres, tags, popularity
		FROM manga WHERE title_id IN (`+strings.Join(marks, ",")+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("manga info: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var m MangaInfo
		var chapters, volumes, endYear sql.NullInt64
		var genres, tags string
		if err := rows.Scan(&id, &m.Format, &m.Publication, &chapters, &volumes, &m.Romaji, &m.English, &m.Native, &endYear,
			&genres, &tags, &m.Popularity); err != nil {
			return nil, err
		}
		m.Chapters, m.Volumes, m.EndYear = intOf(chapters), intOf(volumes), intOf(endYear)
		if err := json.Unmarshal([]byte(genres), &m.Genres); err != nil {
			return nil, fmt.Errorf("manga.genres: %w", err)
		}
		if err := json.Unmarshal([]byte(tags), &m.Tags); err != nil {
			return nil, fmt.Errorf("manga.tags: %w", err)
		}
		out[id] = m
	}
	return out, rows.Err()
}

func intOf(v sql.NullInt64) *int {
	if !v.Valid {
		return nil
	}
	i := int(v.Int64)
	return &i
}

// LookupAniList returns catalog info for the given AniList ids: which are
// manga of the catalog, and the user's entry for them.
func (s *Store) LookupAniList(ctx context.Context, accountID int64, ids []int) (map[int]KnownTMDB, error) {
	out := map[int]KnownTMDB{}
	if len(ids) == 0 {
		return out, nil
	}
	args := []any{accountID, TitleTypeManga}
	marks := make([]string, len(ids))
	for i, id := range ids {
		args = append(args, id)
		marks[i] = "?"
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.anilist_id, t.id, COALESCE(t.public_id, ''), `+optEntryColumns+`
		FROM titles t LEFT JOIN library_entries e ON e.title_id = t.id AND e.account_id = ?
		WHERE t.type = ? AND t.anilist_id IN (`+strings.Join(marks, ",")+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var alID int
		var k KnownTMDB
		var ne nullLibraryEntry
		if err := rows.Scan(append([]any{&alID, &k.TitleID, &k.PublicID}, ne.dest()...)...); err != nil {
			return nil, err
		}
		var err error
		if k.Entry, err = ne.entry(accountID, k.TitleID); err != nil {
			return nil, err
		}
		out[alID] = k
	}
	return out, rows.Err()
}

// MangaCreators returns the names of manga's makers (by title id), in
// every language, in AniList's order: for lists that show a manga with its
// makers.
func (s *Store) MangaCreators(ctx context.Context, titleIDs []int64) (map[int64][]map[string]string, error) {
	return s.makersOf(ctx, titleIDs, MangaJobs)
}

// makersOf returns the names, by title, of the people with one of the jobs
// on the titles, in the credits' order.
func (s *Store) makersOf(ctx context.Context, titleIDs []int64, jobs []string) (map[int64][]map[string]string, error) {
	out := map[int64][]map[string]string{}
	if len(titleIDs) == 0 {
		return out, nil
	}
	args := make([]any, 0, len(titleIDs)+len(jobs))
	marks := make([]string, len(titleIDs))
	for i, id := range titleIDs {
		args = append(args, id)
		marks[i] = "?"
	}
	jobMarks := make([]string, len(jobs))
	for i, j := range jobs {
		args = append(args, j)
		jobMarks[i] = "?"
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.title_id, c.person_id, pt.lang, pt.name
		FROM credits c JOIN person_texts pt ON pt.person_id = c.person_id
		WHERE c.title_id IN (`+strings.Join(marks, ",")+`) AND c.job IN (`+strings.Join(jobMarks, ",")+`)
		ORDER BY c.title_id, c.position, c.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("makers: %w", err)
	}
	defer rows.Close()
	last := map[int64]int64{} // title → the person of its last name
	for rows.Next() {
		var titleID, personID int64
		var lang, name string
		if err := rows.Scan(&titleID, &personID, &lang, &name); err != nil {
			return nil, err
		}
		list := out[titleID]
		if p, ok := last[titleID]; !ok || p != personID {
			list = append(list, map[string]string{})
			last[titleID] = personID
		}
		list[len(list)-1][lang] = name
		out[titleID] = list
	}
	return out, rows.Err()
}

// upsertStaff finds or makes the person of a manga's maker by their AniList
// id. AniList gives no other ids of a person, so they are never tied to a
// person from TMDB or Open Library (never by name: two pages are better than
// one page of two people).
func upsertStaff(ctx context.Context, tx *sql.Tx, c CreatorInput, now time.Time) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM people WHERE anilist_id = ?`, c.AniListID).Scan(&id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		pub, ok := publicid.For(publicid.AniListStaff, c.AniListID)
		if !ok {
			return 0, fmt.Errorf("person with AniList id %d has no public id", c.AniListID)
		}
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO people (public_id, anilist_id, known_for, created_at) VALUES (?, ?, ?, ?) RETURNING id`,
			pub, c.AniListID, AuthorDepartment, formatTime(now)).Scan(&id); err != nil {
			return 0, fmt.Errorf("insert manga maker: %w", err)
		}
	case err != nil:
		return 0, fmt.Errorf("find manga maker: %w", err)
	}
	if c.PhotoPath != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE people SET profile_path = ? WHERE id = ?`, c.PhotoPath, id); err != nil {
			return 0, fmt.Errorf("update manga maker: %w", err)
		}
	}
	if c.Name != "" {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO person_texts (person_id, lang, name) VALUES (?, 'en', ?)
			ON CONFLICT (person_id, lang) DO UPDATE SET name = excluded.name`, id, c.Name); err != nil {
			return 0, fmt.Errorf("save manga maker's name: %w", err)
		}
	}
	return id, nil
}

// PersonManga is one manga of a person's snapshot from AniList (see
// person_manga); it may not be in the catalog.
type PersonManga struct {
	AniListID int    `json:"anilistId"`
	Title     string `json:"title"`
	// OriginalTitle is the original (native) title, else the romaji, as
	// titles.original_title; empty in a snapshot taken before it was kept.
	OriginalTitle string `json:"originalTitle,omitempty"`
	Year          *int   `json:"year,omitempty"`
	CoverPath     string `json:"coverPath"` // "/alcover-….jpg" or ""
	Role          string `json:"role"`      // AniList's role of the person on it ("Story & Art", "Art", …)
}

// StaffDetails is what the first open of the page of a person from AniList
// brings.
type StaffDetails struct {
	CreatorInput
	Bio      string
	Birthday string // YYYY-MM-DD or ""
	Deathday string
	Manga    []PersonManga
}

// SaveStaff stores the details and manga of a person from AniList and sets
// manga_at, so later opens read the database. It returns the person's id.
func (s *Store) SaveStaff(ctx context.Context, d StaffDetails, now time.Time) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// The write comes first (see upsertTitle): upsertStaff's first statement
	// is a read, so mark the row (if any) first.
	if _, err := tx.ExecContext(ctx, `UPDATE people SET manga_at = manga_at WHERE anilist_id = ?`, d.AniListID); err != nil {
		return 0, err
	}
	id, err := upsertStaff(ctx, tx, d.CreatorInput, now)
	if err != nil {
		return 0, err
	}
	items := d.Manga
	if items == nil {
		items = []PersonManga{}
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO person_manga (person_id, items, fetched_at) VALUES (?, ?, ?)
		ON CONFLICT (person_id) DO UPDATE SET items = excluded.items, fetched_at = excluded.fetched_at`,
		id, string(raw), formatTime(now)); err != nil {
		return 0, fmt.Errorf("save person's manga: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE people SET manga_at = ?, birthday = ?, deathday = ? WHERE id = ?`,
		formatTime(now), d.Birthday, d.Deathday, id); err != nil {
		return 0, fmt.Errorf("save person from AniList: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE person_texts SET biography = ? WHERE person_id = ? AND lang = 'en'`, d.Bio, id); err != nil {
		return 0, fmt.Errorf("save person's bio: %w", err)
	}
	return id, tx.Commit()
}

// PersonCatalogManga lists the catalog's manga the person made, with their
// job on each.
func (s *Store) PersonCatalogManga(ctx context.Context, personID int64) ([]PersonManga, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.anilist_id, t.original_title, COALESCE((SELECT x.title FROM title_texts x WHERE x.title_id = t.id AND x.lang = 'en'), ''),
			t.year, t.poster_path, MIN(c.job)
		FROM credits c JOIN titles t ON t.id = c.title_id
		WHERE c.person_id = ? AND t.type = 'manga'
		GROUP BY t.id`, personID)
	if err != nil {
		return nil, fmt.Errorf("person's catalog manga: %w", err)
	}
	defer rows.Close()
	var out []PersonManga
	for rows.Next() {
		var m PersonManga
		var original, english string
		var year sql.NullInt64
		if err := rows.Scan(&m.AniListID, &original, &english, &year, &m.CoverPath, &m.Role); err != nil {
			return nil, err
		}
		m.Title, m.OriginalTitle = english, original
		if m.Title == "" {
			m.Title = original
		}
		m.Year = intOf(year)
		out = append(out, m)
	}
	return out, rows.Err()
}
