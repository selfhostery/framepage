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

// TitleTypeBook is a book: a work on Open Library, whichever of its editions
// (docs/books.md).
const TitleTypeBook = "book"

// An author's credit on a book: crew of the department Writing with the job
// AuthorJob, in Open Library's order.
const (
	AuthorDepartment = "Writing"
	AuthorJob        = "Author"
)

// BookInput is what only a book has, saved with it by SaveBook.
type BookInput struct {
	Subjects []string      // Open Library's subjects, as it gives them
	Authors  []AuthorInput // in Open Library's order
}

// AuthorInput is an author as a book's import brings them from Open Library.
// Wikidata and IMDb tie them to a person from TMDB (see upsertAuthor).
type AuthorInput struct {
	OpenLibraryID int
	Name          string
	PhotoPath     string // "/olphoto-123.jpg", "" when Open Library has none
	Wikidata      string // "Q39829", ""
	IMDb          string // "nm0000175", ""
}

// BookInfo is what only a book has, as stored.
type BookInfo struct {
	Subjects []string
}

// bookPublicID is the public id of a book (see internal/publicid).
func bookPublicID(openLibraryID int) (string, error) {
	pub, ok := publicid.For(publicid.OpenLibraryWork, openLibraryID)
	if !ok {
		return "", fmt.Errorf("book with Open Library id %d has no public id", openLibraryID)
	}
	return pub, nil
}

// SaveBook saves a book from Open Library (insert, or refresh if it exists)
// with its texts, subjects, authors and search index entry, in one
// transaction. t.Book must be set; the authors replace the book's credits.
func (s *Store) SaveBook(ctx context.Context, t Title, now time.Time) (Title, error) {
	if t.Book == nil {
		return Title{}, errors.New("save book: no book data")
	}
	pub, err := bookPublicID(t.OpenLibraryID)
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
		INSERT INTO titles (public_id, type, openlibrary_id, original_title, year, poster_path, created_at, refreshed_at,
			refresh_due_at, refresh_error, refresh_failed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, '', NULL)
		ON CONFLICT (type, openlibrary_id) DO UPDATE SET
			original_title = excluded.original_title, year = excluded.year, poster_path = excluded.poster_path,
			refreshed_at = excluded.refreshed_at, refresh_due_at = excluded.refresh_due_at,
			refresh_error = '', refresh_failed_at = NULL
		RETURNING id`,
		pub, TitleTypeBook, t.OpenLibraryID, t.OriginalTitle, t.Year, t.PosterPath, formatTime(now), formatTime(now),
		formatTime(t.RefreshDueAt)).Scan(&id)
	if err != nil {
		return Title{}, fmt.Errorf("save book: %w", err)
	}
	// Open Library isn't translated: a book has its texts in one language,
	// and the others fall back to it (Title.Text). Languages it no longer
	// sends go.
	if _, err := tx.ExecContext(ctx, `DELETE FROM title_texts WHERE title_id = ?`, id); err != nil {
		return Title{}, err
	}
	names := []string{t.OriginalTitle}
	for lang, text := range t.Texts {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO title_texts (title_id, lang, title, overview, genres, poster_path, backdrop_path)
			VALUES (?, ?, ?, ?, '[]', ?, '')`, id, lang, text.Title, text.Overview, text.PosterPath); err != nil {
			return Title{}, fmt.Errorf("save book text: %w", err)
		}
		names = append(names, text.Title)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO books (title_id, subjects) VALUES (?, ?)
		ON CONFLICT (title_id) DO UPDATE SET subjects = excluded.subjects`, id, jsonList(t.Book.Subjects)); err != nil {
		return Title{}, fmt.Errorf("save book subjects: %w", err)
	}
	if err := applyAutoCategories(ctx, tx, id); err != nil {
		return Title{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM credits WHERE title_id = ?`, id); err != nil {
		return Title{}, fmt.Errorf("delete credits: %w", err)
	}
	seen := map[int]bool{}
	for i, a := range t.Book.Authors {
		if seen[a.OpenLibraryID] {
			continue // Open Library sometimes lists an author twice
		}
		seen[a.OpenLibraryID] = true
		pid, err := upsertAuthor(ctx, tx, a, now)
		if err != nil {
			return Title{}, err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO credits (title_id, person_id, kind, department, job, position) VALUES (?, ?, ?, ?, ?, ?)`,
			id, pid, CreditCrew, AuthorDepartment, AuthorJob, i); err != nil {
			return Title{}, fmt.Errorf("insert author: %w", err)
		}
	}
	// A book is found by its title only: an author's name finds the person.
	if _, err := tx.ExecContext(ctx, `DELETE FROM titles_fts WHERE rowid = ?`, id); err != nil {
		return Title{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO titles_fts (rowid, names) VALUES (?, ?)`,
		id, NormalizeSearch(strings.Join(names, " \n "))); err != nil {
		return Title{}, fmt.Errorf("index book: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Title{}, err
	}
	return s.TitleByID(ctx, id)
}

// TitleByOpenLibrary loads a book by its Open Library work number.
func (s *Store) TitleByOpenLibrary(ctx context.Context, openLibraryID int) (Title, error) {
	t, err := scanTitle(s.db.QueryRowContext(ctx, `SELECT `+titleColumns+` FROM titles t WHERE t.type = ? AND t.openlibrary_id = ?`,
		TitleTypeBook, openLibraryID))
	if err != nil {
		return Title{}, err
	}
	ts := []Title{t}
	err = s.loadTexts(ctx, ts)
	return ts[0], err
}

// BookInfoOf returns what only a book has; ErrNotFound for a title that isn't one.
func (s *Store) BookInfoOf(ctx context.Context, titleID int64) (BookInfo, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT subjects FROM books WHERE title_id = ?`, titleID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return BookInfo{}, ErrNotFound
	}
	if err != nil {
		return BookInfo{}, err
	}
	var b BookInfo
	if err := json.Unmarshal([]byte(raw), &b.Subjects); err != nil {
		return BookInfo{}, fmt.Errorf("books.subjects: %w", err)
	}
	return b, nil
}

// LookupOpenLibrary returns catalog info for the given Open Library work
// numbers: which are books of the catalog, and the user's entry for them.
func (s *Store) LookupOpenLibrary(ctx context.Context, accountID int64, ids []int) (map[int]KnownTMDB, error) {
	out := map[int]KnownTMDB{}
	if len(ids) == 0 {
		return out, nil
	}
	args := []any{accountID, TitleTypeBook}
	marks := make([]string, len(ids))
	for i, id := range ids {
		args = append(args, id)
		marks[i] = "?"
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.openlibrary_id, t.id, COALESCE(t.public_id, ''), `+optEntryColumns+`
		FROM titles t LEFT JOIN library_entries e ON e.title_id = t.id AND e.account_id = ?
		WHERE t.type = ? AND t.openlibrary_id IN (`+strings.Join(marks, ",")+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var olID int
		var k KnownTMDB
		var ne nullLibraryEntry
		if err := rows.Scan(append([]any{&olID, &k.TitleID, &k.PublicID}, ne.dest()...)...); err != nil {
			return nil, err
		}
		var err error
		if k.Entry, err = ne.entry(accountID, k.TitleID); err != nil {
			return nil, err
		}
		out[olID] = k
	}
	return out, rows.Err()
}

// BookAuthors returns the authors' names of books (by title id), in every
// language, in Open Library's order: for lists that show a book with its
// authors.
func (s *Store) BookAuthors(ctx context.Context, titleIDs []int64) (map[int64][]map[string]string, error) {
	out := map[int64][]map[string]string{}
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
		SELECT c.title_id, c.person_id, pt.lang, pt.name
		FROM credits c JOIN person_texts pt ON pt.person_id = c.person_id
		WHERE c.title_id IN (`+strings.Join(marks, ",")+`) AND c.job = 'Author'
		ORDER BY c.title_id, c.position, c.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("book authors: %w", err)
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

// upsertAuthor finds or makes the person of an author from Open Library, by
// their Open Library number; an author new to the catalog joins the person
// from TMDB with the same Wikidata or IMDb id (never by name: two pages are
// better than one page of two people). What TMDB knows wins: an author's
// name and photo fill only what a person from TMDB lacks.
func upsertAuthor(ctx context.Context, tx *sql.Tx, a AuthorInput, now time.Time) (int64, error) {
	var id int64
	var hasTMDB bool
	err := tx.QueryRowContext(ctx, `SELECT id, tmdb_id IS NOT NULL FROM people WHERE openlibrary_id = ?`, a.OpenLibraryID).Scan(&id, &hasTMDB)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		id, err = personByExternalIDs(ctx, tx, a.Wikidata, a.IMDb)
		if err != nil {
			return 0, err
		}
		if id != 0 {
			hasTMDB = true
			if _, err := tx.ExecContext(ctx, `UPDATE people SET openlibrary_id = ? WHERE id = ?`, a.OpenLibraryID, id); err != nil {
				return 0, fmt.Errorf("link author: %w", err)
			}
			break
		}
		pub, ok := publicid.For(publicid.OpenLibraryAuthor, a.OpenLibraryID)
		if !ok {
			return 0, fmt.Errorf("author with Open Library id %d has no public id", a.OpenLibraryID)
		}
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO people (public_id, openlibrary_id, known_for, created_at) VALUES (?, ?, ?, ?) RETURNING id`,
			pub, a.OpenLibraryID, AuthorDepartment, formatTime(now)).Scan(&id); err != nil {
			return 0, fmt.Errorf("insert author: %w", err)
		}
	case err != nil:
		return 0, fmt.Errorf("find author: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE people SET
			wikidata_id = CASE WHEN wikidata_id = '' THEN ? ELSE wikidata_id END,
			imdb_id = CASE WHEN imdb_id = '' THEN ? ELSE imdb_id END,
			profile_path = CASE WHEN profile_path = '' OR (tmdb_id IS NULL AND ? <> '') THEN ? ELSE profile_path END
		WHERE id = ?`, a.Wikidata, a.IMDb, a.PhotoPath, a.PhotoPath, id); err != nil {
		return 0, fmt.Errorf("update author: %w", err)
	}
	if a.Name != "" {
		// Open Library's name is the English one; a person from TMDB keeps theirs.
		q := `INSERT INTO person_texts (person_id, lang, name) VALUES (?, 'en', ?)
			ON CONFLICT (person_id, lang) DO UPDATE SET name = excluded.name`
		if hasTMDB {
			q = `INSERT INTO person_texts (person_id, lang, name) VALUES (?, 'en', ?) ON CONFLICT (person_id, lang) DO NOTHING`
		}
		if _, err := tx.ExecContext(ctx, q, id, a.Name); err != nil {
			return 0, fmt.Errorf("save author name: %w", err)
		}
	}
	return id, nil
}

// linkAuthorToTMDB ties the author (people.id) to TMDB's person tmdbID (0:
// unknown, nothing is done): a person of the catalog with that TMDB id takes
// the author in, else (with adopt) the author gets the TMDB id. It returns
// the person's id after that.
func linkAuthorToTMDB(ctx context.Context, tx *sql.Tx, id int64, tmdbID int, wikidata, imdb string, adopt bool) (int64, error) {
	if tmdbID <= 0 {
		return id, nil
	}
	var other int64
	var otherOL sql.NullInt64
	var w, i string
	err := tx.QueryRowContext(ctx, `SELECT id, openlibrary_id, wikidata_id, imdb_id FROM people WHERE tmdb_id = ?`, tmdbID).
		Scan(&other, &otherOL, &w, &i)
	switch {
	case errors.Is(err, sql.ErrNoRows) && !adopt:
		// Not in the catalog yet: tied when one of their pages is opened.
	case errors.Is(err, sql.ErrNoRows):
		// The person isn't in the catalog yet: the author is them, and their
		// TMDB details come with the page's import.
		if _, err := tx.ExecContext(ctx, `
			UPDATE people SET tmdb_id = ? WHERE id = ? AND tmdb_id IS NULL`, tmdbID, id); err != nil {
			return 0, fmt.Errorf("link author to TMDB: %w", err)
		}
	case err != nil:
		return 0, err
	case other != id && (otherOL.Valid || !sameExternal(w, wikidata) || !sameExternal(i, imdb)):
		// Already another author, or a known id disagrees: better two
		// pages than one page of two people.
	case other != id:
		if err := mergeAuthorInto(ctx, tx, id, other); err != nil {
			return 0, err
		}
		return other, nil
	}
	return id, nil
}

// UpdateAuthor fills in an author of the catalog (by their Open Library
// number) from their record: the photo, the Wikidata and IMDb ids, the name.
// A book's import saves its authors with their names only, and their records
// come after it, in the background (docs/books.md). An author whose ids are
// now a person's from TMDB (in the catalog by those ids, or the catalog's person with TMDB id tmdbID, found by them) becomes one with them (see mergeAuthorInto). An
// author the catalog doesn't have is left alone.
func (s *Store) UpdateAuthor(ctx context.Context, a AuthorInput, tmdbID int, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// The write comes first (see upsertTitle): it also tells whether the author is there.
	var id int64
	var hasTMDB bool
	err = tx.QueryRowContext(ctx, `UPDATE people SET created_at = created_at WHERE openlibrary_id = ? RETURNING id, tmdb_id IS NOT NULL`,
		a.OpenLibraryID).Scan(&id, &hasTMDB)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("update author: %w", err)
	}
	if _, err := upsertAuthor(ctx, tx, a, now); err != nil {
		return err
	}
	if !hasTMDB {
		into, err := personByExternalIDs(ctx, tx, a.Wikidata, a.IMDb)
		if err != nil {
			return err
		}
		if into != 0 && into != id {
			if err := mergeAuthorInto(ctx, tx, id, into); err != nil {
				return err
			}
		} else if _, err := linkAuthorToTMDB(ctx, tx, id, tmdbID, a.Wikidata, a.IMDb, false); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// AuthorsWithoutRecord are the ones of the given Open Library authors whose
// record the catalog doesn't have yet: no page opened (books_at) and nothing
// of the record (photo, Wikidata, IMDb) saved.
func (s *Store) AuthorsWithoutRecord(ctx context.Context, olIDs []int) ([]int, error) {
	if len(olIDs) == 0 {
		return nil, nil
	}
	args := make([]any, len(olIDs))
	marks := make([]string, len(olIDs))
	for i, id := range olIDs {
		args[i] = id
		marks[i] = "?"
	}
	rows, err := s.db.QueryContext(ctx, `SELECT openlibrary_id FROM people
		WHERE openlibrary_id IN (`+strings.Join(marks, ",")+`) AND books_at IS NULL
			AND profile_path = '' AND wikidata_id = '' AND imdb_id = '' ORDER BY openlibrary_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// personByExternalIDs finds the one person from TMDB, not yet tied to an
// author, whose Wikidata or IMDb id is the author's; 0 when there is none, or
// when the ids point at different people or the other id disagrees.
func personByExternalIDs(ctx context.Context, tx *sql.Tx, wikidata, imdb string) (int64, error) {
	if wikidata == "" && imdb == "" {
		return 0, nil
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT id, wikidata_id, imdb_id FROM people
		WHERE openlibrary_id IS NULL AND tmdb_id IS NOT NULL
			AND ((? <> '' AND wikidata_id = ?) OR (? <> '' AND imdb_id = ?))`, wikidata, wikidata, imdb, imdb)
	if err != nil {
		return 0, fmt.Errorf("find person by external ids: %w", err)
	}
	defer rows.Close()
	var found int64
	for rows.Next() {
		var id int64
		var w, i string
		if err := rows.Scan(&id, &w, &i); err != nil {
			return 0, err
		}
		if !sameExternal(w, wikidata) || !sameExternal(i, imdb) || (found != 0 && found != id) {
			return 0, rows.Err()
		}
		found = id
	}
	return found, rows.Err()
}

// sameExternal: two ids of one kind agree unless both are known and differ.
func sameExternal(a, b string) bool { return a == "" || b == "" || a == b }

// mergeAuthorInto makes the author from Open Library (person from) one with
// the person from TMDB (into): the author's credits and books move over, the
// author's own row goes. Both public ids keep opening the page (people are
// found by their sources' ids). Run in the transaction that learned they are
// one person.
func mergeAuthorInto(ctx context.Context, tx *sql.Tx, from, into int64) error {
	var olID int
	var wikidata, imdb, photo, birthday, deathday string
	var booksAt sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT openlibrary_id, wikidata_id, imdb_id, profile_path, birthday, deathday, books_at FROM people WHERE id = ?`, from).
		Scan(&olID, &wikidata, &imdb, &photo, &birthday, &deathday, &booksAt); err != nil {
		return fmt.Errorf("merge author: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE credits SET person_id = ? WHERE person_id = ?`, into, from); err != nil {
		return fmt.Errorf("merge author credits: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO person_books (person_id, items, fetched_at) SELECT ?, items, fetched_at FROM person_books WHERE person_id = ?
		ON CONFLICT (person_id) DO NOTHING`, into, from); err != nil {
		return fmt.Errorf("merge author books: %w", err)
	}
	// The English name and biography fill only what TMDB left empty.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO person_texts (person_id, lang, name, biography) SELECT ?, lang, name, biography FROM person_texts WHERE person_id = ?
		ON CONFLICT (person_id, lang) DO UPDATE SET
			name = CASE WHEN person_texts.name = '' THEN excluded.name ELSE person_texts.name END,
			biography = CASE WHEN person_texts.biography = '' THEN excluded.biography ELSE person_texts.biography END`, into, from); err != nil {
		return fmt.Errorf("merge author texts: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM people WHERE id = ?`, from); err != nil {
		return fmt.Errorf("merge author: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE people SET openlibrary_id = ?, books_at = ?,
			wikidata_id = CASE WHEN wikidata_id = '' THEN ? ELSE wikidata_id END,
			imdb_id = CASE WHEN imdb_id = '' THEN ? ELSE imdb_id END,
			profile_path = CASE WHEN profile_path = '' THEN ? ELSE profile_path END,
			birthday = CASE WHEN birthday = '' THEN ? ELSE birthday END,
			deathday = CASE WHEN deathday = '' THEN ? ELSE deathday END
		WHERE id = ?`, olID, booksAt, wikidata, imdb, photo, birthday, deathday, into); err != nil {
		return fmt.Errorf("merge author: %w", err)
	}
	return nil
}

// linkAuthorOf ties a person from TMDB whose external ids are now known to
// the author from Open Library with the same ids, if the catalog has one:
// the two become one person (see mergeAuthorInto).
func linkAuthorOf(ctx context.Context, tx *sql.Tx, personID int64) error {
	var wikidata, imdb string
	var olID sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT wikidata_id, imdb_id, openlibrary_id FROM people WHERE id = ?`, personID).
		Scan(&wikidata, &imdb, &olID); err != nil {
		return err
	}
	if olID.Valid || (wikidata == "" && imdb == "") {
		return nil
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT id, wikidata_id, imdb_id FROM people
		WHERE tmdb_id IS NULL AND openlibrary_id IS NOT NULL
			AND ((? <> '' AND wikidata_id = ?) OR (? <> '' AND imdb_id = ?))`, wikidata, wikidata, imdb, imdb)
	if err != nil {
		return err
	}
	var found int64
	ok := true
	for rows.Next() {
		var id int64
		var w, i string
		if err := rows.Scan(&id, &w, &i); err != nil {
			rows.Close()
			return err
		}
		if !sameExternal(w, wikidata) || !sameExternal(i, imdb) || (found != 0 && found != id) {
			ok = false
		}
		found = id
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if !ok || found == 0 {
		return nil
	}
	return mergeAuthorInto(ctx, tx, found, personID)
}

// PersonBook is one book of an author's snapshot from Open Library (see
// person_books); it may not be in the catalog.
type PersonBook struct {
	OpenLibraryID int    `json:"openLibraryId"`
	Title         string `json:"title"`
	Year          *int   `json:"year,omitempty"`
	CoverPath     string `json:"coverPath"` // "/olcover-123.jpg" or ""
}

// AuthorDetails is what the first open of an author's page brings from Open
// Library.
type AuthorDetails struct {
	AuthorInput
	Bio       string
	Birthday  string // YYYY-MM-DD or ""
	Deathday  string
	Books     []PersonBook
	TMDBID    int // the person on TMDB with the author's Wikidata or IMDb id, 0 when none was found
	FoundTMDB bool
}

// SaveAuthor stores an author's details and books from Open Library and sets
// books_at, so later opens read the database. A person from TMDB keeps what
// TMDB gave; an author TMDB knows (d.TMDBID) becomes one person with them. It
// returns the person's id.
func (s *Store) SaveAuthor(ctx context.Context, d AuthorDetails, now time.Time) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// The write comes first (see upsertTitle): upsertAuthor's first statement
	// is a read, so mark the row (if any) first.
	if _, err := tx.ExecContext(ctx, `UPDATE people SET books_at = books_at WHERE openlibrary_id = ?`, d.OpenLibraryID); err != nil {
		return 0, err
	}
	id, err := upsertAuthor(ctx, tx, d.AuthorInput, now)
	if err != nil {
		return 0, err
	}
	if id, err = linkAuthorToTMDB(ctx, tx, id, d.TMDBID, d.Wikidata, d.IMDb, true); err != nil {
		return 0, err
	}
	books := d.Books
	if books == nil {
		books = []PersonBook{}
	}
	raw, err := json.Marshal(books)
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO person_books (person_id, items, fetched_at) VALUES (?, ?, ?)
		ON CONFLICT (person_id) DO UPDATE SET items = excluded.items, fetched_at = excluded.fetched_at`,
		id, string(raw), formatTime(now)); err != nil {
		return 0, fmt.Errorf("save author books: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE people SET books_at = ?,
			birthday = CASE WHEN tmdb_id IS NULL OR birthday = '' THEN ? ELSE birthday END,
			deathday = CASE WHEN tmdb_id IS NULL OR deathday = '' THEN ? ELSE deathday END
		WHERE id = ?`, formatTime(now), d.Birthday, d.Deathday, id); err != nil {
		return 0, fmt.Errorf("save author: %w", err)
	}
	if d.Bio != "" {
		if _, err := tx.ExecContext(ctx, `
			UPDATE person_texts SET biography = ? WHERE person_id = ? AND lang = 'en' AND biography = ''`, d.Bio, id); err != nil {
			return 0, fmt.Errorf("save author bio: %w", err)
		}
	}
	return id, tx.Commit()
}

// PersonCatalogBooks lists the catalog's books with the person as an author.
func (s *Store) PersonCatalogBooks(ctx context.Context, personID int64) ([]PersonBook, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT t.openlibrary_id, t.original_title, t.year, t.poster_path
		FROM credits c JOIN titles t ON t.id = c.title_id
		WHERE c.person_id = ? AND c.job = 'Author' AND t.type = 'book'`, personID)
	if err != nil {
		return nil, fmt.Errorf("person's catalog books: %w", err)
	}
	defer rows.Close()
	var out []PersonBook
	for rows.Next() {
		var b PersonBook
		var year sql.NullInt64
		if err := rows.Scan(&b.OpenLibraryID, &b.Title, &year, &b.CoverPath); err != nil {
			return nil, err
		}
		if year.Valid {
			y := int(year.Int64)
			b.Year = &y
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
