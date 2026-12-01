package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Server-wide setting keys (table app_settings; see docs/database.md).
const (
	settingRegistrationOpen = "registration_open"
	settingTMDBKey          = "tmdb_key"
	settingMDBListKey       = "mdblist_key"
)

func (s *Store) getSetting(ctx context.Context, key string) (string, bool, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return v, err == nil, err
}

func (s *Store) setSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO app_settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value,
			updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')`, key, value)
	return err
}

// RegistrationOpen reports whether anyone may sign up. Closed by default.
func (s *Store) RegistrationOpen(ctx context.Context) (bool, error) {
	v, ok, err := s.getSetting(ctx, settingRegistrationOpen)
	return ok && v == "1", err
}

// SetRegistrationOpen opens or closes sign-up.
func (s *Store) SetRegistrationOpen(ctx context.Context, open bool) error {
	v := "0"
	if open {
		v = "1"
	}
	return s.setSetting(ctx, settingRegistrationOpen, v)
}

// TMDBKey is the server's TMDB key as stored: the key itself only encrypted.
type TMDBKey struct {
	Sealed    string    `json:"sealed"` // the key sealed by internal/secret; never the key itself
	Format    string    `json:"format"` // "token" or "api_key"
	Last4     string    `json:"last4"`  // shown to the administrator to recognise the key
	CheckedAt time.Time `json:"checkedAt"`
}

// GetTMDBKey returns the stored key; ok is false when none is set.
func (s *Store) GetTMDBKey(ctx context.Context) (k TMDBKey, ok bool, err error) {
	v, ok, err := s.getSetting(ctx, settingTMDBKey)
	if err != nil || !ok {
		return TMDBKey{}, false, err
	}
	if err := json.Unmarshal([]byte(v), &k); err != nil {
		return TMDBKey{}, false, fmt.Errorf("stored TMDB key: %w", err)
	}
	return k, true, nil
}

// SetTMDBKey stores (replaces) the server's TMDB key.
func (s *Store) SetTMDBKey(ctx context.Context, k TMDBKey) error {
	b, err := json.Marshal(k)
	if err != nil {
		return err
	}
	return s.setSetting(ctx, settingTMDBKey, string(b))
}

// DeleteTMDBKey removes the key. Deleting a missing key is not an error.
func (s *Store) DeleteTMDBKey(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM app_settings WHERE key = ?`, settingTMDBKey)
	return err
}

// MDBListKey is the server's MDBList key as stored: the key itself only
// encrypted. MDBList keys have no format to tell apart, unlike TMDB's.
type MDBListKey struct {
	Sealed    string    `json:"sealed"` // the key sealed by internal/secret; never the key itself
	Last4     string    `json:"last4"`  // shown to the administrator to recognise the key
	CheckedAt time.Time `json:"checkedAt"`
}

// GetMDBListKey returns the stored key; ok is false when none is set.
func (s *Store) GetMDBListKey(ctx context.Context) (k MDBListKey, ok bool, err error) {
	v, ok, err := s.getSetting(ctx, settingMDBListKey)
	if err != nil || !ok {
		return MDBListKey{}, false, err
	}
	if err := json.Unmarshal([]byte(v), &k); err != nil {
		return MDBListKey{}, false, fmt.Errorf("stored MDBList key: %w", err)
	}
	return k, true, nil
}

// SetMDBListKey stores (replaces) the server's MDBList key.
func (s *Store) SetMDBListKey(ctx context.Context, k MDBListKey) error {
	b, err := json.Marshal(k)
	if err != nil {
		return err
	}
	return s.setSetting(ctx, settingMDBListKey, string(b))
}

// DeleteMDBListKey removes the key. Deleting a missing key is not an error.
func (s *Store) DeleteMDBListKey(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM app_settings WHERE key = ?`, settingMDBListKey)
	return err
}
