package server

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"framepage/internal/catalog"
	"framepage/internal/images"
	"framepage/internal/publicid"
	"framepage/internal/store"
	"framepage/internal/tmdb"
)

// langOf is the language of the texts in an answer: ?lang=ru|en; when it is
// missing or unknown, the signed-in user's saved language, else English. One
// rule for every endpoint (the language of a poster choice follows it too).
func langOf(r *http.Request) string {
	if l := r.URL.Query().Get("lang"); slices.Contains(catalog.Languages, l) {
		return l
	}
	if u, ok := currentAccount(r); ok && u.Locale != nil && slices.Contains(catalog.Languages, *u.Locale) {
		return *u.Locale
	}
	return "en"
}

// movieSummaryJSON is a movie in search results and in the library: the short
// set of fields, all always present.
type movieSummaryJSON struct {
	ID            string `json:"id"` // public id: the one id of a movie in the API and in addresses
	Title         string `json:"title"`
	OriginalTitle string `json:"originalTitle"`
	Year          *int   `json:"year"`
	PosterPath    string `json:"posterPath"` // "" when there is none
	// Entry is the signed-in user's own data, null if the movie is not in their library.
	Entry *entryJSON `json:"entry"`
}

// searchItemJSON is a search result: the summary and what it is.
type searchItemJSON struct {
	movieSummaryJSON
	Type    string   `json:"type"`              // "movie", "series" or "book"
	Authors []string `json:"authors,omitempty"` // a book's authors' names; absent for movies and series
}

// tmdbResultJSON is a TMDB search result: the summary, what it is and TMDB's vote.
type tmdbResultJSON struct {
	searchItemJSON
	VoteAverage *float64 `json:"voteAverage"` // null when nobody voted
}

// searchType reads ?type= of a search: all (also when missing), movie,
// series or book; false (and a 422 written) for anything else. A search is
// of the catalog, so the user's library types don't narrow it.
func searchType(w http.ResponseWriter, r *http.Request) (string, bool) {
	switch typ := r.URL.Query().Get("type"); typ {
	case "", "all":
		return catalog.SearchAll, true
	case catalog.SearchMovies, catalog.SearchSeries, catalog.SearchBooks:
		return typ, true
	default:
		writeValidation(w, problems{"type": problemInvalid})
		return "", false
	}
}

// movieJSON is a movie with its details (GET /api/movies/{id}), texts in one
// language. Every field is always there; what is not known is null (or []).
type movieJSON struct {
	movieSummaryJSON
	// TMDBID is for the link to the movie on TMDB; it is not an id to use with this API.
	TMDBID      int      `json:"tmdbId"`
	ReleaseDate *string  `json:"releaseDate"`
	Runtime     *int     `json:"runtime"`
	Genres      []string `json:"genres"`
	// Categories are the codes of the type's set in its order (store.CategoriesOf); CategoriesManual is true
	// when an administrator set them by hand (docs/title-categories.md).
	Categories       []string `json:"categories"`
	CategoriesManual bool     `json:"categoriesManual"`
	Countries        []string `json:"countries"`
	Overview         *string  `json:"overview"`
	BackdropPath     *string  `json:"backdropPath"`
	VoteAverage      *float64 `json:"voteAverage"`
	VoteCount        *int     `json:"voteCount"`
	// The facts about the movie. Budget and Revenue are US dollars; Companies
	// are the studios in TMDB order; Release is the release in the country of
	// the answer's language (RU for ru, US for en), null when TMDB has none.
	OriginalLanguage *string      `json:"originalLanguage"`
	Budget           *int64       `json:"budget"`
	Revenue          *int64       `json:"revenue"`
	Companies        []string     `json:"companies"`
	Release          *releaseJSON `json:"release"`
	// Trailer is the video the trailer button plays: the movie's main trailer
	// in the answer's language (else in the original one), null when none.
	// VideoCount is the videos in those two languages, the trailer included.
	Trailer    *videoJSON `json:"trailer"`
	VideoCount int        `json:"videoCount"`
	// IMDbID is for the link to the movie on IMDb; null until known.
	IMDbID *string `json:"imdbId"`
	// Ratings come from the catalog's own data (filled by a background job),
	// never from an outside call while the page opens.
	Ratings ratingsJSON `json:"ratings"`
	// PosterCustom: posterPath is the user's own choice.
	PosterCustom bool `json:"posterCustom"`
	// Cast: the first actors; Makers: the key crew, one entry per person.
	Cast   []castJSON  `json:"cast"`
	Makers []makerJSON `json:"makers"`
	// CastCount and CrewCount are the people in the full list (credits endpoint).
	CastCount int `json:"castCount"`
	CrewCount int `json:"crewCount"`
	// Franchise is the movie's franchise with its movies, null when it has none.
	Franchise *movieFranchiseJSON `json:"franchise"`
	// OnServers are the media servers the user can open where the movie is,
	// by name; [] when none, or when access can't be known for sure.
	OnServers []onServerJSON `json:"onServers"`
	// What the user did with it on their media servers, read from the local
	// database: their rating there (null when none), a play in progress
	// (null when none) and the plays.
	ServerRating   *serverRatingJSON   `json:"serverRating"`
	ServerProgress *serverProgressJSON `json:"serverProgress"`
	Watches        watchesJSON         `json:"watches"`
	// Suggestions are the user's open suggestions from their media servers
	// for the movie.
	Suggestions []suggestionJSON `json:"suggestions"`
}

// serverRatingJSON is the user's rating on a media server: 0 to 10, halves
// kept; the newest over their servers.
type serverRatingJSON struct {
	Value   float64    `json:"value"`
	Server  string     `json:"server"`
	RatedAt *time.Time `json:"ratedAt"`
}

// serverProgressJSON is a play in progress on a media server: how far it
// got (whole percent, and seconds), where and when. For a series, the
// episode; rewatch when that movie or episode was watched before.
type serverProgressJSON struct {
	Percent  int        `json:"percent"`
	Position int        `json:"position"`
	Duration int        `json:"duration"`
	Server   string     `json:"server"`
	At       *time.Time `json:"at"`
	Season   *int       `json:"season"`
	Episode  *int       `json:"episode"`
	Rewatch  bool       `json:"rewatch"`
}

// watchesJSON is the user's plays of a title on their media servers: how
// many, the newest one, and the newest plays (at most 20), newest first.
type watchesJSON struct {
	Count      int             `json:"count"`
	LastAt     *time.Time      `json:"lastAt"`
	LastServer *string         `json:"lastServer"`
	Plays      []watchPlayJSON `json:"plays"`
}

type watchPlayJSON struct {
	At      time.Time `json:"at"`
	Server  string    `json:"server"`
	Season  *int      `json:"season"`
	Episode *int      `json:"episode"`
}

func toServerRatingJSON(r *store.ServerRating) *serverRatingJSON {
	if r == nil {
		return nil
	}
	return &serverRatingJSON{Value: r.Value, Server: r.Server, RatedAt: optTime(r.RatedAt)}
}

func toServerProgressJSON(p *store.ServerProgress) *serverProgressJSON {
	if p == nil || p.Duration <= 0 {
		return nil
	}
	pct := int(p.Offset * 100 / p.Duration)
	out := &serverProgressJSON{Percent: min(max(pct, 0), 100), Position: int(p.Offset / time.Second),
		Duration: int(p.Duration / time.Second), Server: p.Server, At: optTime(p.At), Rewatch: p.Rewatch}
	if p.Number > 0 {
		out.Season, out.Episode = &p.Season, &p.Number
	}
	return out
}

func toWatchesJSON(in store.TitleServerInfo) watchesJSON {
	out := watchesJSON{Count: in.Watches, Plays: make([]watchPlayJSON, 0, len(in.Plays))}
	for _, p := range in.Plays {
		w := watchPlayJSON{At: p.At, Server: p.Server}
		if p.Number > 0 {
			w.Season, w.Episode = &p.Season, &p.Number
		}
		out.Plays = append(out.Plays, w)
	}
	if len(in.Plays) > 0 {
		out.LastAt, out.LastServer = &in.Plays[0].At, &in.Plays[0].Server
	}
	return out
}

func optTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// onServerJSON is a media server where a title is: its name, its kind
// ("plex") and the address that opens the title there.
type onServerJSON struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	URL  string `json:"url"`
}

func toOnServersJSON(in []catalog.ServerLink) []onServerJSON {
	out := make([]onServerJSON, 0, len(in))
	for _, l := range in {
		out = append(out, onServerJSON{Name: l.Name, Kind: l.Kind, URL: l.URL})
	}
	return out
}

type releaseJSON struct {
	Country       string  `json:"country"`
	Date          *string `json:"date"`
	Certification *string `json:"certification"`
}

// toReleaseJSON picks the release of the language's country.
func toReleaseJSON(t store.Title, lang string) *releaseJSON {
	country := "US"
	if lang == "ru" {
		country = "RU"
	}
	r, ok := t.Releases[country]
	if !ok {
		return nil
	}
	return &releaseJSON{Country: country, Date: strPtr(r.Date), Certification: strPtr(r.Certification)}
}

// ratingValueJSON is one source's rating; votes is null when unknown.
type ratingValueJSON struct {
	Value float64 `json:"value"`
	Votes *int    `json:"votes"`
}

type rottenTomatoesJSON struct {
	Critics  *ratingValueJSON `json:"critics"` // percent
	Audience *ratingValueJSON `json:"audience"`
}

type metacriticJSON struct {
	Critics *ratingValueJSON `json:"critics"` // Metascore, 0 to 100
	Users   *ratingValueJSON `json:"users"`   // 0 to 10
}

type ratingURLsJSON struct {
	RottenTomatoes *string `json:"rottenTomatoes"`
	Metacritic     *string `json:"metacritic"`
}

// ratingsJSON are the ratings from outside TMDB (which stays in voteAverage
// and voteCount). A source with no value at all is null.
type ratingsJSON struct {
	IMDb           *ratingValueJSON    `json:"imdb"` // 0 to 10
	RottenTomatoes *rottenTomatoesJSON `json:"rottenTomatoes"`
	Metacritic     *metacriticJSON     `json:"metacritic"`
	URLs           ratingURLsJSON      `json:"urls"`
}

func toRatingValue(v *catalog.RatingValue) *ratingValueJSON {
	if v == nil {
		return nil
	}
	return &ratingValueJSON{Value: v.Value, Votes: v.Votes}
}

func toRatingsJSON(r catalog.Ratings) ratingsJSON {
	out := ratingsJSON{
		IMDb: toRatingValue(r.IMDb),
		URLs: ratingURLsJSON{RottenTomatoes: r.RottenTomatoesURL, Metacritic: r.MetacriticURL},
	}
	if r.RTCritics != nil || r.RTAudience != nil {
		out.RottenTomatoes = &rottenTomatoesJSON{Critics: toRatingValue(r.RTCritics), Audience: toRatingValue(r.RTAudience)}
	}
	if r.MCCritics != nil || r.MCUsers != nil {
		out.Metacritic = &metacriticJSON{Critics: toRatingValue(r.MCCritics), Users: toRatingValue(r.MCUsers)}
	}
	return out
}

// personJSON is a person as a movie's credits show them.
type personJSON struct {
	ID          string  `json:"id"` // public id
	Name        string  `json:"name"`
	ProfilePath *string `json:"profilePath"` // null when TMDB has no photo
}

type castJSON struct {
	Person    personJSON `json:"person"`
	Character *string    `json:"character"` // null when unknown
}

// makerJSON is a person with their jobs (TMDB's English job names).
type makerJSON struct {
	Person personJSON `json:"person"`
	Jobs   []string   `json:"jobs"`
}

type departmentJSON struct {
	Department string      `json:"department"`
	People     []makerJSON `json:"people"`
}

// creditsJSON is GET /api/movies/{id}/credits.
type creditsJSON struct {
	Cast        []castJSON       `json:"cast"`
	Departments []departmentJSON `json:"departments"`
}

func toPersonJSON(p catalog.Person) personJSON {
	return personJSON{ID: p.ID, Name: p.Name, ProfilePath: strPtr(p.ProfilePath)}
}

func toCastJSON(c []catalog.CastEntry) []castJSON {
	out := make([]castJSON, 0, len(c))
	for _, e := range c {
		out = append(out, castJSON{Person: toPersonJSON(e.Person), Character: strPtr(e.Character)})
	}
	return out
}

func toMakersJSON(c []catalog.CrewEntry) []makerJSON {
	out := make([]makerJSON, 0, len(c))
	for _, e := range c {
		out = append(out, makerJSON{Person: toPersonJSON(e.Person), Jobs: nonNil(e.Jobs)})
	}
	return out
}

// entryJSON is the user's own data about a movie.
type entryJSON struct {
	Status    string    `json:"status"`
	Rating    *float64  `json:"rating"` // 0.5 … 10, step 0.5
	AddedAt   time.Time `json:"addedAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func toEntryJSON(e store.LibraryEntry) *entryJSON {
	return &entryJSON{Status: e.Status, Rating: ratingFromHalves(e.Rating), AddedAt: e.AddedAt, UpdatedAt: e.UpdatedAt}
}

// optEntryJSON is toEntryJSON for an entry that may not exist.
func optEntryJSON(e *store.LibraryEntry) *entryJSON {
	if e == nil {
		return nil
	}
	return toEntryJSON(*e)
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// nonNil keeps an empty list as [] in the JSON, never null.
func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func toSummaryJSON(t store.Title, lang string, e *store.LibraryEntry) movieSummaryJSON {
	tx := t.Text(lang)
	return movieSummaryJSON{
		ID: t.PublicID, Title: tx.Title, OriginalTitle: t.OriginalTitle, Year: t.Year,
		PosterPath: tx.PosterPath, Entry: optEntryJSON(e),
	}
}

func toMovieJSON(p catalog.Preview, lang string) movieJSON {
	t, e := p.Title, p.Entry
	tx := t.Text(lang)
	sum := catalog.Summarize(p.Credits, lang)
	return movieJSON{
		movieSummaryJSON: toSummaryJSON(t, lang, e),
		TMDBID:           t.TMDBID, ReleaseDate: strPtr(t.ReleaseDate), Runtime: t.Runtime,
		Genres: nonNil(tx.Genres), Categories: nonNil(t.Categories), CategoriesManual: t.CategoriesManual, Countries: nonNil(t.Countries),
		Overview: strPtr(tx.Overview), BackdropPath: strPtr(tx.BackdropPath),
		VoteAverage: t.VoteAverage, VoteCount: t.VoteCount,
		IMDbID: t.IMDbID, Ratings: toRatingsJSON(p.Ratings),
		PosterCustom: t.PosterChoices[lang] != "",
		Cast:         toCastJSON(sum.Cast), Makers: toMakersJSON(sum.Makers), CastCount: sum.CastCount, CrewCount: sum.CrewCount,
		Franchise:        toMovieFranchiseJSON(p.FranchiseIn(lang)),
		OriginalLanguage: strPtr(t.OriginalLanguage), Budget: t.Budget, Revenue: t.Revenue,
		Companies: nonNil(t.Companies), Release: toReleaseJSON(t, lang),
		Trailer:      toTrailerJSON(catalog.MainTrailer(p.Videos, lang, t.OriginalLanguage)),
		VideoCount:   len(catalog.VideosIn(p.Videos, lang, t.OriginalLanguage)),
		OnServers:    toOnServersJSON(p.OnServers),
		ServerRating: toServerRatingJSON(p.Server.Rating), ServerProgress: toServerProgressJSON(p.Server.Progress),
		Watches: toWatchesJSON(p.Server), Suggestions: toSuggestionsJSON(p.Suggestions),
	}
}

// writeTMDBError answers for TMDB-related failures; returns false if err is something else.
func (s *server) writeTMDBError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, catalog.ErrNoKey):
		writeError(w, http.StatusConflict, "tmdb_key_missing", "no TMDB key is set; the administrator adds it in server settings")
	case errors.Is(err, tmdb.ErrRejected):
		writeError(w, http.StatusBadGateway, "tmdb_key_rejected", "TMDB no longer accepts the server's key")
	case errors.Is(err, tmdb.ErrRateLimited):
		writeError(w, http.StatusTooManyRequests, "tmdb_rate_limited", "TMDB asks to slow down; try again in a minute")
	case errors.Is(err, tmdb.ErrUnavailable):
		s.Logger.Warn("tmdb unavailable", "err", err)
		writeError(w, http.StatusBadGateway, "tmdb_unavailable", "TMDB is not reachable right now")
	default:
		return false
	}
	return true
}

// GET /api/search?q=…&lang=ru|en&type=all|movie|series|book → {"results": [...]}
// from the shared catalog; the user's own titles come first and carry their status.
func (s *server) handleSearchLocal(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	typ, ok := searchType(w, r)
	if !ok {
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	out := []searchItemJSON{}
	if q != "" {
		hits, err := s.movies.SearchLocal(r.Context(), u.ID, q, typ)
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		var bookIDs []int64
		for _, h := range hits {
			if h.Title.Type == store.TitleTypeBook {
				bookIDs = append(bookIDs, h.Title.ID)
			}
		}
		authors := map[int64][]string{}
		if len(bookIDs) > 0 {
			if authors, err = s.movies.BookAuthorNames(r.Context(), bookIDs, langOf(r)); err != nil {
				s.internalError(w, r, err)
				return
			}
		}
		for _, h := range hits {
			item := searchItemJSON{movieSummaryJSON: toSummaryJSON(h.Title, langOf(r), h.Entry), Type: h.Title.Type}
			if h.Title.Type == store.TitleTypeBook {
				item.Authors = nonNil(authors[h.Title.ID])
			}
			out = append(out, item)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": out})
}

// GET /api/search/tmdb?q=…&lang=ru|en&type=all|movie|series → {"available": bool, "results": [...]}.
// type all (the default) is TMDB's search over movies and series together.
// available=false when no TMDB key is set (search the catalog only).
// Every result carries its public id, in the catalog or not (and status if in the library).
func (s *server) handleSearchTMDB(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	typ, ok := searchType(w, r)
	if !ok {
		return
	}
	if typ == catalog.SearchBooks { // books come from Open Library: /api/search/openlibrary
		writeValidation(w, problems{"type": problemInvalid})
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	hasKey, err := s.movies.HasKey(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := []tmdbResultJSON{}
	if !hasKey || q == "" {
		writeJSON(w, http.StatusOK, map[string]any{"available": hasKey, "results": out})
		return
	}
	hits, err := s.movies.SearchTMDB(r.Context(), u.ID, q, langOf(r), typ)
	if err != nil {
		if !s.writeTMDBError(w, err) {
			s.internalError(w, r, err)
		}
		return
	}
	for _, h := range hits {
		row := tmdbResultJSON{searchItemJSON: searchItemJSON{movieSummaryJSON: movieSummaryJSON{
			ID: h.PublicID, Title: h.Title, OriginalTitle: h.OriginalTitle, Year: catalog.YearOf(h.ReleaseDate),
			PosterPath: h.PosterPath, Entry: optEntryJSON(h.Entry),
		}, Type: h.Type}}
		if h.VoteCount > 0 {
			v := h.VoteAverage
			row.VoteAverage = &v
		}
		out = append(out, row)
	}
	writeJSON(w, http.StatusOK, map[string]any{"available": true, "results": out})
}

// GET /api/movies/{id}?lang=… → the movie for the preview and the movie page,
// always from the catalog: the first time anyone opens a movie the catalog
// lacks, it is imported from TMDB (the only time it waits on TMDB).
func (s *server) handleMovie(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	p, err := s.movies.Movie(r.Context(), u.ID, r.PathValue("id"))
	s.writeMovie(w, r, p, err)
}

// writeMovie answers with a movie and the user's own data, or the error.
func (s *server) writeMovie(w http.ResponseWriter, r *http.Request, p catalog.Preview, err error) {
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		writeError(w, http.StatusNotFound, "movie_not_found", "no such movie")
		return
	case err != nil:
		if !s.writeTMDBError(w, err) {
			s.internalError(w, r, err)
		}
		return
	}
	writeJSON(w, http.StatusOK, toMovieJSON(p, langOf(r)))
}

// GET /api/movies/{id}/credits?lang=… → the full cast (billing order) and the
// crew by department. It never imports a movie (the movie page has already);
// a movie the catalog lacks is 404.
func (s *server) handleCredits(w http.ResponseWriter, r *http.Request) {
	rows, err := s.movies.Credits(r.Context(), r.PathValue("id"))
	if errors.Is(err, catalog.ErrNotFound) {
		writeError(w, http.StatusNotFound, "movie_not_found", "no such movie")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toCreditsJSON(catalog.FullCredits(rows, langOf(r))))
}

func toCreditsJSON(full catalog.Full) creditsJSON {
	out := creditsJSON{Cast: toCastJSON(full.Cast), Departments: make([]departmentJSON, 0, len(full.Departments))}
	for _, d := range full.Departments {
		out.Departments = append(out.Departments, departmentJSON{Department: d.Name, People: toMakersJSON(d.People)})
	}
	return out
}

// POST /api/library?lang=… {"id": "n8q90q3jgz", "status": "planning"} → 201
// (added) or 200 (already in the library, unchanged) with the movie or series and
// its entry. The status must be one of the title's type (a movie can't be
// paused).
func (s *server) handleAddToLibrary(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	var req struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	p := problems{}
	switch {
	case req.ID == "":
		p.add("id", problemRequired)
	case !publicid.Valid(req.ID):
		p.add("id", problemInvalid)
	}
	switch {
	case req.Status == "":
		p.add("status", problemRequired)
	case !catalog.KnownStatus(req.Status):
		p.add("status", problemInvalid)
	}
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	if !libraryTypeOr422(w, u, req.ID) {
		return
	}
	e, t, created, err := s.movies.Add(r.Context(), u.ID, req.ID, req.Status)
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		switch titleTypeOfID(req.ID) {
		case store.TitleTypeSeries:
			writeError(w, http.StatusNotFound, "series_not_found", "TMDB has no such series")
		case store.TitleTypeBook:
			writeError(w, http.StatusNotFound, "book_not_found", "Open Library has no such book")
		default:
			writeError(w, http.StatusNotFound, "movie_not_found", "TMDB has no such movie")
		}
		return
	case errors.Is(err, catalog.ErrBadStatus):
		writeValidation(w, problems{"status": problemInvalid})
		return
	case err != nil:
		s.writeSourceError(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, toSummaryJSON(t, langOf(r), &e))
}

// libraryItemJSON is an item of the library: a series' carries its progress.
type libraryItemJSON struct {
	movieSummaryJSON
	Categories []string      `json:"categories"`
	Progress   *progressJSON `json:"progress,omitempty"`
	// OnServer: the title is on a media server the user can open.
	OnServer bool `json:"onServer"`
}

// movieLibraryItemJSON is a movie of the library: with its play in progress on
// the user's media servers (null when none).
type movieLibraryItemJSON struct {
	libraryItemJSON
	ServerProgress *serverProgressJSON `json:"serverProgress"`
}

// GET /api/library?lang=…&type=movie|series|book&category=all|anime|…&status=all|planning|…&sort=added|title|year|rating&onServer=any|yes|no →
// {"items": [...], "counts": {"all": N, "planning": n, …}, "categoryCounts": {"all": N, "anime": n, …}, "total": N, "hasServers": bool}.
// Counts cover the chosen category and server filter, categoryCounts the server filter
// only, both whatever the status filter; total is the whole library. Defaults: every category and status, newest added first.
func (s *server) handleLibrary(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	q := r.URL.Query()
	opts := catalog.LibraryOptions{Type: q.Get("type"), Category: q.Get("category"), Status: q.Get("status"), Sort: q.Get("sort"), Lang: langOf(r),
		OnServer: q.Get("onServer")}
	if opts.Type == "" {
		opts.Type = store.TitleTypeMovie
	}
	p := problems{}
	if opts.OnServer != "" && !slices.Contains(catalog.OnServerFilters, opts.OnServer) {
		p.add("onServer", problemInvalid)
	}
	if !slices.Contains(store.TitleTypes, opts.Type) {
		p.add("type", problemInvalid)
	} else if !u.HasLibraryType(opts.Type) {
		// A type the user turned off: its library is kept, but not shown.
		p.add("type", problemNotAllowed)
	} else if opts.Status != "" && opts.Status != catalog.StatusAll && !slices.Contains(catalog.StatusesFor(opts.Type), opts.Status) {
		p.add("status", problemInvalid)
	}
	if opts.Sort != "" && !slices.Contains(catalog.Sorts, opts.Sort) {
		p.add("sort", problemInvalid)
	}
	if !categoryFilterOK(opts.Type, opts.Category) {
		p.add("category", problemInvalid)
	}
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	res, err := s.movies.Library(r.Context(), u.ID, opts)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := make([]any, 0, len(res.Items))
	for _, it := range res.Items {
		e := it.LibraryEntry
		item := libraryItemJSON{movieSummaryJSON: toSummaryJSON(it.Title, opts.Lang, &e), Categories: nonNil(it.Title.Categories),
			OnServer: res.OnServer[it.TitleID]}
		if p, ok := res.Progress[it.TitleID]; ok {
			var next *store.Episode
			if p.UpNext != nil {
				if ep, ok := res.UpNext[p.UpNext.ID]; ok {
					next = &ep
				}
			}
			item.Progress = toProgressJSON(p, next, opts.Lang)
		}
		if opts.Type == store.TitleTypeBook {
			out = append(out, bookLibraryItemJSON{libraryItemJSON: item, Authors: catalog.NamesIn(res.Authors[it.TitleID], opts.Lang)})
			continue
		}
		if opts.Type == store.TitleTypeMovie {
			var progress *serverProgressJSON
			if p, ok := res.ServerProgress[it.TitleID]; ok {
				progress = toServerProgressJSON(&p)
			}
			out = append(out, movieLibraryItemJSON{libraryItemJSON: item, ServerProgress: progress})
			continue
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "counts": res.Counts, "categoryCounts": res.CategoryCounts, "total": res.Total, "hasServers": res.HasServers})
}

// GET /api/images/{size}/{file} → a TMDB poster/backdrop served from our disk
// (downloaded on first use). Signed-in users only, so it isn't an open proxy.
func (s *server) handleImage(w http.ResponseWriter, r *http.Request) {
	path, err := s.Images.Path(r.Context(), r.PathValue("size"), r.PathValue("file"))
	switch {
	case errors.Is(err, images.ErrBadRequest):
		writeError(w, http.StatusNotFound, "image_not_found", "no such image")
		return
	case errors.Is(err, images.ErrUnavailable):
		s.Logger.Warn("image unavailable", "err", err)
		writeError(w, http.StatusBadGateway, "image_unavailable", "the image is not available right now")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	// File names are TMDB's content ids: they never change, cache for a year.
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeFile(w, r, path)
}

// videoJSON is one video. Official is left out of the movie's trailer.
type videoJSON struct {
	Key         string  `json:"key"`
	Name        string  `json:"name"`
	Type        string  `json:"type"`
	Lang        string  `json:"lang"`
	PublishedAt *string `json:"publishedAt"`
}

func toTrailerJSON(v *store.Video) *videoJSON {
	if v == nil {
		return nil
	}
	return &videoJSON{Key: v.Key, Name: v.Name, Type: v.Type, Lang: v.Lang, PublishedAt: strPtr(v.PublishedAt)}
}

type videoItemJSON struct {
	videoJSON
	Official bool `json:"official"`
}

type videoLanguageJSON struct {
	Lang  string `json:"lang"`
	Count int    `json:"count"`
}

type videosJSON struct {
	Languages []videoLanguageJSON `json:"languages"`
	Videos    []videoItemJSON     `json:"videos"`
}

// GET /api/movies/{id}/videos?lang=… → the movie's videos in the answer
// language and the original one, by type, newest first. It reads the catalog
// only and never imports a movie (the movie page has already); a movie the
// catalog lacks is 404.
func (s *server) handleVideos(w http.ResponseWriter, r *http.Request) {
	list, err := s.movies.MovieVideos(r.Context(), r.PathValue("id"), langOf(r))
	if errors.Is(err, catalog.ErrNotFound) {
		writeError(w, http.StatusNotFound, "movie_not_found", "no such movie")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toVideosJSON(list))
}

func toVideosJSON(list catalog.VideoList) videosJSON {
	out := videosJSON{Languages: make([]videoLanguageJSON, 0, len(list.Languages)), Videos: make([]videoItemJSON, 0, len(list.Videos))}
	for _, l := range list.Languages {
		out.Languages = append(out.Languages, videoLanguageJSON{Lang: l.Lang, Count: l.Count})
	}
	for _, v := range list.Videos {
		out.Videos = append(out.Videos, videoItemJSON{videoJSON: *toTrailerJSON(&v), Official: v.Official})
	}
	return out
}

// GET /api/videos/{key}/thumb → the YouTube thumbnail of a video the catalog
// knows, from our disk (downloaded once). A key no movie has is 404, so the
// endpoint can't be used to fetch just any image.
func (s *server) handleVideoThumb(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	known, err := s.movies.HasVideo(r.Context(), key)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	if !known {
		writeError(w, http.StatusNotFound, "video_not_found", "no such video")
		return
	}
	path, err := s.VideoThumbs.Thumb(r.Context(), key)
	switch {
	case errors.Is(err, images.ErrBadRequest):
		writeError(w, http.StatusNotFound, "video_not_found", "no such video")
		return
	case errors.Is(err, images.ErrUnavailable):
		s.Logger.Warn("video thumbnail unavailable", "err", err)
		writeError(w, http.StatusBadGateway, "image_unavailable", "the image is not available right now")
		return
	case err != nil:
		s.internalError(w, r, err)
		return
	}
	// A key names the same video for good: cache for a year.
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeFile(w, r, path)
}
