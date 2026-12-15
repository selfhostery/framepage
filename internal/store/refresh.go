package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Why a title's last refresh failed (titles.refresh_error): problems of that
// one title. The saved data stays as it was.
const (
	RefreshNotFound    = "not_found"    // its source (TMDB, Open Library, AniList) no longer has it
	RefreshWrongAnswer = "wrong_answer" // TMDB answered about another title
)

// NextDueTitle is the title of one of the types whose refresh is due
// earliest, if one is due at now (refresh_due_at <= now); ok is false when
// none is.
func (s *Store) NextDueTitle(ctx context.Context, now time.Time, types []string) (ref TitleRef, ok bool, err error) {
	if len(types) == 0 {
		return TitleRef{}, false, nil
	}
	raw, err := json.Marshal(types)
	if err != nil {
		return TitleRef{}, false, err
	}
	err = s.db.QueryRowContext(ctx, `
		SELECT id, COALESCE(tmdb_id, 0), COALESCE(openlibrary_id, 0), COALESCE(anilist_id, 0), type FROM titles
		WHERE refresh_due_at <= ? AND type IN (SELECT value FROM json_each(?))
		ORDER BY refresh_due_at, id LIMIT 1`, formatTime(now), string(raw)).Scan(&ref.ID, &ref.TMDBID, &ref.OpenLibraryID, &ref.AniListID, &ref.Type)
	if errors.Is(err, sql.ErrNoRows) {
		return TitleRef{}, false, nil
	}
	if err != nil {
		return TitleRef{}, false, err
	}
	return ref, true, nil
}

// RecordRefreshFailure keeps why the refresh of a title failed (RefreshNotFound,
// RefreshWrongAnswer) and when it is tried again; the title's data stays.
func (s *Store) RecordRefreshFailure(ctx context.Context, titleID int64, code string, at, nextDue time.Time) error {
	res, err := s.db.ExecContext(ctx, `UPDATE titles SET refresh_error = ?, refresh_failed_at = ?, refresh_due_at = ? WHERE id = ?`,
		code, formatTime(at), formatTime(nextDue), titleID)
	if err != nil {
		return fmt.Errorf("record refresh failure: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetRefreshDue sets when a title is refreshed next (a refresh that saved the
// title but not all its parts keeps it due).
func (s *Store) SetRefreshDue(ctx context.Context, titleID int64, at time.Time) error {
	res, err := s.db.ExecContext(ctx, `UPDATE titles SET refresh_due_at = ? WHERE id = ?`, formatTime(at), titleID)
	if err != nil {
		return fmt.Errorf("set refresh due: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// RefreshCounts is how many titles are due for a refresh by when, and how
// many failed their last one.
type RefreshCounts struct {
	DueNow, DueIn24Hours, DueIn7Days int
	Failed                           int
}

// RefreshCountsAt counts the titles due at now, within 24 hours and within 7
// days of it (each count includes the earlier ones), and those whose last
// refresh failed.
func (s *Store) RefreshCountsAt(ctx context.Context, now time.Time) (RefreshCounts, error) {
	var c RefreshCounts
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(refresh_due_at <= ?), 0), COALESCE(SUM(refresh_due_at <= ?), 0),
			COALESCE(SUM(refresh_due_at <= ?), 0), COALESCE(SUM(refresh_error != ''), 0)
		FROM titles`,
		formatTime(now), formatTime(now.Add(24*time.Hour)), formatTime(now.Add(7*24*time.Hour))).
		Scan(&c.DueNow, &c.DueIn24Hours, &c.DueIn7Days, &c.Failed)
	if err != nil {
		return RefreshCounts{}, fmt.Errorf("refresh counts: %w", err)
	}
	return c, nil
}
