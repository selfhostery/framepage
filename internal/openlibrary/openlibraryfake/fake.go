// Package openlibraryfake is a fake Open Library for tests: the search, works,
// authors and covers Framepage asks for, answered like the real service, so
// tests never reach openlibrary.org. cmd/tmdbfake serves it under
// /openlibrary (the API) and /openlibrary-covers (the covers) for the UI test
// stand.
//
// What it knows (docs/books.md):
//
//   - The Shining (Stephen King): fiction, a cover; King has a photo, a
//     Wikidata id that the fake TMDB doesn't know and a birth date in Open
//     Library's free text. Work 9000001 was merged into it (a redirect).
//   - Stories of Your Life and Others (Ted Chiang): fiction; Chiang's Wikidata
//     id is the one the fake TMDB gives its Ted Chiang (person 1126, the
//     author of Arrival's source): the same person.
//   - Shuna's Journey (Hayao Miyazaki): manga, so fiction; Miyazaki's IMDb id is
//     the fake TMDB's Miyazaki's (person 608).
//   - Sapiens (Yuval Noah Harari): non-fiction; no photo, no external ids.
//   - Sword Art Online 1: Aincrad (Reki Kawahara): a light novel.
//   - Good Omens: two authors.
//   - An Anonymous Chronicle: no author, no cover, no year, no subjects.
//   - Rebecca (Daphne du Maurier): a book with the title of a movie of the
//     fake TMDB.
//
// The search finds a work by its title or its authors' names, like the real
// one, and gives each its number of editions.
//
// Work WorkUnavailable answers 503, WorkBusy 429; the search for
// QueryUnavailable answers 503 and for QueryBusy 429.
package openlibraryfake

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"framepage/internal/openlibrary"
	"framepage/internal/tmdb/tmdbfake"
)

// Requests counts API calls (not covers), so tests can check that pages don't
// call Open Library. Reset it with Requests.Store(0). AuthorRequests counts
// the requests for an author's record among them.
var (
	Requests       atomic.Int64
	AuthorRequests atomic.Int64
)

// Works and authors by number.
const (
	ShiningID      = 81633
	StoriesID      = 27776
	ShunaID        = 5512
	SapiensID      = 17075811
	SAOID          = 17283107
	GoodOmensID    = 453936
	ChronicleID    = 777001
	RebeccaID      = 262463
	MergedID       = 9000001 // redirects to The Shining
	MergedAuthorID = 9000002 // redirects to Stephen King

	KingID      = 19981
	ChiangID    = 1394865
	MiyazakiID  = 223614
	HarariID    = 7119024
	KawaharaID  = 6976342
	PratchettID = 24529
	GaimanID    = 25007
	DuMaurierID = 1835

	WorkUnavailable = 9000503
	WorkBusy        = 9000429
)

// The search queries that make the fake misbehave.
const (
	QueryUnavailable = "unavailable"
	QueryBusy        = "busy"
)

// ChiangWikidata is the Wikidata id the fake TMDB gives its Ted Chiang too.
const ChiangWikidata = "Q1364710"

// MiyazakiIMDb is the IMDb id the fake TMDB gives its Hayao Miyazaki too.
const MiyazakiIMDb = "nm0594503"

// Work is a work the fake knows.
type Work struct {
	ID          int
	Title       string
	Description any // a string, {"type", "value"} or nil
	Subjects    []string
	Covers      []int
	Authors     []int
	Year        int // the first publication year; 0 = unknown
	Editions    int // how many editions it has; 0 = one
}

// Author is an author the fake knows.
type Author struct {
	ID        int
	Name      string
	Bio       any
	BirthDate string
	DeathDate string
	Photos    []int
	Wikidata  string
	IMDb      string
	// More are works of the author the fake has no record of, listed by the
	// author's works search after the known ones.
	More []Work
}

// Works the fake knows, in the order the search lists them.
var Works = []Work{
	{ID: ShiningID, Title: "The Shining", Year: 1977, Editions: 310, Covers: []int{12376585, -1, 12327755}, Authors: []int{KingID},
		Description: map[string]any{"type": "/type/text", "value": "Jack Torrance becomes the winter caretaker of the Overlook Hotel.\r\n\r\n----------\r\nAlso contained in:\r\n- [Some collection](https://openlibrary.org/works/OL1W)"},
		Subjects: []string{"Fiction", "Horror tales", "nyt:e-book-fiction=2013-10-13", "New York Times bestseller", "FICTION / Horror", "Fiction, horror",
			"Haunted hotels", "Ghost stories", "Accessible book", "Protected DAISY", "Colorado, fiction", "Alcoholism", "Families", "Hotels", "Psychics", "Telepathy", "Winter", "Caretakers"}},
	{ID: StoriesID, Title: "Stories of Your Life and Others", Year: 2002, Covers: []int{240726}, Authors: []int{ChiangID},
		Description: "Eight stories, among them the one Arrival was made from.",
		Subjects:    []string{"Science fiction, American", "Short stories"}},
	{ID: ShunaID, Title: "Shuna's Journey", Year: 1983, Covers: []int{10522017}, Authors: []int{MiyazakiID},
		Subjects: []string{"Manga", "Fantasy", "Comics & graphic novels"}},
	{ID: SapiensID, Title: "Sapiens", Year: 2011, Covers: []int{8302446}, Authors: []int{HarariID},
		Description: "A brief history of humankind.",
		Subjects:    []string{"Civilization", "Human beings", "History", "Non-Fiction", "SCIENCE / General", "nyt:combined-print-and-e-book-nonfiction=2015-03-01"}},
	{ID: SAOID, Title: "Sword Art Online 1: Aincrad", Year: 2009, Covers: []int{8226871}, Authors: []int{KawaharaID},
		Subjects: []string{"Light novels", "Virtual reality", "Science fiction"}},
	{ID: GoodOmensID, Title: "Good Omens", Year: 1990, Covers: []int{9045841}, Authors: []int{PratchettID, GaimanID},
		Description: "The world will end on Saturday.",
		Subjects:    []string{"Fiction", "Humorous fiction", "Antichrist"}},
	{ID: ChronicleID, Title: "An Anonymous Chronicle"},
	{ID: RebeccaID, Title: "Rebecca", Year: 1938, Editions: 420, Covers: []int{8231996}, Authors: []int{DuMaurierID},
		Description: "Last night I dreamt I went to Manderley again.", Subjects: []string{"Fiction", "Gothic fiction"}},
}

// Authors the fake knows.
var Authors = []Author{
	{ID: KingID, Name: "Stephen King", BirthDate: "21 September 1947", Photos: []int{14853840}, Wikidata: "Q39829",
		Bio:  map[string]any{"type": "/type/text", "value": "Stephen Edwin King is an American author of horror."},
		More: []Work{{ID: 81626, Title: "Carrie", Year: 1974, Covers: []int{9256043}}, {ID: 81634, Title: "Misery", Year: 1987}}},
	{ID: ChiangID, Name: "Ted Chiang", BirthDate: "1967", Photos: []int{-1, 6370311}, Wikidata: ChiangWikidata,
		Bio: "Ted Chiang writes short science fiction.", More: []Work{{ID: 17365519, Title: "Exhalation", Year: 2019}}},
	{ID: MiyazakiID, Name: "Hayao Miyazaki", BirthDate: "January 5, 1941", IMDb: MiyazakiIMDb},
	{ID: HarariID, Name: "Yuval Noah Harari", BirthDate: "24 February 1976"},
	{ID: KawaharaID, Name: "Reki Kawahara"},
	{ID: PratchettID, Name: "Terry Pratchett", BirthDate: "28 April 1948", DeathDate: "12 March 2015", Photos: []int{6618211}},
	{ID: GaimanID, Name: "Neil Gaiman", BirthDate: "1960-11-10"},
	{ID: DuMaurierID, Name: "Daphne du Maurier", BirthDate: "13 May 1907", DeathDate: "19 April 1989", Photos: []int{6290233}},
}

func workByID(id int) (Work, bool) {
	i := slices.IndexFunc(Works, func(w Work) bool { return w.ID == id })
	if i < 0 {
		return Work{}, false
	}
	return Works[i], true
}

func authorByID(id int) (Author, bool) {
	i := slices.IndexFunc(Authors, func(a Author) bool { return a.ID == id })
	if i < 0 {
		return Author{}, false
	}
	return Authors[i], true
}

// Handler serves the fake API: /search.json, /works/{key}.json and
// /authors/{key}.json.
func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /search.json", func(w http.ResponseWriter, r *http.Request) {
		Requests.Add(1)
		q := r.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		if limit <= 0 {
			limit = 100
		}
		var docs []map[string]any
		switch query := strings.ToLower(strings.TrimSpace(q.Get("q"))); {
		case query == QueryUnavailable:
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "unavailable"})
			return
		case query == QueryBusy:
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "too many requests"})
			return
		case q.Get("author") != "":
			id, _ := openlibrary.ParseKey(q.Get("author"), 'A')
			a, _ := authorByID(id)
			for _, wk := range Works {
				if slices.Contains(wk.Authors, id) {
					docs = append(docs, docJSON(wk))
				}
			}
			for _, wk := range a.More {
				wk.Authors = []int{id}
				docs = append(docs, docJSON(wk))
			}
		case strings.HasPrefix(query, "key:"):
			key := strings.Trim(strings.TrimPrefix(query, "key:"), `"`)
			id, _ := openlibrary.ParseKey(strings.ToUpper(key[strings.LastIndexByte(key, '/')+1:]), 'W')
			if wk, ok := workByID(id); ok {
				docs = append(docs, docJSON(wk))
			}
		default:
			words := strings.Fields(query)
			for _, wk := range Works {
				hay := strings.ToLower(wk.Title)
				for _, id := range wk.Authors {
					a, _ := authorByID(id)
					hay += " " + strings.ToLower(a.Name)
				}
				if len(words) > 0 && !slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(hay, word) }) {
					docs = append(docs, docJSON(wk))
				}
			}
		}
		if len(docs) > limit {
			docs = docs[:limit]
		}
		if docs == nil {
			docs = []map[string]any{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"numFound": len(docs), "start": 0, "docs": docs})
	})
	mux.HandleFunc("GET /works/{key}", func(w http.ResponseWriter, r *http.Request) {
		Requests.Add(1)
		id, ok := openlibrary.ParseKey(strings.TrimSuffix(r.PathValue("key"), ".json"), 'W')
		switch {
		case !ok:
			notFound(w)
			return
		case id == WorkUnavailable:
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "unavailable"})
			return
		case id == WorkBusy:
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "too many requests"})
			return
		case id == MergedID:
			writeJSON(w, http.StatusOK, map[string]any{"key": "/works/" + openlibrary.WorkKey(MergedID), "type": map[string]any{"key": "/type/redirect"},
				"location": "/works/" + openlibrary.WorkKey(ShiningID)})
			return
		}
		wk, ok := workByID(id)
		if !ok {
			notFound(w)
			return
		}
		authors := []map[string]any{}
		for _, a := range wk.Authors {
			authors = append(authors, map[string]any{"author": map[string]any{"key": "/authors/" + openlibrary.AuthorKey(a)},
				"type": map[string]any{"key": "/type/author_role"}})
		}
		body := map[string]any{"key": "/works/" + openlibrary.WorkKey(id), "type": map[string]any{"key": "/type/work"},
			"title": wk.Title, "authors": authors, "first_publish_date": "January 1, 1992"}
		if wk.Description != nil {
			body["description"] = wk.Description
		}
		if wk.Subjects != nil {
			body["subjects"] = wk.Subjects
		}
		if wk.Covers != nil {
			body["covers"] = wk.Covers
		}
		writeJSON(w, http.StatusOK, body)
	})
	mux.HandleFunc("GET /authors/{key}", func(w http.ResponseWriter, r *http.Request) {
		Requests.Add(1)
		AuthorRequests.Add(1)
		id, _ := openlibrary.ParseKey(strings.TrimSuffix(r.PathValue("key"), ".json"), 'A')
		if id == MergedAuthorID {
			writeJSON(w, http.StatusOK, map[string]any{"key": "/authors/" + openlibrary.AuthorKey(id), "type": map[string]any{"key": "/type/redirect"},
				"location": "/authors/" + openlibrary.AuthorKey(KingID)})
			return
		}
		a, ok := authorByID(id)
		if !ok {
			notFound(w)
			return
		}
		body := map[string]any{"key": "/authors/" + openlibrary.AuthorKey(id), "type": map[string]any{"key": "/type/author"},
			"name": a.Name, "personal_name": a.Name}
		if a.Bio != nil {
			body["bio"] = a.Bio
		}
		if a.BirthDate != "" {
			body["birth_date"] = a.BirthDate
		}
		if a.DeathDate != "" {
			body["death_date"] = a.DeathDate
		}
		if a.Photos != nil {
			body["photos"] = a.Photos
		}
		remote := map[string]any{"viaf": "1"}
		if a.Wikidata != "" {
			remote["wikidata"] = a.Wikidata
		}
		if a.IMDb != "" {
			remote["imdb"] = a.IMDb
		}
		body["remote_ids"] = remote
		writeJSON(w, http.StatusOK, body)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { notFound(w) })
	return mux
}

// Covers serves the fake covers and photos (/b/id/{id}-{size}.jpg,
// /a/id/{id}-{size}.jpg): the same tiny image for every one.
func Covers() http.Handler {
	mux := http.NewServeMux()
	serve := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(tmdbfake.PNG)
	}
	mux.HandleFunc("GET /b/id/{file}", serve)
	mux.HandleFunc("GET /a/id/{file}", serve)
	return mux
}

func docJSON(wk Work) map[string]any {
	d := map[string]any{"key": "/works/" + openlibrary.WorkKey(wk.ID), "title": wk.Title}
	var names, keys []string
	for _, id := range wk.Authors {
		a, _ := authorByID(id)
		names = append(names, a.Name)
		keys = append(keys, openlibrary.AuthorKey(id))
	}
	if names != nil {
		d["author_name"], d["author_key"] = names, keys
	}
	if wk.Year > 0 {
		d["first_publish_year"] = wk.Year
	}
	d["edition_count"] = max(wk.Editions, 1)
	for _, c := range wk.Covers {
		if c > 0 {
			d["cover_i"] = c
			break
		}
	}
	return d
}

func notFound(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotFound, map[string]any{"error": "notfound"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
