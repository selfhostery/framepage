package catalog

import (
	"context"
	"strconv"

	"framepage/internal/tmdb"
)

// Matching a media server's items to TMDB (docs/media-servers.md, "Sync
// rules"): internal/media decides; these ask TMDB for it, in the background
// only. Nothing is imported into the catalog here.

// MatchCandidate is a TMDB movie or series offered for a media server's item.
type MatchCandidate struct {
	TMDBID        int
	Title         string
	OriginalTitle string
	Year          int // 0 when TMDB has no date
}

func matchCandidates(list []tmdb.SearchResult) []MatchCandidate {
	out := make([]MatchCandidate, 0, len(list))
	for _, r := range list {
		year := 0
		if len(r.ReleaseDate) >= 4 {
			year, _ = strconv.Atoi(r.ReleaseDate[:4])
		}
		out = append(out, MatchCandidate{TMDBID: r.ID, Title: r.Title, OriginalTitle: r.OriginalTitle, Year: year})
	}
	return out
}

// FindForMatch looks up the movies (or, with series, the series) that have
// an id in another catalog (tmdb.SourceIMDb or tmdb.SourceTVDB). ErrNoKey
// without a TMDB key; TMDB's errors as they are.
func (s *Service) FindForMatch(ctx context.Context, series bool, source, id string) ([]MatchCandidate, error) {
	key, err := s.key(ctx)
	if err != nil {
		return nil, err
	}
	found, err := s.TMDB.Find(ctx, key, source, id, "en")
	if err != nil {
		return nil, err
	}
	if series {
		return matchCandidates(found.Series), nil
	}
	return matchCandidates(found.Movies), nil
}

// SearchForMatch searches TMDB's movies (or, with series, its series) by
// title, the first page in TMDB's order. ErrNoKey without a TMDB key.
func (s *Service) SearchForMatch(ctx context.Context, series bool, title string) ([]MatchCandidate, error) {
	key, err := s.key(ctx)
	if err != nil {
		return nil, err
	}
	var list []tmdb.SearchResult
	if series {
		list, err = s.TMDB.SearchSeries(ctx, key, title, "en")
	} else {
		list, err = s.TMDB.SearchMovies(ctx, key, title, "en")
	}
	if err != nil {
		return nil, err
	}
	return matchCandidates(list), nil
}
