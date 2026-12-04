package catalog

import (
	"context"
	"errors"
	"slices"

	"framepage/internal/store"
)

// ValidKinds reports whether kinds is a choice an administrator may save: one
// to four distinct codes of store.Kinds.
func ValidKinds(kinds []string) bool {
	if len(kinds) == 0 || len(kinds) > len(store.Kinds) {
		return false
	}
	for i, k := range kinds {
		if !slices.Contains(store.Kinds, k) || slices.Contains(kinds[:i], k) {
			return false
		}
	}
	return true
}

// SetKinds sets the kinds of a movie or a series in the catalog by hand
// (administrators only; the caller checks the role). Imports and refreshes
// keep them from now on. ErrBadKind when kinds is not ValidKinds, ErrNotFound
// when the title is not in the catalog. Nothing is asked of TMDB.
func (s *Service) SetKinds(ctx context.Context, publicID string, kinds []string) (store.Title, error) {
	if !ValidKinds(kinds) {
		return store.Title{}, ErrBadKind
	}
	return s.changeKinds(ctx, publicID, func(id int64) error { return s.Store.SetKinds(ctx, id, kinds, s.Now()) })
}

// ResetKinds puts a title's kinds back under the automatic rule, applied at
// once from the stored data.
func (s *Service) ResetKinds(ctx context.Context, publicID string) (store.Title, error) {
	return s.changeKinds(ctx, publicID, func(id int64) error { return s.Store.ResetKinds(ctx, id) })
}

func (s *Service) changeKinds(ctx context.Context, publicID string, change func(id int64) error) (store.Title, error) {
	t, err := s.Store.TitleByPublicID(ctx, publicID)
	if errors.Is(err, store.ErrNotFound) {
		return store.Title{}, ErrNotFound
	}
	if err != nil {
		return store.Title{}, err
	}
	if err := change(t.ID); errors.Is(err, store.ErrNotFound) {
		return store.Title{}, ErrNotFound
	} else if err != nil {
		return store.Title{}, err
	}
	return s.Store.TitleByID(ctx, t.ID)
}
