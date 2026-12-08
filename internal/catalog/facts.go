package catalog

import (
	"framepage/internal/store"
	"framepage/internal/tmdb"
)

// releaseTypePreference is the order in which a country's release types give
// its date: theatrical, limited theatrical, premiere, then digital.
var releaseTypePreference = []int{3, 2, 1, 4}

// factsFromTMDB takes what the movie page shows beside a movie out of TMDB's
// details: money (0 means unknown), the studios and, per country, the release
// date and the age rating.
func factsFromTMDB(m tmdb.Movie) store.Facts {
	f := store.Facts{Companies: m.CompanyNames(), Releases: map[string]store.Release{}}
	if m.Budget > 0 {
		b := m.Budget
		f.Budget = &b
	}
	if m.Revenue > 0 {
		r := m.Revenue
		f.Revenue = &r
	}
	for _, c := range m.ReleaseDates.Results {
		if c.Country == "" {
			continue
		}
		rel := store.Release{Date: releaseDateOf(c.Releases), Certification: certificationOf(c.Releases)}
		if rel != (store.Release{}) {
			f.Releases[c.Country] = rel
		}
	}
	return f
}

// releaseDateOf is the earliest date of the most theatrical kind there is.
func releaseDateOf(list []tmdb.ReleaseDate) string {
	for _, typ := range releaseTypePreference {
		best := ""
		for _, r := range list {
			if r.Type != typ || len(r.Date) < 10 {
				continue
			}
			if d := r.Date[:10]; best == "" || d < best {
				best = d
			}
		}
		if best != "" {
			return best
		}
	}
	return ""
}

// certificationOf is the first age rating of a theatrical release, else the
// first one at all.
func certificationOf(list []tmdb.ReleaseDate) string {
	for _, r := range list {
		if r.Type == 3 && r.Certification != "" {
			return r.Certification
		}
	}
	for _, r := range list {
		if r.Certification != "" {
			return r.Certification
		}
	}
	return ""
}
