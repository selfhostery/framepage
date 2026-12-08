package catalog

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"framepage/internal/store"
	"framepage/internal/tmdb"
)

func logTo(buf *bytes.Buffer) *slog.Logger { return slog.New(slog.NewTextHandler(buf, nil)) }

// Opening a title already first in line (a round stopped at it) wakes the job
// all the same, without a second place in the line.
func TestOpeningATitleAlreadyFirstWakesTheJob(t *testing.T) {
	s := &Service{Now: func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }}
	due := store.Title{ID: 7, RefreshDueAt: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)}
	s.refreshSoon(due)
	<-s.refreshNudged()
	s.refreshSoon(due)
	select {
	case <-s.refreshNudged():
	default:
		t.Fatal("no wake")
	}
	if len(s.refresh.first) != 1 {
		t.Fatalf("first: %v", s.refresh.first)
	}
}

// A problem of one title is recorded on it and the refresh goes on; anything
// else may hit every title and stops the round, with the code the API uses.
func TestRefreshTellsAProblemOfOneTitleFromTrouble(t *testing.T) {
	for _, c := range []struct {
		err  error
		code string
	}{
		{ErrNotFound, store.RefreshNotFound},
		{tmdb.ErrNotFound, store.RefreshNotFound},
		{fmt.Errorf("x: %w %w", errWrongAnswer, tmdb.ErrUnavailable), store.RefreshWrongAnswer},
		{tmdb.ErrRateLimited, ""},
		{errors.New("open TMDB key"), ""},
		{fmt.Errorf("x: %w", tmdb.ErrRejected), ""},
	} {
		if got := refreshErrorCode(c.err); got != c.code || titleOnly(c.err) != (c.code != "") {
			t.Errorf("%v: code %q, want %q", c.err, got, c.code)
		}
	}
	for _, c := range []struct {
		err  error
		code string
	}{
		{tmdb.ErrRejected, RefreshStopKeyRejected},
		{ErrNoKey, RefreshStopKeyRejected},
		{tmdb.ErrRateLimited, RefreshStopRateLimited},
		{fmt.Errorf("%w (status 502)", tmdb.ErrUnavailable), RefreshStopUnavailable},
		{errors.New("database is locked"), RefreshStopInternal},
	} {
		if got := stopCode(c.err); got != c.code {
			t.Errorf("%v: stop code %q, want %q", c.err, got, c.code)
		}
	}
}
