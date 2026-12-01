package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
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

func TestTMDBKeySetting(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	if _, ok, err := s.GetTMDBKey(ctx); ok || err != nil {
		t.Fatalf("fresh db: ok=%v err=%v", ok, err)
	}
	when := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	k := TMDBKey{Sealed: "c2VhbGVk", Format: "token", Last4: "wxyz", CheckedAt: when}
	if err := s.SetTMDBKey(ctx, k); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.GetTMDBKey(ctx)
	if err != nil || !ok || got.Sealed != k.Sealed || got.Format != "token" || got.Last4 != "wxyz" || !got.CheckedAt.Equal(when) {
		t.Fatalf("got %+v ok=%v err=%v", got, ok, err)
	}
	k.Format = "api_key"
	if err := s.SetTMDBKey(ctx, k); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := s.GetTMDBKey(ctx); got.Format != "api_key" {
		t.Fatalf("replace: %+v", got)
	}
	// One row, whatever the number of changes.
	var rows int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM app_settings WHERE key = 'tmdb_key'`).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("rows = %d err=%v, want 1", rows, err)
	}
	if err := s.DeleteTMDBKey(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.GetTMDBKey(ctx); ok {
		t.Fatal("key must be gone after delete")
	}
	if err := s.DeleteTMDBKey(ctx); err != nil {
		t.Fatalf("second delete: %v", err)
	}
}

// A value the store didn't write is an error, not "no key": the administrator
// sees a failure instead of a silently lost key.
func TestTMDBKeySettingUnreadableValue(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	if err := s.setSetting(ctx, settingTMDBKey, "not json"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.GetTMDBKey(ctx); ok || err == nil {
		t.Fatalf("ok=%v err=%v, want an error", ok, err)
	}
}

func TestMDBListKeySetting(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	if _, ok, err := s.GetMDBListKey(ctx); ok || err != nil {
		t.Fatalf("fresh db: ok=%v err=%v", ok, err)
	}
	when := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	k := MDBListKey{Sealed: "c2VhbGVk", Last4: "wxyz", CheckedAt: when}
	if err := s.SetMDBListKey(ctx, k); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.GetMDBListKey(ctx)
	if err != nil || !ok || got.Sealed != k.Sealed || got.Last4 != "wxyz" || !got.CheckedAt.Equal(when) {
		t.Fatalf("got %+v ok=%v err=%v", got, ok, err)
	}
	k.Last4 = "abcd"
	if err := s.SetMDBListKey(ctx, k); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := s.GetMDBListKey(ctx); got.Last4 != "abcd" {
		t.Fatalf("replace: %+v", got)
	}
	// The TMDB key is another setting.
	if _, ok, _ := s.GetTMDBKey(ctx); ok {
		t.Fatal("the MDBList key must not be the TMDB key")
	}
	if err := s.DeleteMDBListKey(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.GetMDBListKey(ctx); ok {
		t.Fatal("key must be gone after delete")
	}
	if err := s.DeleteMDBListKey(ctx); err != nil {
		t.Fatalf("second delete: %v", err)
	}
	if err := s.setSetting(ctx, settingMDBListKey, "not json"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.GetMDBListKey(ctx); ok || err == nil {
		t.Fatalf("unreadable value: ok=%v err=%v, want an error", ok, err)
	}
}
