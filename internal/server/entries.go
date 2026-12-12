package server

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"time"

	"framepage/internal/catalog"
	"framepage/internal/publicid"
	"framepage/internal/store"
)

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
// that is not in the user's library.
func (s *server) titleIDParam(w http.ResponseWriter, r *http.Request) (int64, bool) {
	return s.idParam(w, r, s.movies.TitleID)
}

// libraryTitleIDParam is titleIDParam for the library's endpoints, which take a
// movie or a series.
// libraryTypeOr422 refuses a change to the library of a title whose type the user
// has turned off (Settings → Library): 422 with `type: not_allowed`. What is
// already in the library stays as it is; reading it is not refused.
func libraryTypeOr422(w http.ResponseWriter, u store.Account, publicID string) bool {
	k, _, ok := publicid.Parse(publicID)
	if ok && (k.Type == store.TitleTypeMovie || k.Type == store.TitleTypeSeries) && !u.HasLibraryType(k.Type) {
		writeValidation(w, problems{"type": problemNotAllowed})
		return false
	}
	return true
}

func (s *server) libraryTitleIDParam(w http.ResponseWriter, r *http.Request) (int64, bool) {
	return s.idParam(w, r, s.movies.LibraryTitleID)
}

func (s *server) idParam(w http.ResponseWriter, r *http.Request, resolve func(context.Context, string) (int64, error)) (int64, bool) {
	id, err := resolve(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_in_library", "this movie is not in your library")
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

func (s *server) writeLibraryEntryError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, catalog.ErrNotInLibrary):
		writeError(w, http.StatusNotFound, "not_in_library", "this movie is not in your library")
	case errors.Is(err, catalog.ErrAlreadyInLibrary):
		writeError(w, http.StatusConflict, "already_in_library", "this movie is already in your library")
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

// PATCH /api/library/{id} {status?, rating?: 0.5–10 step 0.5 | null} → 200 entry.
// rating: null clears it; a missing field leaves it as it is. A planned movie
// has no rating: moving to planning clears it, rating one is 422 not_allowed.
func (s *server) handleUpdateLibraryEntry(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	if !libraryTypeOr422(w, u, r.PathValue("id")) {
		return
	}
	titleID, ok := s.libraryTitleIDParam(w, r)
	if !ok {
		return
	}
	var req struct {
		Status optString      `json:"status"` // null is refused, like in PATCH /api/me
		Rating optionalRating `json:"rating"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	var patch store.LibraryEntryPatch
	p := problems{}
	switch {
	case req.Status.null:
		p.add("status", problemInvalid)
	case req.Status.set:
		patch.Status = req.Status.ptr()
		if !catalog.KnownStatus(req.Status.value) {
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
	if !req.Status.set && !req.Rating.set {
		p.add("body", problemRequired)
	}
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	e, err := s.movies.UpdateLibraryEntry(r.Context(), u.ID, titleID, patch)
	if err != nil {
		s.writeLibraryEntryError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toEntryJSON(e))
}

// DELETE /api/library/{id} → 200 with the removed entry (keep it for "Undo").
// The movie stays in the shared catalog.
func (s *server) handleRemoveLibraryEntry(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	if !libraryTypeOr422(w, u, r.PathValue("id")) {
		return
	}
	titleID, ok := s.libraryTitleIDParam(w, r)
	if !ok {
		return
	}
	e, err := s.movies.Remove(r.Context(), u.ID, titleID)
	if err != nil {
		s.writeLibraryEntryError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toEntryJSON(e))
}

// POST /api/library/{id}/restore {status, rating, addedAt?} → 201 entry.
// Inserts the whole entry; used to undo a removal (keeps the original addedAt).
// Never replaces: an existing entry is 409 already_in_library and stays as it is.
func (s *server) handleRestoreLibraryEntry(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	if !libraryTypeOr422(w, u, r.PathValue("id")) {
		return
	}
	titleID, ok := s.libraryTitleIDParam(w, r)
	if !ok {
		return
	}
	// Accepts exactly what DELETE returned, so "Undo" can send it back as is;
	// updatedAt is ignored (the URL and the server decide it).
	var req struct {
		Status    string     `json:"status"`
		Rating    *float64   `json:"rating"`
		AddedAt   *time.Time `json:"addedAt"`
		UpdatedAt *time.Time `json:"updatedAt"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	p := problems{}
	if !catalog.KnownStatus(req.Status) {
		p.add("status", problemInvalid)
	}
	if req.Rating != nil {
		if problem := checkRating(*req.Rating); problem != "" {
			p.add("rating", problem)
		} else if !store.RatingAllowed(req.Status) {
			p.add("rating", problemNotAllowed)
		}
	}
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	e := store.LibraryEntry{AccountID: u.ID, TitleID: titleID, Status: req.Status, Rating: ratingHalves(req.Rating)}
	if req.AddedAt != nil && !req.AddedAt.After(s.Now()) {
		e.AddedAt = req.AddedAt.UTC()
	}
	saved, err := s.movies.Restore(r.Context(), e)
	if err != nil {
		s.writeLibraryEntryError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toEntryJSON(saved))
}
