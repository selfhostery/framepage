package server

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"slices"
	"time"
	"unicode/utf8"

	"framepage/internal/catalog"
	"framepage/internal/store"
)

const noteMax = 2000

// optionalRating tells "field missing" from "rating": null (clear it) and a
// number. A plain pointer can't: encoding/json turns null into nil.
type optionalRating struct {
	set, null, bad bool
	value          float64
}

func (o *optionalRating) UnmarshalJSON(b []byte) error {
	o.set = true
	if string(b) == "null" {
		o.null = true
		return nil
	}
	if err := json.Unmarshal(b, &o.value); err != nil {
		o.bad = true // reported as a field problem, not a broken body
	}
	return nil
}

// titleIDParam resolves the public id in the address to the movie's internal
// id. A malformed id and one the catalog doesn't have are answered like a movie
// that is not in the user's list.
func (s *server) titleIDParam(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := s.movies.TitleID(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_in_list", "this movie is not in your list")
		return 0, false
	case err != nil:
		s.internalError(w, r, err)
		return 0, false
	}
	return id, true
}

// Ratings in the API are 0.5 … 10 in steps of 0.5; the store keeps half
// points 1 … 20 (exact integers).
func checkRating(v float64) string {
	if halves(v) == 0 {
		return problemInvalid
	}
	return ""
}

// halves turns an API rating into half points; 0 if it isn't a valid rating.
func halves(v float64) int {
	h := v * 2
	if h < 1 || h > 20 || h != math.Trunc(h) {
		return 0
	}
	return int(h)
}

func ratingHalves(v *float64) *int {
	if v == nil {
		return nil
	}
	h := halves(*v)
	return &h
}

// ratingFromHalves is the API form of a stored rating.
func ratingFromHalves(h *int) *float64 {
	if h == nil {
		return nil
	}
	v := float64(*h) / 2
	return &v
}

func checkNote(n string) string {
	if utf8.RuneCountInString(n) > noteMax {
		return problemTooLong
	}
	return ""
}

func (s *server) writeEntryError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, catalog.ErrNotInList):
		writeError(w, http.StatusNotFound, "not_in_list", "this movie is not in your list")
	case errors.Is(err, catalog.ErrAlreadyInList):
		writeError(w, http.StatusConflict, "already_in_list", "this movie is already in your list")
	case errors.Is(err, catalog.ErrNotFound):
		writeError(w, http.StatusNotFound, "movie_not_found", "no such movie in the catalog")
	case errors.Is(err, catalog.ErrBadStatus):
		writeValidation(w, problems{"status": problemInvalid})
	case errors.Is(err, catalog.ErrRatingNotAllowed):
		writeValidation(w, problems{"rating": problemNotAllowed})
	default:
		s.internalError(w, r, err)
	}
}

// PATCH /api/list/{id} {status?, rating?: 0.5–10 step 0.5 | null, note?} → 200 entry.
// rating: null clears it; a missing field leaves it as it is. A planned movie
// has no rating: moving to planning clears it, rating one is 422 not_allowed.
func (s *server) handleUpdateEntry(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	titleID, ok := s.titleIDParam(w, r)
	if !ok {
		return
	}
	var req struct {
		Status *string        `json:"status"`
		Rating optionalRating `json:"rating"`
		Note   *string        `json:"note"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	var patch store.EntryPatch
	p := problems{}
	if req.Status != nil {
		patch.Status = req.Status
		if !slices.Contains(catalog.Statuses, *req.Status) {
			p.add("status", problemInvalid)
		}
	}
	switch {
	case !req.Rating.set:
	case req.Rating.bad:
		p.add("rating", problemInvalid)
	case req.Rating.null:
		patch.ClearRating = true
	default:
		p.add("rating", checkRating(req.Rating.value))
		patch.Rating = ratingHalves(&req.Rating.value)
	}
	if req.Note != nil {
		patch.Note = req.Note
		p.add("note", checkNote(*req.Note))
	}
	if req.Status == nil && !req.Rating.set && req.Note == nil {
		p.add("body", problemRequired)
	}
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	e, err := s.movies.UpdateEntry(r.Context(), u.ID, titleID, patch)
	if err != nil {
		s.writeEntryError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toEntryJSON(e))
}

// DELETE /api/list/{id} → 200 with the removed entry (keep it for "Undo").
// The movie stays in the shared catalog.
func (s *server) handleRemoveEntry(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	titleID, ok := s.titleIDParam(w, r)
	if !ok {
		return
	}
	e, err := s.movies.Remove(r.Context(), u.ID, titleID)
	if err != nil {
		s.writeEntryError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toEntryJSON(e))
}

// PUT /api/list/{id} {status, rating, note, addedAt?} → 200 entry.
// Inserts the whole entry; used to undo a removal (keeps the original addedAt).
// Never replaces: an existing entry is 409 already_in_list and stays as it is.
func (s *server) handlePutEntry(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	titleID, ok := s.titleIDParam(w, r)
	if !ok {
		return
	}
	// Accepts exactly what DELETE returned, so "Undo" can send it back as is;
	// updatedAt is ignored (the URL and the server decide it).
	var req struct {
		Status    string     `json:"status"`
		Rating    *float64   `json:"rating"`
		Note      string     `json:"note"`
		AddedAt   *time.Time `json:"addedAt"`
		UpdatedAt *time.Time `json:"updatedAt"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	p := problems{}
	if !slices.Contains(catalog.Statuses, req.Status) {
		p.add("status", problemInvalid)
	}
	if req.Rating != nil {
		if problem := checkRating(*req.Rating); problem != "" {
			p.add("rating", problem)
		} else if !store.RatingAllowed(req.Status) {
			p.add("rating", problemNotAllowed)
		}
	}
	p.add("note", checkNote(req.Note))
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	e := store.Entry{UserID: u.ID, TitleID: titleID, Status: req.Status, Rating: ratingHalves(req.Rating), Note: req.Note}
	if req.AddedAt != nil && !req.AddedAt.After(s.Now()) {
		e.AddedAt = req.AddedAt.UTC()
	}
	saved, err := s.movies.Restore(r.Context(), e)
	if err != nil {
		s.writeEntryError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toEntryJSON(saved))
}
