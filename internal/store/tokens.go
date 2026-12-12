package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// MaxAccessTokens is how many personal access tokens one account may have.
const MaxAccessTokens = 25

// ErrTooManyTokens: the account already has MaxAccessTokens tokens.
var ErrTooManyTokens = errors.New("store: too many access tokens")

// touchEvery is how often a token's last-used time is rewritten at most, so
// using a token doesn't write to the database on every request.
const touchEvery = time.Hour

// AccessToken is a personal access token's record. The token itself is never
// stored, only its hash, which never leaves the store.
type AccessToken struct {
	ID        int64
	AccountID int64
	Name      string
	// Scopes is ["read"] or ["read", "write"].
	Scopes    []string
	CreatedAt time.Time
	// ExpiresAt is nil for a token that never expires.
	ExpiresAt *time.Time
	// LastUsedAt is nil until the token is first used.
	LastUsedAt *time.Time
}

const tokenColumns = `t.id, t.account_id, t.name, t.scopes, t.created_at, t.expires_at, t.last_used_at`

func scanToken(row interface{ Scan(...any) error }) (AccessToken, error) {
	var t AccessToken
	var scopes, created string
	var expires, used sql.NullString
	if err := row.Scan(&t.ID, &t.AccountID, &t.Name, &scopes, &created, &expires, &used); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return AccessToken{}, ErrNotFound
		}
		return AccessToken{}, err
	}
	if err := json.Unmarshal([]byte(scopes), &t.Scopes); err != nil {
		return AccessToken{}, fmt.Errorf("access token %d scopes: %w", t.ID, err)
	}
	var err error
	if t.CreatedAt, err = parseTime(created); err != nil {
		return AccessToken{}, fmt.Errorf("access token %d created_at: %w", t.ID, err)
	}
	for _, f := range []struct {
		src sql.NullString
		dst **time.Time
	}{{expires, &t.ExpiresAt}, {used, &t.LastUsedAt}} {
		if !f.src.Valid {
			continue
		}
		v, err := parseTime(f.src.String)
		if err != nil {
			return AccessToken{}, fmt.Errorf("access token %d time: %w", t.ID, err)
		}
		*f.dst = &v
	}
	return t, nil
}

func nullTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return formatTime(*t)
}

// CreateAccessToken stores a token (hash = auth.HashToken(token)) and returns
// the record with its id. It refuses with ErrTooManyTokens when the user
// already has MaxAccessTokens; the count and the insert are one statement, so
// simultaneous requests can't exceed the limit.
func (s *Store) CreateAccessToken(ctx context.Context, t AccessToken, hash string) (AccessToken, error) {
	scopes, err := json.Marshal(t.Scopes)
	if err != nil {
		return AccessToken{}, err
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO access_tokens (account_id, name, token_hash, scopes, created_at, expires_at)
		SELECT ?, ?, ?, ?, ?, ?
		WHERE (SELECT COUNT(*) FROM access_tokens WHERE account_id = ?) < ?`,
		t.AccountID, t.Name, hash, string(scopes), formatTime(t.CreatedAt), nullTime(t.ExpiresAt), t.AccountID, MaxAccessTokens)
	if err != nil {
		return AccessToken{}, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return AccessToken{}, err
	} else if n == 0 {
		return AccessToken{}, ErrTooManyTokens
	}
	id, err := res.LastInsertId()
	if err != nil {
		return AccessToken{}, err
	}
	t.ID = id
	t.LastUsedAt = nil
	return t, nil
}

// AccessTokens lists the user's tokens, newest first.
func (s *Store) AccessTokens(ctx context.Context, accountID int64) ([]AccessToken, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+tokenColumns+` FROM access_tokens t WHERE t.account_id = ? ORDER BY t.created_at DESC, t.id DESC`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AccessToken{}
	for rows.Next() {
		t, err := scanToken(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// DeleteAccessToken revokes one of the user's tokens; ErrNotFound when the
// token doesn't exist or belongs to someone else.
func (s *Store) DeleteAccessToken(ctx context.Context, accountID, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM access_tokens WHERE id = ? AND account_id = ?`, id, accountID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

// AccountByAccessToken returns the account and the record of a live token, or
// ErrNotFound when the hash is unknown or the token has expired. The account
// is read fresh, so a changed role applies at once.
func (s *Store) AccountByAccessToken(ctx context.Context, hash string, now time.Time) (Account, AccessToken, error) {
	u, err := scanAccount(s.db.QueryRowContext(ctx, `
		SELECT `+accountColumns+`
		FROM access_tokens t JOIN accounts u ON u.id = t.account_id
		WHERE t.token_hash = ? AND (t.expires_at IS NULL OR t.expires_at > ?)`, hash, formatTime(now)))
	if err != nil {
		return Account{}, AccessToken{}, err
	}
	t, err := scanToken(s.db.QueryRowContext(ctx, `
		SELECT `+tokenColumns+` FROM access_tokens t WHERE t.token_hash = ?`, hash))
	if err != nil {
		return Account{}, AccessToken{}, err
	}
	return u, t, nil
}

// TouchAccessToken records that the token was used, but only when it was
// never used or last used over an hour ago.
func (s *Store) TouchAccessToken(ctx context.Context, id int64, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE access_tokens SET last_used_at = ?
		WHERE id = ? AND (last_used_at IS NULL OR last_used_at <= ?)`,
		formatTime(now), id, formatTime(now.Add(-touchEvery)))
	return err
}
