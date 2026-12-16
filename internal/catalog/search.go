package catalog

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"framepage/internal/anilist"
	"framepage/internal/images"
	"framepage/internal/openlibrary"
	"framepage/internal/publicid"
	"framepage/internal/store"
	"framepage/internal/tmdb"
)

// The search (docs/development.md, "The search"): titles of every type and
// people, from the catalog and the sources together, one list per type
// without repeats, ranked by one rule.

// SearchPeople is the search type of people (beside SearchAll and the title types).
const SearchPeople = "person"

// How well a name matches a query: the lower, the better.
const (
	MatchExact = iota // the whole name is the query
	MatchStart        // the name starts with it
	MatchWord         // every word of the query starts a word of the name, somewhere inside
	MatchNone         // a source found it, but by none of the names we have
)

// How many results a search gives: a type's tab, and each section of All.
const (
	SearchTabLimit     = 20
	SearchSectionLimit = 4
	searchCandidates   = 40 // the catalog's best matches ranked further
)

// What became of the source's part of a search.
const (
	SourceOK          = "ok"
	SourceNoKey       = "no_key"      // TMDB: the server has no key, only the catalog was searched
	SourceFailed      = "failed"      // it didn't answer: only the catalog was searched
	SourceUnavailable = "unavailable" // Open Library, AniList: the server has none to ask
	SourceBusy        = "busy"        // Open Library or AniList asked to slow down (429): only the catalog was searched
)

// typeOrder is the order of the sections when they match equally well.
var typeOrder = []string{store.TitleTypeMovie, store.TitleTypeSeries, store.TitleTypeBook, store.TitleTypeManga, SearchPeople}

// Hit is one result of the search: a title or a person.
type Hit struct {
	Type     string // store.TitleTypeMovie, …Series, …Book, …Manga or SearchPeople
	PublicID string // a title's or a person's; known without the catalog
	// Title is a title's title, or a person's name, in the language asked.
	// OriginalTitle is a title's original title; a person's English name
	// when Title is another.
	Title, OriginalTitle string
	Year                 *int
	ImagePath            string              // a title's poster, a person's photo; "" when none
	Authors              []string            // a book's authors, a manga's makers
	Entry                *store.LibraryEntry // the user's library entry; nil when not in their library
	// A person: TMDB's department ("Acting", "Directing", …), whether they
	// are known only from books (an author: "Writing" reads "Author" then),
	// and one or two titles they are known by.
	KnownFor   string
	OnlyBooks  bool
	OnlyManga  bool // known only from manga (AniList): a manga's author or artist
	KnownWorks []string
	Match      int // MatchExact … MatchNone: the best of its names

	popularity float64  // TMDB's votes (titles), its popularity (people), Open Library's editions (books), AniList's popularity (manga) and favourites (its people)
	credits    int      // a person's titles in the catalog: the last tie-break
	personID   int64    // a person's row in the catalog, 0 when not in it
	both       bool     // a person known from TMDB and from Open Library
	books      []string // the books Open Library's search named them by
}

// Section is the results of one type, best first.
type Section struct {
	Type string
	Hits []Hit
	More bool // more were found than Hits shows
}

// SearchResults is the answer of Search. Top is All's best result, taken
// out of its section (nil on a type's tab and when nothing matched).
// Sections come in their order: the one with the best match first, equals in
// typeOrder; a type with no results has none. TMDB tells what became of
// TMDB's part ("" when it wasn't asked).
type SearchResults struct {
	Top      *Hit
	Sections []Section
	TMDB     string
}

// BookResults is the answer of SearchBooks.
type BookResults struct {
	OpenLibrary string // SourceOK, SourceBusy, SourceFailed or SourceUnavailable
	Books       []Hit
	Authors     []Hit // people Open Library names as authors of a work, whose name matched
}

// foldForMatch writes a name the way names are compared: without accents
// (ё is е then), lower case, words of letters and digits split by one space.
func foldForMatch(s string) string {
	var b strings.Builder
	space := true
	for _, r := range norm.NFD.String(s) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			b.WriteRune(unicode.ToLower(r))
			space = false
		case !space:
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

// MatchOf is how well the best of the names matches the query.
func MatchOf(query string, names ...string) int {
	q := foldForMatch(query)
	if q == "" {
		return MatchNone
	}
	words := strings.Fields(q)
	best := MatchNone
	for _, n := range names {
		n = foldForMatch(n)
		switch {
		case n == "":
		case n == q:
			return MatchExact
		case strings.HasPrefix(n, q):
			best = min(best, MatchStart)
		case allWordsStart(words, strings.Fields(n)):
			best = min(best, MatchWord)
		}
	}
	return best
}

// allWordsStart: every query word is the start of a word of the name.
func allWordsStart(query, name []string) bool {
	for _, q := range query {
		if !slices.ContainsFunc(name, func(w string) bool { return strings.HasPrefix(w, q) }) {
			return false
		}
	}
	return true
}

// compareHits ranks two results of one type: the better match; then a title
// in the user's library; then the more popular; then a person with more
// titles in the catalog.
func compareHits(a, b Hit) int {
	return cmp.Or(
		cmp.Compare(a.Match, b.Match),
		compareBool(a.Entry != nil, b.Entry != nil),
		cmp.Compare(b.popularity, a.popularity),
		cmp.Compare(b.credits, a.credits),
	)
}

// compareBool puts true first.
func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	}
	return 1
}

// Search finds titles and people for a user: typ is SearchAll, a title type
// or SearchPeople. All looks for the types of the user's library and people,
// SearchSectionLimit results a section and the best one on top; a type's tab
// for SearchTabLimit of that type. The catalog and TMDB (in one search on
// All) are asked at once; TMDB's trouble leaves the catalog's results.
// Books and manga come from the catalog only: Open Library is SearchBooks,
// AniList SearchManga.
func (s *Service) Search(ctx context.Context, accountID int64, query, lang, typ string) (SearchResults, error) {
	if !ValidSearchType(typ) && typ != SearchPeople {
		return SearchResults{}, ErrBadType
	}
	query = strings.TrimSpace(query)
	var res SearchResults
	if query == "" {
		return res, nil
	}
	var types []string // the title types looked for
	switch typ {
	case SearchAll:
		// Every type, whatever the library holds: the catalog stays whole.
		types = typeOrder[:4]
	case SearchPeople:
	default:
		types = []string{typ}
	}
	people := typ == SearchAll || typ == SearchPeople

	// TMDB, while the catalog is read.
	var (
		wg         sync.WaitGroup
		tmdbTitles []tmdb.SearchResult
		tmdbPeople []tmdb.PersonResult
		tmdbErr    error
		askedTMDB  = people || slices.Contains(types, store.TitleTypeMovie) || slices.Contains(types, store.TitleTypeSeries)
	)
	if askedTMDB {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tmdbTitles, tmdbPeople, tmdbErr = s.searchTMDB(ctx, query, lang, typ)
		}()
	}
	bySection := map[string][]Hit{}
	for _, t := range types {
		hits, err := s.catalogTitles(ctx, accountID, query, lang, t)
		if err != nil {
			wg.Wait()
			return SearchResults{}, err
		}
		bySection[t] = hits
	}
	var catalogPeople []store.PersonHit
	if people {
		var err error
		if catalogPeople, err = s.Store.SearchPeople(ctx, query, searchCandidates); err != nil {
			wg.Wait()
			return SearchResults{}, err
		}
	}
	wg.Wait()
	if askedTMDB {
		switch {
		case tmdbErr == nil:
			res.TMDB = SourceOK
		case errors.Is(tmdbErr, ErrNoKey):
			res.TMDB = SourceNoKey
		case ctx.Err() != nil:
			return SearchResults{}, ctx.Err()
		default:
			slog.Warn("search: TMDB not searched", "err", tmdbErr)
			res.TMDB = SourceFailed
			// Failed means the catalog's results only, even if a part of TMDB's answer was read.
			tmdbTitles, tmdbPeople = nil, nil
		}
	}
	for _, t := range types {
		if t == store.TitleTypeBook || t == store.TitleTypeManga {
			continue
		}
		merged, err := s.mergeTMDBTitles(ctx, accountID, query, t, bySection[t], tmdbTitles)
		if err != nil {
			return SearchResults{}, err
		}
		bySection[t] = merged
	}
	if people {
		hits, err := s.mergePeople(ctx, query, lang, catalogPeople, tmdbPeople, nil, nil)
		if err != nil {
			return SearchResults{}, err
		}
		bySection[SearchPeople] = hits
	}
	limit := SearchTabLimit
	if typ == SearchAll {
		limit = SearchSectionLimit
	}
	res.Top, res.Sections = arrange(bySection, typ == SearchAll, limit)
	return res, nil
}

// arrange sorts each type's results and puts the sections in their order;
// with top, the best result of all is taken out to the top. A section keeps
// at most limit results.
func arrange(bySection map[string][]Hit, top bool, limit int) (*Hit, []Section) {
	var sections []Section
	for _, t := range typeOrder {
		hits := bySection[t]
		if len(hits) == 0 {
			continue
		}
		slices.SortStableFunc(hits, compareHits)
		sections = append(sections, Section{Type: t, Hits: hits})
	}
	// The section with the best match first; equals in typeOrder (a stable sort).
	slices.SortStableFunc(sections, func(a, b Section) int { return cmp.Compare(a.Hits[0].Match, b.Hits[0].Match) })
	var best *Hit
	if top && len(sections) > 0 {
		// The best match of all; equals: a title in the library, then the
		// order of the sections (popularity doesn't compare across types).
		at := 0
		for i, sec := range sections {
			h, b := sec.Hits[0], sections[at].Hits[0]
			if cmp.Or(cmp.Compare(h.Match, b.Match), compareBool(h.Entry != nil, b.Entry != nil)) < 0 {
				at = i
			}
		}
		h := sections[at].Hits[0]
		best = &h
		sections[at].Hits = sections[at].Hits[1:]
	}
	out := sections[:0]
	for _, sec := range sections {
		if len(sec.Hits) == 0 {
			continue
		}
		if len(sec.Hits) > limit {
			sec.More = true
			sec.Hits = sec.Hits[:limit]
		}
		out = append(out, sec)
	}
	return best, out
}

// searchTMDB asks TMDB for the search type: All in one search over movies,
// series and people.
func (s *Service) searchTMDB(ctx context.Context, query, lang, typ string) ([]tmdb.SearchResult, []tmdb.PersonResult, error) {
	key, err := s.key(ctx)
	if err != nil {
		return nil, nil, err
	}
	switch typ {
	case SearchMovies:
		results, err := s.TMDB.SearchMovies(ctx, key, query, lang)
		for i := range results {
			results[i].MediaType = tmdb.MediaMovie
		}
		return results, nil, err
	case SearchSeries:
		results, err := s.TMDB.SearchSeries(ctx, key, query, lang)
		return results, nil, err
	case SearchPeople:
		people, err := s.TMDB.SearchPeople(ctx, key, query, lang)
		return nil, people, err
	}
	return s.TMDB.SearchEverything(ctx, key, query, lang)
}

// catalogTitles is the catalog's titles of a type matching the query, with
// every name they have to rank them by.
func (s *Service) catalogTitles(ctx context.Context, accountID int64, query, lang, typ string) ([]Hit, error) {
	found, err := s.Store.SearchTitles(ctx, accountID, query, searchCandidates, typ)
	if err != nil {
		return nil, err
	}
	var authors map[int64][]string
	if typ == store.TitleTypeBook && len(found) > 0 {
		ids := make([]int64, len(found))
		for i, h := range found {
			ids[i] = h.Title.ID
		}
		if authors, err = s.BookAuthorNames(ctx, ids, lang); err != nil {
			return nil, err
		}
	}
	var mangaInfo map[int64]store.MangaInfo
	if typ == store.TitleTypeManga && len(found) > 0 {
		ids := make([]int64, len(found))
		for i, h := range found {
			ids[i] = h.Title.ID
		}
		if authors, err = s.MangaCreatorNames(ctx, ids, lang); err != nil {
			return nil, err
		}
		if mangaInfo, err = s.Store.MangaInfos(ctx, ids); err != nil {
			return nil, err
		}
	}
	hits := make([]Hit, 0, len(found))
	for _, f := range found {
		t := f.Title
		names := []string{t.OriginalTitle}
		for _, tx := range t.Texts {
			names = append(names, tx.Title)
		}
		if m, ok := mangaInfo[t.ID]; ok {
			names = append(names, m.Romaji, m.English, m.Native)
		}
		tx := t.Text(lang)
		h := Hit{Type: t.Type, PublicID: t.PublicID, Title: tx.Title, OriginalTitle: t.OriginalTitle, Year: t.Year,
			ImagePath: tx.PosterPath, Entry: f.Entry, Match: MatchOf(query, names...)}
		if t.VoteCount != nil {
			h.popularity = float64(*t.VoteCount)
		}
		if m, ok := mangaInfo[t.ID]; ok {
			h.popularity = float64(m.Popularity)
		}
		if typ == store.TitleTypeBook || typ == store.TitleTypeManga {
			h.Authors = authors[t.ID]
			if h.Authors == nil {
				h.Authors = []string{}
			}
		}
		hits = append(hits, h)
	}
	return hits, nil
}

// mergeTMDBTitles adds TMDB's titles of the type to the catalog's: one result
// per title (the catalog's, with TMDB's votes when it has more).
func (s *Service) mergeTMDBTitles(ctx context.Context, accountID int64, query, typ string, hits []Hit, results []tmdb.SearchResult) ([]Hit, error) {
	media, kind := tmdb.MediaMovie, publicid.TMDBMovie
	if typ == store.TitleTypeSeries {
		media, kind = tmdb.MediaTV, publicid.TMDBSeries
	}
	at := map[string]int{}
	for i, h := range hits {
		at[h.PublicID] = i
	}
	var fresh []tmdb.SearchResult
	var ids []int
	for _, r := range results {
		if r.MediaType != media {
			continue
		}
		pid, ok := publicid.For(kind, r.ID)
		if !ok {
			continue
		}
		if i, ok := at[pid]; ok {
			if i >= 0 { // -1: already among the fresh ones (TMDB can list a title twice)
				hits[i].popularity = max(hits[i].popularity, float64(r.VoteCount))
			}
			continue
		}
		at[pid] = -1
		fresh = append(fresh, r)
		ids = append(ids, r.ID)
	}
	known, err := s.Store.LookupTMDB(ctx, accountID, typ, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range fresh {
		pid, _ := publicid.For(kind, r.ID)
		hits = append(hits, Hit{Type: typ, PublicID: pid, Title: r.Title, OriginalTitle: r.OriginalTitle, Year: YearOf(r.ReleaseDate),
			ImagePath: r.PosterPath, Entry: known[r.ID].Entry, Match: MatchOf(query, r.Title, r.OriginalTitle),
			popularity: float64(r.VoteCount)})
	}
	return hits, nil
}

// olAuthor is an author Open Library's search named, with the works it found of theirs.
type olAuthor struct {
	id         int
	name       string
	works      []string
	popularity float64
}

// mergePeople makes one list of the catalog's people, TMDB's and the
// authors Open Library named: a person TMDB or Open Library gives who is in
// the catalog is the catalog's person (a person from TMDB and an author tied
// by their Wikidata or IMDb id are one row there), so nobody is listed twice.
func (s *Service) mergePeople(ctx context.Context, query, lang string, catalog []store.PersonHit, fromTMDB []tmdb.PersonResult, authors []olAuthor, staff []alStaff) ([]Hit, error) {
	tmdbIDs := make([]int, 0, len(fromTMDB))
	for _, p := range fromTMDB {
		tmdbIDs = append(tmdbIDs, p.ID)
	}
	byTMDB, err := s.Store.PeopleByTMDB(ctx, tmdbIDs)
	if err != nil {
		return nil, err
	}
	olIDs := make([]int, 0, len(authors))
	for _, a := range authors {
		olIDs = append(olIDs, a.id)
	}
	byOL, err := s.Store.PeopleByOpenLibrary(ctx, olIDs)
	if err != nil {
		return nil, err
	}
	alIDs := make([]int, 0, len(staff))
	for _, p := range staff {
		alIDs = append(alIDs, p.id)
	}
	byAL, err := s.Store.PeopleByAniList(ctx, alIDs)
	if err != nil {
		return nil, err
	}
	var hits []Hit
	at := map[string]int{} // public id → index in hits
	add := func(p store.PersonHit) int {
		if i, ok := at[p.PublicID]; ok {
			return i
		}
		names := make([]string, 0, len(p.Names))
		for _, n := range p.Names {
			names = append(names, n)
		}
		h := Hit{Type: SearchPeople, PublicID: p.PublicID, ImagePath: p.ProfilePath, KnownFor: p.KnownFor,
			OnlyBooks: p.TMDBID == 0 && p.OpenLibraryID != 0, OnlyManga: p.TMDBID == 0 && p.OpenLibraryID == 0 && p.AniListID != 0,
			Match: MatchOf(query, names...), credits: p.Titles + p.Books + p.Manga, personID: p.ID,
			both: p.TMDBID != 0 && p.OpenLibraryID != 0}
		h.Title, h.OriginalTitle = personNames(p.Names, lang)
		at[p.PublicID] = len(hits)
		hits = append(hits, h)
		return len(hits) - 1
	}
	for _, p := range catalog {
		add(p)
	}
	for _, r := range fromTMDB {
		works := make([]string, 0, 2)
		for _, t := range r.KnownTitles {
			if len(works) < 2 && t.Title != "" {
				works = append(works, t.Title)
			}
		}
		if p, ok := byTMDB[r.ID]; ok {
			i := add(p)
			hits[i].popularity = max(hits[i].popularity, r.Popularity)
			hits[i].Match = min(hits[i].Match, MatchOf(query, r.Name))
			if len(hits[i].KnownWorks) == 0 {
				hits[i].KnownWorks = works
			}
			continue
		}
		pid, ok := publicid.For(publicid.TMDBPerson, r.ID)
		if !ok {
			continue
		}
		if _, ok := at[pid]; ok {
			continue
		}
		at[pid] = len(hits)
		hits = append(hits, Hit{Type: SearchPeople, PublicID: pid, Title: r.Name, ImagePath: r.ProfilePath, KnownFor: r.KnownFor,
			KnownWorks: works, Match: MatchOf(query, r.Name), popularity: r.Popularity})
	}
	for _, a := range authors {
		if p, ok := byOL[a.id]; ok {
			i := add(p)
			hits[i].popularity = max(hits[i].popularity, a.popularity)
			// A linked author keeps TMDB's name: Open Library's may be the better match.
			hits[i].Match = min(hits[i].Match, MatchOf(query, a.name))
			hits[i].books = a.works
			// One known from both sources gets one of each below (screenAndBook).
			if len(hits[i].KnownWorks) == 0 && !hits[i].both {
				hits[i].KnownWorks = a.works
			}
			continue
		}
		pid, ok := publicid.For(publicid.OpenLibraryAuthor, a.id)
		if !ok {
			continue
		}
		if _, ok := at[pid]; ok {
			continue
		}
		at[pid] = len(hits)
		hits = append(hits, Hit{Type: SearchPeople, PublicID: pid, Title: a.name, KnownFor: store.AuthorDepartment, OnlyBooks: true,
			KnownWorks: a.works, Match: MatchOf(query, a.name), popularity: a.popularity})
	}
	for _, a := range staff {
		if p, ok := byAL[a.id]; ok {
			i := add(p)
			hits[i].popularity = max(hits[i].popularity, a.popularity)
			hits[i].Match = min(hits[i].Match, MatchOf(query, a.names...))
			if len(hits[i].KnownWorks) == 0 {
				hits[i].KnownWorks = a.works
			}
			continue
		}
		pid, ok := publicid.For(publicid.AniListStaff, a.id)
		if !ok {
			continue
		}
		if _, ok := at[pid]; ok {
			continue
		}
		at[pid] = len(hits)
		hits = append(hits, Hit{Type: SearchPeople, PublicID: pid, Title: a.names[0], ImagePath: a.photo, KnownFor: store.AuthorDepartment,
			OnlyManga: true, KnownWorks: a.works, Match: MatchOf(query, a.names...), popularity: a.popularity})
	}
	// The catalog's people without titles from a source, and the ones known
	// from both TMDB and Open Library: their own best known.
	var need []int64
	for _, h := range hits {
		if h.personID != 0 && (len(h.KnownWorks) == 0 || h.both) {
			need = append(need, h.personID)
		}
	}
	works, err := s.Store.KnownWorks(ctx, need, 2)
	if err != nil {
		return nil, err
	}
	for i := range hits {
		ws := works[hits[i].personID]
		if hits[i].both {
			hits[i].KnownWorks = screenAndBook(hits[i].KnownWorks, hits[i].books, ws, lang)
		} else if len(hits[i].KnownWorks) == 0 {
			for _, t := range ws {
				hits[i].KnownWorks = append(hits[i].KnownWorks, t.Text(lang).Title)
			}
		}
		if hits[i].KnownWorks == nil {
			hits[i].KnownWorks = []string{}
		}
	}
	return hits, nil
}

// screenAndBook names a person known from both TMDB and Open Library by one
// of each: the best known movie or series (TMDB's first, else the catalog's)
// and the best known book (Open Library's first, else the catalog's). With
// only one kind known, the two best of what there is.
func screenAndBook(fromTMDB, fromOL []string, catalog []store.Title, lang string) []string {
	var screen, book string
	if len(fromTMDB) > 0 {
		screen = fromTMDB[0]
	}
	if len(fromOL) > 0 {
		book = fromOL[0]
	}
	for _, t := range catalog {
		switch {
		case t.Type == store.TitleTypeBook && book == "":
			book = t.Text(lang).Title
		case t.Type != store.TitleTypeBook && screen == "":
			screen = t.Text(lang).Title
		}
	}
	if screen != "" && book != "" && screen != book {
		return []string{screen, book}
	}
	var out []string
	for _, w := range append(append(append([]string{}, fromTMDB...), fromOL...), titlesOf(catalog, lang)...) {
		if len(out) < 2 && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

func titlesOf(ts []store.Title, lang string) []string {
	out := make([]string, 0, len(ts))
	for _, t := range ts {
		out = append(out, t.Text(lang).Title)
	}
	return out
}

// personNames is a person's name in lang (else in the next language of
// store.TextLangs that has one) and
// their English name when that is another one.
func personNames(names map[string]string, lang string) (name, english string) {
	for _, l := range store.TextLangs(lang) {
		if names[l] != "" {
			name = names[l]
			break
		}
	}
	if en := names["en"]; en != "" && en != name {
		english = en
	}
	return name, english
}

// SearchBooks finds books for a user in the catalog and on Open Library, as
// one list ranked like Search's (Open Library's editions are a book's
// popularity), and the authors whose name Open Library's answer matched. A
// book is found by its title only: a work Open Library found by its author's
// name is left out (its author is in Authors). Open Library's trouble leaves
// the catalog's books.
func (s *Service) SearchBooks(ctx context.Context, accountID int64, query, lang string) (BookResults, error) {
	query = strings.TrimSpace(query)
	res := BookResults{OpenLibrary: SourceOK, Books: []Hit{}, Authors: []Hit{}}
	if query == "" {
		return res, nil
	}
	books, err := s.catalogTitles(ctx, accountID, query, lang, store.TitleTypeBook)
	if err != nil {
		return BookResults{}, err
	}
	var docs []openlibrary.Doc
	switch {
	case s.OpenLibrary == nil:
		res.OpenLibrary = SourceUnavailable
	default:
		docs, err = s.OpenLibrary.Search(ctx, query, searchLimit)
		if err != nil {
			if ctx.Err() != nil {
				return BookResults{}, ctx.Err()
			}
			slog.Warn("search: Open Library not searched", "err", err)
			res.OpenLibrary = SourceFailed
			if errors.Is(err, openlibrary.ErrRateLimited) {
				res.OpenLibrary = SourceBusy
			}
			docs = nil
		}
	}
	at := map[string]int{}
	for i, b := range books {
		at[b.PublicID] = i
	}
	var fresh []Hit
	var freshIDs []int
	var authors []olAuthor
	authorAt := map[int]int{}
	for _, d := range docs {
		for _, a := range d.Authors() {
			if a.Name == "" || MatchOf(query, a.Name) == MatchNone {
				continue
			}
			i, ok := authorAt[a.ID]
			if !ok {
				i = len(authors)
				authorAt[a.ID] = i
				authors = append(authors, olAuthor{id: a.ID, name: a.Name})
			}
			if len(authors[i].works) < 2 {
				authors[i].works = append(authors[i].works, d.Title)
			}
			authors[i].popularity = max(authors[i].popularity, float64(d.EditionCount))
		}
		match := MatchOf(query, d.Title)
		if match == MatchNone {
			continue // found by its author's name, not its title
		}
		pid, ok := publicid.For(publicid.OpenLibraryWork, d.ID)
		if !ok {
			continue
		}
		if i, ok := at[pid]; ok {
			if i >= 0 { // -1: already among the fresh ones (a work can come twice)
				books[i].popularity = max(books[i].popularity, float64(d.EditionCount))
			}
			continue
		}
		at[pid] = -1
		names := d.AuthorNames
		if names == nil {
			names = []string{}
		}
		fresh = append(fresh, Hit{Type: store.TitleTypeBook, PublicID: pid, Title: d.Title, OriginalTitle: d.Title,
			Year: validYear(d.FirstPublishYear), ImagePath: images.CoverPath(d.CoverID), Authors: names, Match: match,
			popularity: float64(d.EditionCount)})
		freshIDs = append(freshIDs, d.ID)
	}
	known, err := s.Store.LookupOpenLibrary(ctx, accountID, freshIDs)
	if err != nil {
		return BookResults{}, err
	}
	for i := range fresh {
		fresh[i].Entry = known[freshIDs[i]].Entry
	}
	books = append(books, fresh...)
	slices.SortStableFunc(books, compareHits)
	if len(books) > SearchTabLimit {
		books = books[:SearchTabLimit]
	}
	res.Books = append(res.Books, books...)
	if len(authors) > 0 {
		people, err := s.mergePeople(ctx, query, lang, nil, nil, authors, nil)
		if err != nil {
			return BookResults{}, err
		}
		slices.SortStableFunc(people, compareHits)
		if len(people) > SearchTabLimit {
			people = people[:SearchTabLimit]
		}
		res.Authors = append(res.Authors, people...)
	}
	return res, nil
}

// alStaff is a person AniList's search found by their name, with the manga
// they are known for.
type alStaff struct {
	id         int
	names      []string // the name to show first, then the original
	photo      string
	works      []string
	popularity float64
}

// MangaResults is the answer of SearchManga.
type MangaResults struct {
	AniList string // SourceOK, SourceBusy, SourceFailed or SourceUnavailable
	Manga   []Hit
	People  []Hit // people AniList found by their name, who made manga
}

// SearchManga finds manga for a user in the catalog and on AniList, as one
// list ranked like Search's (AniList's popularity is a manga's), and the
// people AniList found by their name. A manga is found by its names only:
// AniList's search looks at nothing else. AniList's trouble leaves the
// catalog's manga.
func (s *Service) SearchManga(ctx context.Context, accountID int64, query, lang string) (MangaResults, error) {
	query = strings.TrimSpace(query)
	res := MangaResults{AniList: SourceOK, Manga: []Hit{}, People: []Hit{}}
	if query == "" {
		return res, nil
	}
	manga, err := s.catalogTitles(ctx, accountID, query, lang, store.TitleTypeManga)
	if err != nil {
		return MangaResults{}, err
	}
	var found anilist.SearchResult
	switch {
	case s.AniList == nil:
		res.AniList = SourceUnavailable
	default:
		found, err = s.AniList.Search(ctx, query, searchLimit)
		if err != nil {
			if ctx.Err() != nil {
				return MangaResults{}, ctx.Err()
			}
			slog.Warn("search: AniList not searched", "err", err)
			res.AniList = SourceFailed
			if errors.Is(err, anilist.ErrRateLimited) {
				res.AniList = SourceBusy
			}
			found = anilist.SearchResult{}
		}
	}
	at := map[string]int{}
	for i, m := range manga {
		at[m.PublicID] = i
	}
	var fresh []Hit
	var freshIDs []int
	for _, m := range found.Manga {
		pid, ok := publicid.For(publicid.AniListManga, m.ID)
		if !ok {
			continue
		}
		if i, ok := at[pid]; ok {
			if i >= 0 {
				manga[i].popularity = max(manga[i].popularity, float64(m.Popularity))
			}
			continue
		}
		at[pid] = -1
		info := store.MangaInfo{Romaji: strings.TrimSpace(m.Title.Romaji), English: strings.TrimSpace(m.Title.English),
			Native: strings.TrimSpace(m.Title.Native)}
		makers := []string{}
		for _, c := range creatorsOf(m.Staff.Edges) {
			makers = append(makers, c.Name)
		}
		match := MatchOf(query, info.Romaji, info.English, info.Native)
		fresh = append(fresh, Hit{Type: store.TitleTypeManga, PublicID: pid, Title: MangaTitle(info),
			OriginalTitle: cmpOr(info.Native, info.Romaji, info.English), Year: validYear(m.StartDate.Year),
			ImagePath: images.AniListCoverPath(m.Cover.ExtraLarge), Authors: makers, Match: match, popularity: float64(m.Popularity)})
		freshIDs = append(freshIDs, m.ID)
	}
	known, err := s.Store.LookupAniList(ctx, accountID, freshIDs)
	if err != nil {
		return MangaResults{}, err
	}
	for i := range fresh {
		fresh[i].Entry = known[freshIDs[i]].Entry
	}
	manga = append(manga, fresh...)
	slices.SortStableFunc(manga, compareHits)
	if len(manga) > SearchTabLimit {
		manga = manga[:SearchTabLimit]
	}
	res.Manga = append(res.Manga, manga...)
	var staff []alStaff
	for _, p := range found.People {
		names := []string{}
		for _, n := range []string{p.Name.Full, p.Name.Native} {
			if n = strings.TrimSpace(n); n != "" {
				names = append(names, n)
			}
		}
		if len(names) == 0 || MatchOf(query, names...) == MatchNone {
			continue
		}
		works := []string{}
		for _, e := range p.Manga.Edges {
			title := cmpOr(strings.TrimSpace(e.Media.Title.English), strings.TrimSpace(e.Media.Title.Romaji), strings.TrimSpace(e.Media.Title.Native))
			if len(works) < 2 && title != "" && !slices.Contains(works, title) {
				works = append(works, title)
			}
		}
		staff = append(staff, alStaff{id: p.ID, names: names, photo: images.AniListStaffPath(p.Image.Large), works: works,
			popularity: float64(p.Favourites)})
	}
	if len(staff) > 0 {
		people, err := s.mergePeople(ctx, query, lang, nil, nil, nil, staff)
		if err != nil {
			return MangaResults{}, err
		}
		slices.SortStableFunc(people, compareHits)
		if len(people) > SearchTabLimit {
			people = people[:SearchTabLimit]
		}
		res.People = append(res.People, people...)
	}
	return res, nil
}
