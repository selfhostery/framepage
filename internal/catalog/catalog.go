// Package catalog is the service layer for movies: search (own catalog and
// TMDB), preview, adding to a user's library. HTTP handlers, and later MCP and
// the Telegram bot, call this — rules live here, not in the handlers.
package catalog

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"framepage/internal/mediaserver/plex"
	"framepage/internal/publicid"
	"framepage/internal/store"
	"framepage/internal/tmdb"
)

// Errors callers can check with errors.Is.
var (
	ErrNoKey       = errors.New("catalog: no TMDB key configured")
	ErrBadStatus   = errors.New("catalog: unknown status")
	ErrBadSort     = errors.New("catalog: unknown sort")
	ErrBadType     = errors.New("catalog: unknown type")
	ErrBadCategory = errors.New("catalog: unknown category")
	ErrBadOnServer = errors.New("catalog: unknown server filter")
	ErrNotFound    = errors.New("catalog: movie, series, book, manga or person not found")
)

// Languages the catalog keeps texts in (store.Languages).
var Languages = store.Languages

// ReleaseCountry is the country whose release and age rating an answer in
// lang shows (ISO 3166-1): Russia for Russian, Germany for German, otherwise
// the United States.
func ReleaseCountry(lang string) string {
	switch lang {
	case "ru":
		return "RU"
	case "de":
		return "DE"
	}
	return "US"
}

// MovieStatuses are the statuses a movie can have in a library.
var MovieStatuses = []string{store.StatusPlanning, store.StatusWatching, store.StatusCompleted, store.StatusDropped}

// Store is what the service needs from the database (*store.Store).
type Store interface {
	GetTMDBKey(ctx context.Context) (store.TMDBKey, bool, error)
	SearchTitles(ctx context.Context, accountID int64, query string, limit int, typ string) ([]store.SearchHit, error)
	LookupTMDB(ctx context.Context, accountID int64, typ string, tmdbIDs []int) (map[int]store.KnownTMDB, error)
	TitleByTMDB(ctx context.Context, typ string, tmdbID int) (store.Title, error)
	TitleByPublicID(ctx context.Context, publicID string) (store.Title, error)
	ImportTitle(ctx context.Context, t store.Title, credits []store.CreditInput, now time.Time) (store.Title, error)
	CreditsOf(ctx context.Context, titleID int64) ([]store.CreditRow, error)
	SeasonCreditsOf(ctx context.Context, titleID int64, number int) ([]store.CreditRow, error)
	EpisodeCreditsOf(ctx context.Context, titleID int64, season, number int) ([]store.CreditRow, error)
	PersonSeasons(ctx context.Context, personID int64) (map[int]int, error)
	PersonByPublicID(ctx context.Context, publicID string) (store.Person, error)
	SavePerson(ctx context.Context, d store.PersonDetails, now time.Time) error
	CatalogPage(ctx context.Context, typ, category, query string, offset, limit int) ([]store.Title, int, error)
	SetCategories(ctx context.Context, titleID int64, categories []string, now time.Time) error
	ResetCategories(ctx context.Context, titleID int64) error
	SeriesInfosOf(ctx context.Context, titleIDs []int64) (map[int64]store.SeriesInfo, error)
	// Books (books.go).
	SaveBook(ctx context.Context, t store.Title, now time.Time) (store.Title, error)
	TitleByOpenLibrary(ctx context.Context, openLibraryID int) (store.Title, error)
	BookInfoOf(ctx context.Context, titleID int64) (store.BookInfo, error)
	LookupOpenLibrary(ctx context.Context, accountID int64, ids []int) (map[int]store.KnownTMDB, error)
	BookAuthors(ctx context.Context, titleIDs []int64) (map[int64][]map[string]string, error)
	SaveAuthor(ctx context.Context, d store.AuthorDetails, now time.Time) (int64, error)
	PersonCatalogBooks(ctx context.Context, personID int64) ([]store.PersonBook, error)
	UpdateAuthor(ctx context.Context, a store.AuthorInput, tmdbID int, now time.Time) error
	AuthorsWithoutRecord(ctx context.Context, olIDs []int) ([]int, error)
	// Manga (manga.go).
	SaveManga(ctx context.Context, t store.Title, now time.Time) (store.Title, error)
	TitleByAniList(ctx context.Context, aniListID int) (store.Title, error)
	MangaInfoOf(ctx context.Context, titleID int64) (store.MangaInfo, error)
	MangaInfos(ctx context.Context, titleIDs []int64) (map[int64]store.MangaInfo, error)
	LookupAniList(ctx context.Context, accountID int64, ids []int) (map[int]store.KnownTMDB, error)
	MangaCreators(ctx context.Context, titleIDs []int64) (map[int64][]map[string]string, error)
	SaveStaff(ctx context.Context, d store.StaffDetails, now time.Time) (int64, error)
	PersonCatalogManga(ctx context.Context, personID int64) ([]store.PersonManga, error)
	// The search (search.go).
	SearchPeople(ctx context.Context, query string, limit int) ([]store.PersonHit, error)
	PeopleByTMDB(ctx context.Context, ids []int) (map[int]store.PersonHit, error)
	PeopleByOpenLibrary(ctx context.Context, ids []int) (map[int]store.PersonHit, error)
	PeopleByAniList(ctx context.Context, ids []int) (map[int]store.PersonHit, error)
	KnownWorks(ctx context.Context, personIDs []int64, n int) (map[int64][]store.Title, error)
	PeoplePage(ctx context.Context, query string, offset, limit int) ([]store.PersonRow, int, int, error)
	AddLibraryEntry(ctx context.Context, accountID, titleID int64, status string, now time.Time) (store.LibraryEntry, bool, error)
	LibraryEntryFor(ctx context.Context, accountID, titleID int64) (store.LibraryEntry, error)
	LibraryEntries(ctx context.Context, accountID int64, typ string) ([]store.LibraryItem, error)
	UpdateLibraryEntry(ctx context.Context, accountID, titleID int64, p store.LibraryEntryPatch, now time.Time) (store.LibraryEntry, error)
	DeleteLibraryEntry(ctx context.Context, accountID, titleID int64, now time.Time) (store.LibraryEntry, error)
	PutLibraryEntry(ctx context.Context, e store.LibraryEntry) (store.LibraryEntry, error)
	TitleByID(ctx context.Context, id int64) (store.Title, error)
	SetPosterChoice(ctx context.Context, accountID, titleID int64, lang, path string, now time.Time) (string, error)
	ClearPosterChoice(ctx context.Context, accountID, titleID int64, lang string) (string, error)
	ApplyPosterChoices(ctx context.Context, accountID int64, titles []store.Title) error
	GetMDBListKey(ctx context.Context) (store.MDBListKey, bool, error)
	TitlesNeedingRatings(ctx context.Context, staleBefore time.Time, limit int) ([]store.RatingsTarget, error)
	SaveTitleRatings(ctx context.Context, titleID int64, imdbID string, ratings []store.TitleRating, fetchedAt time.Time) error
	TitleRatings(ctx context.Context, titleID int64) ([]store.TitleRating, error)
	SaveFranchise(ctx context.Context, titleID int64, f store.FranchiseInput, now time.Time) error
	ClearFranchise(ctx context.Context, titleID int64, now time.Time) error
	FranchiseOfTitle(ctx context.Context, titleID int64) (*store.Franchise, error)
	FranchiseByPublicID(ctx context.Context, publicID string) (store.Franchise, error)
	VideosOf(ctx context.Context, titleID int64) ([]store.Video, error)
	HasVideo(ctx context.Context, key string) (bool, error)
	SeriesInfoOf(ctx context.Context, titleID int64) (store.SeriesInfo, error)
	SeasonsOf(ctx context.Context, titleID int64) ([]store.Season, error)
	EpisodesOf(ctx context.Context, titleID int64, season int) ([]store.Episode, error)
	EpisodeRefsOf(ctx context.Context, titleIDs []int64) (map[int64][]store.EpisodeRef, error)
	// What is on the media servers the user can open (docs/media-servers.md).
	MediaOnServers(ctx context.Context, accountID int64, titleType string, tmdbID int) ([]store.MediaOnServer, error)
	MediaOnServerTitles(ctx context.Context, accountID int64, titleType string) (map[int64]bool, bool, error)
	TitleServerInfo(ctx context.Context, accountID int64, titleType string, tmdbID int) (store.TitleServerInfo, error)
	EpisodeServerProgress(ctx context.Context, accountID int64, seriesTMDBID, season int) (map[int]store.ServerProgress, error)
	MovieServerProgress(ctx context.Context, accountID int64) (map[int]store.ServerProgress, error)
	LibraryActivity(ctx context.Context, accountID int64, typ string) (map[int64]time.Time, error)
	EpisodesByID(ctx context.Context, ids []int64) ([]store.Episode, error)
	WatchedOf(ctx context.Context, accountID int64, titleIDs []int64) (map[int64]map[int64]time.Time, error)
	SetWatched(ctx context.Context, accountID int64, episodeIDs []int64, watched bool, now time.Time) error
	MarkWatched(ctx context.Context, accountID, titleID int64, episodeIDs []int64, now time.Time) (store.LibraryEntry, error)
	NextDueTitle(ctx context.Context, now time.Time, types []string) (store.TitleRef, bool, error)
	RecordRefreshFailure(ctx context.Context, titleID int64, code string, at, nextDue time.Time) error
	RefreshCountsAt(ctx context.Context, now time.Time) (store.RefreshCounts, error)
	SetRefreshDue(ctx context.Context, titleID int64, at time.Time) error
	// Suggestions from the media servers (suggest.go).
	PendingSuggestTitles(ctx context.Context, accountID int64) ([]store.TitleKey, error)
	PlexTitleFacts(ctx context.Context, accountID int64, titleType string, tmdbID int) (store.PlexTitleFacts, error)
	ClearSuggestEvents(ctx context.Context, f store.PlexTitleFacts, library, rating bool) error
	OpenSuggestions(ctx context.Context, accountID, titleID int64) ([]store.Suggestion, error)
	SaveSuggestion(ctx context.Context, w store.SuggestionWrite, now time.Time) (bool, error)
	ApplySuggestions(ctx context.Context, accountID int64, a store.SuggestionAnswers, now time.Time) (store.ApplyResult, error)
	LibraryRemovedAt(ctx context.Context, accountID, titleID int64) (time.Time, error)
	BellOf(ctx context.Context, accountID int64, types []string, limit int) (store.Bell, error)
	SuggestionsPage(ctx context.Context, accountID int64, f store.SuggestionFilter) (store.SuggestionPage, error)
	MediaFirstReading(ctx context.Context, accountID int64) (bool, error)

	// Import from Plex (plex_import.go).
	AccountByID(ctx context.Context, id int64) (store.Account, error)
	MediaServerAccounts(ctx context.Context, accountID int64) ([]store.MediaServerAccount, error)
	PlexImportOf(ctx context.Context, accountID, mediaServerAccountID int64) (store.PlexImport, error)
	PlexImportMissingTitles(ctx context.Context, mediaServerAccountID int64) ([]store.TitleKey, error)
	TitlesByIDs(ctx context.Context, ids []int64) ([]store.Title, error)
	ApplyPlexImport(ctx context.Context, accountID int64, changes []store.PlexImportChange, had map[int64]bool, now time.Time) (store.PlexImportResult, error)
	FinishImportReady(ctx context.Context, accountID, mediaServerAccountID int64, now time.Time) error
}

// ErrNotInLibrary means the movie isn't in the user's library.
var ErrNotInLibrary = errors.New("catalog: not in your library")

// ErrRatingNotAllowed means a rating was given to a movie the user only plans
// to watch: a rating needs another status (see store.RatingAllowed).
var ErrRatingNotAllowed = errors.New("catalog: no rating while planning")

// UpdateLibraryEntry changes status or rating of a movie in the user's library.
// Moving it to planning removes the rating; rating a planned movie is
// ErrRatingNotAllowed.
func (s *Service) UpdateLibraryEntry(ctx context.Context, accountID, titleID int64, p store.LibraryEntryPatch) (store.LibraryEntry, error) {
	if p.Status != nil {
		t, err := s.Store.TitleByID(ctx, titleID)
		if errors.Is(err, store.ErrNotFound) {
			return store.LibraryEntry{}, ErrNotInLibrary
		}
		if err != nil {
			return store.LibraryEntry{}, err
		}
		if !slices.Contains(StatusesFor(typeOf(t)), *p.Status) {
			return store.LibraryEntry{}, ErrBadStatus
		}
	}
	e, err := s.Store.UpdateLibraryEntry(ctx, accountID, titleID, p, s.Now())
	if errors.Is(err, store.ErrNotFound) {
		return store.LibraryEntry{}, ErrNotInLibrary
	}
	if errors.Is(err, store.ErrRatingNotAllowed) {
		return store.LibraryEntry{}, ErrRatingNotAllowed
	}
	if err == nil {
		s.resuggest(ctx, accountID, titleID)
	}
	return e, err
}

// Remove takes a movie out of the user's library and returns the removed entry,
// so the client can offer "Undo". The movie stays in the shared catalog.
func (s *Service) Remove(ctx context.Context, accountID, titleID int64) (store.LibraryEntry, error) {
	e, err := s.Store.DeleteLibraryEntry(ctx, accountID, titleID, s.Now())
	if errors.Is(err, store.ErrNotFound) {
		return store.LibraryEntry{}, ErrNotInLibrary
	}
	if err == nil {
		s.resuggest(ctx, accountID, titleID)
	}
	return e, err
}

// ErrAlreadyInLibrary means the user already has an entry for the movie (restore
// never overwrites a newer one).
var ErrAlreadyInLibrary = errors.New("catalog: already in your library")

// Restore puts an entry back exactly as it was (undo of Remove). If the movie
// is in the library again, nothing changes: ErrAlreadyInLibrary.
func (s *Service) Restore(ctx context.Context, e store.LibraryEntry) (store.LibraryEntry, error) {
	t, err := s.Store.TitleByID(ctx, e.TitleID)
	if errors.Is(err, store.ErrNotFound) {
		return store.LibraryEntry{}, ErrNotFound
	} else if err != nil {
		return store.LibraryEntry{}, err
	}
	if !slices.Contains(StatusesFor(typeOf(t)), e.Status) {
		return store.LibraryEntry{}, ErrBadStatus
	}
	if e.Rating != nil && !store.RatingAllowed(e.Status) {
		return store.LibraryEntry{}, ErrRatingNotAllowed
	}
	e.UpdatedAt = s.Now()
	if e.AddedAt.IsZero() {
		e.AddedAt = e.UpdatedAt
	}
	saved, err := s.Store.PutLibraryEntry(ctx, e)
	if errors.Is(err, store.ErrLibraryEntryExists) {
		return store.LibraryEntry{}, ErrAlreadyInLibrary
	}
	if err == nil {
		s.resuggest(ctx, e.AccountID, e.TitleID)
	}
	return saved, err
}

// TMDB is what the service needs from TMDB (*tmdb.Client).
type TMDB interface {
	SearchMovies(ctx context.Context, key tmdb.Key, query, lang string) ([]tmdb.SearchResult, error)
	SearchSeries(ctx context.Context, key tmdb.Key, query, lang string) ([]tmdb.SearchResult, error)
	SearchMulti(ctx context.Context, key tmdb.Key, query, lang string) ([]tmdb.SearchResult, error)
	SearchEverything(ctx context.Context, key tmdb.Key, query, lang string) ([]tmdb.SearchResult, []tmdb.PersonResult, error)
	SearchPeople(ctx context.Context, key tmdb.Key, query, lang string) ([]tmdb.PersonResult, error)
	Movie(ctx context.Context, key tmdb.Key, id int, lang string) (tmdb.Movie, error)
	Videos(ctx context.Context, key tmdb.Key, id int, langs ...string) ([]tmdb.Video, error)
	MoviePosters(ctx context.Context, key tmdb.Key, id int, lang string) ([]tmdb.Image, error)
	Person(ctx context.Context, key tmdb.Key, id int, lang string) (tmdb.Person, error)
	Collection(ctx context.Context, key tmdb.Key, id int, lang string) (tmdb.Collection, error)
	Series(ctx context.Context, key tmdb.Key, id int, lang string) (tmdb.Series, error)
	SeriesVideos(ctx context.Context, key tmdb.Key, id int, langs ...string) ([]tmdb.Video, error)
	Find(ctx context.Context, key tmdb.Key, source, id, lang string) (tmdb.Found, error)
}

// Opener decrypts the stored TMDB key (*secret.Box).
type Opener interface {
	Open(sealed string) (string, error)
}

// Service implements catalog use cases.
type Service struct {
	Store   Store
	TMDB    TMDB
	Secrets Opener
	Now     func() time.Time
	// MDBList gives the ratings; nil switches the ratings job off.
	MDBList MDBList
	// OpenLibrary is where books and their authors come from; nil makes every
	// book request fail as Open Library being unavailable.
	OpenLibrary OpenLibrary
	// AniList is where manga and their makers come from; nil makes every
	// manga request fail as AniList being unavailable.
	AniList AniList
	// PlexAppURL is Plex's web app, where "On your server" links open
	// (plex.DefaultAppURL when empty).
	PlexAppURL string

	imports       singleflight.Group // imports of movies by TMDB id ("tv/" and the id for series, "ol/" and the work's number for books, "al/" and the AniList id for manga), see fetchAndSave
	personImports singleflight.Group // imports of people by public id, see personOrImport

	refreshMu sync.Mutex
	refresh   refreshState // the catalog refresh job, see refresh.go

	nudgeOnce sync.Once
	nudge     chan struct{} // see RatingsNudge

	suggestMu       sync.Mutex
	suggestAccounts map[int64]bool // users with titles for the import job, see SuggestPending
	suggestOnce     sync.Once
	suggestNudge    chan struct{}

	// lacking: the titles (store.TitleKey) TMDB said it doesn't have when the
	// import from Plex asked; the import page doesn't count them as waiting.
	// Kept in memory: after a restart the next read learns it again.
	lacking sync.Map

	background sync.WaitGroup // the work Go started, see WaitBackground
}

// Go runs f in the background, after the answer that started it: work a page
// needn't wait for (an author's record after their book was saved).
func (s *Service) Go(f func(ctx context.Context)) {
	s.background.Add(1)
	go func() {
		defer s.background.Done()
		f(context.Background())
	}()
}

// WaitBackground waits until the work Go started is done (tests).
func (s *Service) WaitBackground() { s.background.Wait() }

// errWrongAnswer marks a TMDB answer about another movie than the one asked
// for: a problem of that one movie, not of TMDB as a whole.
var errWrongAnswer = errors.New("tmdb answered about another movie")

// key returns the server's TMDB key, or ErrNoKey.
func (s *Service) key(ctx context.Context) (tmdb.Key, error) {
	k, ok, err := s.Store.GetTMDBKey(ctx)
	if err != nil {
		return tmdb.Key{}, err
	}
	if !ok {
		return tmdb.Key{}, ErrNoKey
	}
	plain, err := s.Secrets.Open(k.Sealed)
	if err != nil {
		return tmdb.Key{}, fmt.Errorf("open TMDB key (was data/secret.key replaced?): %w", err)
	}
	return tmdb.Key{Value: plain, Format: tmdb.KeyFormat(k.Format)}, nil
}

// HasKey reports whether TMDB can be used.
func (s *Service) HasKey(ctx context.Context) (bool, error) {
	_, ok, err := s.Store.GetTMDBKey(ctx)
	return ok, err
}

// Search types: what a search looks for. SearchAll is every type (TMDB's
// search then looks for movies and series).
const (
	SearchAll    = ""
	SearchMovies = store.TitleTypeMovie
	SearchSeries = store.TitleTypeSeries
	SearchBooks  = store.TitleTypeBook
	SearchManga  = store.TitleTypeManga
)

// ValidSearchType reports whether typ is a search type.
func ValidSearchType(typ string) bool {
	return typ == SearchAll || typ == SearchMovies || typ == SearchSeries || typ == SearchBooks || typ == SearchManga
}

// SearchLocal finds titles of the type (SearchAll: every type) in the shared
// catalog; the user's own come first.
func (s *Service) SearchLocal(ctx context.Context, accountID int64, query, typ string) ([]store.SearchHit, error) {
	if !ValidSearchType(typ) {
		return nil, ErrBadType
	}
	return s.Store.SearchTitles(ctx, accountID, query, 20, typ)
}

// TMDBHit is a TMDB search result, marked if it's already in the catalog.
type TMDBHit struct {
	tmdb.SearchResult
	Type     string              // store.TitleTypeMovie or store.TitleTypeSeries
	PublicID string              // its public id (known without the catalog: it encodes the TMDB id)
	Entry    *store.LibraryEntry // the user's library entry, nil if not in their library
}

// SearchTMDB searches TMDB in lang for titles of the type: SearchAll is one
// search over movies and series together, in TMDB's own order. ErrNoKey when
// no key is configured.
func (s *Service) SearchTMDB(ctx context.Context, accountID int64, query, lang, typ string) ([]TMDBHit, error) {
	if !ValidSearchType(typ) || typ == SearchBooks || typ == SearchManga {
		return nil, ErrBadType
	}
	key, err := s.key(ctx)
	if err != nil {
		return nil, err
	}
	var results []tmdb.SearchResult
	switch typ {
	case SearchMovies:
		results, err = s.TMDB.SearchMovies(ctx, key, query, lang)
		for i := range results {
			results[i].MediaType = tmdb.MediaMovie
		}
	case SearchSeries:
		results, err = s.TMDB.SearchSeries(ctx, key, query, lang)
	default:
		results, err = s.TMDB.SearchMulti(ctx, key, query, lang)
	}
	if err != nil {
		return nil, err
	}
	var movieIDs, seriesIDs []int
	for _, r := range results {
		if r.MediaType == tmdb.MediaTV {
			seriesIDs = append(seriesIDs, r.ID)
		} else {
			movieIDs = append(movieIDs, r.ID)
		}
	}
	knownMovies, err := s.Store.LookupTMDB(ctx, accountID, store.TitleTypeMovie, movieIDs)
	if err != nil {
		return nil, err
	}
	knownSeries, err := s.Store.LookupTMDB(ctx, accountID, store.TitleTypeSeries, seriesIDs)
	if err != nil {
		return nil, err
	}
	hits := make([]TMDBHit, 0, len(results))
	for _, r := range results {
		kind, typ, known := publicid.TMDBMovie, store.TitleTypeMovie, knownMovies
		if r.MediaType == tmdb.MediaTV {
			kind, typ, known = publicid.TMDBSeries, store.TitleTypeSeries, knownSeries
		}
		// A result without a usable id (TMDB never sends one, but it isn't
		// checked on the way in) can't be opened or added: leave it out.
		pid, ok := publicid.For(kind, r.ID)
		if !ok {
			continue
		}
		hits = append(hits, TMDBHit{SearchResult: r, Type: typ, PublicID: pid, Entry: known[r.ID].Entry})
	}
	return hits, nil
}

// Preview is what the preview card and the movie page show. It always comes
// from the catalog: a movie that isn't there yet is imported from TMDB first
// (every language), so the catalog fills up as people look at movies.
type Preview struct {
	Title   store.Title
	Entry   *store.LibraryEntry // the user's library entry, nil if not in their library
	Credits []store.CreditRow   // cast and crew; Summarize turns them into an answer's fields
	Videos  []store.Video       // all the movie's videos; MainTrailer and VideosIn pick from them
	Ratings Ratings             // from the catalog's own data, never fetched while a page opens
	// Franchise is the movie's franchise, nil when it has none; FranchiseKnown
	// is the user's data on its movies. Both come from the catalog's own data;
	// FranchiseIn puts them in one language.
	Franchise      *store.Franchise
	FranchiseKnown map[int]store.KnownTMDB
	// OnServers are the servers the user can open where the movie is.
	OnServers []ServerLink
	// Server is what the user did with it on their media servers: Plex's
	// rating and progress, and the plays (from the local database only).
	Server store.TitleServerInfo
	// Suggestions are the user's open suggestions from the media servers.
	Suggestions []SuggestionView
}

// ServerLink is a media server where a title is, with the address that opens
// it there (Plex's web app for kind "plex").
type ServerLink struct {
	Name string
	Kind string
	URL  string
}

// onServers lists where the title is on the user's media servers, read from
// the local database only.
func (s *Service) onServers(ctx context.Context, accountID int64, t store.Title) ([]ServerLink, error) {
	found, err := s.Store.MediaOnServers(ctx, accountID, typeOf(t), t.TMDBID)
	if err != nil {
		return nil, err
	}
	app := s.PlexAppURL
	if app == "" {
		app = plex.DefaultAppURL
	}
	out := make([]ServerLink, 0, len(found))
	for _, f := range found {
		out = append(out, ServerLink{Name: f.Name, Kind: f.Kind, URL: plex.WebURL(app, f.MachineID, f.ItemKey)})
	}
	return out, nil
}

// Movie returns a movie by its public id, for the preview and the movie page.
// A movie the catalog lacks is imported from TMDB first (the id encodes the
// TMDB id), the only time this waits on TMDB. A malformed id, or one of a
// kind this service doesn't know, is ErrNotFound.
func (s *Service) Movie(ctx context.Context, accountID int64, publicID string) (Preview, error) {
	t, err := s.titleOrImport(ctx, publicID)
	if err != nil {
		return Preview{}, err
	}
	return s.forAccount(ctx, accountID, t)
}

// titleOrImport loads a movie from the catalog by its public id, or imports it
// from TMDB when the id is a TMDB movie's.
func (s *Service) titleOrImport(ctx context.Context, publicID string) (store.Title, error) {
	t, err := s.Store.TitleByPublicID(ctx, publicID)
	if errors.Is(err, store.ErrNotFound) {
		tmdbID, ok := tmdbMovieID(publicID)
		if !ok {
			return store.Title{}, ErrNotFound
		}
		return s.fetchAndSave(ctx, tmdbID)
	}
	if err == nil && t.Type != store.TitleTypeMovie {
		return store.Title{}, ErrNotFound
	}
	if err == nil {
		s.refreshSoon(t)
	}
	return t, err
}

// tmdbMovieID is the TMDB id inside a public id of a TMDB movie.
func tmdbMovieID(publicID string) (int, bool) {
	k, id, ok := publicid.Parse(publicID)
	if !ok || k != publicid.TMDBMovie {
		return 0, false
	}
	return id, true
}

// TitleID resolves a public id to the internal id of a movie in the catalog;
// ErrNotFound if the id is malformed, the catalog doesn't have it or it is
// not a movie's.
func (s *Service) TitleID(ctx context.Context, publicID string) (int64, error) {
	return s.titleIDOf(ctx, publicID, store.TitleTypeMovie)
}

// LibraryTitleID is TitleID for a title that can be in a library: a movie, a series or a book.
func (s *Service) LibraryTitleID(ctx context.Context, publicID string) (int64, error) {
	if !publicid.Valid(publicID) {
		return 0, ErrNotFound
	}
	t, err := s.Store.TitleByPublicID(ctx, publicID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !slices.Contains(store.TitleTypes, t.Type)) {
		return 0, ErrNotFound
	}
	return t.ID, err
}

// titleIDOf is TitleID for a title of the given type.
func (s *Service) titleIDOf(ctx context.Context, publicID, typ string) (int64, error) {
	if !publicid.Valid(publicID) {
		return 0, ErrNotFound
	}
	t, err := s.Store.TitleByPublicID(ctx, publicID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && t.Type != typ) {
		return 0, ErrNotFound
	}
	return t.ID, err
}

// forUser adds the user's own poster, status and entry to a catalog movie.
func (s *Service) forAccount(ctx context.Context, accountID int64, t store.Title) (Preview, error) {
	ts := []store.Title{t}
	if err := s.Store.ApplyPosterChoices(ctx, accountID, ts); err != nil {
		return Preview{}, err
	}
	p := Preview{Title: ts[0]}
	var err error
	if p.Credits, err = s.Store.CreditsOf(ctx, t.ID); err != nil {
		return Preview{}, err
	}
	if p.Videos, err = s.Store.VideosOf(ctx, t.ID); err != nil {
		return Preview{}, err
	}
	// Ratings from MDBList show only while the server has an MDBList key:
	// without one they would never be refreshed, so none are shown.
	if _, hasKey, err := s.Store.GetMDBListKey(ctx); err != nil {
		return Preview{}, err
	} else if hasKey {
		rows, err := s.Store.TitleRatings(ctx, t.ID)
		if err != nil {
			return Preview{}, err
		}
		p.Ratings = SummarizeRatings(rows)
	}
	if p.Franchise, err = s.Store.FranchiseOfTitle(ctx, t.ID); err != nil {
		return Preview{}, err
	}
	if p.Franchise != nil {
		if p.FranchiseKnown, err = s.franchiseKnown(ctx, accountID, *p.Franchise); err != nil {
			return Preview{}, err
		}
	}
	if p.OnServers, err = s.onServers(ctx, accountID, t); err != nil {
		return Preview{}, err
	}
	if p.Server, err = s.Store.TitleServerInfo(ctx, accountID, store.TitleTypeMovie, t.TMDBID); err != nil {
		return Preview{}, err
	}
	if p.Suggestions, err = s.TitleSuggestions(ctx, accountID, t.ID); err != nil {
		return Preview{}, err
	}
	e, err := s.Store.LibraryEntryFor(ctx, accountID, t.ID)
	switch {
	case err == nil:
		p.Entry = &e
	case !errors.Is(err, store.ErrNotFound):
		return Preview{}, err
	}
	return p, nil
}

// CatalogTitle is a title as the administrator's catalog lists it; Info
// holds a series' own facts (seasons, episodes, last air date) and is nil for
// a movie.
type CatalogTitle struct {
	store.Title
	Info *store.SeriesInfo
}

// CatalogPage is one page of the whole shared catalog of one type
// (store.TitleTypeMovie or store.TitleTypeSeries), newest first, for the
// administrator, optionally of one category ("" = every category). It never says who
// has a title in their library.
func (s *Service) CatalogPage(ctx context.Context, typ, category, query string, offset, limit int) ([]CatalogTitle, int, error) {
	if category != "" && !slices.Contains(store.CategoriesOf(typ), category) {
		return nil, 0, ErrBadCategory
	}
	titles, total, err := s.Store.CatalogPage(ctx, typ, category, query, offset, limit)
	if err != nil {
		return nil, 0, err
	}
	out := make([]CatalogTitle, len(titles))
	for i, t := range titles {
		out[i].Title = t
	}
	if typ != store.TitleTypeSeries || len(titles) == 0 {
		return out, total, nil
	}
	ids := make([]int64, len(titles))
	for i, t := range titles {
		ids[i] = t.ID
	}
	infos, err := s.Store.SeriesInfosOf(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	for i := range out {
		in := infos[out[i].ID]
		out[i].Info = &in
	}
	return out, total, nil
}

// Add puts a movie into the user's library with status. If the movie isn't in
// the catalog yet, its data is fetched from TMDB in every language and saved
// first. created is false if it was already in the library (left unchanged).
func (s *Service) Add(ctx context.Context, accountID int64, publicID, status string) (store.LibraryEntry, store.Title, bool, error) {
	// The id tells the type, so a status the type doesn't have is refused
	// before anything is imported.
	k, _, _ := publicid.Parse(publicID)
	typ := store.TitleTypeMovie
	switch k {
	case publicid.TMDBSeries:
		typ = store.TitleTypeSeries
	case publicid.OpenLibraryWork:
		typ = store.TitleTypeBook
	case publicid.AniListManga:
		typ = store.TitleTypeManga
	}
	if !slices.Contains(StatusesFor(typ), status) {
		return store.LibraryEntry{}, store.Title{}, false, ErrBadStatus
	}
	var t store.Title
	var err error
	switch typ {
	case store.TitleTypeSeries:
		t, err = s.seriesOrImport(ctx, publicID)
	case store.TitleTypeBook:
		t, err = s.bookOrImport(ctx, publicID)
	case store.TitleTypeManga:
		t, err = s.mangaOrImport(ctx, publicID)
	default:
		t, err = s.titleOrImport(ctx, publicID)
	}
	if err != nil {
		return store.LibraryEntry{}, store.Title{}, false, err
	}
	if !slices.Contains(StatusesFor(typeOf(t)), status) {
		return store.LibraryEntry{}, store.Title{}, false, ErrBadStatus
	}
	e, created, err := s.Store.AddLibraryEntry(ctx, accountID, t.ID, status, s.Now())
	if err != nil {
		return store.LibraryEntry{}, store.Title{}, false, err
	}
	if created {
		s.resuggest(ctx, accountID, t.ID)
	}
	// A poster chosen before the movie was removed comes back with it. The
	// entry is already saved, so a failure here must not report a failed add:
	// answer with the unmodified title (the poster shows up on the next load).
	ts := []store.Title{t}
	if err := s.Store.ApplyPosterChoices(ctx, accountID, ts); err != nil {
		slog.Warn("poster choices not applied after adding a movie", "titleId", t.ID, "error", err)
		return e, t, created, nil
	}
	return e, ts[0], created, nil
}

// fetchAndSave imports a movie: loads it from TMDB in every catalog language
// and stores it. Several people opening the same new movie at once share one
// import (one set of TMDB requests).
func (s *Service) fetchAndSave(ctx context.Context, tmdbID int) (store.Title, error) {
	// The shared import must not fail because the first caller went away.
	ctx = context.WithoutCancel(ctx)
	v, err, _ := s.imports.Do(strconv.Itoa(tmdbID), func() (any, error) {
		// A caller that missed the movie just before another import saved it.
		if t, err := s.Store.TitleByTMDB(ctx, store.TitleTypeMovie, tmdbID); !errors.Is(err, store.ErrNotFound) {
			return t, err
		}
		return s.importMovie(ctx, tmdbID)
	})
	if err = firstImportError(err); err != nil {
		return store.Title{}, err
	}
	return v.(store.Title), nil
}

func (s *Service) importMovie(ctx context.Context, tmdbID int) (store.Title, error) {
	key, err := s.key(ctx)
	if err != nil {
		return store.Title{}, err
	}
	var t store.Title
	texts := map[string]store.TitleText{}
	answers := map[string]tmdb.Movie{}
	for _, lang := range Languages {
		m, err := s.TMDB.Movie(ctx, key, tmdbID, lang)
		if errors.Is(err, tmdb.ErrNotFound) {
			return store.Title{}, ErrNotFound
		}
		if err != nil {
			return store.Title{}, err
		}
		// The public id is made from the TMDB id: an answer about another movie,
		// or with no id at all, is not one this import can save (in any language).
		if m.ID != tmdbID {
			return store.Title{}, fmt.Errorf("tmdb answered for movie %d (%s) with id %d: %w %w", tmdbID, lang, m.ID, errWrongAnswer, tmdb.ErrUnavailable)
		}
		// Language-neutral fields (and fallbacks) come from the English answer.
		if lang == "en" || t.TMDBID == 0 {
			t = fromTMDB(m)
		}
		texts[lang] = textFromTMDB(m)
		answers[lang] = m
	}
	t.Texts = texts
	var videosErr error
	t.Videos, t.VideosChecked, videosErr = s.videosFromTMDB(ctx, key, tmdbID, t.OriginalLanguage, answers)
	now := s.Now()
	t.RefreshDueAt = now.Add(RefreshInterval(t.Type, t.ReleaseDate, nil, now))
	if incomplete(videosErr) {
		t.RefreshDueAt = now // still due: the next round asks again
	}
	saved, err := s.Store.ImportTitle(ctx, t, creditsFromTMDB(answers), now)
	if err != nil {
		return saved, err
	}
	s.RatingsNudge() // the ratings job fetches the new movie's ratings now, not at its next round
	// The franchise comes with the movie, but a failed collection request must
	// not fail the import: the movie stays "not looked up" and stays due, so
	// the next round of the refresh asks again.
	franchiseErr := s.syncFranchise(ctx, key, saved.ID, collectionIDOf(answers["en"]))
	if franchiseErr != nil {
		slog.Warn("franchise not imported with a movie", "titleId", saved.ID, "err", franchiseErr)
		if incomplete(franchiseErr) && !incomplete(videosErr) {
			if err := s.Store.SetRefreshDue(ctx, saved.ID, now); err != nil {
				return store.Title{}, err
			}
		}
	}
	if saved, err = s.Store.TitleByID(ctx, saved.ID); err != nil {
		return store.Title{}, err
	}
	if incomplete(videosErr) {
		return saved, incompleteError{videosErr}
	}
	if incomplete(franchiseErr) {
		return saved, incompleteError{franchiseErr}
	}
	return saved, nil
}

// Sort orders of the library.
const (
	SortAdded  = "added"  // date added, newest first (default)
	SortTitle  = "title"  // by title in the requested language, A→Z
	SortYear   = "year"   // newest year first, no year last
	SortRating = "rating" // my rating high→low, unrated last
	// SortActivity: the user's last action with the title first (a change
	// of the entry, an episode ticked, a play on a media server).
	SortActivity = "activity"
)

// Sorts are the accepted values of LibraryOptions.Sort.
var Sorts = []string{SortAdded, SortTitle, SortYear, SortRating, SortActivity}

// StatusAll is the "no filter" value of LibraryOptions.Status.
const StatusAll = "all"

// LibraryOptions narrows and orders the library. Zero value: every movie, newest first.
type LibraryOptions struct {
	Type     string // store.TitleTypeMovie (also ""), store.TitleTypeSeries, store.TitleTypeBook or store.TitleTypeManga
	Status   string // "", "all" or one of the type's statuses
	Category string // "", "all" or one of the type's categories (store.CategoriesOf)
	Sort     string // "" or one of Sorts
	Lang     string // language of titles for the title sort
	// OnServer: "" or "any" (no filter), "yes" (on a server the user can
	// open) or "no" (on none of them).
	OnServer string
}

// The values of LibraryOptions.OnServer.
const (
	OnServerAny = "any"
	OnServerYes = "yes"
	OnServerNo  = "no"
)

// OnServerFilters are the accepted values of LibraryOptions.OnServer.
var OnServerFilters = []string{OnServerAny, OnServerYes, OnServerNo}

// LibraryResult is the filtered, sorted library plus counts over the whole library.
type LibraryResult struct {
	Items []store.LibraryItem
	// Counts are "all" and every status of the type, over the titles of the
	// chosen category (the whole library when no category is chosen), whatever the status filter.
	Counts map[string]int
	// CategoryCounts are "all" and every category, over the type's library narrowed by
	// the server filter, whatever the category and status filters. A title of two
	// categories counts in both.
	CategoryCounts map[string]int
	// Total is the type's whole library, whatever the filters.
	Total int
	// Progress is each series' progress, by title id (series lists only).
	Progress map[int64]Progress
	// UpNext are the episodes of the progress' UpNext, with their texts, by id.
	UpNext map[int64]store.Episode
	// OnServer is the ids of the type's titles that are on a server the user
	// can open; HasServers tells whether they can open any library at all.
	OnServer   map[int64]bool
	HasServers bool
	// ServerProgress is each movie's play in progress on the user's media
	// servers, by title id (movie lists only; a movie with none is missing).
	ServerProgress map[int64]store.ServerProgress
	// Authors are each book's authors' names by language, in Open Library's
	// order, by title id (book lists only); for manga, its makers' names in
	// AniList's order.
	Authors map[int64][]map[string]string
}

// Library returns the user's library filtered by category and status and sorted. Counts
// cover the chosen category and CategoryCounts the whole library, so neither changes with
// the status filter.
func (s *Service) Library(ctx context.Context, accountID int64, o LibraryOptions) (LibraryResult, error) {
	if o.Type == "" {
		o.Type = store.TitleTypeMovie
	}
	if !slices.Contains(store.TitleTypes, o.Type) {
		return LibraryResult{}, ErrBadType
	}
	statuses := StatusesFor(o.Type)
	if o.Status != "" && o.Status != StatusAll && !slices.Contains(statuses, o.Status) {
		return LibraryResult{}, ErrBadStatus
	}
	if o.Sort != "" && !slices.Contains(Sorts, o.Sort) {
		return LibraryResult{}, ErrBadSort
	}
	if o.Category == StatusAll {
		o.Category = ""
	}
	if o.Category != "" && !slices.Contains(store.CategoriesOf(o.Type), o.Category) {
		return LibraryResult{}, ErrBadCategory
	}
	if o.OnServer != "" && !slices.Contains(OnServerFilters, o.OnServer) {
		return LibraryResult{}, ErrBadOnServer
	}
	// Media servers have movies and series only.
	onServer, hasServers := map[int64]bool{}, false
	if o.Type == store.TitleTypeMovie || o.Type == store.TitleTypeSeries {
		var err error
		if onServer, hasServers, err = s.Store.MediaOnServerTitles(ctx, accountID, o.Type); err != nil {
			return LibraryResult{}, err
		}
	}
	all, err := s.Store.LibraryEntries(ctx, accountID, o.Type) // newest first
	if err != nil {
		return LibraryResult{}, err
	}
	all = slices.DeleteFunc(all, func(it store.LibraryItem) bool { return typeOf(it.Title) != o.Type })
	res := LibraryResult{Counts: map[string]int{StatusAll: 0}, CategoryCounts: map[string]int{StatusAll: 0}, Total: len(all),
		OnServer: onServer, HasServers: hasServers}
	for _, st := range statuses {
		res.Counts[st] = 0
	}
	for _, k := range store.CategoriesOf(o.Type) {
		res.CategoryCounts[k] = 0
	}
	items := make([]store.LibraryItem, 0, len(all))
	for _, it := range all {
		// The server filter narrows every count, so a chip's number is what
		// the library would show.
		if (o.OnServer == OnServerYes && !onServer[it.TitleID]) || (o.OnServer == OnServerNo && onServer[it.TitleID]) {
			continue
		}
		res.CategoryCounts[StatusAll]++
		for _, k := range it.Title.Categories {
			res.CategoryCounts[k]++
		}
		if o.Category != "" && !slices.Contains(it.Title.Categories, o.Category) {
			continue
		}
		res.Counts[StatusAll]++
		res.Counts[it.Status]++
		if o.Status == "" || o.Status == StatusAll || it.Status == o.Status {
			items = append(items, it)
		}
	}
	if o.Sort == SortActivity {
		at, err := s.Store.LibraryActivity(ctx, accountID, o.Type)
		if err != nil {
			return LibraryResult{}, err
		}
		// Stable: equal times keep the newest added first.
		slices.SortStableFunc(items, func(a, b store.LibraryItem) int { return at[b.TitleID].Compare(at[a.TitleID]) })
	} else {
		sortItems(items, o.Sort, o.Lang)
	}
	res.Items = items
	switch o.Type {
	case store.TitleTypeSeries:
		if err := s.libraryProgress(ctx, accountID, &res); err != nil {
			return LibraryResult{}, err
		}
	case store.TitleTypeBook:
		ids := make([]int64, len(items))
		for i, it := range items {
			ids[i] = it.TitleID
		}
		if res.Authors, err = s.Store.BookAuthors(ctx, ids); err != nil {
			return LibraryResult{}, err
		}
	case store.TitleTypeManga:
		ids := make([]int64, len(items))
		for i, it := range items {
			ids[i] = it.TitleID
		}
		if res.Authors, err = s.Store.MangaCreators(ctx, ids); err != nil {
			return LibraryResult{}, err
		}
	default:
		if err := s.libraryServerProgress(ctx, accountID, &res); err != nil {
			return LibraryResult{}, err
		}
	}
	return res, nil
}

// libraryServerProgress fills a movie library's plays in progress on the user's
// media servers.
func (s *Service) libraryServerProgress(ctx context.Context, accountID int64, res *LibraryResult) error {
	res.ServerProgress = map[int64]store.ServerProgress{}
	if len(res.Items) == 0 {
		return nil
	}
	byTMDB, err := s.Store.MovieServerProgress(ctx, accountID)
	if err != nil {
		return err
	}
	for _, it := range res.Items {
		if p, ok := byTMDB[it.Title.TMDBID]; ok {
			res.ServerProgress[it.TitleID] = p
		}
	}
	return nil
}

// libraryProgress fills a series library's progress and up next episodes.
func (s *Service) libraryProgress(ctx context.Context, accountID int64, res *LibraryResult) error {
	ids := make([]int64, len(res.Items))
	for i, it := range res.Items {
		ids[i] = it.TitleID
	}
	refs, err := s.Store.EpisodeRefsOf(ctx, ids)
	if err != nil {
		return err
	}
	watched, err := s.Store.WatchedOf(ctx, accountID, ids)
	if err != nil {
		return err
	}
	res.Progress, res.UpNext = map[int64]Progress{}, map[int64]store.Episode{}
	var next []int64
	for _, id := range ids {
		p := ProgressOf(refs[id], watched[id], s.Now())
		res.Progress[id] = p
		if p.UpNext != nil {
			next = append(next, p.UpNext.ID)
		}
	}
	eps, err := s.Store.EpisodesByID(ctx, next)
	if err != nil {
		return err
	}
	for _, e := range eps {
		res.UpNext[e.ID] = e
	}
	return nil
}

// sortItems orders items, which come newest first; ties keep that order.
func sortItems(items []store.LibraryItem, by, lang string) {
	var cmpFn func(a, b store.LibraryItem) int
	switch by {
	case SortTitle:
		tag, err := language.Parse(lang)
		if err != nil {
			tag = language.English
		}
		c := collate.New(tag)
		cmpFn = func(a, b store.LibraryItem) int {
			return c.CompareString(a.Title.Text(lang).Title, b.Title.Text(lang).Title)
		}
	case SortYear:
		cmpFn = func(a, b store.LibraryItem) int { return nilLast(a.Title.Year, b.Title.Year) }
	case SortRating:
		cmpFn = func(a, b store.LibraryItem) int { return nilLast(a.Rating, b.Rating) }
	default:
		return
	}
	slices.SortStableFunc(items, cmpFn)
}

// nilLast compares for descending order, nil after any value.
func nilLast(a, b *int) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	}
	return cmp.Compare(*b, *a)
}

func fromTMDB(m tmdb.Movie) store.Title {
	t := store.Title{
		Type: store.TitleTypeMovie, TMDBID: m.ID, OriginalTitle: m.OriginalTitle, OriginalLanguage: m.OriginalLanguage,
		ReleaseDate: m.ReleaseDate, PosterPath: m.PosterPath, BackdropPath: m.BackdropPath,
		Countries: m.Countries(),
	}
	f := factsFromTMDB(m)
	t.Budget, t.Revenue, t.Companies, t.Releases, t.FactsChecked = f.Budget, f.Revenue, f.Companies, f.Releases, true
	if m.IMDbID != "" {
		id := m.IMDbID
		t.IMDbID = &id
	}
	if y := YearOf(m.ReleaseDate); y != nil {
		t.Year = y
	}
	if m.Runtime > 0 {
		r := m.Runtime
		t.Runtime = &r
	}
	if m.VoteCount > 0 {
		avg, n := m.VoteAverage, m.VoteCount
		t.VoteAverage, t.VoteCount = &avg, &n
	}
	return t
}

// textFromTMDB keeps everything TMDB localizes: title, overview, genres and
// the poster/backdrop chosen for the language (people's names are credits).
func textFromTMDB(m tmdb.Movie) store.TitleText {
	return store.TitleText{
		Title: m.Title, Overview: m.Overview, Genres: m.GenreNames(),
		PosterPath: m.PosterPath, BackdropPath: m.BackdropPath,
	}
}

// YearOf takes the year from a YYYY-MM-DD date, or nil.
func YearOf(date string) *int {
	if len(date) < 4 {
		return nil
	}
	y, err := strconv.Atoi(date[:4])
	if err != nil || y < 1800 {
		return nil
	}
	return &y
}

// typeOf is a title's type; a title with none (only in tests' fakes) is a movie.
func typeOf(t store.Title) string {
	if t.Type == "" {
		return store.TitleTypeMovie
	}
	return t.Type
}
