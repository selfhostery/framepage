// Package tmdbfake is a fake TMDB API for tests. It answers like the real
// TMDB v3 API for the endpoints Framepage uses, so API and UI tests never call
// the real service. Grow it together with the TMDB client.
package tmdbfake

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"framepage/internal/mdblist/mdblistfake"
)

// The keys the fake knows have the real shapes, so format detection works on
// them, but none is written in the code: each is derived at run time from a
// plain phrase, so the source holds nothing that looks like a key or a token
// (secret scanners would, rightly, flag one). UI tests, which run in another
// process, ask the fake for them: GET /fake/keys.
var (
	// ValidToken is accepted as a v4 Read Access Token (Authorization: Bearer).
	ValidToken = fakeToken("valid token")
	// ValidAPIKey is accepted as a v3 API key (?api_key=).
	ValidAPIKey = fakeAPIKey("valid api key")
	// RejectedAPIKey has the shape of a key, but TMDB doesn't know it: 401.
	RejectedAPIKey = fakeAPIKey("rejected api key")
	// BrokenAPIKey makes the fake answer 503, as if TMDB were down.
	BrokenAPIKey = fakeAPIKey("broken api key")
	// BusyAPIKey makes the fake answer 429 (rate limited).
	BusyAPIKey = fakeAPIKey("busy api key")
)

func digest(phrase string) [sha256.Size]byte {
	return sha256.Sum256([]byte("framepage fake tmdb: " + phrase))
}

// fakeAPIKey is 32 hex characters, the shape of a v3 API key.
func fakeAPIKey(phrase string) string {
	d := digest(phrase)
	return hex.EncodeToString(d[:16])
}

// fakeToken has the three dot-separated parts of a JWT, the shape of a v4
// Read Access Token (which always starts with "eyJ").
func fakeToken(phrase string) string {
	enc := base64.RawURLEncoding.EncodeToString
	a, b, c := digest(phrase+" 1"), digest(phrase+" 2"), digest(phrase+" 3")
	return "eyJ" + enc(a[:12]) + "." + enc(b[:24]) + "." + enc(c[:])
}

// Keys is what GET /fake/keys answers: every key the fake knows.
type Keys struct {
	Token    string `json:"token"`
	APIKey   string `json:"apiKey"`
	Rejected string `json:"rejected"`
	Broken   string `json:"broken"`
	Busy     string `json:"busy"`
	// The keys of the fake MDBList (mounted under /mdblist by cmd/tmdbfake).
	MDBList         string `json:"mdblist"`
	MDBListRejected string `json:"mdblistRejected"`
	MDBListBroken   string `json:"mdblistBroken"`
	MDBListBusy     string `json:"mdblistBusy"`
}

// KnownKeys returns the keys of this fake.
func KnownKeys() Keys {
	return Keys{Token: ValidToken, APIKey: ValidAPIKey, Rejected: RejectedAPIKey, Broken: BrokenAPIKey, Busy: BusyAPIKey,
		MDBList: mdblistfake.ValidKey, MDBListRejected: mdblistfake.RejectedKey,
		MDBListBroken: mdblistfake.BrokenKey, MDBListBusy: mdblistfake.BusyKey}
}

// Requests counts API calls (not image downloads), so tests can check that
// pages don't call TMDB. Reset it with Requests.Store(0).
var Requests atomic.Int64

// Handler returns the fake API (under /3), the image server (under /t/p) and,
// under /fake, the helpers for tests (the keys the fake knows).
func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /fake/keys", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, KnownKeys())
	})
	mux.HandleFunc("GET /3/authentication", func(w http.ResponseWriter, r *http.Request) {
		Requests.Add(1)
		if !authorize(w, r) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "status_code": 1, "status_message": "Success."})
	})
	mux.HandleFunc("GET /3/search/movie", func(w http.ResponseWriter, r *http.Request) {
		Requests.Add(1)
		if !authorize(w, r) {
			return
		}
		results := movieSearchJSON(r.URL.Query().Get("query"), r.URL.Query().Get("language"))
		writeJSON(w, http.StatusOK, map[string]any{"page": 1, "results": results, "total_pages": 1, "total_results": len(results)})
	})
	mux.HandleFunc("GET /3/movie/{id}", func(w http.ResponseWriter, r *http.Request) {
		Requests.Add(1)
		if !authorize(w, r) {
			return
		}
		id, _ := strconv.Atoi(r.PathValue("id"))
		m, ok := movieByID(id)
		if !ok {
			notFound(w)
			return
		}
		tx := m.text(r.URL.Query().Get("language"))
		genres := []map[string]any{}
		for i, g := range tx.Genres {
			genres = append(genres, map[string]any{"id": i + 1, "name": g})
		}
		countries := []map[string]any{}
		for _, c := range m.Countries {
			countries = append(countries, map[string]any{"iso_3166_1": c, "name": c})
		}
		body := map[string]any{
			"id": m.ID, "title": tx.Title, "original_title": m.OriginalTitle, "original_language": m.OriginalLanguage,
			"release_date": m.ReleaseDate, "runtime": m.Runtime, "overview": tx.Overview,
			"poster_path": nullable(tx.Poster), "backdrop_path": nullable(tx.Backdrop),
			"vote_average": m.VoteAverage, "vote_count": m.VoteCount, "genres": genres, "production_countries": countries,
			"imdb_id": nullable(m.IMDbID), "belongs_to_collection": belongsToCollection(m.ID, r.URL.Query().Get("language")),
			"budget": m.Budget, "revenue": m.Revenue, "production_companies": companiesJSON(m.Companies),
		}
		if strings.Contains(r.URL.Query().Get("append_to_response"), "release_dates") {
			body["release_dates"] = map[string]any{"results": releaseDatesJSON(m.Releases)}
		}
		if strings.Contains(r.URL.Query().Get("append_to_response"), "credits") {
			body["credits"] = creditsJSON(m.ID, r.URL.Query().Get("language"))
		}
		if strings.Contains(r.URL.Query().Get("append_to_response"), "videos") {
			body["videos"] = map[string]any{"results": videosJSON(m.ID, r.URL.Query().Get("include_video_language"), r.URL.Query().Get("language"))}
		}
		writeJSON(w, http.StatusOK, body)
	})
	registerVideos(mux)
	registerSeries(mux)
	registerFind(mux)
	mux.HandleFunc("GET /3/collection/{id}", func(w http.ResponseWriter, r *http.Request) {
		Requests.Add(1)
		if !authorize(w, r) {
			return
		}
		if id, _ := strconv.Atoi(r.PathValue("id")); id != CollectionID {
			notFound(w)
			return
		}
		writeJSON(w, http.StatusOK, collectionJSON(r.URL.Query().Get("language")))
	})
	registerSearch(mux)
	mux.HandleFunc("GET /3/person/{id}", func(w http.ResponseWriter, r *http.Request) {
		Requests.Add(1)
		if !authorize(w, r) {
			return
		}
		id, _ := strconv.Atoi(r.PathValue("id"))
		p, ok := peopleByID()[id]
		if !ok {
			notFound(w)
			return
		}
		appended := r.URL.Query().Get("append_to_response")
		writeJSON(w, http.StatusOK, personJSON(p, r.URL.Query().Get("language"),
			strings.Contains(appended, "combined_credits"), strings.Contains(appended, "external_ids")))
	})
	// Posters and backdrops: the same tiny image for every file, except the
	// names that make the fake misbehave (see ImageMissing and ImageBroken).
	// Like the real API, include_image_language=ru,en,null limits the languages
	// ("null" is textless); without it every poster comes back.
	mux.HandleFunc("GET /3/movie/{id}/images", func(w http.ResponseWriter, r *http.Request) {
		Requests.Add(1)
		if !authorize(w, r) {
			return
		}
		id, _ := strconv.Atoi(r.PathValue("id"))
		m, ok := movieByID(id)
		if !ok {
			notFound(w)
			return
		}
		var want []string
		if v := r.URL.Query().Get("include_image_language"); v != "" {
			want = strings.Split(v, ",")
		}
		posters := []map[string]any{}
		for _, p := range postersOf(m) {
			iso := "null"
			if s, ok := p.ISO.(string); ok {
				iso = s
			}
			if want != nil && !slices.Contains(want, iso) {
				continue
			}
			posters = append(posters, map[string]any{
				"file_path": p.File, "width": 1000, "height": 1500, "iso_639_1": p.ISO, "aspect_ratio": 0.667,
				"vote_average": 5.0, "vote_count": 1,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": m.ID, "backdrops": []any{}, "logos": []any{}, "posters": posters})
	})
	mux.HandleFunc("GET /t/p/{size}/{file}", func(w http.ResponseWriter, r *http.Request) {
		switch r.PathValue("file") {
		case ImageMissing:
			http.NotFound(w, r)
		case ImageBroken:
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>not an image</html>"))
		default:
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(PNG)
		}
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { notFound(w) })
	return mux
}

// File names under /t/p/{size}/ that make the fake misbehave: ImageMissing is
// answered with 404, ImageBroken with something that is not an image.
const (
	ImageMissing = "missing.jpg"
	ImageBroken  = "broken.jpg"
)

// foldForSearch lower-cases and turns the Russian yo into e, like the real search does.
func foldForSearch(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "ё", "е")
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// authorize answers like TMDB for bad keys and reports whether to continue.
func authorize(w http.ResponseWriter, r *http.Request) bool {
	switch key(r) {
	case ValidToken, ValidAPIKey:
		return true
	case BrokenAPIKey:
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"success": false, "status_code": 9, "status_message": "Service offline - try again later.",
		})
	case BusyAPIKey:
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"success": false, "status_code": 25, "status_message": "Your request count is over the allowed limit.",
		})
	default:
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"success": false, "status_code": 7, "status_message": "Invalid API key: You must be granted a valid key.",
		})
	}
	return false
}

func notFound(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotFound, map[string]any{
		"success": false, "status_code": 34, "status_message": "The resource you requested could not be found.",
	})
}

func key(r *http.Request) string {
	if bearer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		return bearer
	}
	return r.URL.Query().Get("api_key")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json;charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func companiesJSON(names []string) []map[string]any {
	out := []map[string]any{}
	for i, n := range names {
		out = append(out, map[string]any{"id": i + 1, "name": n, "logo_path": nil, "origin_country": "US"})
	}
	return out
}

func releaseDatesJSON(all []CountryReleases) []map[string]any {
	out := []map[string]any{}
	for _, c := range all {
		list := []map[string]any{}
		for _, r := range c.Releases {
			list = append(list, map[string]any{
				"certification": r.Certification, "release_date": r.Date, "type": r.Type, "note": "", "iso_639_1": "",
			})
		}
		out = append(out, map[string]any{"iso_3166_1": c.Country, "release_dates": list})
	}
	return out
}

// movieSearchJSON is /search/movie's results for a query.
func movieSearchJSON(query, lang string) []map[string]any {
	q := foldForSearch(query)
	results := []map[string]any{}
	for _, m := range Movies {
		if q == "" || !strings.Contains(foldForSearch(m.OriginalTitle+" "+m.RU.Title+" "+m.EN.Title+" "+m.DE.Title), q) {
			continue
		}
		results = append(results, movieResultJSON(m, lang))
	}
	return results
}

// movieResultJSON is a movie as search and find list it.
func movieResultJSON(m Movie, lang string) map[string]any {
	tx := m.text(lang)
	return map[string]any{
		"id": m.ID, "title": tx.Title, "original_title": m.OriginalTitle, "original_language": m.OriginalLanguage,
		"release_date": m.ReleaseDate, "poster_path": nullable(tx.Poster), "backdrop_path": nullable(tx.Backdrop),
		"overview": tx.Overview, "vote_average": m.VoteAverage, "vote_count": m.VoteCount, "genre_ids": []int{},
	}
}

// SeasonCreditRequests counts the requests for a season's cast and crew
// (/tv/{id}/season/{n}/aggregate_credits), which TMDB can't append to the
// series' request.
var SeasonCreditRequests atomic.Int64
