package store

import (
	"context"
	"path/filepath"
	"testing"
)

func TestRegistrationSetting(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()

	open, err := s.RegistrationOpen(ctx)
	if err != nil || open {
		t.Fatalf("registration must be closed by default: open=%v err=%v", open, err)
	}
	for _, want := range []bool{true, false, true, true} {
		if err := s.SetRegistrationOpen(ctx, want); err != nil {
			t.Fatal(err)
		}
		if got, err := s.RegistrationOpen(ctx); err != nil || got != want {
			t.Fatalf("RegistrationOpen = %v (err %v), want %v", got, err, want)
		}
	}
	// One row, whatever the number of changes.
	var rows int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM app_settings WHERE key = 'registration_open'`).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("rows = %d err=%v, want 1", rows, err)
	}
}

// A value the store didn't write counts as closed: only "1" opens it.
func TestRegistrationSettingUnknownValueIsClosed(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	if err := s.setSetting(ctx, settingRegistrationOpen, "yes"); err != nil {
		t.Fatal(err)
	}
	if open, err := s.RegistrationOpen(ctx); err != nil || open {
		t.Fatalf("open=%v err=%v, want closed", open, err)
	}
}
