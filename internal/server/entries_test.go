package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

type entryBody struct {
	Status    string    `json:"status"`
	Rating    *float64  `json:"rating"`
	AddedAt   time.Time `json:"addedAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func patchEntry(t *testing.T, c *client, id string, body any, want int) entryBody {
	t.Helper()
	resp := c.do(t, http.MethodPatch, fmt.Sprintf("/api/library/%s", id), body)
	expectStatus(t, resp, want)
	var e entryBody
	if want == http.StatusOK {
		decode(t, resp, &e)
	}
	return e
}

func previewEntry(t *testing.T, c *client, tmdbID int) *entryBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/movies/"+pidOf(tmdbID)+"?lang=en", nil)
	expectStatus(t, resp, http.StatusOK)
	var body struct {
		Entry *entryBody `json:"entry"`
	}
	decode(t, resp, &body)
	return body.Entry
}

func TestMovieDetailsIncludeMyEntry(t *testing.T) {
	_, _, account := movieEnv(t)
	if e := previewEntry(t, account, 157336); e != nil {
		t.Fatalf("not in library yet: %+v", e)
	}
	addToLibrary(t, account, 157336, "planning", http.StatusCreated)
	e := previewEntry(t, account, 157336)
	if e == nil || e.Status != "planning" || e.Rating != nil || e.AddedAt.IsZero() {
		t.Fatalf("entry: %+v", e)
	}
}

func TestUpdateStatusAndRating(t *testing.T) {
	_, _, account := movieEnv(t)
	m := addToLibrary(t, account, 157336, "planning", http.StatusCreated)

	e := patchEntry(t, account, m.ID, map[string]any{"status": "completed", "rating": 7.5}, http.StatusOK)
	if e.Status != "completed" || *e.Rating != 7.5 {
		t.Fatalf("patch: %+v", e)
	}
	// Only the rating; the rest stays.
	e = patchEntry(t, account, m.ID, map[string]any{"rating": 10}, http.StatusOK)
	if e.Status != "completed" || *e.Rating != 10 {
		t.Fatalf("rating only: %+v", e)
	}
	// rating: null clears it.
	e = patchEntry(t, account, m.ID, map[string]any{"rating": nil}, http.StatusOK)
	if e.Rating != nil || e.Status != "completed" {
		t.Fatalf("clear rating: %+v", e)
	}
	got := previewEntry(t, account, 157336)
	if got.Status != "completed" || got.Rating != nil {
		t.Fatalf("stored: %+v", got)
	}
}

func TestUpdateEntryValidation(t *testing.T) {
	_, _, account := movieEnv(t)
	m := addToLibrary(t, account, 157336, "planning", http.StatusCreated)
	cases := []struct {
		body  string
		field string
	}{
		{`{"rating":0}`, "rating"},
		{`{"rating":11}`, "rating"},
		{`{"rating":10.5}`, "rating"},
		{`{"rating":0.25}`, "rating"},
		{`{"rating":7.4}`, "rating"},
		{`{"rating":-1}`, "rating"},
		{`{"rating":"9"}`, "rating"},
		{`{"status":"paused"}`, "status"},
		{`{"status":"in_progress"}`, "status"},
		{`{"status":null}`, "status"},
		{`{"status":null,"rating":8}`, "status"},
		{`{}`, "body"},
	}
	for _, tc := range cases {
		resp := account.do(t, http.MethodPatch, fmt.Sprintf("/api/library/%s", m.ID), tc.body)
		e := expectError(t, resp, http.StatusUnprocessableEntity, "validation_failed")
		if _, ok := e.Fields[tc.field]; !ok {
			t.Fatalf("%.40s: fields = %v, want %s", tc.body, e.Fields, tc.field)
		}
	}
	if got := previewEntry(t, account, 157336); got.Status != "planning" || got.Rating != nil {
		t.Fatalf("refused changes were saved: %+v", got)
	}
}

func TestEntriesArePrivate(t *testing.T) {
	env, _, anna := movieEnv(t)
	m := addToLibrary(t, anna, 157336, "planning", http.StatusCreated)
	boris := env.registerAccount(t, "boris@example.com", newPassword())

	// Boris can't change or remove Anna's entry: for him it's simply not in his library.
	expectError(t, boris.do(t, http.MethodPatch, fmt.Sprintf("/api/library/%s", m.ID), map[string]any{"rating": 1}),
		http.StatusNotFound, "not_in_library")
	expectError(t, boris.do(t, http.MethodDelete, fmt.Sprintf("/api/library/%s", m.ID), nil),
		http.StatusNotFound, "not_in_library")
	if e := previewEntry(t, boris, 157336); e != nil {
		t.Fatalf("boris sees an entry: %+v", e)
	}
	if e := previewEntry(t, anna, 157336); e == nil || e.Rating != nil || e.Status != "planning" {
		t.Fatalf("anna's entry changed: %+v", e)
	}
	expectError(t, anna.do(t, http.MethodPatch, "/api/library/abc", map[string]any{"rating": 1}), http.StatusNotFound, "not_in_library")
}

func TestRemoveAndUndo(t *testing.T) {
	_, _, account := movieEnv(t)
	m := addToLibrary(t, account, 157336, "planning", http.StatusCreated)
	patchEntry(t, account, m.ID, map[string]any{"status": "completed", "rating": 0.5}, http.StatusOK)
	before := previewEntry(t, account, 157336)

	resp := account.do(t, http.MethodDelete, fmt.Sprintf("/api/library/%s", m.ID), nil)
	expectStatus(t, resp, http.StatusOK)
	var removed entryBody
	decode(t, resp, &removed)
	if removed.Status != "completed" || *removed.Rating != 0.5 {
		t.Fatalf("removed: %+v", removed)
	}
	if previewEntry(t, account, 157336) != nil {
		t.Fatal("entry must be gone")
	}
	// The movie is still in the catalog (found locally, no status).
	if r := searchLocal(t, account, "interstellar", "en"); len(r) != 1 || r[0].Entry != nil {
		t.Fatalf("catalog after remove: %+v", r)
	}
	expectError(t, account.do(t, http.MethodDelete, fmt.Sprintf("/api/library/%s", m.ID), nil), http.StatusNotFound, "not_in_library")

	// Undo: put the removed entry back, with its original "added" date.
	resp = account.do(t, http.MethodPost, fmt.Sprintf("/api/library/%s/restore", m.ID), removed)
	expectStatus(t, resp, http.StatusCreated)
	back := previewEntry(t, account, 157336)
	if back.Status != "completed" || *back.Rating != 0.5 || !back.AddedAt.Equal(before.AddedAt) {
		t.Fatalf("restored %+v, was %+v", back, before)
	}
}

func TestUndoDoesNotOverwriteANewerEntry(t *testing.T) {
	_, _, account := movieEnv(t)
	m := addToLibrary(t, account, 157336, "planning", http.StatusCreated)
	path := fmt.Sprintf("/api/library/%s", m.ID)
	resp := account.do(t, http.MethodDelete, path, nil)
	expectStatus(t, resp, http.StatusOK)
	var removed entryBody
	decode(t, resp, &removed)
	// The movie is added again and changed before "Undo" is pressed.
	addToLibrary(t, account, 157336, "planning", http.StatusCreated)
	patchEntry(t, account, m.ID, map[string]any{"status": "completed", "rating": 9}, http.StatusOK)
	before := previewEntry(t, account, 157336)

	expectError(t, account.do(t, http.MethodPost, path+"/restore", removed), http.StatusConflict, "already_in_library")
	after := previewEntry(t, account, 157336)
	if after.Status != "completed" || *after.Rating != 9 || !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatalf("a refused restore must not change the entry: %+v, was %+v", after, before)
	}
}

func TestPutEntryValidation(t *testing.T) {
	_, _, account := movieEnv(t)
	m := addToLibrary(t, account, 157336, "planning", http.StatusCreated)
	for _, body := range []map[string]any{
		{"status": "paused"},
		{"status": "completed", "rating": 12},
		{"status": "completed", "rating": 6.25},
	} {
		expectError(t, account.do(t, http.MethodPost, fmt.Sprintf("/api/library/%s/restore", m.ID), body), http.StatusUnprocessableEntity, "validation_failed")
	}
	expectError(t, account.do(t, http.MethodPost, "/api/library/"+pidOf(1)+"/restore", map[string]any{"status": "planning"}), http.StatusNotFound, "not_in_library")
	// A future "added" date is ignored (set to now). Restoring needs the entry to be gone.
	expectStatus(t, account.do(t, http.MethodDelete, fmt.Sprintf("/api/library/%s", m.ID), nil), http.StatusOK)
	resp := account.do(t, http.MethodPost, fmt.Sprintf("/api/library/%s/restore", m.ID), map[string]any{"status": "planning", "addedAt": "2999-01-01T00:00:00Z"})
	expectStatus(t, resp, http.StatusCreated)
	var e entryBody
	decode(t, resp, &e)
	if e.AddedAt.Year() == 2999 {
		t.Fatal("future addedAt must not be accepted")
	}
}

// A movie you only plan to watch has no rating.
func TestAPlannedMovieHasNoRating(t *testing.T) {
	_, _, account := movieEnv(t)
	m := addToLibrary(t, account, 157336, "planning", http.StatusCreated)
	path := fmt.Sprintf("/api/library/%s", m.ID)

	for _, body := range []map[string]any{{"rating": 7}, {"status": "planning", "rating": 7}} {
		e := expectError(t, account.do(t, http.MethodPatch, path, body), http.StatusUnprocessableEntity, "validation_failed")
		if e.Fields["rating"] != "not_allowed" {
			t.Fatalf("%v: fields = %v", body, e.Fields)
		}
	}
	// Watched and rated in one request is fine.
	e := patchEntry(t, account, m.ID, map[string]any{"status": "completed", "rating": 8.5}, http.StatusOK)
	if e.Status != "completed" || e.Rating == nil || *e.Rating != 8.5 {
		t.Fatalf("watched + rating: %+v", e)
	}
	// Dropped movies keep their rating.
	if e := patchEntry(t, account, m.ID, map[string]any{"status": "dropped"}, http.StatusOK); e.Rating == nil || *e.Rating != 8.5 {
		t.Fatalf("dropped: %+v", e)
	}
	// Back to planning: the rating goes, in the answer and for good.
	if e := patchEntry(t, account, m.ID, map[string]any{"status": "planning"}, http.StatusOK); e.Rating != nil || e.Status != "planning" {
		t.Fatalf("back to planning: %+v", e)
	}
	if got := previewEntry(t, account, 157336); got.Rating != nil {
		t.Fatalf("stored: %+v", got)
	}

	// Undo of a removal can't bring back a planned movie with a rating either.
	expectStatus(t, account.do(t, http.MethodDelete, path, nil), http.StatusOK)
	e2 := expectError(t, account.do(t, http.MethodPost, path+"/restore", map[string]any{"status": "planning", "rating": 6}), http.StatusUnprocessableEntity, "validation_failed")
	if e2.Fields["rating"] != "not_allowed" {
		t.Fatalf("put: fields = %v", e2.Fields)
	}
}

// The library routes take the public id; one that is malformed or that the
// catalog doesn't have is answered like a movie that is not in the library.
func TestLibraryRoutesRefuseUnknownIDs(t *testing.T) {
	_, _, account := movieEnv(t)
	addToLibrary(t, account, 157336, "planning", http.StatusCreated)
	for _, id := range []string{pidOf(1), "999999", "abc", strings.ToUpper(pidOf(157336))} {
		for _, c := range []struct {
			method, suffix string
			body           any
		}{
			{http.MethodPatch, "", map[string]any{"rating": 5}},
			{http.MethodPost, "/restore", map[string]any{"status": "planning"}},
			{http.MethodDelete, "", nil},
			{http.MethodGet, "/posters?lang=en", nil},
			{http.MethodPut, "/poster?lang=en", map[string]any{"path": nil}},
		} {
			expectError(t, account.do(t, c.method, "/api/library/"+id+c.suffix, c.body), http.StatusNotFound, "not_in_library")
		}
	}
}
