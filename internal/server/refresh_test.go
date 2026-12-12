package server

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"framepage/internal/store"
	"framepage/internal/tmdb/tmdbfake"
)

type refreshRowBody struct {
	ID            string `json:"id"`
	TMDBID        int    `json:"tmdbId"`
	Title         string `json:"title"`
	RefreshedAt   string `json:"refreshedAt"`
	NextRefreshAt string `json:"nextRefreshAt"`
	RefreshError  *struct {
		Code string `json:"code"`
		At   string `json:"at"`
	} `json:"refreshError"`
	SeasonCount *int `json:"seasonCount"`
}

type refreshStatusBody struct {
	KeySet       bool `json:"keySet"`
	Running      bool `json:"running"`
	DueNow       int  `json:"dueNow"`
	DueIn24Hours int  `json:"dueIn24Hours"`
	DueIn7Days   int  `json:"dueIn7Days"`
	Failed       int  `json:"failed"`
	LastRound    *struct {
		StartedAt  string  `json:"startedAt"`
		FinishedAt *string `json:"finishedAt"`
		Refreshed  int     `json:"refreshed"`
		Failed     int     `json:"failed"`
		StoppedBy  *string `json:"stoppedBy"`
	} `json:"lastRound"`
}

func refreshTitle(t *testing.T, c *client, id string) refreshRowBody {
	t.Helper()
	resp := c.do(t, http.MethodPost, "/api/admin/catalog/"+id+"/refresh?lang=en", nil)
	expectStatus(t, resp, http.StatusOK)
	var b refreshRowBody
	decode(t, resp, &b)
	return b
}

func refreshStatus(t *testing.T, c *client) refreshStatusBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/admin/refresh", nil)
	expectStatus(t, resp, http.StatusOK)
	var b refreshStatusBody
	decode(t, resp, &b)
	return b
}

// oldTitle saves a title as an older server did, due for a refresh at once.
func oldTitle(t *testing.T, env *testEnv, typ string, tmdbID int) store.Title {
	t.Helper()
	saved, err := env.store.UpsertTitle(context.Background(), store.Title{Type: typ, TMDBID: tmdbID, OriginalTitle: "Old",
		Texts: map[string]store.TitleText{"en": {Title: "Old"}}, RefreshDueAt: env.now().Add(-time.Hour)}, env.now())
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func TestAdminRefreshesATitleNow(t *testing.T) {
	env, admin, account := movieEnv(t)
	movie := oldTitle(t, env, store.TitleTypeMovie, 157336)
	show := oldTitle(t, env, store.TitleTypeSeries, 95396)

	got := refreshTitle(t, admin, movie.PublicID)
	if got.ID != movie.PublicID || got.Title != "Interstellar" || got.RefreshError != nil || got.SeasonCount != nil {
		t.Fatalf("movie: %+v", got)
	}
	refreshed, _ := time.Parse(time.RFC3339, got.RefreshedAt)
	next, _ := time.Parse(time.RFC3339, got.NextRefreshAt)
	if d := next.Sub(refreshed); d < 29*24*time.Hour || d > 31*24*time.Hour {
		t.Fatalf("an old movie is refreshed monthly: %s → %s", got.RefreshedAt, got.NextRefreshAt)
	}
	if s := refreshTitle(t, admin, show.PublicID); s.Title != "Severance" || s.SeasonCount == nil || *s.SeasonCount != 2 {
		t.Fatalf("series: %+v", s)
	}
	// The catalog rows carry the same fields.
	b := adminCatalog(t, admin, "?lang=en")
	if len(b.Items) != 1 || b.Items[0].Title != "Interstellar" {
		t.Fatalf("catalog: %+v", b)
	}

	expectError(t, admin.do(t, http.MethodPost, "/api/admin/catalog/"+pidOf(999999)+"/refresh", nil), http.StatusNotFound, "title_not_found")
	expectError(t, admin.do(t, http.MethodPost, "/api/admin/catalog/nonsense/refresh", nil), http.StatusNotFound, "title_not_found")
	expectError(t, account.do(t, http.MethodPost, "/api/admin/catalog/"+movie.PublicID+"/refresh", nil), http.StatusForbidden, "forbidden")
	expectError(t, env.newClient().do(t, http.MethodPost, "/api/admin/catalog/"+movie.PublicID+"/refresh", nil), http.StatusUnauthorized, "unauthenticated")
}

// A title TMDB no longer has keeps its data; the answer, the catalog row and
// the status say why it failed.
func TestARefreshTMDBCannotDoIsOnTheRow(t *testing.T) {
	env, admin, _ := movieEnv(t)
	lost := oldTitle(t, env, store.TitleTypeMovie, 1)
	got := refreshTitle(t, admin, lost.PublicID)
	if got.Title != "Old" || got.RefreshError == nil || got.RefreshError.Code != "not_found" || got.RefreshError.At == "" {
		t.Fatalf("lost: %+v", got)
	}
	resp := admin.do(t, http.MethodGet, "/api/admin/catalog?lang=en", nil)
	expectStatus(t, resp, http.StatusOK)
	var b struct {
		Items []refreshRowBody `json:"items"`
	}
	decode(t, resp, &b)
	if len(b.Items) != 1 || b.Items[0].RefreshError == nil || b.Items[0].RefreshError.Code != "not_found" {
		t.Fatalf("catalog: %+v", b.Items)
	}
	if st := refreshStatus(t, admin); st.Failed != 1 || st.DueNow != 0 {
		t.Fatalf("status: %+v", st)
	}
}

func TestARefreshNowNeedsTMDB(t *testing.T) {
	env, admin, _ := movieEnv(t)
	movie := oldTitle(t, env, store.TitleTypeMovie, 157336)
	storeKey(t, env, tmdbfake.BusyAPIKey)
	expectError(t, admin.do(t, http.MethodPost, "/api/admin/catalog/"+movie.PublicID+"/refresh", nil), http.StatusTooManyRequests, "tmdb_rate_limited")
	storeKey(t, env, tmdbfake.BrokenAPIKey)
	expectError(t, admin.do(t, http.MethodPost, "/api/admin/catalog/"+movie.PublicID+"/refresh", nil), http.StatusBadGateway, "tmdb_unavailable")
	storeKey(t, env, tmdbfake.RejectedAPIKey)
	expectError(t, admin.do(t, http.MethodPost, "/api/admin/catalog/"+movie.PublicID+"/refresh", nil), http.StatusBadGateway, "tmdb_key_rejected")
	expectStatus(t, admin.do(t, http.MethodDelete, "/api/admin/tmdb", nil), http.StatusNoContent)
	expectError(t, admin.do(t, http.MethodPost, "/api/admin/catalog/"+movie.PublicID+"/refresh", nil), http.StatusConflict, "tmdb_key_missing")
	if st := refreshStatus(t, admin); st.KeySet || st.DueNow != 1 {
		t.Fatalf("status without a key: %+v", st)
	}
}

func TestRefreshStatusAndRun(t *testing.T) {
	env, admin, account := movieEnv(t)
	preview(t, account, "157336", "en") // imported now: due in a month
	oldTitle(t, env, store.TitleTypeMovie, 129)
	oldTitle(t, env, store.TitleTypeMovie, 1)

	st := refreshStatus(t, admin)
	if !st.KeySet || st.Running || st.DueNow != 2 || st.DueIn24Hours != 2 || st.DueIn7Days != 2 || st.Failed != 0 || st.LastRound != nil {
		t.Fatalf("before: %+v", st)
	}
	resp := admin.do(t, http.MethodPost, "/api/admin/refresh/run", nil)
	expectStatus(t, resp, http.StatusAccepted)
	var asked refreshStatusBody
	decode(t, resp, &asked)
	if asked.DueNow != 2 {
		t.Fatalf("run: %+v", asked)
	}

	// The round itself (main runs it in the background).
	env.movies.RefreshRound(context.Background(), 0, slog.New(slog.NewTextHandler(io.Discard, nil)))
	st = refreshStatus(t, admin)
	if st.DueNow != 0 || st.Failed != 1 || st.LastRound == nil || st.LastRound.Refreshed != 1 || st.LastRound.Failed != 1 ||
		st.LastRound.StoppedBy != nil || st.LastRound.FinishedAt == nil {
		t.Fatalf("after: %+v %+v", st, st.LastRound)
	}

	// A round stopped by TMDB says why.
	oldTitle(t, env, store.TitleTypeMovie, 27205)
	storeKey(t, env, tmdbfake.BusyAPIKey)
	env.movies.RefreshRound(context.Background(), 0, slog.New(slog.NewTextHandler(io.Discard, nil)))
	st = refreshStatus(t, admin)
	if st.DueNow != 1 || st.LastRound == nil || st.LastRound.StoppedBy == nil || *st.LastRound.StoppedBy != "tmdb_rate_limited" {
		t.Fatalf("stopped: %+v %+v", st, st.LastRound)
	}

	// The POSTs change something: JSON only, from this site only.
	for _, path := range []string{"/api/admin/refresh/run", "/api/admin/catalog/" + pidOf(157336) + "/refresh"} {
		expectError(t, admin.doWith(t, http.MethodPost, path, nil, map[string]string{"Content-Type": "text/plain"}),
			http.StatusUnsupportedMediaType, "json_required")
		expectError(t, admin.doWith(t, http.MethodPost, path, nil, map[string]string{"Sec-Fetch-Site": "cross-site"}),
			http.StatusForbidden, "cross_site")
	}

	for _, c := range []struct{ method, path string }{{http.MethodGet, "/api/admin/refresh"}, {http.MethodPost, "/api/admin/refresh/run"}} {
		expectError(t, account.do(t, c.method, c.path, nil), http.StatusForbidden, "forbidden")
		expectError(t, env.newClient().do(t, c.method, c.path, nil), http.StatusUnauthorized, "unauthenticated")
	}
}
