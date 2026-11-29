package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// List statuses. Movies use planning, completed and dropped in the UI;
// in_progress and paused are for series and books later.
const (
	StatusPlanning   = "planning"
	StatusInProgress = "in_progress"
	StatusCompleted  = "completed"
	StatusPaused     = "paused"
	StatusDropped    = "dropped"
)

// Entry is a work in a user's list.
type Entry struct {
	UserID    int64
	TitleID   int64
	Status    string
	Rating    *int
	Note      string
	AddedAt   time.Time
	UpdatedAt time.Time
}

func scanEntry(row interface{ Scan(...any) error }) (Entry, error) {
	var e Entry
	var rating sql.NullInt64
	var added, updated string
	if err := row.Scan(&e.UserID, &e.TitleID, &e.Status, &rating, &e.Note, &added, &updated); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Entry{}, ErrNotFound
		}
		return Entry{}, err
	}
	if rating.Valid {
		v := int(rating.Int64)
		e.Rating = &v
	}
	var err error
	if e.AddedAt, err = parseTime(added); err != nil {
		return Entry{}, err
	}
	e.UpdatedAt, err = parseTime(updated)
	return e, err
}

const entryColumns = `e.user_id, e.title_id, e.status, e.rating, e.note, e.added_at, e.updated_at`

// AddEntry puts a work into the user's list. If it is already there, the
// existing entry is returned unchanged and created is false.
func (s *Store) AddEntry(ctx context.Context, userID, titleID int64, status string, now time.Time) (e Entry, created bool, err error) {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO list_entries (user_id, title_id, status, added_at, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (user_id, title_id) DO NOTHING`,
		userID, titleID, status, formatTime(now), formatTime(now))
	if err != nil {
		return Entry{}, false, err
	}
	n, _ := res.RowsAffected()
	e, err = s.EntryFor(ctx, userID, titleID)
	return e, n == 1, err
}

// EntryFor returns the user's entry for a work.
func (s *Store) EntryFor(ctx context.Context, userID, titleID int64) (Entry, error) {
	return scanEntry(s.db.QueryRowContext(ctx, `SELECT `+entryColumns+` FROM list_entries e WHERE e.user_id = ? AND e.title_id = ?`, userID, titleID))
}

// ListItem is an entry with its work.
type ListItem struct {
	Entry
	Title Title
}

// ListEntries returns the user's list, most recently added first.
func (s *Store) ListEntries(ctx context.Context, userID int64) ([]ListItem, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+entryColumns+`, `+titleColumns+`
		FROM list_entries e JOIN titles t ON t.id = e.title_id
		WHERE e.user_id = ?
		ORDER BY e.added_at DESC, e.title_id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []ListItem
	for rows.Next() {
		var it ListItem
		var rating sql.NullInt64
		var added, updated string
		t, err := scanTitle(rowsPrefix{rows, []any{&it.UserID, &it.TitleID, &it.Status, &rating, &it.Note, &added, &updated}})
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
