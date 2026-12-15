// Package anilistfake is a fake AniList for tests: the GraphQL queries
// Framepage sends (a manga, a person, the search) and the pictures, answered
// like the real service, so tests never reach anilist.co. cmd/tmdbfake serves
// it under /anilist (the API) and /anilist-images (the pictures) for the UI
// test stand.
//
// What it knows (docs/manga.md):
//
//   - Vagabond Tide (Japan, releasing, no counts yet): Story & Art by Rei
//     Kanzaki, who has a picture, a birth date and a biography; a spoiler
//     tag that is never shown.
//   - Iron Lotus (Korea, finished, 201 chapters, 14 volumes): Story by Min
//     Seo-jun (from the "Original Story" role), Art by Park Ha-eun, and an
//     assistant who is not a maker.
//   - Jade Courier (China): manhua. Paper Lantern (Taiwan): manhua.
//   - Le Rivage (France): manfra. Northern Ink (the United States): OEL manga.
//   - Last Letter (Japan, a one-shot of one chapter): Story & Art by Rei
//     Kanzaki too.
//   - Starfall Academy (Japan): a light novel (NOVEL), which is a book, so it
//     is never a manga: the search leaves it out and opening it is not found.
//
// The search finds a manga by any of its names and a person by their name.
// Manga MangaUnavailable answers 500, MangaBusy 429; the search for
// QueryUnavailable answers 500 and for QueryBusy 429.
package anilistfake

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"

	"framepage/internal/tmdb/tmdbfake"
)

// Requests counts API calls (not pictures), so tests can check that pages
// don't call AniList. Reset it with Requests.Store(0).
var Requests atomic.Int64

// Manga and people by id.
const (
	VagabondID   = 910001
	IronLotusID  = 910002
	JadeID       = 910003
	LanternID    = 910004
	RivageID     = 910005
	NorthernID   = 910006
	LastLetterID = 910007
	StarfallID   = 910008 // a light novel

	KanzakiID  = 920001
	MinID      = 920002
	ParkID     = 920003
	HelperID   = 920004
	VoltaID    = 920005 // Jade Courier's maker
	LioID      = 920006 // Paper Lantern's
	MarchandID = 920007 // Le Rivage's
	HaleID     = 920008 // Northern Ink's
	AsuraID    = 920009 // Starfall Academy's author (light novels only)

	MangaUnavailable = 990500
	MangaBusy        = 990429
	QueryUnavailable = "anilist down"
	QueryBusy        = "anilist busy"
)

type credit struct {
	staff int
	role  string
}

type manga struct {
	id                      int
	format, status, country string
	romaji, english, native string
	chapters, volumes       int
	start, end              [3]int
	description             string
	genres                  []string
	tags                    []map[string]any
	cover                   string
	popularity              int
	staff                   []credit
}

type person struct {
	id                  int
	full, native, image string
	description         string
	birth, death        [3]int
	favourites          int
}

var mangas = []manga{
	{id: VagabondID, format: "MANGA", status: "RELEASING", country: "JP", romaji: "Nagare no Shio", english: "Vagabond Tide",
		native: "流れの潮", start: [3]int{1999, 4, 2}, popularity: 250000,
		description: "A wandering swordsman follows the tide.<br><br>A story of the sea. <i>(Source: Fake)</i>",
		genres:      []string{"Action", "Adventure"},
		tags: []map[string]any{{"name": "Swordplay", "rank": 92, "isGeneralSpoiler": false, "isMediaSpoiler": false},
			{"name": "Seinen", "rank": 88, "isGeneralSpoiler": false, "isMediaSpoiler": false},
			{"name": "Tragedy", "rank": 70, "isGeneralSpoiler": false, "isMediaSpoiler": true}},
		cover: "bx910001-AbCdEf.jpg", staff: []credit{{KanzakiID, "Story & Art"}}},
	{id: IronLotusID, format: "MANGA", status: "FINISHED", country: "KR", romaji: "Cheol Yeonkkot", english: "Iron Lotus",
		native: "철 연꽃", chapters: 201, volumes: 14, start: [3]int{2018, 3, 4}, end: [3]int{2023, 12, 29}, popularity: 180000,
		description: "A hunter rises.", genres: []string{"Action", "Fantasy"},
		cover: "bx910002-GhIjKl.png",
		staff: []credit{{MinID, "Original Story"}, {ParkID, "Art"}, {HelperID, "Assistant"}}},
	{id: JadeID, format: "MANGA", status: "RELEASING", country: "CN", romaji: "Yu Shi", english: "Jade Courier",
		start: [3]int{2015, 1, 1}, popularity: 9000, staff: []credit{{VoltaID, "Story & Art"}}},
	{id: LanternID, format: "MANGA", status: "FINISHED", country: "TW", romaji: "Zhi Deng", english: "Paper Lantern",
		start: [3]int{2010, 5, 5}, popularity: 800, staff: []credit{{LioID, "Story & Art"}}},
	{id: RivageID, format: "MANGA", status: "FINISHED", country: "FR", romaji: "Le Rivage", start: [3]int{2016, 0, 0},
		popularity: 4000, staff: []credit{{MarchandID, "Story & Art"}}},
	{id: NorthernID, format: "MANGA", status: "CANCELLED", country: "US", romaji: "Northern Ink", english: "Northern Ink",
		start: [3]int{2005, 6, 1}, end: [3]int{2007, 1, 1}, popularity: 1200, staff: []credit{{HaleID, "Story & Art"}}},
	{id: LastLetterID, format: "ONE_SHOT", status: "FINISHED", country: "JP", romaji: "Saigo no Tegami", english: "Last Letter",
		native: "最後の手紙", chapters: 1, volumes: 1, start: [3]int{2021, 7, 19}, end: [3]int{2021, 7, 19}, popularity: 60000,
		cover: "bx910007-MnOpQr.jpg", staff: []credit{{KanzakiID, "Story & Art"}}},
	{id: StarfallID, format: "NOVEL", status: "RELEASING", country: "JP", romaji: "Hoshifuri Gakuen", english: "Starfall Academy",
		start: [3]int{2012, 1, 1}, popularity: 50000, staff: []credit{{AsuraID, "Story"}}},
}

var people = []person{
	{id: KanzakiID, full: "Rei Kanzaki", native: "神崎 玲", image: "n920001-StUvWx.png",
		description: "A mangaka of the sea.<br>Born in a port town.", birth: [3]int{1960, 11, 3}, favourites: 9000},
	{id: MinID, full: "Min Seo-jun", native: "민서준", favourites: 300},
	{id: ParkID, full: "Park Ha-eun", native: "박하은", image: "n920003-YzAbCd.jpg", favourites: 500},
	{id: HelperID, full: "Kim Assistant", favourites: 1},
	{id: VoltaID, full: "Volta Chen", favourites: 10},
	{id: LioID, full: "Lio Wang", favourites: 5},
	{id: MarchandID, full: "Claire Marchand", favourites: 7},
	{id: HaleID, full: "Ada Hale", birth: [3]int{1970, 0, 0}, death: [3]int{2020, 2, 30}, favourites: 3},
	{id: AsuraID, full: "Tomo Asura", favourites: 100},
}

func mangaByID(id int) (manga, bool) {
	i := slices.IndexFunc(mangas, func(m manga) bool { return m.id == id })
	if i < 0 {
		return manga{}, false
	}
	return mangas[i], true
}

func personByID(id int) (person, bool) {
	i := slices.IndexFunc(people, func(p person) bool { return p.id == id })
	if i < 0 {
		return person{}, false
	}
	return people[i], true
}

func date(d [3]int) map[string]any {
	out := map[string]any{"year": nil, "month": nil, "day": nil}
	for i, k := range []string{"year", "month", "day"} {
		if d[i] > 0 {
			out[k] = d[i]
		}
	}
	return out
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func count(n int) any {
	if n == 0 {
		return nil
	}
	return n
}

// imagesBase is where the fake says its pictures are; the cache only keeps
// the file name, so any address of the right shape does.
const imagesBase = "https://s4.anilist.co/file/anilistcdn"

func coverJSON(file string) map[string]any {
	if file == "" {
		return map[string]any{"extraLarge": imagesBase + "/media/manga/cover/large/default.jpg",
			"large": imagesBase + "/media/manga/cover/medium/default.jpg", "medium": imagesBase + "/media/manga/cover/small/default.jpg"}
	}
	return map[string]any{"extraLarge": imagesBase + "/media/manga/cover/large/" + file,
		"large": imagesBase + "/media/manga/cover/medium/" + file, "medium": imagesBase + "/media/manga/cover/small/" + file}
}

func staffImageJSON(file string) map[string]any {
	if file == "" {
		file = "default.jpg"
	}
	return map[string]any{"large": imagesBase + "/staff/large/" + file, "medium": imagesBase + "/staff/medium/" + file}
}

func staffRef(p person) map[string]any {
	return map[string]any{"id": p.id, "name": map[string]any{"full": p.full, "native": nullable(p.native)},
		"image": staffImageJSON(p.image)}
}

func mediaJSON(m manga, full bool, staffLimit int) map[string]any {
	out := map[string]any{"id": m.id, "format": m.format, "status": m.status, "chapters": count(m.chapters),
		"volumes": count(m.volumes), "countryOfOrigin": m.country,
		"title":     map[string]any{"romaji": m.romaji, "english": nullable(m.english), "native": nullable(m.native)},
		"startDate": date(m.start), "endDate": date(m.end), "coverImage": coverJSON(m.cover), "popularity": m.popularity}
	if full {
		out["description"] = nullable(m.description)
		genres := m.genres
		if genres == nil {
			genres = []string{}
		}
		tags := m.tags
		if tags == nil {
			tags = []map[string]any{}
		}
		out["genres"], out["tags"] = genres, tags
	}
	if staffLimit > 0 {
		edges := []map[string]any{}
		for _, c := range m.staff {
			if len(edges) == staffLimit {
				break
			}
			p, _ := personByID(c.staff)
			edges = append(edges, map[string]any{"role": c.role, "node": staffRef(p)})
		}
		out["staff"] = map[string]any{"edges": edges}
	}
	return out
}

func staffJSON(p person, full bool, mangaLimit int) map[string]any {
	out := staffRef(p)
	out["favourites"] = p.favourites
	if full {
		out["description"] = nullable(p.description)
		out["dateOfBirth"], out["dateOfDeath"] = date(p.birth), date(p.death)
	}
	edges := []map[string]any{}
	for _, m := range mangas {
		for _, c := range m.staff {
			if c.staff == p.id && len(edges) < mangaLimit {
				edges = append(edges, map[string]any{"staffRole": c.role, "node": mediaJSON(m, false, 0)})
			}
		}
	}
	out["staffMedia"] = map[string]any{"edges": edges}
	return out
}

func matches(q string, names ...string) bool {
	q = strings.ToLower(strings.TrimSpace(q))
	for _, n := range names {
		if n != "" && strings.Contains(strings.ToLower(n), q) {
			return true
		}
	}
	return false
}

// Handler is the fake GraphQL endpoint (POST /).
func Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, errorsJSON("method not allowed", 405))
			return
		}
		Requests.Add(1)
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, errorsJSON("bad request", 400))
			return
		}
		intVar := func(k string) int {
			f, _ := req.Variables[k].(float64)
			return int(f)
		}
		switch {
		case strings.Contains(req.Query, "Media(id:"):
			id := intVar("id")
			switch id {
			case MangaUnavailable:
				writeJSON(w, http.StatusInternalServerError, errorsJSON("internal", 500))
				return
			case MangaBusy:
				w.Header().Set("Retry-After", "1")
				writeJSON(w, http.StatusTooManyRequests, errorsJSON("Too Many Requests.", 429))
				return
			}
			m, ok := mangaByID(id)
			if !ok {
				writeJSON(w, http.StatusNotFound, map[string]any{"data": map[string]any{"Media": nil}, "errors": []any{map[string]any{"message": "Not Found.", "status": 404}}})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"Media": mediaJSON(m, true, 25)}})
		case strings.Contains(req.Query, "Staff(id:"):
			p, ok := personByID(intVar("id"))
			if !ok {
				writeJSON(w, http.StatusNotFound, map[string]any{"data": map[string]any{"Staff": nil}, "errors": []any{map[string]any{"message": "Not Found.", "status": 404}}})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"Staff": staffJSON(p, true, 50)}})
		case strings.Contains(req.Query, "Page("):
			q, _ := req.Variables["q"].(string)
			switch q {
			case QueryUnavailable:
				writeJSON(w, http.StatusInternalServerError, errorsJSON("internal", 500))
				return
			case QueryBusy:
				w.Header().Set("Retry-After", "1")
				writeJSON(w, http.StatusTooManyRequests, errorsJSON("Too Many Requests.", 429))
				return
			}
			found := []map[string]any{}
			for _, m := range mangas {
				// The real search takes format_in: [MANGA, ONE_SHOT].
				if (m.format == "MANGA" || m.format == "ONE_SHOT") && matches(q, m.romaji, m.english, m.native) {
					found = append(found, mediaJSON(m, false, 4))
				}
			}
			staff := []map[string]any{}
			for _, p := range people {
				if matches(q, p.full, p.native) {
					staff = append(staff, staffJSON(p, false, 4))
				}
			}
			writeJSON(w, http.StatusOK, map[string]any{"data": map[string]any{
				"manga":  map[string]any{"media": found},
				"people": map[string]any{"staff": staff},
			}})
		default:
			writeJSON(w, http.StatusBadRequest, errorsJSON("unknown query", 400))
		}
	})
}

func errorsJSON(msg string, status int) map[string]any {
	return map[string]any{"data": nil, "errors": []any{map[string]any{"message": msg, "status": status}}}
}

// Images serves the fake pictures (/media/manga/cover/{size}/{file},
// /staff/{size}/{file}): the same tiny image for every one.
func Images() http.Handler {
	mux := http.NewServeMux()
	serve := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(tmdbfake.PNG)
	}
	mux.HandleFunc("GET /media/manga/cover/{size}/{file}", serve)
	mux.HandleFunc("GET /staff/{size}/{file}", serve)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
