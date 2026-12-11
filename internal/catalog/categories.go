package catalog

import (
	"context"
	"errors"
	"slices"

	"framepage/internal/store"
)

// ValidCategories reports whether categories is a choice an administrator may
// save for a title of type typ: one or more distinct codes of the type's set
// (store.CategoriesOf).
func ValidCategories(typ string, categories []string) bool {
	set := store.CategoriesOf(typ)
	if len(categories) == 0 || len(categories) > len(set) {
		return false
	}
	for i, k := range categories {
		if !slices.Contains(set, k) || slices.Contains(categories[:i], k) {
			return false
		}
	}
	return true
}

// SetCategories sets the categories of a movie or a series in the catalog by
// hand (administrators only; the caller checks the role). Imports and
// refreshes keep them from now on. ErrNotFound when the title is not in the
// catalog, ErrBadCategory when categories is not ValidCategories for its
// type. Nothing is asked of TMDB.
func (s *Service) SetCategories(ctx context.Context, publicID string, categories []string) (store.Title, error) {
	return s.changeCategories(ctx, publicID, func(t store.Title) error {
		if !ValidCategories(t.Type, categories) {
			return ErrBadCategory
		}
		return s.Store.SetCategories(ctx, t.ID, categories, s.Now())
	})
}

// ResetCategories puts a title's categories back under the automatic rule,
// applied at once from the stored data.
func (s *Service) ResetCategories(ctx context.Context, publicID string) (store.Title, error) {
	return s.changeCategories(ctx, publicID, func(t store.Title) error { return s.Store.ResetCategories(ctx, t.ID) })
}

func (s *Service) changeCategories(ctx context.Context, publicID string, change func(t store.Title) error) (store.Title, error) {
	t, err := s.Store.TitleByPublicID(ctx, publicID)
	if errors.Is(err, store.ErrNotFound) {
		return store.Title{}, ErrNotFound
	}
	if err != nil {
		return store.Title{}, err
	}
	if err := change(t); errors.Is(err, store.ErrNotFound) {
		return store.Title{}, ErrNotFound
	} else if err != nil {
		return store.Title{}, err
	}
	return s.Store.TitleByID(ctx, t.ID)
}
