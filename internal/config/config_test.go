package config

import (
	"errors"
	"log/slog"
	"testing"

	"framepage/internal/version"
)

// env makes a getenv function from a map.
func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestDefaults(t *testing.T) {
	cfg, err := LoadFrom(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != DefaultAddr {
		t.Fatalf("Addr = %q, want %q", cfg.Addr, DefaultAddr)
	}
	if cfg.DataDir != DefaultDataDir {
		t.Fatalf("DataDir = %q, want %q", cfg.DataDir, DefaultDataDir)
	}
}

func TestTMDBAPIURL(t *testing.T) {
	cfg, _ := LoadFrom(env(nil))
	if cfg.TMDBAPIURL != DefaultTMDBAPIURL {
		t.Fatalf("TMDBAPIURL = %q, want the real TMDB", cfg.TMDBAPIURL)
	}
	cfg, _ = LoadFrom(env(map[string]string{"FRAMEPAGE_TMDB_API_URL": " https://tmdb.example.com/3 "}))
	if cfg.TMDBAPIURL != "https://tmdb.example.com/3" {
		t.Fatalf("TMDBAPIURL = %q (spaces trimmed)", cfg.TMDBAPIURL)
	}
	// Plain HTTP only when tests say so explicitly: the key travels with every request.
	if _, err := LoadFrom(env(map[string]string{"FRAMEPAGE_TMDB_API_URL": "http://tmdbfake:18081/3"})); !errors.Is(err, ErrTMDBNotHTTPS) {
		t.Fatalf("http without FRAMEPAGE_TMDB_ALLOW_HTTP: err = %v, want ErrTMDBNotHTTPS", err)
	}
	cfg, err := LoadFrom(env(map[string]string{"FRAMEPAGE_TMDB_API_URL": "http://tmdbfake:18081/3", "FRAMEPAGE_TMDB_ALLOW_HTTP": "1"}))
	if err != nil || cfg.TMDBAPIURL != "http://tmdbfake:18081/3" {
		t.Fatalf("http with FRAMEPAGE_TMDB_ALLOW_HTTP=1: %q %v", cfg.TMDBAPIURL, err)
	}
	for _, bad := range []string{"ftp://tmdb.example.com/3", "tmdb.example.com/3", "https://"} {
		if _, err := LoadFrom(env(map[string]string{"FRAMEPAGE_TMDB_API_URL": bad, "FRAMEPAGE_TMDB_ALLOW_HTTP": "1"})); !errors.Is(err, ErrTMDBNotHTTPS) {
			t.Fatalf("%q: err = %v, want ErrTMDBNotHTTPS", bad, err)
		}
	}
	cfg, _ = LoadFrom(env(map[string]string{"FRAMEPAGE_TMDB_API_URL": "  "}))
	if cfg.TMDBAPIURL != DefaultTMDBAPIURL {
		t.Fatalf("blank TMDBAPIURL = %q, want the default", cfg.TMDBAPIURL)
	}
}

func TestTMDBImageURL(t *testing.T) {
	cfg, _ := LoadFrom(env(nil))
	if cfg.TMDBImageURL != DefaultTMDBImageURL {
		t.Fatalf("TMDBImageURL = %q, want the real TMDB", cfg.TMDBImageURL)
	}
	cfg, _ = LoadFrom(env(map[string]string{"FRAMEPAGE_TMDB_IMAGE_URL": " http://tmdbfake:18081/t/p ", "FRAMEPAGE_TMDB_ALLOW_HTTP": "1"}))
	if cfg.TMDBImageURL != "http://tmdbfake:18081/t/p" {
		t.Fatalf("TMDBImageURL = %q (spaces trimmed)", cfg.TMDBImageURL)
	}
	cfg, _ = LoadFrom(env(map[string]string{"FRAMEPAGE_TMDB_IMAGE_URL": "  "}))
	if cfg.TMDBImageURL != DefaultTMDBImageURL {
		t.Fatalf("blank TMDBImageURL = %q, want the default", cfg.TMDBImageURL)
	}
}

func TestDataDirFromEnvironment(t *testing.T) {
	cfg, _ := LoadFrom(env(map[string]string{"FRAMEPAGE_DATA_DIR": " /data "}))
	if cfg.DataDir != "/data" {
		t.Fatalf("DataDir = %q, want /data (spaces trimmed)", cfg.DataDir)
	}
}

func TestAddrFromEnvironment(t *testing.T) {
	cfg, err := LoadFrom(env(map[string]string{"FRAMEPAGE_ADDR": " 0.0.0.0:9000 "}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != "0.0.0.0:9000" {
		t.Fatalf("Addr = %q, want 0.0.0.0:9000 (spaces trimmed)", cfg.Addr)
	}
}

func TestBlankAddrMeansDefault(t *testing.T) {
	cfg, _ := LoadFrom(env(map[string]string{"FRAMEPAGE_ADDR": "   "}))
	if cfg.Addr != DefaultAddr {
		t.Fatalf("Addr = %q, want the default", cfg.Addr)
	}
}

// Development builds log everything; release builds log at info.
func TestLogLevelFollowsBuild(t *testing.T) {
	cases := []struct {
		version string
		want    slog.Level
	}{
		{version.Dev, slog.LevelDebug},
		{"v0.1.0", slog.LevelInfo},
		{"v1.2.3-rc.1", slog.LevelInfo},
	}
	for _, tc := range cases {
		if got := logLevelFor(tc.version); got != tc.want {
			t.Errorf("logLevelFor(%q) = %v, want %v", tc.version, got, tc.want)
		}
	}
}

func TestMDBListAPIURL(t *testing.T) {
	cfg, err := LoadFrom(env(nil))
	if err != nil || cfg.MDBListAPIURL != DefaultMDBListAPIURL {
		t.Fatalf("default: %q %v", cfg.MDBListAPIURL, err)
	}
	cfg, _ = LoadFrom(env(map[string]string{"FRAMEPAGE_MDBLIST_API_URL": " https://mdblist.example.com "}))
	if cfg.MDBListAPIURL != "https://mdblist.example.com" {
		t.Fatalf("MDBListAPIURL = %q (spaces trimmed)", cfg.MDBListAPIURL)
	}
	if _, err := LoadFrom(env(map[string]string{"FRAMEPAGE_MDBLIST_API_URL": "http://mdblist:18081/mdblist"})); !errors.Is(err, ErrMDBListNotHTTPS) {
		t.Fatalf("http without FRAMEPAGE_TMDB_ALLOW_HTTP: err = %v", err)
	}
	cfg, err = LoadFrom(env(map[string]string{"FRAMEPAGE_MDBLIST_API_URL": "http://mdblist:18081/mdblist", "FRAMEPAGE_TMDB_ALLOW_HTTP": "1"}))
	if err != nil || cfg.MDBListAPIURL != "http://mdblist:18081/mdblist" {
		t.Fatalf("http with the flag: %q %v", cfg.MDBListAPIURL, err)
	}
	for _, bad := range []string{"ftp://mdblist.example.com", "mdblist.example.com", "https://"} {
		if _, err := LoadFrom(env(map[string]string{"FRAMEPAGE_MDBLIST_API_URL": bad, "FRAMEPAGE_TMDB_ALLOW_HTTP": "1"})); !errors.Is(err, ErrMDBListNotHTTPS) {
			t.Fatalf("%q: err = %v", bad, err)
		}
	}
}

func TestYouTubeThumbURL(t *testing.T) {
	cfg, err := LoadFrom(env(nil))
	if err != nil || cfg.YouTubeThumbURL != DefaultYouTubeThumbURL || DefaultYouTubeThumbURL != "https://i.ytimg.com/vi" {
		t.Fatalf("default: %q %v", cfg.YouTubeThumbURL, err)
	}
	cfg, err = LoadFrom(env(map[string]string{"FRAMEPAGE_YOUTUBE_THUMB_URL": "  "}))
	if err != nil || cfg.YouTubeThumbURL != DefaultYouTubeThumbURL {
		t.Fatalf("blank: %q %v", cfg.YouTubeThumbURL, err)
	}
	if _, err := LoadFrom(env(map[string]string{"FRAMEPAGE_YOUTUBE_THUMB_URL": "http://thumbs.example.com/vi"})); !errors.Is(err, ErrYouTubeThumbNotHTTPS) {
		t.Fatalf("plain http: %v", err)
	}
	if _, err := LoadFrom(env(map[string]string{"FRAMEPAGE_YOUTUBE_THUMB_URL": "not a url"})); !errors.Is(err, ErrYouTubeThumbNotHTTPS) {
		t.Fatalf("not a url: %v", err)
	}
	cfg, err = LoadFrom(env(map[string]string{"FRAMEPAGE_YOUTUBE_THUMB_URL": "http://tmdbfake:18081/yt/vi", "FRAMEPAGE_TMDB_ALLOW_HTTP": "1"}))
	if err != nil || cfg.YouTubeThumbURL != "http://tmdbfake:18081/yt/vi" {
		t.Fatalf("allowed http: %q %v", cfg.YouTubeThumbURL, err)
	}
}

func TestPlexURLs(t *testing.T) {
	cfg, err := LoadFrom(env(nil))
	if err != nil || cfg.PlexTVURL != "https://plex.tv" || cfg.PlexAppURL != "https://app.plex.tv" {
		t.Fatalf("default: %q %q %v", cfg.PlexTVURL, cfg.PlexAppURL, err)
	}
	for _, name := range []string{"FRAMEPAGE_PLEX_TV_URL", "FRAMEPAGE_PLEX_APP_URL"} {
		if _, err := LoadFrom(env(map[string]string{name: "http://plex.example.com"})); !errors.Is(err, ErrPlexNotHTTPS) {
			t.Fatalf("%s over http: %v", name, err)
		}
		if _, err := LoadFrom(env(map[string]string{name: "not a url"})); !errors.Is(err, ErrPlexNotHTTPS) {
			t.Fatalf("%s not a url: %v", name, err)
		}
	}
	cfg, err = LoadFrom(env(map[string]string{"FRAMEPAGE_PLEX_TV_URL": "http://tmdbfake:18081/plextv",
		"FRAMEPAGE_PLEX_APP_URL": "http://tmdbfake:18081/plexapp", "FRAMEPAGE_TMDB_ALLOW_HTTP": "1"}))
	if err != nil || cfg.PlexTVURL != "http://tmdbfake:18081/plextv" || cfg.PlexAppURL != "http://tmdbfake:18081/plexapp" {
		t.Fatalf("allowed http: %+v %v", cfg, err)
	}
}
