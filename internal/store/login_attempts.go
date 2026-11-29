package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Sign-in protection. Failures are counted per key within a window; reaching
// the limit locks the key for LoginLockDuration. Keys: "email:<address>",
// "ip:<address>" (see the server's sign-in handler).
const (
	// LoginWindow is how long failures add up: the window starts at the first
	// failure and the counter starts over once it has passed.
	LoginWindow = 15 * time.Minute
	// LoginLockDuration is how long a key stays locked once its limit is reached.
	LoginLockDuration = 15 * time.Minute

	// Allowed range of the administrator's setting and its default.
	DefaultLoginMaxAttempts = 5
	MinLoginMaxAttempts     = 3
	MaxLoginMaxAttempts     = 20
)

const settingLoginMaxAttempts = "login_max_attempts"

// LoginMaxAttempts is how many failed attempts per e-mail lock sign-in
// (DefaultLoginMaxAttempts until the administrator changes it).
func (s *Store) LoginMaxAttempts(ctx context.Context) (int, error) {
	v, ok, err := s.getSetting(ctx, settingLoginMaxAttempts)
	if err != nil || !ok {
		return DefaultLoginMaxAttempts, err
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < MinLoginMaxAttempts || n > MaxLoginMaxAttempts {
		return DefaultLoginMaxAttempts, nil // damaged value: fall back to the safe default
	}
	return n, nil
}

// SetLoginMaxAttempts stores the limit. The caller checks the range.
func (s *Store) SetLoginMaxAttempts(ctx context.Context, n int) error {
	return s.setSetting(ctx, settingLoginMaxAttempts, strconv.Itoa(n))
}

// LoginLockRemaining returns how long sign-in stays locked, taking the
// longest lock among the keys; 0 when none of them is locked.
func (s *Store) LoginLockRemaining(ctx context.Context, now time.Time, keys ...string) (time.Duration, error) {
	if len(keys) == 0 {
		return 0, nil
	}
	args := []any{formatTime(now)}
	marks := make([]string, len(keys))
	for i, k := range keys {
		marks[i] = "?"
		args = append(args, k)
	}
	var until *string
	err := s.db.QueryRowContext(ctx,
		`SELECT MAX(locked_until) FROM login_attempts WHERE locked_until > ? AND key IN (`+strings.Join(marks, ",")+`)`,
		args...).Scan(&until)
	if err != nil || until == nil {
		return 0, err
	}
	t, err := parseTime(*until)
	if err != nil {
		return 0, err
	}
	return t.Sub(now), nil
}

// RecordLoginFailure counts one failed attempt for key. When the failures in
// the current window reach limit, the key is locked until now + LoginLockDuration.
// A single statement, so concurrent failures are not lost.
func (s *Store) RecordLoginFailure(ctx context.Context, key string, limit int, now time.Time) error {
	// ?1 key, ?2 now, ?3 oldest window start that still counts, ?4 limit, ?5 lock end
	// In the UPDATE, column references on the right are the values before the update.
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO login_attempts (key, failures, window_start, locked_until)
		VALUES (?1, 1, ?2, CASE WHEN 1 >= ?4 THEN ?5 END)
		ON CONFLICT (key) DO UPDATE SET
			failures     = CASE WHEN window_start > ?3 THEN failures + 1 ELSE 1 END,
			window_start = CASE WHEN window_start > ?3 THEN window_start ELSE ?2 END,
			locked_until = CASE
				WHEN (CASE WHEN window_start > ?3 THEN failures + 1 ELSE 1 END) >= ?4 THEN ?5
				WHEN locked_until > ?2 THEN locked_until -- never shorten a lock that is still running
				END`,
		key, formatTime(now), formatTime(now.Add(-LoginWindow)), limit, formatTime(now.Add(LoginLockDuration)))
	return err
}

// ReserveLoginAttempt counts one attempt for key BEFORE the password is
// checked, so that concurrent requests can't all pass a lock check made before
// any of them was counted: at most limit attempts per window are ever checked.
// Counting is the same as RecordLoginFailure (the attempt that reaches limit
// locks the key). ok is false, and nothing is counted, while key is locked.
// One statement: the check and the count can't interleave.
func (s *Store) ReserveLoginAttempt(ctx context.Context, key string, limit int, now time.Time) (ok bool, err error) {
	// ?1 key, ?2 now, ?3 oldest window start that still counts, ?4 limit, ?5 lock end
	var failures int
	err = s.db.QueryRowContext(ctx, `
		INSERT INTO login_attempts (key, failures, window_start, locked_until)
		VALUES (?1, 1, ?2, CASE WHEN 1 >= ?4 THEN ?5 END)
		ON CONFLICT (key) DO UPDATE SET
			failures     = CASE WHEN window_start > ?3 THEN failures + 1 ELSE 1 END,
			window_start = CASE WHEN window_start > ?3 THEN window_start ELSE ?2 END,
			locked_until = CASE
				WHEN (CASE WHEN window_start > ?3 THEN failures + 1 ELSE 1 END) >= ?4 THEN ?5
				END
		WHERE locked_until IS NULL OR locked_until <= ?2
		RETURNING failures`,
		key, formatTime(now), formatTime(now.Add(-LoginWindow)), limit, formatTime(now.Add(LoginLockDuration))).Scan(&failures)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil // locked: the update was skipped
	}
	return err == nil, err
}

// ReleaseLoginAttempt gives back one reserved attempt that turned out not to
// be a failure (a successful sign-in, or a request refused for another key).
// If that attempt was the one that reached limit, the lock it set goes too:
// only failures lock.
func (s *Store) ReleaseLoginAttempt(ctx context.Context, key string, limit int) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE login_attempts SET
			failures = failures - 1,
			locked_until = CASE WHEN failures - 1 < ? THEN NULL ELSE locked_until END
		WHERE key = ? AND failures > 0`, limit, key)
	return err
}

// ClearLoginAttempts forgets the failures of key (after a successful sign-in).
func (s *Store) ClearLoginAttempts(ctx context.Context, key string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM login_attempts WHERE key = ?`, key)
	return err
}

// DeleteExpiredLoginAttempts removes rows whose window and lock have both passed.
func (s *Store) DeleteExpiredLoginAttempts(ctx context.Context, now time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `
		DELETE FROM login_attempts
		WHERE window_start <= ? AND (locked_until IS NULL OR locked_until <= ?)`,
		formatTime(now.Add(-LoginWindow)), formatTime(now))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
