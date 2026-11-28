package config

import (
	"log/slog"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := LoadFrom(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != DefaultAddr || cfg.DataDir != DefaultDataDir || cfg.TMDBAPIURL != DefaultTMDBAPIURL {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Fatalf("log level = %v, want info", cfg.LogLevel)
	}
}

func TestLoadOverrides(t *testing.T) {
	cfg, err := LoadFrom(env(map[string]string{
		"FRAMEPAGE_ADDR":         "0.0.0.0:9000",
		"FRAMEPAGE_DATA_DIR":     "/srv/framepage",
		"FRAMEPAGE_TMDB_API_URL": "http://127.0.0.1:1234/3/",
		"FRAMEPAGE_LOG_LEVEL":    "debug",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != "0.0.0.0:9000" || cfg.DataDir != "/srv/framepage" {
		t.Fatalf("overrides not applied: %+v", cfg)
	}
	if cfg.TMDBAPIURL != "http://127.0.0.1:1234/3" {
		t.Fatalf("trailing slash not trimmed: %q", cfg.TMDBAPIURL)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Fatalf("log level = %v, want debug", cfg.LogLevel)
	}
}

func TestLoadBadLogLevel(t *testing.T) {
	if _, err := LoadFrom(env(map[string]string{"FRAMEPAGE_LOG_LEVEL": "loud"})); err == nil {
		t.Fatal("expected an error for an unknown log level")
	}
}
