package catalog

import (
	"context"
	"errors"
	"slices"

	"framepage/internal/store"
	"framepage/internal/tmdb"
)

// ErrBadLang means a language the catalog doesn't keep (Languages).
var ErrBadLang = errors.New("catalog: unknown language")

// PosterOption is one poster the user can pick.
type PosterOption struct {
	Path          string
	Width, Height int
}

// PosterChoices is what the poster picker shows.
type PosterChoices struct {
	Posters []PosterOption // posters with text in the language, TMDB order; the default is among them
	Default string         // the catalog's poster for the language
	Current string         // what the user sees now: their choice, else Default
}

// titleInLibrary loads a title the user has in their library.
func (s *Service) titleInLibrary(ctx context.Context, accountID, titleID int64) (store.Title, error) {
	if _, err := s.Store.LibraryEntryFor(ctx, accountID, titleID); errors.Is(err, store.ErrNotFound) {
		return store.Title{}, ErrNotInLibrary
	} else if err != nil {
		return store.Title{}, err
	}
	t, err := s.Store.TitleByID(ctx, titleID)
	if errors.Is(err, store.ErrNotFound) {
		return store.Title{}, ErrNotFound
	}
	return t, err
}

// Posters lists the posters TMDB has for a movie in the user's library, in lang.
// This is the only place that asks TMDB for them, and only when the user
// opens the picker.
func (s *Service) Posters(ctx context.Context, accountID, titleID int64, lang string) (PosterChoices, error) {
	if !slices.Contains(Languages, lang) {
		return PosterChoices{}, ErrBadLang
	}
	t, err := s.titleInLibrary(ctx, accountID, titleID)
	if err != nil {
		return PosterChoices{}, err
	}
	def := t.Text(lang).PosterPath // before the user's choice is applied
	key, err := s.key(ctx)
	if err != nil {
		return PosterChoices{}, err
	}
	images, err := s.TMDB.MoviePosters(ctx, key, t.TMDBID, lang)
	if errors.Is(err, tmdb.ErrNotFound) {
		images, err = nil, nil // TMDB forgot the movie: the default is all we have
	}
	if err != nil {
		return PosterChoices{}, err
	}
	out := PosterChoices{Default: def, Current: def}
	if def != "" && !slices.ContainsFunc(images, func(i tmdb.Image) bool { return i.FilePath == def }) {
		out.Posters = append(out.Posters, PosterOption{Path: def})
	}
	for _, i := range images {
		out.Posters = append(out.Posters, PosterOption{Path: i.FilePath, Width: i.Width, Height: i.Height})
	}
	ts := []store.Title{t}
	if err := s.Store.ApplyPosterChoices(ctx, accountID, ts); err != nil {
		return PosterChoices{}, err
	}
	out.Current = ts[0].Text(lang).PosterPath
	// TMDB may no longer list the saved poster: it is still the current one, so the picker must show it.
	if out.Current != "" && !slices.ContainsFunc(out.Posters, func(o PosterOption) bool { return o.Path == out.Current }) {
		at := 0
		if len(out.Posters) > 0 && out.Posters[0].Path == def {
			at = 1
		}
		out.Posters = slices.Insert(out.Posters, at, PosterOption{Path: out.Current})
	}
	return out, nil
}

// SetPoster saves the user's poster for a movie in their library in lang. A nil
// path, or the default poster itself, goes back to the default. It returns
// the poster the user now sees, whether it is their own choice, and the own
// choice it replaced ("" when the default was shown) as stored right before
// this write. No TMDB call.
func (s *Service) SetPoster(ctx context.Context, accountID, titleID int64, lang string, path *string) (string, bool, string, error) {
	if !slices.Contains(Languages, lang) {
		return "", false, "", ErrBadLang
	}
	t, err := s.titleInLibrary(ctx, accountID, titleID)
	if err != nil {
		return "", false, "", err
	}
	def := t.Text(lang).PosterPath
	if path == nil || *path == def {
		prev, err := s.Store.ClearPosterChoice(ctx, accountID, titleID, lang)
		if err != nil {
			return "", false, "", err
		}
		return def, false, prev, nil
	}
	prev, err := s.Store.SetPosterChoice(ctx, accountID, titleID, lang, *path, s.Now())
	if err != nil {
		return "", false, "", err
	}
	return *path, true, prev, nil
}
