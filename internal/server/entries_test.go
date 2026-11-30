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
	Note      string    `json:"note"`
	AddedAt   time.Time `json:"addedAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func patchEntry(t *testing.T, c *client, id string, body any, want int) entryBody {
	t.Helper()
	resp := c.do(t, http.MethodPatch, fmt.Sprintf("/api/list/%s", id), body)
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
	_, _, user := movieEnv(t)
	if e := previewEntry(t, user, 157336); e != nil {
		t.Fatalf("not in list yet: %+v", e)
	}
	addToList(t, user, 157336, "planning", http.StatusCreated)
	e := previewEntry(t, user, 157336)
	if e == nil || e.Status != "planning" || e.Rating != nil || e.Note != "" || e.AddedAt.IsZero() {
		t.Fatalf("entry: %+v", e)
	}
}

func TestUpdateStatusRatingNote(t *testing.T) {
	_, _, user := movieEnv(t)
	m := addToList(t, user, 157336, "planning", http.StatusCreated)

	e := patchEntry(t, user, m.ID, map[string]any{"status": "completed", "rating": 7.5, "note": "Сцена с волнами!"}, http.StatusOK)
	if e.Status != "completed" || *e.Rating != 7.5 || e.Note != "Сцена с волнами!" {
		t.Fatalf("patch: %+v", e)
	}
	// Only the rating; the rest stays.
	e = patchEntry(t, user, m.ID, map[string]any{"rating": 10}, http.StatusOK)
	if e.Status != "completed" || *e.Rating != 10 || e.Note != "Сцена с волнами!" {
		t.Fatalf("rating only: %+v", e)
	}
	// rating: null clears it.
	e = patchEntry(t, user, m.ID, map[string]any{"rating": nil}, http.StatusOK)
	if e.Rating != nil || e.Status != "completed" {
		t.Fatalf("clear rating: %+v", e)
	}
	got := previewEntry(t, user, 157336)
	if got.Status != "completed" || got.Rating != nil || got.Note != "Сцена с волнами!" {
		t.Fatalf("stored: %+v", got)
	}
}

func TestUpdateEntryValidation(t *testing.T) {
	_, _, user := movieEnv(t)
	m := addToList(t, user, 157336, "planning", http.StatusCreated)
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
		{`{"status":"watching"}`, "status"},
		{`{"note":"` + strings.Repeat("я", 2001) + `"}`, "note"},
		{`{}`, "body"},
	}
	for _, tc := range cases {
		resp := user.do(t, http.MethodPatch, fmt.Sprintf("/api/list/%s", m.ID), tc.body)
		e := expectError(t, resp, http.StatusUnprocessableEntity, "validation_failed")
		if _, ok := e.Fields[tc.field]; !ok {
			t.Fatalf("%.40s: fields = %v, want %s", tc.body, e.Fields, tc.field)
		}
	}
	if got := previewEntry(t, user, 157336); got.Status != "planning" || got.Rating != nil {
		t.Fatalf("refused changes were saved: %+v", got)
	}
}

func TestEntriesArePrivate(t *testing.T) {
	env, _, anna := movieEnv(t)
	m := addToList(t, anna, 157336, "planning", http.StatusCreated)
	boris := env.registerUser(t, "boris@example.com", newPassword())

	// Boris can't change or remove Anna's entry: for him it's simply not in his list.
	expectError(t, boris.do(t, http.MethodPatch, fmt.Sprintf("/api/list/%s", m.ID), map[string]any{"rating": 1}),
		http.StatusNotFound, "not_in_list")
	expectError(t, boris.do(t, http.MethodDelete, fmt.Sprintf("/api/list/%s", m.ID), nil),
		http.StatusNotFound, "not_in_list")
	if e := previewEntry(t, boris, 157336); e != nil {
		t.Fatalf("boris sees an entry: %+v", e)
	}
	if e := previewEntry(t, anna, 157336); e == nil || e.Rating != nil || e.Status != "planning" {
		t.Fatalf("anna's entry changed: %+v", e)
	}
	expectError(t, anna.do(t, http.MethodPatch, "/api/list/abc", map[string]any{"rating": 1}), http.StatusNotFound, "not_in_list")
}

func TestRemoveAndUndo(t *testing.T) {
	_, _, user := movieEnv(t)
	m := addToList(t, user, 157336, "planning", http.StatusCreated)
	patchEntry(t, user, m.ID, map[string]any{"status": "completed", "rating": 0.5, "note": "заметка"}, http.StatusOK)
	before := previewEntry(t, user, 157336)

	resp := user.do(t, http.MethodDelete, fmt.Sprintf("/api/list/%s", m.ID), nil)
	expectStatus(t, resp, http.StatusOK)
	var removed entryBody
	decode(t, resp, &removed)
	if removed.Status != "completed" || *removed.Rating != 0.5 || removed.Note != "заметка" {
		t.Fatalf("removed: %+v", removed)
	}
	if previewEntry(t, user, 157336) != nil {
		t.Fatal("entry must be gone")
	}
	// The movie is still in the catalog (found locally, no status).
	if r := searchLocal(t, user, "interstellar", "en"); len(r) != 1 || r[0].Status != nil {
		t.Fatalf("catalog after remove: %+v", r)
	}
	expectError(t, user.do(t, http.MethodDelete, fmt.Sprintf("/api/list/%s", m.ID), nil), http.StatusNotFound, "not_in_list")

	// Undo: put the removed entry back, with its original "added" date.
	resp = user.do(t, http.MethodPut, fmt.Sprintf("/api/list/%s", m.ID), removed)
	expectStatus(t, resp, http.StatusOK)
	back := previewEntry(t, user, 157336)
	if back.Status != "completed" || *back.Rating != 0.5 || back.Note != "заметка" || !back.AddedAt.Equal(before.AddedAt) {
		t.Fatalf("restored %+v, was %+v", back, before)
	}
}

func TestUndoDoesNotOverwriteANewerEntry(t *testing.T) {
	_, _, user := movieEnv(t)
	m := addToList(t, user, 157336, "planning", http.StatusCreated)
	path := fmt.Sprintf("/api/list/%s", m.ID)
	resp := user.do(t, http.MethodDelete, path, nil)
	expectStatus(t, resp, http.StatusOK)
	var removed entryBody
	decode(t, resp, &removed)
	// The movie is added again and changed before "Undo" is pressed.
	addToList(t, user, 157336, "planning", http.StatusCreated)
	patchEntry(t, user, m.ID, map[string]any{"status": "completed", "rating": 9, "note": "новее"}, http.StatusOK)
	before := previewEntry(t, user, 157336)

	expectError(t, user.do(t, http.MethodPut, path, removed), http.StatusConflict, "already_in_list")
	after := previewEntry(t, user, 157336)
	if after.Status != "completed" || *after.Rating != 9 || after.Note != "новее" || !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatalf("a refused restore must not change the entry: %+v, was %+v", after, before)
	}
}

func TestPutEntryValidation(t *testing.T) {
	_, _, user := movieEnv(t)
	m := addToList(t, user, 157336, "planning", http.StatusCreated)
	for _, body := range []map[string]any{
		{"status": "watching"},
		{"status": "completed", "rating": 12},
		{"status": "completed", "rating": 6.25},
	} {
		expectError(t, user.do(t, http.MethodPut, fmt.Sprintf("/api/list/%s", m.ID), body), http.StatusUnprocessableEntity, "validation_failed")
	}
	expectError(t, user.do(t, http.MethodPut, "/api/list/"+pidOf(1), map[string]any{"status": "planning"}), http.StatusNotFound, "not_in_list")
	// A future "added" date is ignored (set to now). Restoring needs the entry to be gone.
	expectStatus(t, user.do(t, http.MethodDelete, fmt.Sprintf("/api/list/%s", m.ID), nil), http.StatusOK)
	resp := user.do(t, http.MethodPut, fmt.Sprintf("/api/list/%s", m.ID), map[string]any{"status": "planning", "addedAt": "2999-01-01T00:00:00Z"})
	expectStatus(t, resp, http.StatusOK)
	var e entryBody
	decode(t, resp, &e)
	if e.AddedAt.Year() == 2999 {
		t.Fatal("future addedAt must not be accepted")
	}
}

// A movie you only plan to watch has no rating.
func TestAPlannedMovieHasNoRating(t *testing.T) {
	_, _, user := movieEnv(t)
	m := addToList(t, user, 157336, "planning", http.StatusCreated)
	path := fmt.Sprintf("/api/list/%s", m.ID)

	for _, body := range []map[string]any{{"rating": 7}, {"status": "planning", "rating": 7}} {
		e := expectError(t, user.do(t, http.MethodPatch, path, body), http.StatusUnprocessableEntity, "validation_failed")
		if e.Fields["rating"] != "not_allowed" {
			t.Fatalf("%v: fields = %v", body, e.Fields)
		}
	}
	// Watched and rated in one request is fine.
	e := patchEntry(t, user, m.ID, map[string]any{"status": "completed", "rating": 8.5}, http.StatusOK)
	if e.Status != "completed" || e.Rating == nil || *e.Rating != 8.5 {
		t.Fatalf("watched + rating: %+v", e)
	}
	// Dropped movies keep their rating.
	if e := patchEntry(t, user, m.ID, map[string]any{"status": "dropped"}, http.StatusOK); e.Rating == nil || *e.Rating != 8.5 {
		t.Fatalf("dropped: %+v", e)
	}
	// Back to planning: the rating goes, in the answer and for good.
	if e := patchEntry(t, user, m.ID, map[string]any{"status": "planning"}, http.StatusOK); e.Rating != nil || e.Status != "planning" {
		t.Fatalf("back to planning: %+v", e)
	}
	if got := previewEntry(t, user, 157336); got.Rating != nil {
		t.Fatalf("stored: %+v", got)
	}

	// Undo of a removal can't bring back a planned movie with a rating either.
	expectStatus(t, user.do(t, http.MethodDelete, path, nil), http.StatusOK)
	e2 := expectError(t, user.do(t, http.MethodPut, path, map[string]any{"status": "planning", "rating": 6}), http.StatusUnprocessableEntity, "validation_failed")
	if e2.Fields["rating"] != "not_allowed" {
		t.Fatalf("put: fields = %v", e2.Fields)
	}
}

// The list routes take the public id; one that is malformed or that the
// catalog doesn't have is answered like a movie that is not in the list.
func TestListRoutesRefuseUnknownIDs(t *testing.T) {
	_, _, user := movieEnv(t)
	addToList(t, user, 157336, "planning", http.StatusCreated)
	for _, id := range []string{pidOf(1), "999999", "abc", strings.ToUpper(pidOf(157336))} {
		for _, c := range []struct {
			method, suffix string
			body           any
		}{
			{http.MethodPatch, "", map[string]any{"rating": 5}},
			{http.MethodPut, "", map[string]any{"status": "planning"}},
			{http.MethodDelete, "", nil},
			{http.MethodGet, "/posters?lang=en", nil},
			{http.MethodPut, "/poster", map[string]any{"lang": "en", "path": nil}},
		} {
			expectError(t, user.do(t, c.method, "/api/list/"+id+c.suffix, c.body), http.StatusNotFound, "not_in_list")
		}
	}
}
