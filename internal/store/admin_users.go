package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrAdminProtected: administrators can't be blocked.
var ErrAdminProtected = errors.New("store: an administrator can't be blocked")

// ErrLastAdmin: the account is the only administrator, so it can't be deleted.
var ErrLastAdmin = errors.New("store: the last administrator can't be deleted")

// UserRow is an account as the administrator's list of users shows it.
type UserRow struct {
	User
	// LastSignInAt is nil when the account has not signed in since it was recorded.
	LastSignInAt *time.Time
	// Titles is how many titles are in the user's library.
	Titles int
}

// UsersPage is one page of all accounts (the administrator's view): newest
// first, optionally narrowed by a substring of the e-mail or the name,
// case-insensitive. total counts every match.
func (s *Store) UsersPage(ctx context.Context, query string, offset, limit int) (users []UserRow, total int, err error) {
	where, args := ``, []any{}
	if q := strings.TrimSpace(query); q != "" {
		pattern := "%" + likeEscape(NormalizeSearch(q)) + "%"
		where = ` WHERE fp_fold(u.email) LIKE ? ESCAPE '\' OR fp_fold(u.display_name) LIKE ? ESCAPE '\'`
		args = append(args, pattern, pattern)
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users u`+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("users count: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+userColumns+`, u.last_sign_in_at,
			(SELECT COUNT(*) FROM library_entries e WHERE e.user_id = u.id)
		FROM users u`+where+` ORDER BY u.created_at DESC, u.id DESC LIMIT ? OFFSET ?`,
		append(args, limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("users page: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var r UserRow
		var created string
		var last, blocked, tracked sql.NullString // the tracked types are not listed
		if err := rows.Scan(&r.ID, &r.Email, &r.DisplayName, &r.PasswordHash, &r.Role, &r.Locale, &r.Theme, &created, &blocked,
			&r.TrackedTypesChosen, &tracked, &last, &r.Titles); err != nil {
			return nil, 0, err
		}
		if r.CreatedAt, err = parseTime(created); err != nil {
			return nil, 0, fmt.Errorf("user %d created_at: %w", r.ID, err)
		}
		if blocked.Valid {
			t, err := parseTime(blocked.String)
			if err != nil {
				return nil, 0, fmt.Errorf("user %d blocked_at: %w", r.ID, err)
			}
			r.BlockedAt = &t
		}
		if last.Valid {
			t, err := parseTime(last.String)
			if err != nil {
				return nil, 0, fmt.Errorf("user %d last_sign_in_at: %w", r.ID, err)
			}
			r.LastSignInAt = &t
		}
		users = append(users, r)
	}
	return users, total, rows.Err()
}

// DeleteUser deletes an account with everything that is only theirs (library,
// ratings, posters, progress, sessions, tokens, a reset link: the foreign keys
// cascade); the shared catalog stays. The only administrator is never deleted:
// the check is part of the same statement, so two administrators deleting
// each other at the same time can't leave the server without one.
// ErrNotFound when there is no such account, ErrLastAdmin for the last administrator.
func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		DELETE FROM users
		WHERE id = ? AND (role <> 'admin' OR (SELECT COUNT(*) FROM users WHERE role = 'admin') > 1)`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n > 0 {
		// The user's media links went with them; forget the servers and
		// libraries no one else can open.
		if err := deleteUnusedMedia(ctx, tx); err != nil {
			return err
		}
		return tx.Commit()
	}
	tx.Rollback()
	if _, err := s.UserByID(ctx, id); err != nil {
		return err // ErrNotFound
	}
	return ErrLastAdmin
}

// CreatePasswordReset stores a reset link for the user (tokenHash =
// auth.HashToken(token)); it replaces the user's earlier link, which stops
// working. ErrNotFound when there is no such account.
func (s *Store) CreatePasswordReset(ctx context.Context, userID int64, tokenHash string, now, expires time.Time) error {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO password_resets (user_id, token_hash, created_at, expires_at)
		SELECT id, ?, ?, ? FROM users WHERE id = ?
		ON CONFLICT (user_id) DO UPDATE SET
			token_hash = excluded.token_hash, created_at = excluded.created_at, expires_at = excluded.expires_at`,
		tokenHash, formatTime(now), formatTime(expires), userID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	return ErrNotFound
}

// UserByPasswordReset returns the account a live reset link belongs to;
// ErrNotFound for an unknown, used, replaced or expired link.
func (s *Store) UserByPasswordReset(ctx context.Context, tokenHash string, now time.Time) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `
		SELECT `+userColumns+`
		FROM password_resets r JOIN users u ON u.id = r.user_id
		WHERE r.token_hash = ? AND r.expires_at > ?`, tokenHash, formatTime(now)))
}

// ResetPassword uses a live reset link: in one transaction the link is
// deleted (so it works once), the password is replaced, and every session and
// access token of the account is revoked. Returns the account; ErrNotFound for
// an unknown, used, replaced or expired link.
func (s *Store) ResetPassword(ctx context.Context, tokenHash, passwordHash string, now time.Time) (User, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	// The DELETE comes first: the transaction takes the write lock at once,
	// and two requests with the same link can't both get past it.
	var userID int64
	err = tx.QueryRowContext(ctx, `
		DELETE FROM password_resets WHERE token_hash = ? AND expires_at > ? RETURNING user_id`,
		tokenHash, formatTime(now)).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, passwordHash, userID); err != nil {
		return User{}, err
	}
	for _, q := range []string{`DELETE FROM sessions WHERE user_id = ?`, `DELETE FROM access_tokens WHERE user_id = ?`} {
		if _, err := tx.ExecContext(ctx, q, userID); err != nil {
			return User{}, err
		}
	}
	u, err := scanUser(tx.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users u WHERE u.id = ?`, userID))
	if err != nil {
		return User{}, err
	}
	return u, tx.Commit()
}

// DeleteExpiredPasswordResets removes reset links that ended at or before now.
func (s *Store) DeleteExpiredPasswordResets(ctx context.Context, now time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM password_resets WHERE expires_at <= ?`, formatTime(now))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// BlockUser blocks an account: it records when (kept if already blocked) and
// deletes every session of the account, in one transaction, so the user is
// signed out at their next action. Access tokens stay, they are just refused
// while the account is blocked. Data is untouched. ErrNotFound when there is
// no such account, ErrAdminProtected for an administrator (decided in the same
// statement as the block).
func (s *Store) BlockUser(ctx context.Context, id int64, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		UPDATE users SET blocked_at = COALESCE(blocked_at, ?) WHERE id = ? AND role <> 'admin'`,
		formatTime(now), id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		tx.Rollback()
		if _, err := s.UserByID(ctx, id); err != nil {
			return err // ErrNotFound
		}
		return ErrAdminProtected
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// UnblockUser lifts the block (nothing to do for an account that isn't
// blocked). ErrNotFound when there is no such account.
func (s *Store) UnblockUser(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `UPDATE users SET blocked_at = NULL WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	return ErrNotFound
}
