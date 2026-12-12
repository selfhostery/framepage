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
type AccountRow struct {
	Account
	// LastSignInAt is nil when the account has not signed in since it was recorded.
	LastSignInAt *time.Time
	// Titles is how many titles are in the user's library.
	Titles int
}

// AccountsPage is one page of all accounts (the administrator's view): newest
// first, optionally narrowed by a substring of the e-mail or the name,
// case-insensitive. total counts every match.
func (s *Store) AccountsPage(ctx context.Context, query string, offset, limit int) (accounts []AccountRow, total int, err error) {
	where, args := ``, []any{}
	if q := strings.TrimSpace(query); q != "" {
		pattern := "%" + likeEscape(NormalizeSearch(q)) + "%"
		where = ` WHERE fp_fold(u.email) LIKE ? ESCAPE '\' OR fp_fold(u.display_name) LIKE ? ESCAPE '\'`
		args = append(args, pattern, pattern)
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM accounts u`+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("accounts count: %w", err)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+accountColumns+`, u.last_sign_in_at,
			(SELECT COUNT(*) FROM library_entries e WHERE e.account_id = u.id)
		FROM accounts u`+where+` ORDER BY u.created_at DESC, u.id DESC LIMIT ? OFFSET ?`,
		append(args, limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("accounts page: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var r AccountRow
		var created string
		var last, blocked, types sql.NullString // the library types are not listed
		if err := rows.Scan(&r.ID, &r.Email, &r.DisplayName, &r.PasswordHash, &r.Role, &r.Locale, &r.Theme, &r.AdminView, &created, &blocked,
			&r.LibraryTypesChosen, &types, &last, &r.Titles); err != nil {
			return nil, 0, err
		}
		if r.CreatedAt, err = parseTime(created); err != nil {
			return nil, 0, fmt.Errorf("account %d created_at: %w", r.ID, err)
		}
		if blocked.Valid {
			t, err := parseTime(blocked.String)
			if err != nil {
				return nil, 0, fmt.Errorf("account %d blocked_at: %w", r.ID, err)
			}
			r.BlockedAt = &t
		}
		if last.Valid {
			t, err := parseTime(last.String)
			if err != nil {
				return nil, 0, fmt.Errorf("account %d last_sign_in_at: %w", r.ID, err)
			}
			r.LastSignInAt = &t
		}
		accounts = append(accounts, r)
	}
	return accounts, total, rows.Err()
}

// DeleteAccount deletes an account with everything that is only theirs (library,
// ratings, posters, progress, sessions, tokens, a reset link: the foreign keys
// cascade); the shared catalog stays. The only administrator is never deleted:
// the check is part of the same statement, so two administrators deleting
// each other at the same time can't leave the server without one.
// ErrNotFound when there is no such account, ErrLastAdmin for the last administrator.
func (s *Store) DeleteAccount(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		DELETE FROM accounts
		WHERE id = ? AND (role <> 'admin' OR (SELECT COUNT(*) FROM accounts WHERE role = 'admin') > 1)`, id)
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
	if _, err := s.AccountByID(ctx, id); err != nil {
		return err // ErrNotFound
	}
	return ErrLastAdmin
}

// CreatePasswordReset stores a reset link for the user (tokenHash =
// auth.HashToken(token)); it replaces the user's earlier link, which stops
// working. ErrNotFound when there is no such account.
func (s *Store) CreatePasswordReset(ctx context.Context, accountID int64, tokenHash string, now, expires time.Time) error {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO password_resets (account_id, token_hash, created_at, expires_at)
		SELECT id, ?, ?, ? FROM accounts WHERE id = ?
		ON CONFLICT (account_id) DO UPDATE SET
			token_hash = excluded.token_hash, created_at = excluded.created_at, expires_at = excluded.expires_at`,
		tokenHash, formatTime(now), formatTime(expires), accountID)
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
func (s *Store) AccountByPasswordReset(ctx context.Context, tokenHash string, now time.Time) (Account, error) {
	return scanAccount(s.db.QueryRowContext(ctx, `
		SELECT `+accountColumns+`
		FROM password_resets r JOIN accounts u ON u.id = r.account_id
		WHERE r.token_hash = ? AND r.expires_at > ?`, tokenHash, formatTime(now)))
}

// ResetPassword uses a live reset link: in one transaction the link is
// deleted (so it works once), the password is replaced, and every session and
// access token of the account is revoked. Returns the account; ErrNotFound for
// an unknown, used, replaced or expired link.
func (s *Store) ResetPassword(ctx context.Context, tokenHash, passwordHash string, now time.Time) (Account, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Account{}, err
	}
	defer tx.Rollback()
	// The DELETE comes first: the transaction takes the write lock at once,
	// and two requests with the same link can't both get past it.
	var accountID int64
	err = tx.QueryRowContext(ctx, `
		DELETE FROM password_resets WHERE token_hash = ? AND expires_at > ? RETURNING account_id`,
		tokenHash, formatTime(now)).Scan(&accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	if err != nil {
		return Account{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET password_hash = ? WHERE id = ?`, passwordHash, accountID); err != nil {
		return Account{}, err
	}
	for _, q := range []string{`DELETE FROM sessions WHERE account_id = ?`, `DELETE FROM access_tokens WHERE account_id = ?`} {
		if _, err := tx.ExecContext(ctx, q, accountID); err != nil {
			return Account{}, err
		}
	}
	u, err := scanAccount(tx.QueryRowContext(ctx, `SELECT `+accountColumns+` FROM accounts u WHERE u.id = ?`, accountID))
	if err != nil {
		return Account{}, err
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

// BlockAccount blocks an account: it records when (kept if already blocked) and
// deletes every session of the account, in one transaction, so the user is
// signed out at their next action. Access tokens stay, they are just refused
// while the account is blocked. Data is untouched. ErrNotFound when there is
// no such account, ErrAdminProtected for an administrator (decided in the same
// statement as the block).
func (s *Store) BlockAccount(ctx context.Context, id int64, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `
		UPDATE accounts SET blocked_at = COALESCE(blocked_at, ?) WHERE id = ? AND role <> 'admin'`,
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
		if _, err := s.AccountByID(ctx, id); err != nil {
			return err // ErrNotFound
		}
		return ErrAdminProtected
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE account_id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// UnblockAccount lifts the block (nothing to do for an account that isn't
// blocked). ErrNotFound when there is no such account.
func (s *Store) UnblockAccount(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `UPDATE accounts SET blocked_at = NULL WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	return ErrNotFound
}
