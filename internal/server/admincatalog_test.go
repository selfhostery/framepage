package server

import (
	"net/http"
	"testing"
)

type catalogBody struct {
	Total int `json:"total"`
	Items []struct {
		ID          string `json:"id"`
		TMDBID      int    `json:"tmdbId"`
		Title       string `json:"title"`
		Year        *int   `json:"year"`
		AddedAt     string `json:"addedAt"`
		RefreshedAt string `json:"refreshedAt"`
	} `json:"items"`
}

func adminCatalog(t *testing.T, c *client, query string) catalogBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/admin/catalog"+query, nil)
	expectStatus(t, resp, http.StatusOK)
	var b catalogBody
	decode(t, resp, &b)
	return b
}

func TestAdminSeesTheWholeCatalog(t *testing.T) {
	_, admin, account := movieEnv(t)
	if b := adminCatalog(t, admin, ""); b.Total != 0 || len(b.Items) != 0 {
		t.Fatalf("empty catalog: %+v", b)
	}
	// One movie only looked at, one added to a library: both are in the catalog.
	preview(t, account, "129", "en")
	addToLibrary(t, account, 157336, "planning", http.StatusCreated)

	b := adminCatalog(t, admin, "?lang=ru")
	if b.Total != 2 || len(b.Items) != 2 || b.Items[0].TMDBID != 157336 || b.Items[0].Title != "Интерстеллар" ||
		b.Items[1].TMDBID != 129 || b.Items[0].ID == "" || b.Items[0].AddedAt == "" || b.Items[0].RefreshedAt == "" {
		t.Fatalf("catalog: %+v", b)
	}
	if b := adminCatalog(t, admin, "?limit=1&offset=1&lang=en"); b.Total != 2 || len(b.Items) != 1 || b.Items[0].Title != "Spirited Away" {
		t.Fatalf("second page: %+v", b)
	}
	if b := adminCatalog(t, admin, "?q=spirit"); b.Total != 1 || len(b.Items) != 1 || b.Items[0].TMDBID != 129 {
		t.Fatalf("search: %+v", b)
	}
	for _, q := range []string{"?limit=0", "?limit=101", "?limit=x", "?offset=-1"} {
		expectError(t, admin.do(t, http.MethodGet, "/api/admin/catalog"+q, nil), http.StatusUnprocessableEntity, "validation_failed")
	}
}

func TestOnlyAdminsSeeTheCatalog(t *testing.T) {
	env, _, account := movieEnv(t)
	expectError(t, account.do(t, http.MethodGet, "/api/admin/catalog", nil), http.StatusForbidden, "forbidden")
	expectError(t, env.newClient().do(t, http.MethodGet, "/api/admin/catalog", nil), http.StatusUnauthorized, "unauthenticated")
	expectError(t, account.do(t, http.MethodGet, "/api/admin/catalog?type=series", nil), http.StatusForbidden, "forbidden")
	expectError(t, env.newClient().do(t, http.MethodGet, "/api/admin/catalog?type=series", nil), http.StatusUnauthorized, "unauthenticated")
}

type seriesCatalogBody struct {
	Total int `json:"total"`
	Items []struct {
		ID           string  `json:"id"`
		TMDBID       int     `json:"tmdbId"`
		Title        string  `json:"title"`
		Year         *int    `json:"year"`
		FirstAirDate *string `json:"firstAirDate"`
		LastAirDate  *string `json:"lastAirDate"`
		Status       *string `json:"status"`
		SeasonCount  int     `json:"seasonCount"`
		EpisodeCount int     `json:"episodeCount"`
	} `json:"items"`
}

func seriesCatalog(t *testing.T, c *client, query string) seriesCatalogBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/admin/catalog?type=series"+query, nil)
	expectStatus(t, resp, http.StatusOK)
	var b seriesCatalogBody
	decode(t, resp, &b)
	return b
}

// ?type=series lists the catalog's series with their years and size; without
// a type the catalog stays movies only, as current clients expect.
func TestAdminSeesTheSeriesCatalog(t *testing.T) {
	_, admin, account := movieEnv(t)
	preview(t, account, "129", "en")
	getSeries(t, account, seriesPid(95396), "en")
	getSeries(t, account, seriesPid(1429), "en")

	b := seriesCatalog(t, admin, "&lang=ru")
	if b.Total != 2 || len(b.Items) != 2 || b.Items[0].TMDBID != 1429 || b.Items[1].TMDBID != 95396 {
		t.Fatalf("series catalog: %+v", b)
	}
	aot, sev := b.Items[0], b.Items[1]
	if aot.Title != "Атака титанов" || *aot.Status != "Ended" || *aot.FirstAirDate != "2013-04-07" || *aot.LastAirDate != "2013-04-07" ||
		aot.SeasonCount != 1 || aot.EpisodeCount != 1 || *aot.Year != 2013 {
		t.Fatalf("attack on titan: %+v", aot)
	}
	if sev.ID != seriesPid(95396) || *sev.Status != "Returning Series" || sev.SeasonCount != 2 || sev.EpisodeCount != 5 {
		t.Fatalf("severance: %+v", sev)
	}
	if b := seriesCatalog(t, admin, "&q=severance&limit=1"); b.Total != 1 || len(b.Items) != 1 || b.Items[0].TMDBID != 95396 {
		t.Fatalf("series search: %+v", b)
	}
	if b := seriesCatalog(t, admin, "&limit=1&offset=1"); b.Total != 2 || len(b.Items) != 1 || b.Items[0].TMDBID != 95396 {
		t.Fatalf("series second page: %+v", b)
	}

	// Without a type, and with type=movie: the movie only.
	for _, q := range []string{"", "?type=movie"} {
		if m := adminCatalog(t, admin, q); m.Total != 1 || len(m.Items) != 1 || m.Items[0].TMDBID != 129 {
			t.Fatalf("movies %q: %+v", q, m)
		}
	}
	expectError(t, admin.do(t, http.MethodGet, "/api/admin/catalog?type=anime", nil), http.StatusUnprocessableEntity, "validation_failed")
}
