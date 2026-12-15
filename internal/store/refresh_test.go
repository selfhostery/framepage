package store

import (
	"bytes"
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRefreshQueueFailuresAndCounts(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	save := func(tmdbID int, typ string, due time.Time) Title {
		t.Helper()
		got, err := s.UpsertTitle(ctx, Title{Type: typ, TMDBID: tmdbID, OriginalTitle: "T", RefreshDueAt: due}, now)
		if err != nil {
			t.Fatal(err)
		}
		if !got.RefreshDueAt.Equal(due) || got.RefreshError != "" || got.RefreshFailedAt != nil {
			t.Fatalf("saved: %+v", got)
		}
		return got
	}
	late := save(1, TitleTypeMovie, now.Add(-time.Hour))
	early := save(2, TitleTypeSeries, now.Add(-48*time.Hour))
	save(3, TitleTypeMovie, now.Add(time.Hour))
	save(4, TitleTypeMovie, now.Add(3*24*time.Hour))
	save(5, TitleTypeMovie, now.Add(30*24*time.Hour))

	// The earliest due comes first, with its type.
	ref, ok, err := s.NextDueTitle(ctx, now, TitleTypes)
	if err != nil || !ok || ref != (TitleRef{ID: early.ID, TMDBID: 2, Type: TitleTypeSeries}) {
		t.Fatalf("next: %+v %v %v", ref, ok, err)
	}
	// Only the types asked for.
	if ref, ok, err := s.NextDueTitle(ctx, now, []string{TitleTypeMovie}); err != nil || !ok || ref.ID != late.ID {
		t.Fatalf("movies only: %+v %v %v", ref, ok, err)
	}
	if _, ok, err := s.NextDueTitle(ctx, now, []string{TitleTypeBook}); ok || err != nil {
		t.Fatalf("books only: %v %v", ok, err)
	}
	if _, ok, err := s.NextDueTitle(ctx, now, nil); ok || err != nil {
		t.Fatalf("no types: %v %v", ok, err)
	}
	c, err := s.RefreshCountsAt(ctx, now)
	if err != nil || c != (RefreshCounts{DueNow: 2, DueIn24Hours: 3, DueIn7Days: 4}) {
		t.Fatalf("counts: %+v %v", c, err)
	}

	// A failure keeps the data, says why and sets the next try.
	if err := s.RecordRefreshFailure(ctx, early.ID, RefreshNotFound, now, now.Add(7*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, err := s.TitleByID(ctx, early.ID)
	if err != nil || got.RefreshError != RefreshNotFound || got.RefreshFailedAt == nil || !got.RefreshFailedAt.Equal(now) ||
		!got.RefreshDueAt.Equal(now.Add(7*24*time.Hour)) || got.OriginalTitle != "T" {
		t.Fatalf("failed: %+v %v", got, err)
	}
	if ref, _, _ := s.NextDueTitle(ctx, now, TitleTypes); ref.ID != late.ID {
		t.Fatalf("next after the failure: %+v", ref)
	}
	if c, _ := s.RefreshCountsAt(ctx, now); c != (RefreshCounts{DueNow: 1, DueIn24Hours: 2, DueIn7Days: 4, Failed: 1}) {
		t.Fatalf("counts after the failure: %+v", c)
	}
	if err := s.RecordRefreshFailure(ctx, 9999, RefreshNotFound, now, now); err != ErrNotFound {
		t.Fatalf("unknown title: %v", err)
	}

	// A save (the next refresh that works) clears the error.
	saved := save(2, TitleTypeSeries, now.Add(24*time.Hour))
	if saved.ID != early.ID {
		t.Fatal("another row")
	}
	// Nothing is due once every title is in the future.
	save(1, TitleTypeMovie, now.Add(time.Minute))
	if _, ok, err := s.NextDueTitle(ctx, now, TitleTypes); ok || err != nil {
		t.Fatalf("nothing is due: %v %v", ok, err)
	}
}

// The update makes every saved title due once, by the time it was last
// fetched, so the oldest data is refreshed first.
func TestMigrationMakesEveryTitleDue(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	old, err := openUpTo(ctx, path, 20)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		tmdbID    int
		refreshed string
	}{{1, "2026-12-01T10:00:00.000Z"}, {2, "2026-11-01T10:00:00.000Z"}} {
		if _, err := old.db.ExecContext(ctx, `INSERT INTO titles (type, tmdb_id, original_title, created_at, refreshed_at)
			VALUES ('movie', ?, 'Old', ?, ?)`, row.tmdbID, row.refreshed, row.refreshed); err != nil {
			t.Fatal(err)
		}
	}
	old.Close()

	s := openTemp(t, path)
	ref, ok, err := s.NextDueTitle(ctx, time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), TitleTypes)
	if err != nil || !ok || ref.TMDBID != 2 {
		t.Fatalf("the oldest first: %+v %v %v", ref, ok, err)
	}
	got, err := s.TitleByID(ctx, ref.ID)
	if err != nil || !got.RefreshDueAt.Equal(got.RefreshedAt) || got.RefreshError != "" {
		t.Fatalf("%+v %v", got, err)
	}
}

// An episode TMDB no longer has goes with the watched marks on it, and the
// log says so.
func TestADroppedEpisodeTakesItsWatchedMarks(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	account, err := s.CreateFirstAdmin(ctx, "admin@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	saved, err := s.ImportTitle(ctx, seriesTitle(SeasonInput{Number: 1,
		Episodes: []EpisodeInput{episode(11, 1, "A"), episode(12, 2, "B")}}), nil, now)
	if err != nil {
		t.Fatal(err)
	}
	eps, err := s.EpisodesOf(ctx, saved.ID, 1)
	if err != nil || len(eps) != 2 {
		t.Fatalf("episodes: %+v %v", eps, err)
	}
	if err := s.SetWatched(ctx, account.ID, []int64{eps[0].ID, eps[1].ID}, true, now); err != nil {
		t.Fatal(err)
	}

	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(prev)
	if _, err := s.ImportTitle(ctx, seriesTitle(SeasonInput{Number: 1, Episodes: []EpisodeInput{episode(12, 1, "B")}}), nil, now); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, "episode_watches"); n != 1 {
		t.Fatalf("watched marks = %d, want 1", n)
	}
	if l := logs.String(); !strings.Contains(l, "watchedMarks=1") || !strings.Contains(l, "episodes=1") {
		t.Fatalf("log: %q", l)
	}
	// A refresh that drops nothing watched says nothing.
	logs.Reset()
	if _, err := s.ImportTitle(ctx, seriesTitle(SeasonInput{Number: 1, Episodes: []EpisodeInput{episode(12, 1, "B")}}), nil, now); err != nil {
		t.Fatal(err)
	}
	if logs.Len() != 0 {
		t.Fatalf("log: %q", logs.String())
	}
}
