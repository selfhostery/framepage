package catalog

import (
	"testing"

	"framepage/internal/store"
	"framepage/internal/tmdb"
)

func movieWithReleases(country string, list ...tmdb.ReleaseDate) tmdb.Movie {
	var m tmdb.Movie
	m.ReleaseDates.Results = []tmdb.CountryReleases{{Country: country, Releases: list}}
	return m
}

func TestFactsFromTMDBPicksTheReleaseOfEachCountry(t *testing.T) {
	m := movieWithReleases("RU",
		tmdb.ReleaseDate{Type: 4, Date: "2015-02-10T00:00:00.000Z", Certification: "6+"},
		tmdb.ReleaseDate{Type: 1, Date: "2014-10-26T00:00:00.000Z"},
		tmdb.ReleaseDate{Type: 3, Date: "2014-11-08T00:00:00.000Z"},
		tmdb.ReleaseDate{Type: 3, Date: "2014-11-06T00:00:00.000Z", Certification: "12+"},
	)
	m.Budget, m.Revenue = 0, 5
	m.ReleaseDates.Results = append(m.ReleaseDates.Results,
		tmdb.CountryReleases{Country: "FR", Releases: []tmdb.ReleaseDate{{Type: 5, Certification: "U"}}},
		tmdb.CountryReleases{Country: "DE", Releases: []tmdb.ReleaseDate{{Type: 3}}},
		tmdb.CountryReleases{Country: "JP", Releases: []tmdb.ReleaseDate{{Type: 2, Date: "2014-12-01T00:00:00.000Z"}, {Type: 1, Date: "2014-11-01T00:00:00.000Z"}}})
	f := factsFromTMDB(m)
	if f.Budget != nil || f.Revenue == nil || *f.Revenue != 5 {
		t.Fatalf("money: %v %v", f.Budget, f.Revenue)
	}
	want := map[string]store.Release{
		"RU": {Date: "2014-11-06", Certification: "12+"}, // the earliest theatrical date, the theatrical rating
		"FR": {Certification: "U"},                       // no date, a rating from another kind
		"JP": {Date: "2014-12-01"},                       // limited theatrical beats a premiere
	}
	if len(f.Releases) != len(want) { // DE has nothing: left out
		t.Fatalf("releases: %+v", f.Releases)
	}
	for c, r := range want {
		if f.Releases[c] != r {
			t.Fatalf("%s: %+v, want %+v", c, f.Releases[c], r)
		}
	}
}
