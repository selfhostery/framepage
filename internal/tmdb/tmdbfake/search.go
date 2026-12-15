package tmdbfake

import (
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
)

// The search for people (/search/person, and the people among
// /search/multi's results): every person the fake has a page for whose name,
// in either language, contains the query, the most popular first, each with
// a few titles they are known for.
//
//   - Brad Pitt: a person only the search and his own page know (no movie of
//     the fake credits him), the most popular of all; his titles are movies
//     the fake has no page for.

// Pitt is the fake's Brad Pitt.
var Pitt = person{287, "Brad Pitt", "Брэд Питт", "/pitt.jpg", "Acting"}

// popularityOf is TMDB's popularity of a few people; everyone else has 1.
var popularityOf = map[int]float64{Pitt.ID: 40, nolan.ID: 12, mcConaug.ID: 8, caine.ID: 6}

func popularity(id int) float64 {
	if p, ok := popularityOf[id]; ok {
		return p
	}
	return 1
}

// SearchPeopleRequests counts /search/person requests, so tests can check
// which search asked it.
var SearchPeopleRequests atomic.Int64

// peopleSearchJSON is /search/person's results for a query in lang.
func peopleSearchJSON(query, lang string) []map[string]any {
	q := foldForSearch(query)
	var found []person
	if q != "" {
		for _, p := range peopleByID() {
			if strings.Contains(foldForSearch(p.EN+" "+p.RU), q) {
				found = append(found, p)
			}
		}
	}
	slices.SortFunc(found, func(a, b person) int {
		if pa, pb := popularity(a.ID), popularity(b.ID); pa != pb {
			if pa > pb {
				return -1
			}
			return 1
		}
		return a.ID - b.ID
	})
	results := []map[string]any{}
	for _, p := range found {
		results = append(results, map[string]any{
			"id": p.ID, "name": p.name(lang), "original_name": p.EN, "profile_path": nullable(p.Profile),
			"known_for_department": p.KnownFor, "popularity": popularity(p.ID), "known_for": knownForJSON(p, lang),
		})
	}
	return results
}

// knownForJSON is up to three titles a person is known for: the fake's
// movies they are credited on, then the ones it has no page for.
func knownForJSON(p person, lang string) []map[string]any {
	out := []map[string]any{}
	for _, m := range Movies {
		c := creditsOf[m.ID]
		on := slices.ContainsFunc(c.Cast, func(a castCredit) bool { return a.P.ID == p.ID }) ||
			slices.ContainsFunc(c.Crew, func(x crewCredit) bool { return x.P.ID == p.ID })
		if on && len(out) < 3 {
			r := movieResultJSON(m, lang)
			r["media_type"] = "movie"
			out = append(out, r)
		}
	}
	for _, x := range extraCreditsOf[p.ID] {
		if len(out) == 3 || slices.ContainsFunc(out, func(r map[string]any) bool { return r["id"] == x.Movie }) {
			continue
		}
		e := extraMovies[x.Movie]
		title := e.EN
		if lang == "ru-RU" {
			title = e.RU
		}
		out = append(out, map[string]any{"id": e.ID, "media_type": "movie", "title": title, "original_title": e.Original,
			"release_date": e.Date, "poster_path": nullable(e.Poster)})
	}
	return out
}

func registerSearch(mux *http.ServeMux) {
	mux.HandleFunc("GET /3/search/person", func(w http.ResponseWriter, r *http.Request) {
		Requests.Add(1)
		SearchPeopleRequests.Add(1)
		if !authorize(w, r) {
			return
		}
		results := peopleSearchJSON(r.URL.Query().Get("query"), r.URL.Query().Get("language"))
		writeJSON(w, http.StatusOK, map[string]any{"page": 1, "results": results, "total_pages": 1, "total_results": len(results)})
	})
}
