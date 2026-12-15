// Package mcptools is Framepage's set of Model Context Protocol tools, for
// movies, books and manga. It has
// no HTTP in it: New builds an MCP server for one request's user, and every
// tool calls internal/catalog, so the rules (private libraries, the shared
// catalog, no rating on a title you plan to watch or read) are the web app's. The
// endpoint, authentication and scopes are in internal/server/mcp.go; the tools
// are described in docs/mcp.md.
package mcptools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"framepage/internal/catalog"
	"framepage/internal/publicid"
	"framepage/internal/store"
	"framepage/internal/tmdb"
	"framepage/internal/version"
)

const (
	defaultSearchLimit = 10
	maxSearchLimit     = 20
	defaultListLimit   = 50
	maxListLimit       = 100
)

type tools struct {
	svc     *catalog.Service
	account store.Account
	lang    string
	baseURL string
	movies  bool // the user's library holds movies: the movie tools are there
	books   bool // the same for books
	manga   bool // the same for manga
}

// ToolsOff is what an assistant is told when the user's library holds
// no movies, books or manga: every tool is about one of them, so there are none.
const ToolsOff = "The user's library in Framepage holds no movies, books or manga (they are turned off in Settings → Library), and the tools work with those only, so there are no tools. Turning Movies, Books or Manga on again brings their tools back with the user's library as it was."

// privateCache marks every cacheable result (tools/list and the like) as
// private: the server is built per account, and what it lists depends on the
// account's library types and the token's scope, so a shared cache must never
// serve one user's answer to another. The SDK's default is "public".
func privateCache(_ context.Context, _ mcp.Request, c *mcp.Cacheable) {
	c.CacheScope = "private"
}

// New builds the MCP server for one user. The write tools exist only when
// canWrite is set, so a read-only token never sees them; the movie tools only
// while the user's library holds movies, the book tools only while it holds
// books, the manga tools only while it holds manga, and no tool while it
// holds none of them.
func New(svc *catalog.Service, u store.Account, canWrite bool, baseURL string) *mcp.Server {
	t := &tools{svc: svc, account: u, lang: "en", baseURL: strings.TrimRight(baseURL, "/"),
		movies: u.HasLibraryType(store.TitleTypeMovie), books: u.HasLibraryType(store.TitleTypeBook),
		manga: u.HasLibraryType(store.TitleTypeManga)}
	if u.Locale != nil && slices.Contains(catalog.Languages, *u.Locale) {
		t.lang = *u.Locale
	}
	if !t.movies && !t.books && !t.manga {
		// The tools capability stays, so tools/list answers with no tools
		// instead of an error.
		return mcp.NewServer(&mcp.Implementation{Name: "framepage", Version: version.Version}, &mcp.ServerOptions{
			Instructions: ToolsOff, SetCacheable: privateCache,
			Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}},
		})
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "framepage", Version: version.Version}, &mcp.ServerOptions{SetCacheable: privateCache})

	// Open world: the tools that may ask TMDB, Open Library or AniList (search, and
	// opening or adding a title the catalog doesn't have yet); the others only
	// read or change the library.
	f, tr := false, true
	if t.movies {
		t.addMovieTools(s, canWrite)
	}
	if t.books {
		t.addBookTools(s, canWrite)
	}
	if t.manga {
		t.addMangaTools(s, canWrite)
	}
	if !canWrite {
		return s
	}
	kinds, from := t.kinds()
	mcp.AddTool(s, &mcp.Tool{
		Name: "add_to_library",
		Description: "Put " + kinds + " in the user's library with a status (planning = plan to watch, watching = watching, completed = watched, dropped). " +
			t.bookNote() + "Get the id from " + from + " first. A title already in the library is left as it is (added is false).",
		// Write tools are not idempotent: a client may repeat such a call on its
		// own, and if the library changed in between, the repeat would undo that.
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &f, OpenWorldHint: &tr},
	}, t.addToLibrary)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "remove_from_library",
		Description: "Take " + kinds + " from the user's library (it stays in the shared catalog). Returns the removed entry, so it can be put back with add_to_library and " + t.updateTools() + ". Ask the user before removing.",
		Annotations: &mcp.ToolAnnotations{OpenWorldHint: &f}, // destructive by default
	}, t.removeFromLibrary)
	return s
}

// on are the kinds of title the tools take, in their order: a movie, a
// book, a manga, each while the user's library holds it.
func (t *tools) on() []string {
	var out []string
	for _, k := range []struct {
		kind string
		on   bool
	}{{"movie", t.movies}, {"book", t.books}, {"manga", t.manga}} {
		if k.on {
			out = append(out, k.kind)
		}
	}
	return out
}

// kinds names what the library tools take ("a movie or a book") and where
// their ids come from.
func (t *tools) kinds() (kinds, from string) {
	var names, searches []string
	for _, k := range t.on() {
		names = append(names, "a "+k)
		searches = append(searches, searchTool[k])
	}
	return oneOf(names), oneOf(searches)
}

// searchTool and updateTool are each kind's tools.
var (
	searchTool = map[string]string{"movie": "search_movies", "book": "search_books", "manga": "search_manga"}
	updateTool = map[string]string{"movie": "update_my_movie", "book": "update_my_book", "manga": "update_my_manga"}
)

func (t *tools) bookNote() string {
	var note string
	switch {
	case t.books && t.manga:
		note = "A book or a manga can also be paused. " + bookStatusMeaning + " " + mangaStatusMeaning + " "
	case t.books:
		note = "A book can also be paused. " + bookStatusMeaning + " "
	case t.manga:
		note = "A manga can also be paused. " + mangaStatusMeaning + " "
	}
	return note
}

func (t *tools) updateTools() string {
	var names []string
	for _, k := range t.on() {
		names = append(names, updateTool[k])
	}
	return oneOf(names)
}

// ratingSchema is an update tool's input schema with rating as a number or null.
func ratingSchema[In any](what string) *jsonschema.Schema {
	sch, err := jsonschema.For[In](nil)
	if err != nil {
		panic(err)
	}
	sch.Properties["rating"] = &jsonschema.Schema{
		Types:       []string{"number", "null"},
		Description: "The user's rating from 0.5 to 10 in steps of 0.5; null removes the rating. A " + what + " on planning has no rating.",
	}
	return sch
}

func (t *tools) addBookTools(s *mcp.Server, canWrite bool) {
	f, tr := false, true
	mcp.AddTool(s, &mcp.Tool{
		Name:        "search_books",
		Description: "Search for books by title or author (any language). Use it to find a book's id before get_book or add_to_library. Results include whether each book is already in the user's library.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &tr},
	}, t.searchBooks)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_book",
		Description: "Get everything about one book by its id (from search_books or list_my_books): title, authors, year of first publication, subjects, description, a link to its page, and the user's own status and rating if it is in their library. Opening a book that is new to this server adds it to the shared catalog; it needs only read access.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true, DestructiveHint: &f, OpenWorldHint: &tr},
	}, t.getBook)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_my_books",
		Description: "List the books in the user's own library, filtered by status and sorted. Also returns how many books the library has in each status, so counting needs no paging. " + bookStatusMeaning,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &f},
	}, t.listMyBooks)
	if !canWrite {
		return
	}
	mcp.AddTool(s, &mcp.Tool{
		Name: "update_my_book",
		Description: "Change the status and/or the rating of a book that is in the user's library; give at least one. " + bookStatusMeaning + " " +
			"A book with status planning has no rating: rating it is refused, and moving a rated book to planning removes its rating, " +
			"so confirm that with the user before doing it.",
		Annotations: &mcp.ToolAnnotations{OpenWorldHint: &f}, // destructive by default
		InputSchema: ratingSchema[updateBookIn]("book"),
	}, t.updateMyBook)
}

func (t *tools) addMovieTools(s *mcp.Server, canWrite bool) {
	f, tr := false, true
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &f}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "search_movies",
		Description: "Search for movies by title (any language). Use it to find a movie's id before get_movie or add_to_library. Results include whether each movie is already in the user's library.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &tr},
	}, t.searchMovies)
	// get_movie imports a movie the catalog doesn't have yet, so it is not read-only.
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_movie",
		Description: "Get everything about one movie by its id (from search_movies or list_my_movies): title, year, runtime, directors, genres, overview, ratings (TMDB, and when the server has them IMDb, Rotten Tomatoes and Metacritic), a link to its page, and the user's own status and rating if it is in their library. Opening a movie that is new to this server adds it to the shared catalog; it needs only read access.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true, DestructiveHint: &f, OpenWorldHint: &tr},
	}, t.getMovie)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_my_movies",
		Description: "List the movies in the user's own library, filtered by status and sorted. Also returns how many movies the library has in each status, so counting needs no paging.",
		Annotations: readOnly,
	}, t.listMyMovies)
	if !canWrite {
		return
	}
	mcp.AddTool(s, &mcp.Tool{
		Name: "update_my_movie",
		Description: "Change the status and/or the rating of a movie that is in the user's library; give at least one. " +
			"A movie with status planning has no rating: rating it is refused, and moving a rated movie to planning removes its rating, " +
			"so confirm that with the user before doing it.",
		// Destructive (the default): moving a rated movie to planning removes its rating.
		Annotations: &mcp.ToolAnnotations{OpenWorldHint: &f}, // destructive by default
		InputSchema: ratingSchema[updateIn]("movie"),
	}, t.updateMyMovie)
}

// ---- results ----

// entryOut is the user's library entry for a movie, a book or a manga.
type entryOut struct {
	Status  string   `json:"status" jsonschema:"planning, watching, paused (books and manga only), completed or dropped"`
	Rating  *float64 `json:"rating" jsonschema:"0.5 to 10, null if not rated"`
	AddedAt string   `json:"added_at" jsonschema:"when it was added to the library, RFC 3339"`
}

func entryFrom(e store.LibraryEntry) entryOut {
	return entryOut{Status: e.Status, Rating: fromHalves(e.Rating), AddedAt: e.AddedAt.UTC().Format(time.RFC3339)}
}

func fromHalves(h *int) *float64 {
	if h == nil {
		return nil
	}
	v := float64(*h) / 2
	return &v
}

// toHalves converts 0.5 … 10 in steps of 0.5 to half points; ok is false for anything else.
func toHalves(v float64) (int, bool) {
	h := v * 2
	if h < 1 || h > 20 || h != math.Trunc(h) {
		return 0, false
	}
	return int(h), true
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func text(s string) []mcp.Content { return []mcp.Content{&mcp.TextContent{Text: s}} }

// fail is a tool error the model can read and act on.
// The SDK validates the output of an error too, so zero must satisfy the
// output schema (no null where an array or object is required).
func fail[Out any](msg string, zero Out) (*mcp.CallToolResult, Out, error) {
	return &mcp.CallToolResult{IsError: true, Content: text(msg)}, zero, nil
}

// oneOf lists the accepted values for a message: "a, b or c".
func oneOf(values []string) string {
	if len(values) < 2 {
		return strings.Join(values, "")
	}
	return strings.Join(values[:len(values)-1], ", ") + " or " + values[len(values)-1]
}

func ok[Out any](summary string, out Out) (*mcp.CallToolResult, Out, error) {
	return &mcp.CallToolResult{Content: text(summary)}, out, nil
}

const tmdbDown = "Movie data can't be loaded right now (TMDB is not reachable or not set up on this server). Movies already in the catalog still work."

// isTMDBProblem reports whether err means TMDB can't be used right now.
func isTMDBProblem(err error) bool {
	return errors.Is(err, catalog.ErrNoKey) || errors.Is(err, tmdb.ErrRejected) ||
		errors.Is(err, tmdb.ErrRateLimited) || errors.Is(err, tmdb.ErrUnavailable)
}

const (
	notInLibrary    = "This movie is not in the user's library."
	notInLibraryAdd = notInLibrary + " Add it with add_to_library first."
)

// notInLibraryOf is notInLibrary for a kind of title ("movie", "book").
func notInLibraryOf(kind string) string { return "This " + kind + " is not in the user's library." }

// internal logs an unexpected failure and gives the client a plain message:
// the error itself may name files or the database, which a token holder
// shouldn't see.
func internal(err error) error {
	slog.Error("mcp tool failed", "err", err)
	return errors.New("something went wrong on the server; try again later")
}

func unknownID(id string) string {
	return fmt.Sprintf("Unknown movie id %q. Ids come from search_movies or list_my_movies; search for the movie first.", id)
}

// resolve finds the movie behind an id, importing it if the catalog doesn't
// have it yet (an id encodes the TMDB id, see internal/publicid). A problem the
// model can act on comes back as msg; err is unexpected.
func (t *tools) resolve(ctx context.Context, id string) (p catalog.Preview, msg string, err error) {
	p, err = t.svc.Movie(ctx, t.account.ID, id)
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		return p, unknownID(id), nil
	case isTMDBProblem(err):
		slog.Warn("mcp: movie import failed", "err", err)
		return p, tmdbDown, nil
	}
	return p, "", err
}

// inCatalog finds a movie of the catalog by its id, never importing one: a
// movie the catalog lacks can't be in the user's library. msg is for the model.
func (t *tools) inCatalog(ctx context.Context, id, notThere string) (p catalog.Preview, msg string, err error) {
	if !publicid.Valid(id) {
		return p, unknownID(id), nil
	}
	if _, err := t.svc.TitleID(ctx, id); errors.Is(err, catalog.ErrNotFound) {
		return p, notThere, nil
	} else if err != nil {
		return p, "", err
	}
	p, err = t.svc.Movie(ctx, t.account.ID, id)
	return p, "", err
}

// ---- search_movies ----

type searchIn struct {
	Query string `json:"query" jsonschema:"title or part of a title, in any language"`
	Limit int    `json:"limit,omitempty" jsonschema:"how many results, 1 to 20 (default 10)"`
}

type searchItem struct {
	ID            string  `json:"id" jsonschema:"the movie's id, for the other tools"`
	Title         string  `json:"title"`
	OriginalTitle string  `json:"original_title"`
	Year          *int    `json:"year"`
	MyStatus      *string `json:"my_status" jsonschema:"the user's status for it, null if not in their library"`
}

type searchOut struct {
	Results []searchItem `json:"results"`
}

// statusPtr is the status of an entry, nil when the movie is not in the library.
func statusPtr(e *store.LibraryEntry) *string {
	if e == nil {
		return nil
	}
	return &e.Status
}

func (t *tools) searchMovies(ctx context.Context, _ *mcp.CallToolRequest, in searchIn) (*mcp.CallToolResult, searchOut, error) {
	q := strings.TrimSpace(in.Query)
	if q == "" {
		return fail("The query is empty. Give a movie title to search for.", searchOut{Results: []searchItem{}})
	}
	limit := in.Limit
	switch {
	case limit == 0:
		limit = defaultSearchLimit
	case limit < 1 || limit > maxSearchLimit:
		return fail(fmt.Sprintf("limit must be from 1 to %d.", maxSearchLimit), searchOut{Results: []searchItem{}})
	}
	local, err := t.svc.SearchLocal(ctx, t.account.ID, q, catalog.SearchMovies) // assistants know movies only
	if err != nil {
		return nil, searchOut{}, internal(err)
	}
	out := searchOut{Results: []searchItem{}}
	seen := map[string]bool{}
	for _, h := range local {
		seen[h.PublicID] = true
		out.Results = append(out.Results, searchItem{
			ID: h.PublicID, Title: h.Text(t.lang).Title, OriginalTitle: h.OriginalTitle, Year: h.Year, MyStatus: statusPtr(h.Entry),
		})
	}
	note := ""
	hits, err := t.svc.SearchTMDB(ctx, t.account.ID, q, t.lang, catalog.SearchMovies)
	switch {
	case errors.Is(err, catalog.ErrNoKey):
		// Without a TMDB key only the catalog is searched.
	case isTMDBProblem(err):
		slog.Warn("mcp: tmdb search failed", "err", err)
		note = " TMDB could not be searched right now, so these are only the movies already in the catalog."
	case err != nil:
		return nil, searchOut{}, internal(err)
	default:
		for _, h := range hits {
			if seen[h.PublicID] {
				continue
			}
			seen[h.PublicID] = true
			out.Results = append(out.Results, searchItem{
				ID: h.PublicID, Title: h.Title, OriginalTitle: h.OriginalTitle, Year: catalog.YearOf(h.ReleaseDate), MyStatus: statusPtr(h.Entry),
			})
		}
	}
	if len(out.Results) > limit {
		out.Results = out.Results[:limit]
	}
	if len(out.Results) == 0 {
		return ok("No movies found."+note, out)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Found %d movies.%s\n", len(out.Results), note)
	for _, r := range out.Results {
		fmt.Fprintf(&b, "- %s: %s%s%s\n", r.ID, r.Title, yearText(r.Year), statusText(r.MyStatus))
	}
	return ok(b.String(), out)
}

func yearText(y *int) string {
	if y == nil {
		return ""
	}
	return fmt.Sprintf(" (%d)", *y)
}

func statusText(s *string) string {
	if s == nil {
		return ""
	}
	return " [in my library: " + *s + "]"
}

// ---- get_movie ----

type idIn struct {
	ID string `json:"id" jsonschema:"the movie's id from search_movies or list_my_movies"`
}

type movieOut struct {
	ID             string      `json:"id"`
	Title          string      `json:"title"`
	OriginalTitle  string      `json:"original_title"`
	Year           *int        `json:"year"`
	ReleaseDate    string      `json:"release_date" jsonschema:"YYYY-MM-DD, empty if unknown"`
	RuntimeMinutes *int        `json:"runtime_minutes"`
	Directors      []string    `json:"directors"`
	Genres         []string    `json:"genres"`
	Overview       string      `json:"overview"`
	TMDBRating     *float64    `json:"tmdb_rating" jsonschema:"TMDB's average vote, 0 to 10"`
	TMDBVotes      *int        `json:"tmdb_votes"`
	IMDbID         *string     `json:"imdb_id" jsonschema:"IMDb id (tt...), null if unknown"`
	Ratings        ratingsOut  `json:"ratings" jsonschema:"ratings from other sources; every one is null until the server has fetched it or when the source has none"`
	PageURL        string      `json:"page_url" jsonschema:"the movie's page in the Framepage web app"`
	MyEntry        *entryOut   `json:"my_entry" jsonschema:"the user's library entry, null if the movie is not in their library"`
	OnMyServers    []serverOut `json:"on_my_servers" jsonschema:"the user's media servers (Plex) that have this movie, only ones the user can open; empty when none or when that isn't known"`
	ServerRating   *float64    `json:"server_rating" jsonschema:"the user's own rating in Plex, 0 to 10 (the one set last over their servers; separate from my_entry's rating), null when none"`
	TimesWatched   int         `json:"times_watched" jsonschema:"how many plays of the movie the user's media servers reported"`
	LastWatchedAt  *string     `json:"last_watched_at" jsonschema:"when the newest of those plays was (RFC 3339), null when none"`
}

// serverOut is a media server where a title is.
type serverOut struct {
	Name string `json:"name"`
	Kind string `json:"kind" jsonschema:"plex"`
	URL  string `json:"url" jsonschema:"opens the movie on that server in the server's web app"`
}

// ratingOut is one source's rating; votes is null when unknown.
type ratingOut struct {
	Value float64 `json:"value"`
	Votes *int    `json:"votes"`
}

type ratingsOut struct {
	IMDb               *ratingOut `json:"imdb" jsonschema:"IMDb rating, 0 to 10"`
	RottenTomatoesCrit *ratingOut `json:"rotten_tomatoes_critics" jsonschema:"Rotten Tomatoes critics score, percent"`
	RottenTomatoesAud  *ratingOut `json:"rotten_tomatoes_audience" jsonschema:"Rotten Tomatoes audience score, percent"`
	MetacriticCritics  *ratingOut `json:"metacritic_critics" jsonschema:"Metascore, 0 to 100"`
	MetacriticUsers    *ratingOut `json:"metacritic_users" jsonschema:"Metacritic users score, 0 to 10"`
	RottenTomatoesURL  *string    `json:"rotten_tomatoes_url"`
	MetacriticURL      *string    `json:"metacritic_url"`
}

func ratingFrom(v *catalog.RatingValue) *ratingOut {
	if v == nil {
		return nil
	}
	return &ratingOut{Value: v.Value, Votes: v.Votes}
}

func ratingsFrom(r catalog.Ratings) ratingsOut {
	return ratingsOut{
		IMDb: ratingFrom(r.IMDb), RottenTomatoesCrit: ratingFrom(r.RTCritics), RottenTomatoesAud: ratingFrom(r.RTAudience),
		MetacriticCritics: ratingFrom(r.MCCritics), MetacriticUsers: ratingFrom(r.MCUsers),
		RottenTomatoesURL: r.RottenTomatoesURL, MetacriticURL: r.MetacriticURL,
	}
}

func (t *tools) getMovie(ctx context.Context, _ *mcp.CallToolRequest, in idIn) (*mcp.CallToolResult, movieOut, error) {
	p, msg, err := t.resolve(ctx, in.ID)
	if err != nil {
		return nil, movieOut{}, internal(err)
	}
	if msg != "" {
		return fail(msg, movieOut{Directors: []string{}, Genres: []string{}, OnMyServers: []serverOut{}})
	}
	tx := p.Title.Text(t.lang)
	out := movieOut{
		ID: p.Title.PublicID, Title: tx.Title, OriginalTitle: p.Title.OriginalTitle, Year: p.Title.Year,
		ReleaseDate: p.Title.ReleaseDate, RuntimeMinutes: p.Title.Runtime, Directors: nonNil(catalog.Directors(p.Credits, t.lang)), Genres: nonNil(tx.Genres),
		Overview: tx.Overview, TMDBRating: p.Title.VoteAverage, TMDBVotes: p.Title.VoteCount,
		IMDbID: p.Title.IMDbID, Ratings: ratingsFrom(p.Ratings),
		PageURL:     t.baseURL + "/movies/" + p.Title.PublicID,
		OnMyServers: make([]serverOut, 0, len(p.OnServers)),
	}
	for _, l := range p.OnServers {
		out.OnMyServers = append(out.OnMyServers, serverOut{Name: l.Name, Kind: l.Kind, URL: l.URL})
	}
	if r := p.Server.Rating; r != nil {
		v := r.Value
		out.ServerRating = &v
	}
	out.TimesWatched = p.Server.Watches
	if len(p.Server.Plays) > 0 {
		at := p.Server.Plays[0].At.UTC().Format(time.RFC3339)
		out.LastWatchedAt = &at
	}
	if p.Entry != nil {
		e := entryFrom(*p.Entry)
		out.MyEntry = &e
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s%s", out.Title, yearText(out.Year))
	if out.RuntimeMinutes != nil {
		fmt.Fprintf(&b, ", %d min", *out.RuntimeMinutes)
	}
	if len(out.Directors) > 0 {
		b.WriteString(". Directed by " + strings.Join(out.Directors, ", "))
	}
	b.WriteString(". ")
	if out.MyEntry == nil {
		b.WriteString("Not in the user's library.")
	} else {
		b.WriteString("In the user's library: " + out.MyEntry.Status)
		if out.MyEntry.Rating != nil {
			fmt.Fprintf(&b, ", rated %g", *out.MyEntry.Rating)
		}
		b.WriteString(".")
	}
	if len(out.OnMyServers) > 0 {
		names := make([]string, len(out.OnMyServers))
		for i, s := range out.OnMyServers {
			names[i] = s.Name
		}
		b.WriteString(" On the user's server: " + strings.Join(names, ", ") + ".")
	}
	if out.ServerRating != nil {
		fmt.Fprintf(&b, " Rated %g in Plex.", *out.ServerRating)
	}
	if out.TimesWatched > 0 {
		fmt.Fprintf(&b, " Watched %d time(s) per the user's media servers, last on %s.", out.TimesWatched, (*out.LastWatchedAt)[:10])
	}
	b.WriteString(" " + out.PageURL)
	return ok(b.String(), out)
}

// ---- list_my_movies ----

type libraryIn struct {
	Status string `json:"status,omitempty" jsonschema:"all (default), planning, watching, completed or dropped"`
	Sort   string `json:"sort,omitempty" jsonschema:"added (default, newest first), title, year, rating (highest first) or activity (the last action first: a change, an episode ticked, a play on a media server)"`
	Limit  int    `json:"limit,omitempty" jsonschema:"how many movies, 1 to 100 (default 50)"`
	Offset int    `json:"offset,omitempty" jsonschema:"how many movies to skip, for the next page"`
}

type libraryItem struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Year    *int     `json:"year"`
	Status  string   `json:"status"`
	Rating  *float64 `json:"rating" jsonschema:"0.5 to 10, null if not rated"`
	AddedAt string   `json:"added_at"`
}

type libraryOut struct {
	Items  []libraryItem  `json:"items"`
	Total  int            `json:"total" jsonschema:"how many movies match the status filter"`
	Counts map[string]int `json:"counts" jsonschema:"movies per status over the whole library, and under all the sum"`
}

func (t *tools) listMyMovies(ctx context.Context, _ *mcp.CallToolRequest, in libraryIn) (*mcp.CallToolResult, libraryOut, error) {
	status := in.Status
	if status == "" {
		status = catalog.StatusAll
	}
	if status != catalog.StatusAll && !slices.Contains(catalog.MovieStatuses, status) {
		return fail("status must be all, planning, watching, completed or dropped.", libraryOut{Items: []libraryItem{}, Counts: map[string]int{}})
	}
	if in.Sort != "" && !slices.Contains(catalog.Sorts, in.Sort) {
		return fail("sort must be "+oneOf(catalog.Sorts)+".", libraryOut{Items: []libraryItem{}, Counts: map[string]int{}})
	}
	limit := in.Limit
	switch {
	case limit == 0:
		limit = defaultListLimit
	case limit < 1 || limit > maxListLimit:
		return fail(fmt.Sprintf("limit must be from 1 to %d.", maxListLimit), libraryOut{Items: []libraryItem{}, Counts: map[string]int{}})
	}
	if in.Offset < 0 {
		return fail("offset can't be negative.", libraryOut{Items: []libraryItem{}, Counts: map[string]int{}})
	}
	res, err := t.svc.Library(ctx, t.account.ID, catalog.LibraryOptions{Status: status, Sort: in.Sort, Lang: t.lang})
	if err != nil {
		return nil, libraryOut{}, internal(err)
	}
	out := libraryOut{Items: []libraryItem{}, Total: len(res.Items), Counts: res.Counts}
	if in.Offset < len(res.Items) {
		page := res.Items[in.Offset:min(len(res.Items), in.Offset+limit)]
		for _, it := range page {
			out.Items = append(out.Items, libraryItem{
				ID: it.Title.PublicID, Title: it.Title.Text(t.lang).Title, Year: it.Title.Year, Status: it.Status,
				Rating: fromHalves(it.Rating), AddedAt: it.AddedAt.UTC().Format(time.RFC3339),
			})
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d movies match (the library has %d: %d planning, %d watching, %d completed, %d dropped). Showing %d from %d.\n",
		out.Total, res.Counts[catalog.StatusAll], res.Counts[store.StatusPlanning], res.Counts[store.StatusWatching],
		res.Counts[store.StatusCompleted], res.Counts[store.StatusDropped], len(out.Items), in.Offset)
	for _, it := range out.Items {
		r := ""
		if it.Rating != nil {
			r = fmt.Sprintf(", rated %g", *it.Rating)
		}
		fmt.Fprintf(&b, "- %s: %s%s [%s%s]\n", it.ID, it.Title, yearText(it.Year), it.Status, r)
	}
	return ok(b.String(), out)
}

// ---- add_to_library ----

type addIn struct {
	ID     string `json:"id" jsonschema:"the movie's, the book's or the manga's id from search_movies, search_books or search_manga"`
	Status string `json:"status,omitempty" jsonschema:"planning (default), watching, paused (books and manga only), completed or dropped"`
}

type addOut struct {
	Entry entryOut `json:"entry"`
	Added bool     `json:"added" jsonschema:"false if the movie was already in the library and was left as it is"`
}

// typeOf is the type of title an id is for, by its kind: a book, a manga, or
// else a movie (a series' id is no movie's, and the movie tools say so).
func typeOf(id string) string {
	switch {
	case isBookID(id):
		return store.TitleTypeBook
	case isMangaID(id):
		return store.TitleTypeManga
	}
	return store.TitleTypeMovie
}

// offered says why the library tools don't take a type, "" when they do.
func (t *tools) offered(typ string) string {
	switch {
	case typ == store.TitleTypeBook && !t.books:
		return "The user's library doesn't hold books (Books are turned off in Settings → Library)."
	case typ == store.TitleTypeManga && !t.manga:
		return "The user's library doesn't hold manga (Manga is turned off in Settings → Library)."
	case typ == store.TitleTypeMovie && !t.movies:
		return "The user's library doesn't hold movies (Movies are turned off in Settings → Library). Ids of books come from search_books, of manga from search_manga."
	}
	return ""
}

func (t *tools) addToLibrary(ctx context.Context, _ *mcp.CallToolRequest, in addIn) (*mcp.CallToolResult, addOut, error) {
	typ := typeOf(in.ID)
	if msg := t.offered(typ); msg != "" {
		return fail(msg, addOut{})
	}
	status := in.Status
	if status == "" {
		status = store.StatusPlanning
	}
	if statuses := catalog.StatusesFor(typ); !slices.Contains(statuses, status) {
		return fail("status of a "+typ+" must be "+oneOf(statuses)+".", addOut{})
	}
	var publicID, msg string
	var err error
	if typ == store.TitleTypeBook {
		var p catalog.BookPage
		p, msg, err = t.resolveBook(ctx, in.ID)
		publicID = p.Title.PublicID
	} else if typ == store.TitleTypeManga {
		var p catalog.MangaPage
		p, msg, err = t.resolveManga(ctx, in.ID)
		publicID = p.Title.PublicID
	} else {
		var p catalog.Preview
		p, msg, err = t.resolve(ctx, in.ID)
		publicID = p.Title.PublicID
	}
	if err != nil {
		return nil, addOut{}, internal(err)
	}
	if msg != "" {
		return fail(msg, addOut{})
	}
	e, title, created, err := t.svc.Add(ctx, t.account.ID, publicID, status)
	if err != nil {
		return nil, addOut{}, internal(err)
	}
	out := addOut{Entry: entryFrom(e), Added: created}
	name := title.Text(t.lang).Title
	if !created {
		return ok(fmt.Sprintf("%s was already in the library (%s); left as it is.", name, e.Status), out)
	}
	return ok(fmt.Sprintf("Added %s to the library as %s.", name, e.Status), out)
}

// ---- update_my_movie ----

// OptionalRating tells a missing rating from rating: null (which removes it).
type OptionalRating struct {
	Set   bool
	Value *float64
}

// UnmarshalJSON records that the field was present, and its value or null.
func (o *OptionalRating) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Value = nil
		return nil
	}
	var v float64
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

type updateIn struct {
	ID     string         `json:"id" jsonschema:"the movie's id"`
	Status string         `json:"status,omitempty" jsonschema:"planning, watching, completed or dropped"`
	Rating OptionalRating `json:"rating,omitempty"`
}

// patchOf reads an update tool's status and rating; msg is for the model.
func patchOf(status string, rating OptionalRating, statuses []string) (patch store.LibraryEntryPatch, msg string) {
	if status != "" {
		if !slices.Contains(statuses, status) {
			return patch, "status must be " + oneOf(statuses) + "."
		}
		patch.Status = &status
	}
	switch {
	case !rating.Set:
	case rating.Value == nil:
		patch.ClearRating = true
	default:
		h, valid := toHalves(*rating.Value)
		if !valid {
			return patch, "rating must be from 0.5 to 10 in steps of 0.5, or null to remove it."
		}
		patch.Rating = &h
	}
	if patch.Status == nil && !rating.Set {
		return patch, "Give a status, a rating or both."
	}
	return patch, ""
}

// updatedText is an update tool's answer.
func updatedText(name string, e store.LibraryEntry) string {
	r := "not rated"
	if v := fromHalves(e.Rating); v != nil {
		r = fmt.Sprintf("rated %g", *v)
	}
	return fmt.Sprintf("%s is now %s, %s.", name, e.Status, r)
}

func (t *tools) updateMyMovie(ctx context.Context, _ *mcp.CallToolRequest, in updateIn) (*mcp.CallToolResult, entryResult, error) {
	patch, msg := patchOf(in.Status, in.Rating, catalog.MovieStatuses)
	if msg != "" {
		return fail(msg, entryResult{})
	}
	p, msg, err := t.inCatalog(ctx, in.ID, notInLibraryAdd)
	if err != nil {
		return nil, entryResult{}, internal(err)
	}
	if msg != "" {
		return fail(msg, entryResult{})
	}
	e, err := t.svc.UpdateLibraryEntry(ctx, t.account.ID, p.Title.ID, patch)
	switch {
	case errors.Is(err, catalog.ErrNotInLibrary):
		return fail(notInLibraryAdd, entryResult{})
	case errors.Is(err, catalog.ErrRatingNotAllowed):
		return fail("A movie on planning (plan to watch) has no rating. Change its status to completed or dropped first, or leave the rating out.", entryResult{})
	case err != nil:
		return nil, entryResult{}, internal(err)
	}
	return ok(updatedText(p.Title.Text(t.lang).Title, e), entryResult{Entry: entryFrom(e)})
}

// entryResult is an entry after a change or removal.
type entryResult struct {
	Entry entryOut `json:"entry"`
}

// ---- remove_from_library ----

type removeIn struct {
	ID string `json:"id" jsonschema:"the movie's, the book's or the manga's id"`
}

func (t *tools) removeFromLibrary(ctx context.Context, _ *mcp.CallToolRequest, in removeIn) (*mcp.CallToolResult, entryResult, error) {
	typ := typeOf(in.ID)
	if msg := t.offered(typ); msg != "" {
		return fail(msg, entryResult{})
	}
	notThere := notInLibraryOf(typ)
	var title store.Title
	var msg string
	var err error
	if typ == store.TitleTypeBook {
		var p catalog.BookPage
		p, msg, err = t.bookInCatalog(ctx, in.ID, notThere)
		title = p.Title
	} else if typ == store.TitleTypeManga {
		var p catalog.MangaPage
		p, msg, err = t.mangaInCatalog(ctx, in.ID, notThere)
		title = p.Title
	} else {
		var p catalog.Preview
		p, msg, err = t.inCatalog(ctx, in.ID, notThere)
		title = p.Title
	}
	if err != nil {
		return nil, entryResult{}, internal(err)
	}
	if msg != "" {
		return fail(msg, entryResult{})
	}
	e, err := t.svc.Remove(ctx, t.account.ID, title.ID)
	switch {
	case errors.Is(err, catalog.ErrNotInLibrary):
		return fail(notThere, entryResult{})
	case err != nil:
		return nil, entryResult{}, internal(err)
	}
	out := entryResult{Entry: entryFrom(e)}
	r := ""
	if out.Entry.Rating != nil {
		r = fmt.Sprintf(", rated %g", *out.Entry.Rating)
	}
	return ok(fmt.Sprintf("Removed %s from the library (it was %s%s).", title.Text(t.lang).Title, e.Status, r), out)
}
