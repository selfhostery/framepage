package catalog

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"testing"

	"framepage/internal/store"
	"framepage/internal/tmdb"
)

func logTo(buf *bytes.Buffer) *slog.Logger { return slog.New(slog.NewTextHandler(buf, nil)) }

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
