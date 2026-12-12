package server

import (
	"net/http"
	"slices"
	"testing"
	"time"
)

type categoriesListBody struct {
	Items []struct {
		Title      string   `json:"title"`
		Categories []string `json:"categories"`
	} `json:"items"`
	Counts         map[string]int `json:"counts"`
	CategoryCounts map[string]int `json:"categoryCounts"`
}

func categoriesList(t *testing.T, c *client, query string) categoriesListBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/library?lang=en&"+query, nil)
	expectStatus(t, resp, http.StatusOK)
	var b categoriesListBody
	decode(t, resp, &b)
	return b
}

func (b categoriesListBody) titles() []string {
	out := []string{}
	for _, it := range b.Items {
		out = append(out, it.Title)
	}
	return out
}

type categoriesBody struct {
	Categories       []string `json:"categories"`
	CategoriesManual bool     `json:"categoriesManual"`
}

func putCategories(t *testing.T, c *client, id string, categories []string, want int) categoriesBody {
	t.Helper()
	resp := c.do(t, http.MethodPut, "/api/admin/catalog/"+id+"/categories", map[string]any{"categories": categories})
	expectStatus(t, resp, want)
	var b categoriesBody
	if want == http.StatusOK {
		decode(t, resp, &b)
	}
	return b
}

// The automatic rule at import: genres and the original language decide.
func TestImportedTitlesGetTheirCategories(t *testing.T) {
	_, _, account := movieEnv(t)
	for _, c := range []struct {
		tmdbID string
		want   []string
	}{
		{"27205", []string{"live_action"}},             // Inception
		{"129", []string{"anime"}},                     // Spirited Away: Animation, Japanese
		{"812", []string{"animation"}},                 // Aladdin
		{"515042", []string{"documentary"}},            // Free Solo
		{"8885", []string{"animation", "documentary"}}, // Waltz with Bashir
	} {
		m := preview(t, account, c.tmdbID, "ru")
		if !slices.Equal(m.Categories, c.want) || m.CategoriesManual {
			t.Errorf("%s: %v (manual %v), want %v", c.tmdbID, m.Categories, m.CategoriesManual, c.want)
		}
	}
	for _, c := range []struct {
		tmdbID int
		want   []string
	}{
		{95396, []string{"live_action"}}, // Severance
		{456, []string{"animation"}},     // The Simpsons
		{1429, []string{"anime"}},        // Attack on Titan
	} {
		s := getSeries(t, account, seriesPid(c.tmdbID), "en")
		if !slices.Equal(s.Categories, c.want) || s.CategoriesManual {
			t.Errorf("series %d: %v (manual %v), want %v", c.tmdbID, s.Categories, s.CategoriesManual, c.want)
		}
	}
}

func TestLibraryFiltersByCategory(t *testing.T) {
	env, _, account := movieEnv(t)
	for _, id := range []int{27205, 129, 812, 8885, 515042} {
		env.advance(time.Minute)
		addToLibrary(t, account, id, "planning", http.StatusCreated)
	}
	e := addToLibrary(t, account, 8885, "planning", http.StatusOK)
	patchEntry(t, account, e.ID, map[string]any{"status": "completed"}, http.StatusOK)

	all := categoriesList(t, account, "")
	wantCategoryCounts := map[string]int{"all": 5, "live_action": 1, "animation": 2, "anime": 1, "documentary": 2}
	if !mapsEqual(all.CategoryCounts, wantCategoryCounts) || all.Counts["all"] != 5 || all.Counts["planning"] != 4 {
		t.Fatalf("no filter: counts %v, categories %v", all.Counts, all.CategoryCounts)
	}
	if all.Items[0].Title != "Free Solo" || !slices.Equal(all.Items[0].Categories, []string{"documentary"}) {
		t.Fatalf("items carry their categories: %+v", all.Items)
	}

	// Waltz with Bashir is animation and documentary: it is in both.
	anim := categoriesList(t, account, "category=animation")
	if !slices.Equal(anim.titles(), []string{"Waltz with Bashir", "Aladdin"}) {
		t.Fatalf("animation: %v", anim.titles())
	}
	// Status counts follow the category; category counts stay the whole library.
	if anim.Counts["all"] != 2 || anim.Counts["completed"] != 1 || anim.Counts["planning"] != 1 || !mapsEqual(anim.CategoryCounts, wantCategoryCounts) {
		t.Fatalf("animation counts: %v %v", anim.Counts, anim.CategoryCounts)
	}
	doc := categoriesList(t, account, "category=documentary&status=completed")
	if !slices.Equal(doc.titles(), []string{"Waltz with Bashir"}) || doc.Counts["all"] != 2 {
		t.Fatalf("documentary and completed: %v %v", doc.titles(), doc.Counts)
	}
	if b := categoriesList(t, account, "category=all"); len(b.Items) != 5 {
		t.Fatalf("category=all: %v", b.titles())
	}

	// A series library has its own categories.
	resp := account.do(t, http.MethodPost, "/api/library", map[string]any{"id": seriesPid(1429), "status": "planning"})
	expectStatus(t, resp, http.StatusCreated)
	series := categoriesList(t, account, "type=series&category=anime")
	if len(series.Items) != 1 || !slices.Equal(series.Items[0].Categories, []string{"anime"}) || series.CategoryCounts["all"] != 1 {
		t.Fatalf("series: %+v %v", series.Items, series.CategoryCounts)
	}
	if b := categoriesList(t, account, "type=series&category=animation"); len(b.Items) != 0 || b.Counts["all"] != 0 || b.CategoryCounts["all"] != 1 {
		t.Fatalf("an empty category is not an empty library: %+v", b)
	}

	for _, q := range []string{"category=cartoon", "category=Anime", "category=performance"} {
		expectError(t, account.do(t, http.MethodGet, "/api/library?"+q, nil), http.StatusUnprocessableEntity, "validation_failed")
	}
}

func TestAdminCatalogFiltersByCategory(t *testing.T) {
	_, admin, account := movieEnv(t)
	for _, id := range []string{"27205", "129", "8885"} {
		preview(t, account, id, "en")
	}
	getSeries(t, account, seriesPid(456), "en")

	var b struct {
		Total int `json:"total"`
		Items []struct {
			Title      string   `json:"title"`
			Categories []string `json:"categories"`
		} `json:"items"`
	}
	resp := admin.do(t, http.MethodGet, "/api/admin/catalog?lang=en&category=animation", nil)
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &b)
	if b.Total != 1 || b.Items[0].Title != "Waltz with Bashir" || !slices.Equal(b.Items[0].Categories, []string{"animation", "documentary"}) {
		t.Fatalf("movies of animation: %+v", b)
	}
	resp = admin.do(t, http.MethodGet, "/api/admin/catalog?lang=en&type=series&category=animation", nil)
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &b)
	if b.Total != 1 || b.Items[0].Title != "The Simpsons" || !slices.Equal(b.Items[0].Categories, []string{"animation"}) {
		t.Fatalf("series of animation: %+v", b)
	}
	if c := adminCatalog(t, admin, "?category=all"); c.Total != 3 {
		t.Fatalf("every category: %+v", c)
	}
	expectError(t, admin.do(t, http.MethodGet, "/api/admin/catalog?category=cartoon", nil), http.StatusUnprocessableEntity, "validation_failed")
}

func TestAdminSetsCategoriesByHand(t *testing.T) {
	_, admin, account := movieEnv(t)
	preview(t, account, "27205", "en") // Inception: live action by the rule
	id := pidOf(27205)

	got := putCategories(t, admin, id, []string{"animation", "live_action"}, http.StatusOK)
	if !slices.Equal(got.Categories, []string{"live_action", "animation"}) || !got.CategoriesManual {
		t.Fatalf("set: %+v", got)
	}
	if m := preview(t, account, "27205", "en"); !slices.Equal(m.Categories, []string{"live_action", "animation"}) || !m.CategoriesManual {
		t.Fatalf("the movie shows them: %v %v", m.Categories, m.CategoriesManual)
	}
	if b := categoriesList(t, account, ""); len(b.Items) != 0 {
		t.Fatalf("setting categories adds nothing to a library: %v", b.titles())
	}

	// Back to automatic.
	resp := admin.do(t, http.MethodDelete, "/api/admin/catalog/"+id+"/categories", nil)
	expectStatus(t, resp, http.StatusOK)
	var reset categoriesBody
	decode(t, resp, &reset)
	if !slices.Equal(reset.Categories, []string{"live_action"}) || reset.CategoriesManual {
		t.Fatalf("reset: %+v", reset)
	}

	// A series too.
	getSeries(t, account, seriesPid(456), "en")
	if got := putCategories(t, admin, seriesPid(456), []string{"animation", "anime"}, http.StatusOK); !slices.Equal(got.Categories, []string{"animation", "anime"}) {
		t.Fatalf("series: %+v", got)
	}
	if s := getSeries(t, account, seriesPid(456), "en"); !slices.Equal(s.Categories, []string{"animation", "anime"}) || !s.CategoriesManual {
		t.Fatalf("the series shows them: %v %v", s.Categories, s.CategoriesManual)
	}
}

func TestSettingCategoriesIsChecked(t *testing.T) {
	env, admin, account := movieEnv(t)
	preview(t, account, "27205", "en")
	id := pidOf(27205)
	path := "/api/admin/catalog/" + id + "/categories"

	// Administrators only, signed in.
	expectError(t, account.do(t, http.MethodPut, path, map[string]any{"categories": []string{"anime"}}), http.StatusForbidden, "forbidden")
	expectError(t, account.do(t, http.MethodDelete, path, nil), http.StatusForbidden, "forbidden")
	expectError(t, env.newClient().do(t, http.MethodPut, path, map[string]any{"categories": []string{"anime"}}), http.StatusUnauthorized, "unauthenticated")
	if m := preview(t, account, "27205", "en"); !slices.Equal(m.Categories, []string{"live_action"}) || m.CategoriesManual {
		t.Fatalf("a user changed nothing: %v", m.Categories)
	}

	for _, body := range []map[string]any{
		{"categories": []string{}},
		{"categories": []string{"cartoon"}},
		{"categories": []string{"anime", "anime"}},
		{"categories": []string{"live_action", "animation", "anime", "documentary", "live_action"}},
	} {
		expectError(t, admin.do(t, http.MethodPut, path, body), http.StatusUnprocessableEntity, "validation_failed")
	}
	expectError(t, admin.do(t, http.MethodPut, path, map[string]any{}), http.StatusUnprocessableEntity, "validation_failed")
	expectError(t, admin.do(t, http.MethodPut, path, map[string]any{"categories": []string{"anime"}, "extra": 1}), http.StatusBadRequest, "bad_request")

	// Not in the catalog (a valid id TMDB may know, but nobody opened it), and no such id.
	expectError(t, admin.do(t, http.MethodPut, "/api/admin/catalog/"+pidOf(129)+"/categories", map[string]any{"categories": []string{"anime"}}), http.StatusNotFound, "title_not_found")
	expectError(t, admin.do(t, http.MethodDelete, "/api/admin/catalog/nope/categories", nil), http.StatusNotFound, "title_not_found")

	// All four at once is fine.
	if got := putCategories(t, admin, id, []string{"documentary", "anime", "animation", "live_action"}, http.StatusOK); len(got.Categories) != 4 {
		t.Fatalf("all four: %+v", got)
	}
}

func mapsEqual(a, b map[string]int) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}
