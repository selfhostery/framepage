package server

import (
	"net/http"
	"slices"
	"testing"
	"time"
)

type libraryBody struct {
	Items []struct {
		Title string     `json:"title"`
		Entry *entryBody `json:"entry"`
	} `json:"items"`
	Counts map[string]int `json:"counts"`
}

func getLibrary(t *testing.T, c *client, query string) libraryBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/library?"+query, nil)
	expectStatus(t, resp, http.StatusOK)
	var body libraryBody
	decode(t, resp, &body)
	return body
}

func (l libraryBody) titles() []string {
	out := []string{}
	for _, it := range l.Items {
		out = append(out, it.Title)
	}
	return out
}

// seedLibrary gives the user five movies, added in this order:
//
//	Interstellar 2014 completed 9, Inception 2010 completed 9, Arrival 2016 planning,
//	Spirited Away 2001 dropped 7.5, Parasite 2019 planning.
func seedLibrary(t *testing.T, env *testEnv, account *client) {
	t.Helper()
	for _, m := range []struct {
		id     int
		status string
		rating any
	}{
		{157336, "completed", 9}, {27205, "completed", 9}, {329865, "planning", nil}, {129, "dropped", 7.5}, {496243, "planning", nil},
	} {
		env.advance(time.Minute) // a different "added" time for each
		e := addToLibrary(t, account, m.id, "planning", http.StatusCreated)
		patch := map[string]any{"status": m.status}
		if m.rating != nil {
			patch["rating"] = m.rating
		}
		patchEntry(t, account, e.ID, patch, http.StatusOK)
	}
}

func TestLibrarySortsAndFilters(t *testing.T) {
	env, _, account := movieEnv(t)
	seedLibrary(t, env, account)

	cases := []struct {
		name  string
		query string
		want  []string
	}{
		{"default: newest added first", "lang=en", []string{"Parasite", "Spirited Away", "Arrival", "Inception", "Interstellar"}},
		{"all and added are the defaults", "lang=en&status=all&sort=added", []string{"Parasite", "Spirited Away", "Arrival", "Inception", "Interstellar"}},
		{"title en", "lang=en&sort=title", []string{"Arrival", "Inception", "Interstellar", "Parasite", "Spirited Away"}},
		{"title ru", "lang=ru&sort=title", []string{"Интерстеллар", "Начало", "Паразиты", "Прибытие", "Унесённые призраками"}},
		{"year: newest first", "lang=en&sort=year", []string{"Parasite", "Arrival", "Interstellar", "Inception", "Spirited Away"}},
		// Equal ratings (9, 9) and unrated ones keep newest-added-first; unrated go last.
		{"rating: high first, unrated last", "lang=en&sort=rating", []string{"Inception", "Interstellar", "Spirited Away", "Parasite", "Arrival"}},
		{"status completed", "lang=en&status=completed", []string{"Inception", "Interstellar"}},
		{"status planning", "lang=en&status=planning", []string{"Parasite", "Arrival"}},
		{"status dropped", "lang=en&status=dropped", []string{"Spirited Away"}},
		{"filter and sort together", "lang=ru&status=planning&sort=title", []string{"Паразиты", "Прибытие"}},
		{"rating within a filter", "lang=en&status=completed&sort=rating", []string{"Inception", "Interstellar"}},
	}
	for _, c := range cases {
		got := getLibrary(t, account, c.query)
		if !slices.Equal(got.titles(), c.want) {
			t.Errorf("%s (%s): got %v, want %v", c.name, c.query, got.titles(), c.want)
		}
		// Counts always describe the whole library.
		want := map[string]int{"all": 5, "planning": 2, "watching": 0, "completed": 2, "dropped": 1}
		if len(got.Counts) != len(want) {
			t.Errorf("%s: counts %v", c.name, got.Counts)
		}
		for k, v := range want {
			if got.Counts[k] != v {
				t.Errorf("%s: counts %v, want %v", c.name, got.Counts, want)
				break
			}
		}
	}
}

func TestLibraryItemsKeepRating(t *testing.T) {
	env, _, account := movieEnv(t)
	seedLibrary(t, env, account)
	l := getLibrary(t, account, "lang=en&sort=rating")
	if l.Items[0].Entry.Rating == nil || *l.Items[0].Entry.Rating != 9 || l.Items[2].Entry.Rating == nil || *l.Items[2].Entry.Rating != 7.5 || l.Items[4].Entry.Rating != nil {
		t.Fatalf("ratings: %+v", l.Items)
	}
}

func TestMovieWatchingStatus(t *testing.T) {
	env, _, account := movieEnv(t)
	seedLibrary(t, env, account)
	// A movie can be set to watching and back (even with a rating); paused is a series' status.
	e := patchEntry(t, account, pidOf(157336), map[string]any{"status": "watching", "rating": 8}, http.StatusOK)
	if e.Status != "watching" || e.Rating == nil || *e.Rating != 8 {
		t.Fatalf("set watching: %+v", e)
	}
	got := getLibrary(t, account, "lang=en&status=watching")
	if !slices.Equal(got.titles(), []string{"Interstellar"}) {
		t.Fatalf("watching filter: %v", got.titles())
	}
	if got.Counts["watching"] != 1 || got.Counts["completed"] != 1 || got.Counts["all"] != 5 {
		t.Fatalf("counts: %v", got.Counts)
	}
	expectError(t, account.do(t, http.MethodGet, "/api/library?lang=en&status=paused", nil), http.StatusUnprocessableEntity, "validation_failed")
	expectError(t, account.do(t, http.MethodPatch, "/api/library/"+pidOf(157336), map[string]any{"status": "paused"}), http.StatusUnprocessableEntity, "validation_failed")
	expectError(t, account.do(t, http.MethodPost, "/api/library?lang=en", map[string]any{"id": pidOf(1), "status": "paused"}), http.StatusUnprocessableEntity, "validation_failed")
	patchEntry(t, account, pidOf(157336), map[string]any{"status": "completed"}, http.StatusOK)
	if got := getLibrary(t, account, "lang=en&status=watching"); len(got.Items) != 0 || got.Counts["watching"] != 0 {
		t.Fatalf("taken off watching: %+v", got)
	}
}

func TestEmptyLibraryHasZeroCounts(t *testing.T) {
	_, _, account := movieEnv(t)
	l := getLibrary(t, account, "lang=en&status=completed&sort=year")
	if len(l.Items) != 0 || l.Counts["all"] != 0 || len(l.Counts) != 5 {
		t.Fatalf("empty: %+v", l)
	}
}

func TestLibraryRejectsUnknownStatusAndSort(t *testing.T) {
	_, _, account := movieEnv(t)
	for query, field := range map[string]string{"status=watched": "status", "status=paused": "status", "sort=popularity": "sort", "status=Completed": "status"} {
		e := expectError(t, account.do(t, http.MethodGet, "/api/library?"+query, nil), http.StatusUnprocessableEntity, "validation_failed")
		if e.Fields[field] != "invalid" {
			t.Errorf("%s: fields %v", query, e.Fields)
		}
	}
	e := expectError(t, account.do(t, http.MethodGet, "/api/library?status=x&sort=y", nil), http.StatusUnprocessableEntity, "validation_failed")
	if e.Fields["status"] == "" || e.Fields["sort"] == "" {
		t.Errorf("both fields expected: %v", e.Fields)
	}
}

func TestLibraryCountsOnlyMyEntries(t *testing.T) {
	env, _, anna := movieEnv(t)
	boris := env.registerAccount(t, "boris@example.com", newPassword())
	seedLibrary(t, env, anna)
	addToLibrary(t, boris, 157336, "dropped", http.StatusCreated)

	b := getLibrary(t, boris, "lang=en")
	if len(b.Items) != 1 || b.Counts["all"] != 1 || b.Counts["dropped"] != 1 || b.Counts["completed"] != 0 {
		t.Fatalf("boris: %+v", b)
	}
	a := getLibrary(t, anna, "lang=en&status=dropped")
	if a.Counts["all"] != 5 || a.Counts["dropped"] != 1 || !slices.Equal(a.titles(), []string{"Spirited Away"}) {
		t.Fatalf("anna: %+v", a)
	}
}
