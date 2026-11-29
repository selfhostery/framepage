package store

import (
	"context"
	"database/sql"
	"errors"
)

// Server-wide setting keys (table app_settings; see docs/database.md).
const settingRegistrationOpen = "registration_open"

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
