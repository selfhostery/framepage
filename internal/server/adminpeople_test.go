package server

import (
	"net/http"
	"testing"
	"time"
)

type adminPeopleBody struct {
	Total       int `json:"total"`
	PagesLoaded int `json:"pagesLoaded"`
	People      []struct {
		ID           string  `json:"id"`
		Name         string  `json:"name"`
		OriginalName *string `json:"originalName"`
		KnownFor     *string `json:"knownFor"`
		ProfilePath  *string `json:"profilePath"`
		Movies       int     `json:"movies"`
		Books        int     `json:"books"`
		Manga        int     `json:"manga"`
		PageLoaded   bool    `json:"pageLoaded"`
		AddedAt      string  `json:"addedAt"`
	} `json:"people"`
}

func adminPeople(t *testing.T, c *client, query string) adminPeopleBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/admin/people"+query, nil)
	expectStatus(t, resp, http.StatusOK)
	var b adminPeopleBody
	decode(t, resp, &b)
	return b
}

func TestAdminSeesThePeopleCatalog(t *testing.T) {
	_, admin, account := movieEnv(t)
	if b := adminPeople(t, admin, ""); b.Total != 0 || b.PagesLoaded != 0 || b.People == nil || len(b.People) != 0 {
		t.Fatalf("empty catalog: %+v", b)
	}
	// Interstellar (14 actors, 14 credits of makers) and Arrival (5 actors, 4 credits of makers).
	preview(t, account, "157336", "en")
	preview(t, account, "329865", "en")
	all := adminPeople(t, admin, "?lang=en&limit=100")
	if all.Total != len(all.People) || all.Total < 20 || all.PagesLoaded != 0 {
		t.Fatalf("people: total %d, %d listed, %d loaded", all.Total, len(all.People), all.PagesLoaded)
	}
	// Newest first: Arrival's people were added last.
	// Compared as times: the text drops trailing zeros of the fraction, so it doesn't sort as time does.
	first, err1 := time.Parse(time.RFC3339Nano, all.People[0].AddedAt)
	last, err2 := time.Parse(time.RFC3339Nano, all.People[len(all.People)-1].AddedAt)
	if err1 != nil || err2 != nil || last.After(first) {
		t.Fatalf("order: first %s, last %s", all.People[0].AddedAt, all.People[len(all.People)-1].AddedAt)
	}

	b := adminPeople(t, admin, "?lang=ru&q=нолан")
	if b.Total != 2 || len(b.People) != 2 {
		t.Fatalf("both Nolans: %+v", b)
	}
	if b := adminPeople(t, admin, "?lang=ru&q=%D0%9A%D0%A0%D0%98%D0%A1%D0%A2%D0%9E%D0%A4%D0%95%D0%A0"); b.Total != 1 {
		t.Fatalf("a Russian name in capitals: %+v", b)
	}
	nolan := adminPeople(t, admin, "?lang=ru&q=Christopher")
	if nolan.Total != 1 {
		t.Fatalf("an English name while the library is in Russian: %+v", nolan)
	}
	n := nolan.People[0]
	if n.ID != personPid(525) || n.Name != "Кристофер Нолан" || n.OriginalName == nil || *n.OriginalName != "Christopher Nolan" ||
		n.KnownFor == nil || *n.KnownFor != "Directing" || n.ProfilePath == nil || n.Movies != 1 || n.PageLoaded || n.AddedAt == "" {
		t.Fatalf("Nolan: %+v", n)
	}
	// In English the name is the original: nothing to show twice.
	if en := adminPeople(t, admin, "?lang=en&q=nolan"); en.Total != 2 {
		t.Fatalf("english: %+v", en)
	} else {
		for _, p := range en.People {
			if p.OriginalName != nil {
				t.Fatalf("original name next to the English one: %+v", p)
			}
		}
	}
	// A person with a credit on both movies is one person with two movies; one with
	// many credits on a movie still counts the movie once.
	preview(t, account, "27205", "en")
	if b := adminPeople(t, admin, "?q=Christopher+Nolan"); b.Total != 1 || b.People[0].Movies != 2 {
		t.Fatalf("Nolan on two movies: %+v", b)
	}

	// Paging.
	page := adminPeople(t, admin, "?limit=5&offset=3")
	full := adminPeople(t, admin, "?limit=100")
	if page.Total != full.Total || len(page.People) != 5 || page.People[0].ID != full.People[3].ID {
		t.Fatalf("page: %+v", page)
	}
	if b := adminPeople(t, admin, "?offset=1000"); b.Total != full.Total || len(b.People) != 0 {
		t.Fatalf("past the end: %+v", b)
	}
	if b := adminPeople(t, admin, "?q=no+one+is+called+like+this"); b.Total != 0 || len(b.People) != 0 {
		t.Fatalf("no match: %+v", b)
	}
	for _, q := range []string{"?limit=0", "?limit=101", "?limit=x", "?offset=-1", "?offset=x"} {
		expectError(t, admin.do(t, http.MethodGet, "/api/admin/people"+q, nil), http.StatusUnprocessableEntity, "validation_failed")
	}
}

func TestOpeningAPersonMarksTheirPageLoaded(t *testing.T) {
	_, admin, account := movieEnv(t)
	preview(t, account, "157336", "en")
	personPage(t, account, 525, "en")
	b := adminPeople(t, admin, "?q=nolan")
	if b.PagesLoaded != 1 {
		t.Fatalf("loaded: %+v", b)
	}
	for _, p := range b.People {
		if p.PageLoaded != (p.ID == personPid(525)) {
			t.Fatalf("pageLoaded: %+v", p)
		}
	}
	// The summary counts everyone, whatever the search.
	if b := adminPeople(t, admin, "?q=zimmer"); b.Total != 1 || b.PagesLoaded != 1 || b.People[0].PageLoaded {
		t.Fatalf("zimmer: %+v", b)
	}
}

func TestOnlyAdminsSeeThePeopleCatalog(t *testing.T) {
	env, _, account := movieEnv(t)
	expectError(t, account.do(t, http.MethodGet, "/api/admin/people", nil), http.StatusForbidden, "forbidden")
	expectError(t, env.newClient().do(t, http.MethodGet, "/api/admin/people", nil), http.StatusUnauthorized, "unauthenticated")
}
