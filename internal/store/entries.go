package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Statuses in a library. Which type may use which is decided by the catalog
// (catalog.StatusesFor): a movie has planning, watching, completed and dropped; a
// series also paused.
const (
	StatusPlanning  = "planning"
	StatusWatching  = "watching"
	StatusPaused    = "paused"
	StatusCompleted = "completed"
	StatusDropped   = "dropped"
)

// LibraryEntry is a title in a user's library.
type LibraryEntry struct {
	AccountID int64
	TitleID   int64
	Status    string
	Rating    *int // half points 1 … 20: 15 is 7.5 of 10 (nil — no rating)
	AddedAt   time.Time
	UpdatedAt time.Time
}

func scanLibraryEntry(row interface{ Scan(...any) error }) (LibraryEntry, error) {
	var e LibraryEntry
	var rating sql.NullInt64
	var added, updated string
	if err := row.Scan(&e.AccountID, &e.TitleID, &e.Status, &rating, &added, &updated); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return LibraryEntry{}, ErrNotFound
		}
		return LibraryEntry{}, err
	}
	if rating.Valid {
		v := int(rating.Int64)
		e.Rating = &v
	}
	var err error
	if e.AddedAt, err = parseTime(added); err != nil {
		return LibraryEntry{}, err
	}
	e.UpdatedAt, err = parseTime(updated)
	return e, err
}

// optEntryColumns are the entry's columns of a LEFT JOIN: all NULL when the
// user has no entry. Scan them into a nullLibraryEntry.
const optEntryColumns = `e.status, e.rating, e.added_at, e.updated_at`

// nullLibraryEntry receives optEntryColumns.
type nullLibraryEntry struct {
	status, added, updated sql.NullString
	rating                 sql.NullInt64
}

func (n *nullLibraryEntry) dest() []any { return []any{&n.status, &n.rating, &n.added, &n.updated} }

// entry is the user's library entry, nil if the columns were NULL.
func (n nullLibraryEntry) entry(accountID, titleID int64) (*LibraryEntry, error) {
	if !n.status.Valid {
		return nil, nil
	}
	e := LibraryEntry{AccountID: accountID, TitleID: titleID, Status: n.status.String}
	if n.rating.Valid {
		v := int(n.rating.Int64)
		e.Rating = &v
	}
	var err error
	if e.AddedAt, err = parseTime(n.added.String); err != nil {
		return nil, err
	}
	if e.UpdatedAt, err = parseTime(n.updated.String); err != nil {
		return nil, err
	}
	return &e, nil
}

const entryColumns = `e.account_id, e.title_id, e.status, e.rating, e.added_at, e.updated_at`

// AddLibraryEntry puts a title into the user's library. If it is already there, the
// existing entry is returned unchanged and created is false.
func (s *Store) AddLibraryEntry(ctx context.Context, accountID, titleID int64, status string, now time.Time) (e LibraryEntry, created bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return LibraryEntry{}, false, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		INSERT INTO library_entries (account_id, title_id, status, added_at, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (account_id, title_id) DO NOTHING`,
		accountID, titleID, status, formatTime(now), formatTime(now))
	if err != nil {
		return LibraryEntry{}, false, err
	}
	n, _ := res.RowsAffected()
	if err := forgetRemoval(ctx, tx, accountID, titleID); err != nil {
		return LibraryEntry{}, false, err
	}
	e, err = scanLibraryEntry(tx.QueryRowContext(ctx, `SELECT `+entryColumns+` FROM library_entries e WHERE e.account_id = ? AND e.title_id = ?`, accountID, titleID))
	if err != nil {
		return LibraryEntry{}, false, err
	}
	return e, n == 1, tx.Commit()
}

// forgetRemoval deletes the record that the user removed the title from
// their library: it is in the library again (docs/media-servers.md, "Sync rules":
// a play newer than a removal suggests adding the title again).
func forgetRemoval(ctx context.Context, tx *sql.Tx, accountID, titleID int64) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM library_removals WHERE account_id = ? AND title_id = ?`, accountID, titleID)
	return err
}

// LibraryEntryFor returns the user's library entry for a title.
func (s *Store) LibraryEntryFor(ctx context.Context, accountID, titleID int64) (LibraryEntry, error) {
	return scanLibraryEntry(s.db.QueryRowContext(ctx, `SELECT `+entryColumns+` FROM library_entries e WHERE e.account_id = ? AND e.title_id = ?`, accountID, titleID))
}

// LibraryEntryPatch changes parts of an entry; nil fields stay as they are.
// ClearRating removes the rating (Rating is ignored then).
type LibraryEntryPatch struct {
	Status      *string
	Rating      *int
	ClearRating bool
}

// RatingAllowed reports whether an entry with this status may have a rating:
// a title you only plan to watch or read has none.
func RatingAllowed(status string) bool { return status != StatusPlanning }

// UpdateLibraryEntry changes the user's library entry. ErrNotFound if the title isn't in their
// list. Moving it to planning removes its rating; giving a rating to an entry
// that is (or becomes) planning is refused with ErrRatingNotAllowed. Both are
// decided in the one statement, against the entry as it is at that moment.
func (s *Store) UpdateLibraryEntry(ctx context.Context, accountID, titleID int64, p LibraryEntryPatch, now time.Time) (LibraryEntry, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE library_entries SET
			status = COALESCE(?1, status),
			rating = CASE WHEN COALESCE(?1, status) = 'planning' OR ?2 THEN NULL ELSE COALESCE(?3, rating) END,
			-- A change that changes nothing (the same status or rating again) is
			-- no action: updated_at, which the library's activity order reads, stays.
			-- (In SET, the columns are the values before this update.)
			updated_at = CASE WHEN COALESCE(?1, status) = status
				AND (CASE WHEN COALESCE(?1, status) = 'planning' OR ?2 THEN NULL ELSE COALESCE(?3, rating) END) IS rating
				THEN updated_at ELSE ?4 END
		WHERE account_id = ?5 AND title_id = ?6
			AND NOT (?3 IS NOT NULL AND NOT ?2 AND COALESCE(?1, status) = 'planning')`,
		p.Status, p.ClearRating, p.Rating, formatTime(now), accountID, titleID)
	if err != nil {
		return LibraryEntry{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := s.LibraryEntryFor(ctx, accountID, titleID); err != nil {
			return LibraryEntry{}, err // ErrNotFound when it isn't in the library
		}
		return LibraryEntry{}, ErrRatingNotAllowed
	}
	return s.LibraryEntryFor(ctx, accountID, titleID)
}

// DeleteLibraryEntry removes a title from the user's library and returns what was
// removed (so it can be put back). ErrNotFound if it wasn't there.
// The title stays in the shared catalog.
func (s *Store) DeleteLibraryEntry(ctx context.Context, accountID, titleID int64, now time.Time) (LibraryEntry, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return LibraryEntry{}, err
	}
	defer tx.Rollback()
	// One statement: what comes back is exactly the row that was deleted, even
	// if another request changes the entry at the same moment.
	e, err := scanLibraryEntry(tx.QueryRowContext(ctx, `
		DELETE FROM library_entries WHERE account_id = ? AND title_id = ?
		RETURNING account_id, title_id, status, rating, added_at, updated_at`, accountID, titleID))
	if err != nil {
		return LibraryEntry{}, err
	}
	// Remembered, so older plays in Plex don't suggest adding it again.
	if _, err := tx.ExecContext(ctx, `INSERT INTO library_removals (account_id, title_id, removed_at) VALUES (?, ?, ?)
		ON CONFLICT (account_id, title_id) DO UPDATE SET removed_at = excluded.removed_at`, accountID, titleID, formatTime(now)); err != nil {
		return LibraryEntry{}, err
	}
	return e, tx.Commit()
}

// PutLibraryEntry inserts a whole entry, e.g. to undo a removal. It never replaces:
// if the user already has an entry for the title (a newer one), nothing changes
// and the error is ErrLibraryEntryExists.
func (s *Store) PutLibraryEntry(ctx context.Context, e LibraryEntry) (LibraryEntry, error) {
	if e.Rating != nil && !RatingAllowed(e.Status) {
		return LibraryEntry{}, ErrRatingNotAllowed
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return LibraryEntry{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		INSERT INTO library_entries (account_id, title_id, status, rating, added_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (account_id, title_id) DO NOTHING`,
		e.AccountID, e.TitleID, e.Status, e.Rating, formatTime(e.AddedAt), formatTime(e.UpdatedAt))
	if err != nil {
		return LibraryEntry{}, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return LibraryEntry{}, err
	} else if n == 0 {
		return LibraryEntry{}, ErrLibraryEntryExists
	}
	if err := forgetRemoval(ctx, tx, e.AccountID, e.TitleID); err != nil {
		return LibraryEntry{}, err
	}
	saved, err := scanLibraryEntry(tx.QueryRowContext(ctx, `SELECT `+entryColumns+` FROM library_entries e WHERE e.account_id = ? AND e.title_id = ?`, e.AccountID, e.TitleID))
	if err != nil {
		return LibraryEntry{}, err
	}
	return saved, tx.Commit()
}

// LibraryItem is an entry with its title.
type LibraryItem struct {
	LibraryEntry
	Title Title
}

// LibraryEntries returns the user's library of one type (every type when typ is
// ""), most recently added first.
func (s *Store) LibraryEntries(ctx context.Context, accountID int64, typ string) ([]LibraryItem, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+entryColumns+`, `+titleColumns+`
		FROM library_entries e JOIN titles t ON t.id = e.title_id
		WHERE e.account_id = ? AND (? = '' OR t.type = ?)
		ORDER BY e.added_at DESC, e.title_id DESC`, accountID, typ, typ)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []LibraryItem
	for rows.Next() {
		var it LibraryItem
		var rating sql.NullInt64
		var added, updated string
		t, err := scanTitle(rowsPrefix{rows, []any{&it.AccountID, &it.TitleID, &it.Status, &rating, &added, &updated}})
		if err != nil {
			return nil, err
		}
		if rating.Valid {
			v := int(rating.Int64)
			it.Rating = &v
		}
		if it.AddedAt, err = parseTime(added); err != nil {
			return nil, err
		}
		if it.UpdatedAt, err = parseTime(updated); err != nil {
			return nil, err
		}
		it.Title = t
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	titles := make([]Title, len(items))
	for i := range items {
		titles[i] = items[i].Title
	}
	if err := s.loadTexts(ctx, titles); err != nil {
		return nil, err
	}
	if err := s.ApplyPosterChoices(ctx, accountID, titles); err != nil {
		return nil, err
	}
	for i := range items {
		items[i].Title = titles[i]
	}
	return items, nil
}

// rowsPrefix lets scanTitle read a row whose first columns belong to something else.
type rowsPrefix struct {
	rows   *sql.Rows
	prefix []any
}

func (r rowsPrefix) Scan(dest ...any) error { return r.rows.Scan(append(r.prefix, dest...)...) }
