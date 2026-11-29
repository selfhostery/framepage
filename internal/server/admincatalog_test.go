package server

import (
	"net/http"
	"testing"
)

type catalogBody struct {
	Total int `json:"total"`
	Items []struct {
		ID          string `json:"id"`
		TitleID     int64  `json:"titleId"`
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
	_, admin, user := movieEnv(t)
	if b := adminCatalog(t, admin, ""); b.Total != 0 || len(b.Items) != 0 {
		t.Fatalf("empty catalog: %+v", b)
	}
	// One movie only looked at, one added to a list: both are in the catalog.
	preview(t, user, "129", "en")
	addToList(t, user, 157336, "planning", http.StatusCreated)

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
	env, _, user := movieEnv(t)
	expectError(t, user.do(t, http.MethodGet, "/api/admin/catalog", nil), http.StatusForbidden, "forbidden")
	expectError(t, env.newClient().do(t, http.MethodGet, "/api/admin/catalog", nil), http.StatusUnauthorized, "unauthenticated")
}
