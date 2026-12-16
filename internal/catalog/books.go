package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"framepage/internal/images"
	"framepage/internal/openlibrary"
	"framepage/internal/publicid"
	"framepage/internal/store"
	"framepage/internal/tmdb"
)

// OpenLibrary is what the service needs from Open Library (*openlibrary.Client).
type OpenLibrary interface {
	Search(ctx context.Context, query string, limit int) ([]openlibrary.Doc, error)
	SearchWork(ctx context.Context, id int) (openlibrary.Doc, error)
	Work(ctx context.Context, id int) (openlibrary.Work, error)
	Author(ctx context.Context, id int) (openlibrary.Author, error)
	AuthorWorks(ctx context.Context, authorID, limit int) ([]openlibrary.Doc, error)
}

// BookStatuses are the statuses a book can have in a library: the same codes
// as a series', which clients name for reading (watching is "Reading",
// completed "Read").
var BookStatuses = SeriesStatuses

// How much of Open Library a book and an author bring.
const (
	searchLimit       = 20
	maxAuthorsPerBook = 10
	authorBooksLimit  = 100
	maxSubjectsShown  = 10
)

// BookHit is a book of Open Library's search, marked if it is in the catalog.
type BookHit struct {
	PublicID  string // known without the catalog: it encodes the work's number
	Title     string
	Authors   []string
	Year      *int
	CoverPath string              // "/olcover-123.jpg" or ""
	Entry     *store.LibraryEntry // the user's library entry, nil if not in their library
}

// SearchOpenLibrary searches Open Library for books, the best matches first.
func (s *Service) SearchOpenLibrary(ctx context.Context, accountID int64, query string) ([]BookHit, error) {
	if s.OpenLibrary == nil {
		return nil, openlibrary.ErrUnavailable
	}
	docs, err := s.OpenLibrary.Search(ctx, query, searchLimit)
	if err != nil {
		return nil, err
	}
	ids := make([]int, 0, len(docs))
	for _, d := range docs {
		ids = append(ids, d.ID)
	}
	known, err := s.Store.LookupOpenLibrary(ctx, accountID, ids)
	if err != nil {
		return nil, err
	}
	hits := make([]BookHit, 0, len(docs))
	for _, d := range docs {
		pid, ok := publicid.For(publicid.OpenLibraryWork, d.ID)
		if !ok {
			continue
		}
		hits = append(hits, BookHit{PublicID: pid, Title: d.Title, Authors: d.AuthorNames, Year: validYear(d.FirstPublishYear),
			CoverPath: images.CoverPath(d.CoverID), Entry: known[d.ID].Entry})
	}
	return hits, nil
}

// BookPage is what a book's page shows.
type BookPage struct {
	Title    store.Title
	Entry    *store.LibraryEntry // the user's library entry, nil if not in their library
	Subjects []string            // the subjects worth showing (ShownSubjects)
	Authors  []store.CreditRow   // in Open Library's order
}

// Book returns a book by its public id, for its page. A book the catalog
// lacks is imported from Open Library first, the only time this waits on Open
// Library. A malformed id, or one of another kind, is ErrNotFound.
func (s *Service) Book(ctx context.Context, accountID int64, publicID string) (BookPage, error) {
	t, err := s.bookOrImport(ctx, publicID)
	if err != nil {
		return BookPage{}, err
	}
	p := BookPage{Title: t}
	info, err := s.Store.BookInfoOf(ctx, t.ID)
	if err != nil {
		return BookPage{}, err
	}
	p.Subjects = ShownSubjects(info.Subjects)
	credits, err := s.Store.CreditsOf(ctx, t.ID)
	if err != nil {
		return BookPage{}, err
	}
	for _, c := range credits {
		if c.Job == store.AuthorJob {
			p.Authors = append(p.Authors, c)
		}
	}
	e, err := s.Store.LibraryEntryFor(ctx, accountID, t.ID)
	switch {
	case err == nil:
		p.Entry = &e
	case !errors.Is(err, store.ErrNotFound):
		return BookPage{}, err
	}
	return p, nil
}

// bookOrImport loads a book from the catalog by its public id, or imports it
// from Open Library when the id is a work's.
func (s *Service) bookOrImport(ctx context.Context, publicID string) (store.Title, error) {
	t, err := s.Store.TitleByPublicID(ctx, publicID)
	if err == nil && t.Type != store.TitleTypeBook {
		return store.Title{}, ErrNotFound
	}
	if err == nil {
		s.refreshSoon(t)
	}
	if !errors.Is(err, store.ErrNotFound) {
		return t, err
	}
	k, olID, ok := publicid.Parse(publicID)
	if !ok || k != publicid.OpenLibraryWork {
		return store.Title{}, ErrNotFound
	}
	// The shared import must not fail because the first caller went away.
	ctx = context.WithoutCancel(ctx)
	v, err, _ := s.imports.Do("ol/"+strconv.Itoa(olID), func() (any, error) {
		// A caller that missed the book just before another import saved it.
		if t, err := s.Store.TitleByOpenLibrary(ctx, olID); !errors.Is(err, store.ErrNotFound) {
			return t, err
		}
		return s.importBook(ctx, olID)
	})
	if err != nil {
		return store.Title{}, err
	}
	return v.(store.Title), nil
}

// importBook fetches a book from Open Library (the work; its year, cover and
// authors' names from the search index) and saves it: two requests, so the
// first open of a book doesn't wait for a request per author. The authors'
// records (photo, Wikidata and IMDb ids, which may make an author one with a
// person from TMDB) come after it, in the background (fillAuthors). A work
// Open Library merged into another is saved as that one.
func (s *Service) importBook(ctx context.Context, olID int) (store.Title, error) {
	t, err := s.fetchBook(ctx, olID, false)
	if err != nil {
		return store.Title{}, err
	}
	saved, err := s.Store.SaveBook(ctx, t, s.Now())
	if err != nil {
		return store.Title{}, err
	}
	ids := make([]int, 0, len(t.Book.Authors))
	for _, a := range t.Book.Authors {
		ids = append(ids, a.OpenLibraryID)
	}
	s.Go(func(ctx context.Context) { s.fillAuthors(ctx, ids) })
	return saved, nil
}

// fillAuthors fetches the records of a book's authors the catalog has only by
// name, as background work of Open Library (it waits for the turns nobody
// else needs), and saves them. An author who can't be fetched now keeps their
// name; the book's refresh or the author's page brings the rest.
func (s *Service) fillAuthors(ctx context.Context, olIDs []int) {
	ids, err := s.Store.AuthorsWithoutRecord(ctx, olIDs)
	if err != nil {
		slog.Warn("authors' records not fetched", "err", err)
		return
	}
	ctx = openlibrary.Background(ctx)
	for _, id := range ids {
		a, err := s.OpenLibrary.Author(ctx, id)
		if errors.Is(err, openlibrary.ErrNotFound) {
			continue
		}
		if err != nil {
			slog.Warn("an author's record not fetched", "author", id, "err", err)
			return
		}
		in := authorInput(a)
		in.OpenLibraryID = id // the number the book saved, also when Open Library merged the author into another
		// TMDB's person with the same Wikidata or IMDb id is the same one: tied
		// now, so search shows one person before anyone opens the page.
		tmdbID := s.findOnTMDB(ctx, a.Wikidata, a.IMDb)
		if err := s.Store.UpdateAuthor(ctx, in, tmdbID, s.Now()); err != nil {
			slog.Warn("an author's record not saved", "author", id, "err", err)
			return
		}
	}
}

// refreshBook fetches a book in the catalog again and saves it. A work Open
// Library merged into another one since is saved in its own row with the
// other one's data: the book keeps its id and its users' entries.
func (s *Service) refreshBook(ctx context.Context, olID int) (store.Title, error) {
	t, err := s.fetchBook(ctx, olID, true)
	if err != nil {
		return store.Title{}, err
	}
	t.OpenLibraryID = olID
	return s.Store.SaveBook(ctx, t, s.Now())
}

// fetchBook reads a book from Open Library as the catalog stores it. With
// records, each author's record is fetched too (the refresh, in the
// background); without, the authors come with the names the search index
// gives, and only an author it doesn't name is fetched.
func (s *Service) fetchBook(ctx context.Context, olID int, records bool) (store.Title, error) {
	if s.OpenLibrary == nil {
		return store.Title{}, openlibrary.ErrUnavailable
	}
	w, err := s.OpenLibrary.Work(ctx, olID)
	if errors.Is(err, openlibrary.ErrNotFound) {
		return store.Title{}, ErrNotFound
	}
	if err != nil {
		return store.Title{}, err
	}
	// The year of the first publication and the main cover are the search
	// index's: the work's own date is often an edition's.
	doc, err := s.OpenLibrary.SearchWork(ctx, w.ID)
	if err != nil && !errors.Is(err, openlibrary.ErrNotFound) {
		return store.Title{}, err
	}
	named := map[int]string{}
	if !records {
		for _, a := range doc.Authors() {
			if a.Name != "" {
				named[a.ID] = a.Name
			}
		}
	}
	authors := make([]store.AuthorInput, 0, len(w.AuthorIDs))
	for _, id := range w.AuthorIDs {
		if len(authors) == maxAuthorsPerBook {
			break
		}
		if name, ok := named[id]; ok {
			authors = append(authors, store.AuthorInput{OpenLibraryID: id, Name: name})
			continue
		}
		a, err := s.OpenLibrary.Author(ctx, id)
		if errors.Is(err, openlibrary.ErrNotFound) {
			continue // a dangling author: the book goes without them
		}
		if err != nil {
			return store.Title{}, err
		}
		authors = append(authors, authorInput(a))
	}
	cover := doc.CoverID
	if cover <= 0 && len(w.Covers) > 0 {
		cover = w.Covers[0]
	}
	now := s.Now()
	year := validYear(doc.FirstPublishYear)
	t := store.Title{
		Type: store.TitleTypeBook, OpenLibraryID: w.ID, OriginalTitle: w.Title, Year: year,
		PosterPath: images.CoverPath(cover),
		Texts: map[string]store.TitleText{
			"en": {Title: w.Title, Overview: CleanDescription(w.Description), PosterPath: images.CoverPath(cover)},
		},
		Book:         &store.BookInput{Subjects: w.Subjects, Authors: authors},
		RefreshDueAt: now.Add(BookRefreshInterval(year, now)),
	}
	return t, nil
}

func authorInput(a openlibrary.Author) store.AuthorInput {
	in := store.AuthorInput{OpenLibraryID: a.ID, Name: a.Name, Wikidata: a.Wikidata, IMDb: a.IMDb}
	if len(a.Photos) > 0 {
		in.PhotoPath = images.PhotoPath(a.Photos[0])
	}
	return in
}

// BookRefreshInterval is how long a book stays as it is before the catalog
// refresh fetches it again: a book first published this year or the last
// gets its covers, descriptions and subjects filled in by Open Library's
// editors, so in a week; any other in a month.
func BookRefreshInterval(year *int, now time.Time) time.Duration {
	if year != nil && *year >= now.Year()-1 {
		return 7 * 24 * time.Hour
	}
	return 30 * 24 * time.Hour
}

// validYear drops years no book has (Open Library has some, like 0 or 9999).
func validYear(y *int) *int {
	if y == nil || *y < 1 || *y > time.Now().Year()+5 {
		return nil
	}
	v := *y
	return &v
}

// descriptionTail is what Open Library's editors put below a description: a
// rule and the collections the work is also in, links in Markdown.
var descriptionTail = regexp.MustCompile(`(?m)^\s*-{3,}\s*$`)

// CleanDescription is a work's description without the tail of links below
// a rule, with plain line breaks.
func CleanDescription(d string) string {
	d = strings.ReplaceAll(d, "\r\n", "\n")
	if loc := descriptionTail.FindStringIndex(d); loc != nil {
		d = d[:loc[0]]
	}
	return strings.TrimSpace(d)
}

// noiseSubjects are subjects (lower case) about the record or a list, not the book.
var noiseSubjects = []string{"accessible book", "protected daisy", "in library", "lending library", "large type books",
	"new york times bestseller", "new york times reviewed", "overdrive", "open library staff picks", "internet archive wishlist",
	"long now manual for civilization", "reading level-grade 7", "fiction, general"}

// ShownSubjects picks the subjects worth showing on a book's page: Open
// Library's own order, without the ones that describe the record or a list
// (marked "nyt:…", "genre:…", BISAC's "FICTION / Horror", lists with commas),
// without repeats, at most ten, each starting with a capital letter.
func ShownSubjects(subjects []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, s := range subjects {
		s = strings.TrimSpace(s)
		low := strings.ToLower(s)
		if s == "" || strings.ContainsAny(s, ":,") || strings.Contains(s, " / ") || slices.Contains(noiseSubjects, low) || seen[low] {
			continue
		}
		seen[low] = true
		r := []rune(s)
		out = append(out, strings.ToUpper(string(r[0]))+string(r[1:]))
		if len(out) == maxSubjectsShown {
			break
		}
	}
	return out
}

// importAuthor fetches an author's record and books from Open Library and
// stores them. An author who isn't tied to a person from TMDB yet is looked
// up there by their Wikidata or IMDb id (when the server has a TMDB key): if
// TMDB has them, they are one person, and the page shows their movies too.
//
// It returns the author's number on Open Library, which is another one than
// olID when Open Library merged that author into another.
func (s *Service) importAuthor(ctx context.Context, olID int, tmdbKnown bool) (int, error) {
	if s.OpenLibrary == nil {
		return 0, openlibrary.ErrUnavailable
	}
	a, err := s.OpenLibrary.Author(ctx, olID)
	if errors.Is(err, openlibrary.ErrNotFound) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	docs, err := s.OpenLibrary.AuthorWorks(ctx, a.ID, authorBooksLimit)
	if err != nil {
		return 0, err
	}
	d := store.AuthorDetails{AuthorInput: authorInput(a), Bio: CleanDescription(a.Bio),
		Birthday: OpenLibraryDate(a.BirthDate), Deathday: OpenLibraryDate(a.DeathDate), Books: []store.PersonBook{}}
	for _, doc := range docs {
		d.Books = append(d.Books, store.PersonBook{OpenLibraryID: doc.ID, Title: doc.Title, Year: validYear(doc.FirstPublishYear),
			CoverPath: images.CoverPath(doc.CoverID)})
	}
	if !tmdbKnown {
		d.TMDBID = s.findOnTMDB(ctx, a.Wikidata, a.IMDb)
	}
	_, err = s.Store.SaveAuthor(ctx, d, s.Now())
	return a.ID, err
}

// findOnTMDB is the TMDB id of the person with the Wikidata or IMDb id; 0
// when TMDB has none or can't be asked (no key, TMDB in trouble: the author's
// page doesn't wait for that, and the two are tied later when the person's
// page from TMDB is opened).
func (s *Service) findOnTMDB(ctx context.Context, wikidata, imdb string) int {
	if s.TMDB == nil || (wikidata == "" && imdb == "") {
		return 0
	}
	key, err := s.key(ctx)
	if err != nil {
		return 0
	}
	found := 0
	for _, q := range []struct{ source, id string }{{tmdb.SourceWikidata, wikidata}, {tmdb.SourceIMDb, imdb}} {
		if q.id == "" {
			continue
		}
		f, err := s.TMDB.Find(ctx, key, q.source, q.id, "en")
		if err != nil {
			slog.Warn("TMDB not asked about an author", "source", q.source, "err", err)
			return 0
		}
		if len(f.People) > 1 {
			return 0 // two people for one id: better two pages than one page of two
		}
		if len(f.People) == 1 {
			if found != 0 && found != f.People[0] {
				return 0
			}
			found = f.People[0]
		}
	}
	return found
}

var monthNames = map[string]time.Month{}

func init() {
	for m := time.January; m <= time.December; m++ {
		monthNames[strings.ToLower(m.String())] = m
		monthNames[strings.ToLower(m.String()[:3])] = m
	}
}

var (
	dayMonthYear = regexp.MustCompile(`^(\d{1,2})\s+([A-Za-z]+)\.?,?\s+(\d{4})$`)
	monthDayYear = regexp.MustCompile(`^([A-Za-z]+)\.?\s+(\d{1,2}),?\s+(\d{4})$`)
	isoDate      = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})$`)
)

// OpenLibraryDate reads a birth or death date as Open Library's editors write
// it ("21 September 1947", "September 21, 1947", "1947-09-21") as YYYY-MM-DD;
// "" for one it can't read or that has no day ("1947").
func OpenLibraryDate(s string) string {
	s = strings.TrimSpace(s)
	var y, d int
	var m time.Month
	switch {
	case isoDate.MatchString(s):
		p := isoDate.FindStringSubmatch(s)
		y, _ = strconv.Atoi(p[1])
		mi, _ := strconv.Atoi(p[2])
		m = time.Month(mi)
		d, _ = strconv.Atoi(p[3])
	case dayMonthYear.MatchString(s):
		p := dayMonthYear.FindStringSubmatch(s)
		d, _ = strconv.Atoi(p[1])
		m = monthNames[strings.ToLower(p[2])]
		y, _ = strconv.Atoi(p[3])
	case monthDayYear.MatchString(s):
		p := monthDayYear.FindStringSubmatch(s)
		m = monthNames[strings.ToLower(p[1])]
		d, _ = strconv.Atoi(p[2])
		y, _ = strconv.Atoi(p[3])
	default:
		return ""
	}
	if m == 0 {
		return ""
	}
	t := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	if t.Day() != d || t.Month() != m {
		return "" // 31 February
	}
	return fmt.Sprintf("%04d-%02d-%02d", y, int(m), d)
}

// BookItem is a book on a person's page: from the author's books on Open
// Library and the catalog's books with them as an author. It may not be in
// the catalog: its public id encodes the work's number, so opening it
// imports it.
type BookItem struct {
	PublicID  string
	Title     string
	Year      *int
	CoverPath string
	Entry     *store.LibraryEntry // the user's library entry, nil if not in their library
}

// personBooks lists a person's books: the snapshot of Open Library's list and
// the catalog's books they are an author of, newest first (no year last).
func (s *Service) personBooks(ctx context.Context, accountID int64, p store.Person) ([]BookItem, error) {
	catalogBooks, err := s.Store.PersonCatalogBooks(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	all := append(slices.Clone(p.Books), catalogBooks...)
	ids := make([]int, 0, len(all))
	seen := map[int]bool{}
	var books []store.PersonBook
	for _, b := range all {
		if seen[b.OpenLibraryID] {
			continue
		}
		seen[b.OpenLibraryID] = true
		ids = append(ids, b.OpenLibraryID)
		books = append(books, b)
	}
	known, err := s.Store.LookupOpenLibrary(ctx, accountID, ids)
	if err != nil {
		return nil, err
	}
	out := []BookItem{}
	for _, b := range books {
		pid, ok := publicid.For(publicid.OpenLibraryWork, b.OpenLibraryID)
		if !ok {
			continue
		}
		out = append(out, BookItem{PublicID: pid, Title: b.Title, Year: b.Year, CoverPath: b.CoverPath, Entry: known[b.OpenLibraryID].Entry})
	}
	slices.SortStableFunc(out, func(a, b BookItem) int { return nilLast(a.Year, b.Year) })
	return out, nil
}

// AuthorsIn are the book's authors as its page shows them, names in lang.
func (p BookPage) AuthorsIn(lang string) []Person {
	out := make([]Person, 0, len(p.Authors))
	for _, a := range p.Authors {
		out = append(out, personOf(a, lang))
	}
	return out
}

// NamesIn picks each name in lang (else in the next language of store.TextLangs).
func NamesIn(names []map[string]string, lang string) []string {
	out := make([]string, 0, len(names))
	for _, n := range names {
		if v := pick(n, lang); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// BookAuthorNames are the authors' names of books in the catalog (by title
// id) in lang, in Open Library's order: for lists that show books without
// their pages, like search results.
func (s *Service) BookAuthorNames(ctx context.Context, titleIDs []int64, lang string) (map[int64][]string, error) {
	all, err := s.Store.BookAuthors(ctx, titleIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]string, len(all))
	for id, names := range all {
		out[id] = NamesIn(names, lang)
	}
	return out, nil
}
