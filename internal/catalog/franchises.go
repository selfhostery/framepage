package catalog

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"framepage/internal/publicid"
	"framepage/internal/store"
	"framepage/internal/tmdb"
)

// FranchisePartView is a movie of a franchise as a page shows it. The movie
// may not be in the catalog: its public id is made from the TMDB id, so opening
// it imports it.
type FranchisePartView struct {
	PublicID      string
	Title         string
	OriginalTitle string
	Year          *int
	ReleaseDate   string // "" when unknown
	PosterPath    string
	InCatalog     bool
	Entry         *store.LibraryEntry // the user's library entry, nil if not in their library (or not in the catalog)
}

// FranchiseView is a franchise in one language with the user's own data on its
// movies. It is read from the database only.
type FranchiseView struct {
	Franchise store.Franchise
	Name      string
	Overview  string // "" when there is none
	Parts     []FranchisePartView
	InLibrary int // movies of the franchise in the user's library
	Completed int // of them, completed
}

// FranchiseIn is the movie's franchise in lang, nil when it has none.
func (p Preview) FranchiseIn(lang string) *FranchiseView {
	if p.Franchise == nil {
		return nil
	}
	v := buildFranchiseView(*p.Franchise, p.FranchiseKnown, lang)
	return &v
}

// Franchise returns a franchise by its public id for its page. It never
// imports: a franchise is in the catalog because one of its movies was
// imported. A malformed id, or one of another kind, is ErrNotFound.
func (s *Service) Franchise(ctx context.Context, accountID int64, publicID, lang string) (FranchiseView, error) {
	if k, _, ok := publicid.Parse(publicID); !ok || k != publicid.TMDBCollection {
		return FranchiseView{}, ErrNotFound
	}
	f, err := s.Store.FranchiseByPublicID(ctx, publicID)
	if errors.Is(err, store.ErrNotFound) {
		return FranchiseView{}, ErrNotFound
	}
	if err != nil {
		return FranchiseView{}, err
	}
	return s.franchiseView(ctx, accountID, f, lang)
}

// franchiseKnown looks up the movies of a franchise in the catalog with the
// user's entries, in one query (a franchise has parts in every language, the
// same movies).
func (s *Service) franchiseKnown(ctx context.Context, accountID int64, f store.Franchise) (map[int]store.KnownTMDB, error) {
	ids := []int{}
	for _, t := range f.Texts {
		for _, p := range t.Parts {
			ids = append(ids, p.TMDBID)
		}
	}
	return s.Store.LookupTMDB(ctx, accountID, store.TitleTypeMovie, ids)
}

func (s *Service) franchiseView(ctx context.Context, accountID int64, f store.Franchise, lang string) (FranchiseView, error) {
	known, err := s.franchiseKnown(ctx, accountID, f)
	if err != nil {
		return FranchiseView{}, err
	}
	return buildFranchiseView(f, known, lang), nil
}

func buildFranchiseView(f store.Franchise, known map[int]store.KnownTMDB, lang string) FranchiseView {
	v := FranchiseView{Franchise: f, Parts: []FranchisePartView{}}
	order := []string{lang, "en", "ru"}
	for _, l := range order {
		if v.Name == "" {
			v.Name = f.Texts[l].Name
		}
		if v.Overview == "" {
			v.Overview = f.Texts[l].Overview
		}
	}
	var parts []store.FranchisePart
	for _, l := range order {
		if parts = f.Texts[l].Parts; len(parts) > 0 {
			break
		}
	}
	for _, p := range parts {
		pid, ok := publicid.For(publicid.TMDBMovie, p.TMDBID)
		if !ok {
			continue // an id out of range can't be opened
		}
		k, inCatalog := known[p.TMDBID]
		v.Parts = append(v.Parts, FranchisePartView{
			PublicID: pid, Title: p.Title, OriginalTitle: p.OriginalTitle, Year: p.Year, ReleaseDate: p.ReleaseDate,
			PosterPath: p.PosterPath, InCatalog: inCatalog, Entry: k.Entry,
		})
		if k.Entry != nil {
			v.InLibrary++
			if k.Entry.Status == store.StatusCompleted {
				v.Completed++
			}
		}
	}
	return v
}

// sortParts puts the parts in release order: no date last, then by TMDB id so
// the order never jumps.
func sortParts(parts []store.FranchisePart) {
	slices.SortStableFunc(parts, func(a, b store.FranchisePart) int {
		if (a.ReleaseDate == "") != (b.ReleaseDate == "") {
			if a.ReleaseDate == "" {
				return 1
			}
			return -1
		}
		if c := cmp.Compare(a.ReleaseDate, b.ReleaseDate); c != 0 {
			return c
		}
		return cmp.Compare(a.TMDBID, b.TMDBID)
	})
}

// syncFranchise looks up a movie's franchise: collectionID is the movie's
// belongs_to_collection (0: none). The collection is fetched in every
// language and stored with the link; for a movie with none, the movie is only
// marked as looked up. Any failure leaves franchise_checked_at as it was, so
// the backfill asks again.
func (s *Service) syncFranchise(ctx context.Context, key tmdb.Key, titleID int64, collectionID int) error {
	if collectionID <= 0 {
		return s.Store.ClearFranchise(ctx, titleID, s.Now())
	}
	in := store.FranchiseInput{TMDBID: collectionID, Texts: map[string]store.FranchiseText{}}
	for i, lang := range Languages {
		c, err := s.TMDB.Collection(ctx, key, collectionID, lang)
		if err != nil {
			return err
		}
		if c.ID != collectionID {
			return fmt.Errorf("tmdb answered for collection %d (%s) with id %d: %w %w", collectionID, lang, c.ID, errWrongAnswer, tmdb.ErrUnavailable)
		}
		// Language-neutral fields come from the English answer, else the first.
		if lang == "en" || i == 0 {
			in.PosterPath, in.BackdropPath = c.PosterPath, c.BackdropPath
		}
		parts := make([]store.FranchisePart, 0, len(c.Parts))
		for _, p := range c.Parts {
			if p.ID <= 0 {
				continue
			}
			parts = append(parts, store.FranchisePart{
				TMDBID: p.ID, Title: p.Title, OriginalTitle: p.OriginalTitle, ReleaseDate: p.ReleaseDate,
				Year: YearOf(p.ReleaseDate), PosterPath: p.PosterPath,
			})
		}
		sortParts(parts)
		in.Texts[lang] = store.FranchiseText{Name: c.Name, Overview: c.Overview, Parts: parts}
	}
	return s.Store.SaveFranchise(ctx, titleID, in, s.Now())
}

// collectionIDOf is the id of the collection a movie belongs to, 0 for none.
func collectionIDOf(m tmdb.Movie) int {
	if m.BelongsToCollection == nil {
		return 0
	}
	return m.BelongsToCollection.ID
}
