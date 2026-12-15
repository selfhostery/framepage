package server

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"framepage/internal/openlibrary/openlibraryfake"
	"framepage/internal/store"
)

// dueBook saves a book in the catalog as if it was imported long ago: old
// data, due for a refresh at once.
func dueBook(t *testing.T, env *testEnv, olID int) store.Title {
	t.Helper()
	saved, err := env.store.SaveBook(context.Background(), store.Title{Type: store.TitleTypeBook, OpenLibraryID: olID, OriginalTitle: "Old",
		Texts: map[string]store.TitleText{"en": {Title: "Old"}}, Book: &store.BookInput{}, RefreshDueAt: env.now().Add(-time.Hour)}, env.now())
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func refreshRound(env *testEnv) {
	env.movies.RefreshRound(context.Background(), 0, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

// olDown makes the fake Open Library answer every request with status.
func olDown(env *testEnv, status int) {
	env.mu.Lock()
	defer env.mu.Unlock()
	env.olHook = func(w http.ResponseWriter, r *http.Request) bool {
		w.WriteHeader(status)
		return true
	}
}

func olUp(env *testEnv) {
	env.mu.Lock()
	defer env.mu.Unlock()
	env.olHook = nil
}

func TestAdminRefreshesABookNow(t *testing.T) {
	env := newTestEnv(t) // no TMDB key: a book needs none
	admin := env.setupAdmin(t)
	book := dueBook(t, env, openlibraryfake.ShiningID)
	got := refreshTitle(t, admin, book.PublicID)
	if got.ID != book.PublicID || got.Title != "The Shining" || got.RefreshError != nil || got.TMDBID != 0 {
		t.Fatalf("book: %+v", got)
	}
	refreshed, _ := time.Parse(time.RFC3339, got.RefreshedAt)
	next, _ := time.Parse(time.RFC3339, got.NextRefreshAt)
	if d := next.Sub(refreshed); d < 29*24*time.Hour || d > 31*24*time.Hour {
		t.Fatalf("a book of 1977 is refreshed monthly: %s → %s", got.RefreshedAt, got.NextRefreshAt)
	}
	if b := openBook(t, admin, openlibraryfake.ShiningID); len(b.Authors) != 1 || len(b.Subjects) == 0 {
		t.Fatalf("after the refresh: %+v", b)
	}

	// A book Open Library no longer has keeps its data.
	lost := dueBook(t, env, 123456789)
	if got := refreshTitle(t, admin, lost.PublicID); got.Title != "Old" || got.RefreshError == nil || got.RefreshError.Code != "not_found" {
		t.Fatalf("lost: %+v", got)
	}

	// A work merged into another since keeps its row and id, with the other's data.
	merged := dueBook(t, env, openlibraryfake.MergedID)
	if got := refreshTitle(t, admin, merged.PublicID); got.ID != merged.PublicID || got.Title != "The Shining" || got.RefreshError != nil {
		t.Fatalf("merged: %+v", got)
	}

	// Open Library's trouble is an error answer; the book stays as it was.
	olDown(env, http.StatusServiceUnavailable)
	expectError(t, admin.do(t, http.MethodPost, "/api/admin/catalog/"+book.PublicID+"/refresh", nil), http.StatusBadGateway, "openlibrary_unavailable")
	olDown(env, http.StatusTooManyRequests)
	expectError(t, admin.do(t, http.MethodPost, "/api/admin/catalog/"+book.PublicID+"/refresh", nil), http.StatusTooManyRequests, "openlibrary_rate_limited")
}

// Without a TMDB key the round still refreshes books.
func TestRefreshRoundOfBooksWithoutTMDBKey(t *testing.T) {
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	dueBook(t, env, openlibraryfake.SapiensID)
	oldTitle(t, env, store.TitleTypeMovie, 157336)
	refreshRound(env)
	st := refreshStatus(t, admin)
	if st.KeySet || st.DueNow != 1 || st.LastRound == nil || st.LastRound.Refreshed != 1 || st.LastRound.StoppedBy != nil {
		t.Fatalf("status: %+v %+v", st, st.LastRound)
	}
	if b := openBook(t, admin, openlibraryfake.SapiensID); b.Title != "Sapiens" {
		t.Fatalf("book: %+v", b)
	}
}

// Trouble of one source stops its titles only: the other's go on.
func TestRefreshRoundKeepsSourcesApart(t *testing.T) {
	env, admin, _ := movieEnv(t)
	book := dueBook(t, env, openlibraryfake.ShiningID)
	oldTitle(t, env, store.TitleTypeMovie, 157336)
	olDown(env, http.StatusServiceUnavailable)
	refreshRound(env)
	st := refreshStatus(t, admin)
	if st.DueNow != 1 || st.LastRound == nil || st.LastRound.Refreshed != 1 || st.LastRound.Failed != 0 ||
		st.LastRound.StoppedBy == nil || *st.LastRound.StoppedBy != "openlibrary_unavailable" {
		t.Fatalf("Open Library down: %+v %+v", st, st.LastRound)
	}
	// The next round brings the book.
	olUp(env)
	refreshRound(env)
	if st := refreshStatus(t, admin); st.DueNow != 0 || st.LastRound.Refreshed != 1 || st.LastRound.StoppedBy != nil {
		t.Fatalf("Open Library back: %+v %+v", st, st.LastRound)
	}
	got, err := env.store.TitleByID(context.Background(), book.ID)
	if err != nil || got.OriginalTitle != "The Shining" {
		t.Fatalf("book: %+v %v", got, err)
	}
}

// Opening a book whose refresh is overdue puts it first in line, without
// waiting for Open Library.
func TestOverdueBookIsRefreshedFirst(t *testing.T) {
	env, _, account := movieEnv(t)
	oldTitle(t, env, store.TitleTypeMovie, 157336)
	book := dueBook(t, env, openlibraryfake.GoodOmensID)
	before := openlibraryfake.Requests.Load()
	if b := openBook(t, account, openlibraryfake.GoodOmensID); b.Title != "Old" {
		t.Fatalf("opened: %+v", b)
	}
	if openlibraryfake.Requests.Load() != before {
		t.Fatal("opening a book in the catalog must not call Open Library")
	}
	// The movie was due earlier, but the opened book goes first: stop the
	// round on TMDB after the book.
	storeKey(t, env, strings.Repeat("0", 32))
	refreshRound(env)
	got, err := env.store.TitleByID(context.Background(), book.ID)
	if err != nil || got.OriginalTitle != "Good Omens" {
		t.Fatalf("book: %+v %v", got, err)
	}
}
