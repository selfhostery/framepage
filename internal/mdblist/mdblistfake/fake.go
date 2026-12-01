// Package mdblistfake is a fake MDBList API for tests. It answers like the
// real service for the two calls Framepage makes (checking a key and asking
// for the ratings of movies by TMDB id), so tests never reach the real one.
// It knows the ratings of some of the movies the fake TMDB knows.
package mdblistfake

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"sync/atomic"
)

// The keys the fake knows are derived at run time from a plain phrase, so the
// source holds nothing that looks like a key. UI tests ask for them through
// GET /fake/keys of the fake TMDB.
var (
	// ValidKey is accepted.
	ValidKey = fakeKey("valid key")
	// RejectedKey has the shape of a key, but MDBList doesn't know it: 403.
	RejectedKey = fakeKey("rejected key")
	// BrokenKey makes the fake answer 503, as if MDBList were down.
	BrokenKey = fakeKey("broken key")
	// BusyKey makes the fake answer 429 (rate limited) with Retry-After.
	BusyKey = fakeKey("busy key")
)

func fakeKey(phrase string) string {
	d := sha256.Sum256([]byte("framepage fake mdblist: " + phrase))
	return hex.EncodeToString(d[:16])
}

// Requests counts API calls, so tests can check that pages don't call MDBList.
// Reset it with Requests.Store(0).
var Requests atomic.Int64

// The TMDB ids of the fake TMDB's movies this fake knows ratings for.
const (
	InterstellarID = 157336 // every source
	InceptionID    = 27205  // IMDb only
	// Arrival (329865), Spirited Away (129) and Parasite (496243) are not
	// known: they are left out of the answer, as the real service does for
	// a movie it has no data for.
)

// Rating is one rating the fake answers with.
type Rating struct {
	Source string
	Value  float64
	Votes  int
	URL    string
}

// Movie is what the fake knows about one movie.
type Movie struct {
	IMDbID  string
	Ratings []Rating
}

// Movies by TMDB id.
var Movies = map[int]Movie{
	InterstellarID: {IMDbID: "tt0816692", Ratings: []Rating{
		{"imdb", 8.7, 2200000, "https://www.imdb.com/title/tt0816692/"},
		{"tomatoes", 73, 400, "https://www.rottentomatoes.com/m/interstellar_2014"},
		{"popcorn", 86, 250000, ""},
		{"metacritic", 74, 46, "https://www.metacritic.com/movie/interstellar"},
		{"metacriticuser", 8.6, 4000, ""},
		{"tmdb", 84, 37200, ""},
		{"letterboxd", 4.3, 3000000, ""},
	}},
	InceptionID: {IMDbID: "tt1375666", Ratings: []Rating{
		{"imdb", 8.8, 2500000, "https://www.imdb.com/title/tt1375666/"},
		// Sources with no value are sent as null, and left out by the client.
		{"tomatoes", -1, 0, ""},
		{"metacritic", -1, 0, ""},
	}},
}

// Handler returns the fake API (mount it where the real API's root would be).
func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /user", func(w http.ResponseWriter, r *http.Request) {
		Requests.Add(1)
		if !authorize(w, r) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"user_id": 1, "api_requests": 1000, "api_requests_count": 0})
	})
	mux.HandleFunc("POST /tmdb/movie/", func(w http.ResponseWriter, r *http.Request) {
		Requests.Add(1)
		if !authorize(w, r) {
			return
		}
		var req struct {
			IDs []int `json:"ids"`
		}
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err := json.Unmarshal(body, &req); err != nil || len(req.IDs) > 200 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid request"})
			return
		}
		out := []map[string]any{}
		for _, id := range req.IDs {
			if m, ok := Movies[id]; ok {
				out = append(out, itemJSON(id, m))
			}
		}
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not found"})
	})
	return mux
}

func itemJSON(tmdbID int, m Movie) map[string]any {
	ratings := []map[string]any{}
	for _, r := range m.Ratings {
		var value, votes any
		if r.Value >= 0 {
			value, votes = r.Value, r.Votes
		}
		row := map[string]any{"source": r.Source, "value": value, "score": value, "votes": votes}
		if r.URL != "" {
			row["url"] = r.URL
		}
		ratings = append(ratings, row)
	}
	return map[string]any{
		"id": tmdbID, "title": "fake", "ids": map[string]any{"imdb": m.IMDbID, "tmdb": tmdbID}, "ratings": ratings,
	}
}

func authorize(w http.ResponseWriter, r *http.Request) bool {
	switch r.URL.Query().Get("apikey") {
	case ValidKey:
		return true
	case BrokenKey:
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "service offline"})
	case BusyKey:
		w.Header().Set("Retry-After", "60")
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "API Limit Reached"})
	default:
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "Invalid API key"})
	}
	return false
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
