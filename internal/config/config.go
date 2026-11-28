// Package config loads server settings from environment variables.
package config

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
)

// DefaultAddr is used when FRAMEPAGE_ADDR is empty.
// Port 4080, not 8080: Windows often reserves 7xxx–8xxx blocks for
// Hyper-V/WSL/Docker, which makes 8080 fail with "access forbidden".
const DefaultAddr = "127.0.0.1:4080"

// Config holds everything the server needs to start.
type Config struct {
	// Addr is the host:port the HTTP server listens on (FRAMEPAGE_ADDR).
	Addr string
	// LogLevel is debug, info, warn or error (FRAMEPAGE_LOG_LEVEL).
	LogLevel slog.Level
}

// Load reads the configuration from the process environment.
func Load() (Config, error) {
	return LoadFrom(os.Getenv)
}

// LoadFrom reads the configuration using getenv, which makes it easy to test.
func LoadFrom(getenv func(string) string) (Config, error) {
	cfg := Config{
		Addr:     valueOr(getenv("FRAMEPAGE_ADDR"), DefaultAddr),
		LogLevel: slog.LevelInfo,
	}
	if lvl := getenv("FRAMEPAGE_LOG_LEVEL"); lvl != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(lvl)); err != nil {
			return Config{}, fmt.Errorf("FRAMEPAGE_LOG_LEVEL: %w", err)
		}
	}
	return cfg, nil
}

func valueOr(v, fallback string) string {
	if v = strings.TrimSpace(v); v != "" {
		return v
	}
	return fallback
}
