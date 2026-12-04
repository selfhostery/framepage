package server

import (
	"net/http"
	"slices"
	"testing"
	"time"
)

type kindsListBody struct {
	Items []struct {
		Title string   `json:"title"`
		Kinds []string `json:"kinds"`
	} `json:"items"`
	Counts     map[string]int `json:"counts"`
	KindCounts map[string]int `json:"kindCounts"`
}

func kindsList(t *testing.T, c *client, query string) kindsListBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/list?lang=en&"+query, nil)
	expectStatus(t, resp, http.StatusOK)
	var b kindsListBody
	decode(t, resp, &b)
	return b
}

func (b kindsListBody) titles() []string {
	out := []string{}
	for _, it := range b.Items {
		out = append(out, it.Title)
	}
	return out
}

type kindsBody struct {
	Kinds       []string `json:"kinds"`
	KindsManual bool     `json:"kindsManual"`
}

func putKinds(t *testing.T, c *client, id string, kinds []string, want int) kindsBody {
	t.Helper()
	resp := c.do(t, http.MethodPut, "/api/admin/catalog/"+id+"/kinds", map[string]any{"kinds": kinds})
	expectStatus(t, resp, want)
	var b kindsBody
	if want == http.StatusOK {
		decode(t, resp, &b)
	}
	return b
}

// The automatic rule at import: genres and the original language decide.
func TestImportedTitlesGetTheirKinds(t *testing.T) {
	_, _, user := movieEnv(t)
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
		m := preview(t, user, c.tmdbID, "ru")
		if !slices.Equal(m.Kinds, c.want) || m.KindsManual {
			t.Errorf("%s: %v (manual %v), want %v", c.tmdbID, m.Kinds, m.KindsManual, c.want)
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
		s := getSeries(t, user, seriesPid(c.tmdbID), "en")
		if !slices.Equal(s.Kinds, c.want) || s.KindsManual {
			t.Errorf("series %d: %v (manual %v), want %v", c.tmdbID, s.Kinds, s.KindsManual, c.want)
		}
	}
}

func TestListFiltersByKind(t *testing.T) {
	env, _, user := movieEnv(t)
	for _, id := range []int{27205, 129, 812, 8885, 515042} {
		env.advance(time.Minute)
		addToList(t, user, id, "planning", http.StatusCreated)
	}
	e := addToList(t, user, 8885, "planning", http.StatusOK)
	patchEntry(t, user, e.ID, map[string]any{"status": "completed"}, http.StatusOK)

	all := kindsList(t, user, "")
	wantKindCounts := map[string]int{"all": 5, "live_action": 1, "animation": 2, "anime": 1, "documentary": 2}
	if !mapsEqual(all.KindCounts, wantKindCounts) || all.Counts["all"] != 5 || all.Counts["planning"] != 4 {
		t.Fatalf("no filter: counts %v, kinds %v", all.Counts, all.KindCounts)
	}
	if all.Items[0].Title != "Free Solo" || !slices.Equal(all.Items[0].Kinds, []string{"documentary"}) {
		t.Fatalf("items carry their kinds: %+v", all.Items)
	}

	// Waltz with Bashir is animation and documentary: it is in both.
	anim := kindsList(t, user, "kind=animation")
	if !slices.Equal(anim.titles(), []string{"Waltz with Bashir", "Aladdin"}) {
		t.Fatalf("animation: %v", anim.titles())
	}
	// Status counts follow the kind; kind counts stay the whole list.
	if anim.Counts["all"] != 2 || anim.Counts["completed"] != 1 || anim.Counts["planning"] != 1 || !mapsEqual(anim.KindCounts, wantKindCounts) {
		t.Fatalf("animation counts: %v %v", anim.Counts, anim.KindCounts)
	}
	doc := kindsList(t, user, "kind=documentary&status=completed")
	if !slices.Equal(doc.titles(), []string{"Waltz with Bashir"}) || doc.Counts["all"] != 2 {
		t.Fatalf("documentary and completed: %v %v", doc.titles(), doc.Counts)
	}
	if b := kindsList(t, user, "kind=all"); len(b.Items) != 5 {
		t.Fatalf("kind=all: %v", b.titles())
	}

	// A series list has its own kinds.
	resp := user.do(t, http.MethodPost, "/api/list", map[string]any{"id": seriesPid(1429), "status": "planning"})
	expectStatus(t, resp, http.StatusCreated)
	series := kindsList(t, user, "type=series&kind=anime")
	if len(series.Items) != 1 || !slices.Equal(series.Items[0].Kinds, []string{"anime"}) || series.KindCounts["all"] != 1 {
		t.Fatalf("series: %+v %v", series.Items, series.KindCounts)
	}
	if b := kindsList(t, user, "type=series&kind=animation"); len(b.Items) != 0 || b.Counts["all"] != 0 || b.KindCounts["all"] != 1 {
		t.Fatalf("an empty kind is not an empty list: %+v", b)
	}

	for _, q := range []string{"kind=cartoon", "kind=Anime", "kind=performance"} {
		expectError(t, user.do(t, http.MethodGet, "/api/list?"+q, nil), http.StatusUnprocessableEntity, "validation_failed")
	}
}

func TestAdminCatalogFiltersByKind(t *testing.T) {
	_, admin, user := movieEnv(t)
	for _, id := range []string{"27205", "129", "8885"} {
		preview(t, user, id, "en")
	}
	getSeries(t, user, seriesPid(456), "en")

	var b struct {
		Total int `json:"total"`
		Items []struct {
			Title string   `json:"title"`
			Kinds []string `json:"kinds"`
		} `json:"items"`
	}
	resp := admin.do(t, http.MethodGet, "/api/admin/catalog?lang=en&kind=animation", nil)
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &b)
	if b.Total != 1 || b.Items[0].Title != "Waltz with Bashir" || !slices.Equal(b.Items[0].Kinds, []string{"animation", "documentary"}) {
		t.Fatalf("movies of animation: %+v", b)
	}
	resp = admin.do(t, http.MethodGet, "/api/admin/catalog?lang=en&type=series&kind=animation", nil)
	expectStatus(t, resp, http.StatusOK)
	decode(t, resp, &b)
	if b.Total != 1 || b.Items[0].Title != "The Simpsons" || !slices.Equal(b.Items[0].Kinds, []string{"animation"}) {
		t.Fatalf("series of animation: %+v", b)
	}
	if c := adminCatalog(t, admin, "?kind=all"); c.Total != 3 {
		t.Fatalf("every kind: %+v", c)
	}
	expectError(t, admin.do(t, http.MethodGet, "/api/admin/catalog?kind=cartoon", nil), http.StatusUnprocessableEntity, "validation_failed")
}

func TestAdminSetsKindsByHand(t *testing.T) {
	_, admin, user := movieEnv(t)
	preview(t, user, "27205", "en") // Inception: live action by the rule
	id := pidOf(27205)

	got := putKinds(t, admin, id, []string{"animation", "live_action"}, http.StatusOK)
	if !slices.Equal(got.Kinds, []string{"live_action", "animation"}) || !got.KindsManual {
		t.Fatalf("set: %+v", got)
	}
	if m := preview(t, user, "27205", "en"); !slices.Equal(m.Kinds, []string{"live_action", "animation"}) || !m.KindsManual {
		t.Fatalf("the movie shows them: %v %v", m.Kinds, m.KindsManual)
	}
	if b := kindsList(t, user, ""); len(b.Items) != 0 {
		t.Fatalf("setting kinds adds nothing to a list: %v", b.titles())
	}

	// Back to automatic.
	resp := admin.do(t, http.MethodDelete, "/api/admin/catalog/"+id+"/kinds", nil)
	expectStatus(t, resp, http.StatusOK)
	var reset kindsBody
	decode(t, resp, &reset)
	if !slices.Equal(reset.Kinds, []string{"live_action"}) || reset.KindsManual {
		t.Fatalf("reset: %+v", reset)
	}

	// A series too.
	getSeries(t, user, seriesPid(456), "en")
	if got := putKinds(t, admin, seriesPid(456), []string{"animation", "anime"}, http.StatusOK); !slices.Equal(got.Kinds, []string{"animation", "anime"}) {
		t.Fatalf("series: %+v", got)
	}
	if s := getSeries(t, user, seriesPid(456), "en"); !slices.Equal(s.Kinds, []string{"animation", "anime"}) || !s.KindsManual {
		t.Fatalf("the series shows them: %v %v", s.Kinds, s.KindsManual)
	}
}

func TestSettingKindsIsChecked(t *testing.T) {
	env, admin, user := movieEnv(t)
	preview(t, user, "27205", "en")
	id := pidOf(27205)
	path := "/api/admin/catalog/" + id + "/kinds"

	// Administrators only, signed in.
	expectError(t, user.do(t, http.MethodPut, path, map[string]any{"kinds": []string{"anime"}}), http.StatusForbidden, "forbidden")
	expectError(t, user.do(t, http.MethodDelete, path, nil), http.StatusForbidden, "forbidden")
	expectError(t, env.newClient().do(t, http.MethodPut, path, map[string]any{"kinds": []string{"anime"}}), http.StatusUnauthorized, "unauthenticated")
	if m := preview(t, user, "27205", "en"); !slices.Equal(m.Kinds, []string{"live_action"}) || m.KindsManual {
		t.Fatalf("a user changed nothing: %v", m.Kinds)
	}

	for _, body := range []map[string]any{
		{"kinds": []string{}},
		{"kinds": []string{"cartoon"}},
		{"kinds": []string{"anime", "anime"}},
		{"kinds": []string{"live_action", "animation", "anime", "documentary", "live_action"}},
	} {
		expectError(t, admin.do(t, http.MethodPut, path, body), http.StatusUnprocessableEntity, "validation_failed")
	}
	expectError(t, admin.do(t, http.MethodPut, path, map[string]any{}), http.StatusUnprocessableEntity, "validation_failed")
	expectError(t, admin.do(t, http.MethodPut, path, map[string]any{"kinds": []string{"anime"}, "extra": 1}), http.StatusBadRequest, "bad_request")

	// Not in the catalog (a valid id TMDB may know, but nobody opened it), and no such id.
	expectError(t, admin.do(t, http.MethodPut, "/api/admin/catalog/"+pidOf(129)+"/kinds", map[string]any{"kinds": []string{"anime"}}), http.StatusNotFound, "title_not_found")
	expectError(t, admin.do(t, http.MethodDelete, "/api/admin/catalog/nope/kinds", nil), http.StatusNotFound, "title_not_found")

	// All four at once is fine.
	if got := putKinds(t, admin, id, []string{"documentary", "anime", "animation", "live_action"}, http.StatusOK); len(got.Kinds) != 4 {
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
