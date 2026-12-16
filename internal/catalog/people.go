package catalog

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strconv"
	"strings"

	"framepage/internal/publicid"
	"framepage/internal/store"
	"framepage/internal/tmdb"
)

// PersonPage is a person's page in one language: the person, their texts and
// the filmography grouped by job, with the user's own status on the titles.
type PersonPage struct {
	Person       store.Person
	Name         string
	OriginalName string // the English spelling when the shown name differs, else ""
	Biography    string // "" when there is none
	Groups       []FilmographyGroup
	Books        []BookItem  // an author's books, newest first; empty for a person who wrote none
	MyTotal      int         // the person's titles in the user's library
	MyCompleted  int         // of them, completed
	MyBooks      int         // of MyTotal, the person's books
	MyBooksDone  int         // of them, completed (read)
	Manga        []MangaItem // a person's manga, newest first; empty for a person who made none
	MyManga      int         // of MyTotal, the person's manga
	MyMangaDone  int         // of them, completed (read)
}

// FilmographyTitle is a movie or a series of a filmography. It may not be in
// the catalog: its public id is made from the TMDB id, so opening it imports it.
type FilmographyTitle struct {
	Type          string // store.TitleTypeMovie or store.TitleTypeSeries
	PublicID      string
	Title         string
	OriginalTitle string
	Year          *int
	PosterPath    string
	Entry         *store.LibraryEntry // the user's library entry, nil if not in their library (or not in the catalog)
}

// FilmographyItem is a title in a group, with the character (acting) or all the
// person's jobs on it in that group (crew). A series also has how many of its
// episodes the person is in (TMDB's count) and, for an actor of a series in
// the catalog, in how many of its seasons.
type FilmographyItem struct {
	Title     FilmographyTitle
	Character string
	Jobs      []string
	Episodes  *int
	Seasons   *int
}

// FilmographyGroup is what a person did, with their titles, newest first.
type FilmographyGroup struct {
	Job        string // "Actor", a key job's first name ("Screenplay") or TMDB's job name
	Department string
	Items      []FilmographyItem
}

// Person returns a person by their public id for their page. A person whose
// details the catalog doesn't have yet (not known at all, or known only from a
// movie's credits or a book) is imported first, from TMDB and, for an author,
// from Open Library, the only time this waits on them, like a movie's first
// open. A malformed id is ErrNotFound.
func (s *Service) Person(ctx context.Context, accountID int64, publicID, lang string) (PersonPage, error) {
	p, err := s.personOrImport(ctx, publicID)
	if err != nil {
		return PersonPage{}, err
	}
	items := p.Filmography[lang]
	if items == nil {
		for _, l := range store.TextLangs("en") {
			if items = p.Filmography[l]; items != nil {
				break
			}
		}
	}
	ids := map[string][]int{}
	seen := map[titleKey]bool{}
	for _, it := range items {
		k := keyOf(it)
		if !seen[k] {
			seen[k] = true
			ids[k.typ] = append(ids[k.typ], k.tmdbID)
		}
	}
	// One query per type for every title of the filmography.
	known := map[titleKey]store.KnownTMDB{}
	for _, typ := range []string{store.TitleTypeMovie, store.TitleTypeSeries} {
		got, err := s.Store.LookupTMDB(ctx, accountID, typ, ids[typ])
		if err != nil {
			return PersonPage{}, err
		}
		for id, k := range got {
			known[titleKey{typ, id}] = k
		}
	}
	seasons, err := s.Store.PersonSeasons(ctx, p.ID)
	if err != nil {
		return PersonPage{}, err
	}
	books, err := s.personBooks(ctx, accountID, p)
	if err != nil {
		return PersonPage{}, err
	}
	manga, err := s.personManga(ctx, accountID, p)
	if err != nil {
		return PersonPage{}, err
	}
	page := PersonPage{
		Person:    p,
		Name:      pickText(p.Texts, lang, func(t store.PersonText) string { return t.Name }),
		Biography: pickText(p.Texts, lang, func(t store.PersonText) string { return t.Biography }),
		Groups:    groupFilmography(items, known, seasons),
		Books:     books,
		Manga:     manga,
	}
	if en := p.Texts["en"].Name; lang != "en" && en != "" && en != page.Name {
		page.OriginalName = en
	}
	mine := func(e *store.LibraryEntry) {
		if e != nil {
			page.MyTotal++
			if e.Status == store.StatusCompleted {
				page.MyCompleted++
			}
		}
	}
	for id := range seen {
		mine(known[id].Entry)
	}
	for _, b := range books {
		mine(b.Entry)
		if b.Entry != nil {
			page.MyBooks++
			if b.Entry.Status == store.StatusCompleted {
				page.MyBooksDone++
			}
		}
	}
	for _, m := range manga {
		mine(m.Entry)
		if m.Entry != nil {
			page.MyManga++
			if m.Entry.Status == store.StatusCompleted {
				page.MyMangaDone++
			}
		}
	}
	return page, nil
}

// pickText returns the non-empty text in lang, else in the next language of
// store.TextLangs that has one.
func pickText(texts map[string]store.PersonText, lang string, field func(store.PersonText) string) string {
	for _, l := range store.TextLangs(lang) {
		if v := field(texts[l]); v != "" {
			return v
		}
	}
	return ""
}

// personOrImport loads a person with their details from the catalog, or
// imports what is missing (one import of a person at a time): TMDB's details
// of a person from TMDB, Open Library's record and books of an author. A
// person who is both gets both; an author's import may find them on TMDB.
func (s *Service) personOrImport(ctx context.Context, publicID string) (store.Person, error) {
	k, sourceID, ok := publicid.Parse(publicID)
	if !ok || (k != publicid.TMDBPerson && k != publicid.OpenLibraryAuthor && k != publicid.AniListStaff) {
		return store.Person{}, ErrNotFound
	}
	p, err := s.Store.PersonByPublicID(ctx, publicID)
	if err == nil && personComplete(p) {
		return p, nil
	}
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return store.Person{}, err
	}
	// The shared import must not fail because the first caller went away.
	ctx = context.WithoutCancel(ctx)
	v, err, _ := s.personImports.Do(publicID, func() (any, error) {
		// Each step brings one part: the source of the id, then the other
		// one the person turns out to have.
		for step := 0; ; step++ {
			p, err := s.Store.PersonByPublicID(ctx, publicID)
			switch {
			case err != nil && !errors.Is(err, store.ErrNotFound):
				return store.Person{}, err
			case err == nil && personComplete(p):
				return p, nil
			case step == 3:
				return store.Person{}, fmt.Errorf("person %s: still incomplete after importing", publicID)
			case errors.Is(err, store.ErrNotFound) && k == publicid.TMDBPerson:
				err = s.importPerson(ctx, sourceID)
			case errors.Is(err, store.ErrNotFound) && k == publicid.AniListStaff:
				err = s.importStaff(ctx, sourceID)
			case p.AniListID != 0 && p.MangaAt == nil:
				// A maker of manga is only ever from AniList (it gives no other
				// ids to tie them to another source).
				err = s.importStaff(ctx, p.AniListID)
			case errors.Is(err, store.ErrNotFound):
				var saved int
				saved, err = s.importAuthor(ctx, sourceID, false)
				if err == nil && saved != sourceID {
					// Open Library merged the author into another one: the
					// page is that one's (the id asked for isn't stored, and
					// the catalog never links to it).
					if publicID, ok = publicid.For(publicid.OpenLibraryAuthor, saved); !ok {
						return store.Person{}, ErrNotFound
					}
				}
			case p.OpenLibraryID != 0 && p.BooksAt == nil:
				_, err = s.importAuthor(ctx, p.OpenLibraryID, p.TMDBID != 0)
				if err != nil && p.DetailsAt != nil {
					// A person whose books can't come now (Open Library in
					// trouble) still has a page: their movies and series.
					slog.Warn("a person's books not imported", "person", publicID, "err", err)
					return p, nil
				}
			default:
				err = s.importPerson(ctx, p.TMDBID)
				if err != nil && p.BooksAt != nil {
					// An author whose page from TMDB can't come now (no key,
					// TMDB in trouble) still has a page: their books.
					slog.Warn("an author's movies not imported", "person", publicID, "err", err)
					return p, nil
				}
			}
			if err != nil {
				return store.Person{}, err
			}
		}
	})
	if err != nil {
		return store.Person{}, err
	}
	return v.(store.Person), nil
}

// personComplete: everything the person's page shows is in the catalog.
func personComplete(p store.Person) bool {
	return (p.TMDBID == 0 || p.DetailsAt != nil) && (p.OpenLibraryID == 0 || p.BooksAt != nil) && (p.AniListID == 0 || p.MangaAt != nil)
}

// importPerson fetches a person from TMDB in every language and stores their
// details, texts and filmography.
func (s *Service) importPerson(ctx context.Context, tmdbID int) error {
	key, err := s.key(ctx)
	if err != nil {
		return err
	}
	d := store.PersonDetails{TMDBID: tmdbID, Texts: map[string]store.PersonText{}, Filmography: map[string][]store.TitleCredit{}}
	for i, lang := range Languages {
		p, err := s.TMDB.Person(ctx, key, tmdbID, lang)
		if errors.Is(err, tmdb.ErrNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if p.ID != tmdbID {
			return fmt.Errorf("tmdb answered for person %d (%s) with id %d: %w %w", tmdbID, lang, p.ID, errWrongAnswer, tmdb.ErrUnavailable)
		}
		// Language-neutral facts come from the English answer, else the first.
		if lang == "en" || i == 0 {
			d.ProfilePath, d.KnownFor, d.Birthday, d.Deathday = p.ProfilePath, p.KnownFor, p.Birthday, p.Deathday
			d.PlaceOfBirth, d.IMDbID, d.WikidataID = p.PlaceOfBirth, p.IMDbID, p.ExternalIDs.WikidataID
		}
		d.Texts[lang] = store.PersonText{Name: p.Name, Biography: strings.TrimSpace(p.Biography)}
		d.Filmography[lang] = titleCredits(p)
	}
	return s.Store.SavePerson(ctx, d, s.Now())
}

// titleCredits is the movie and series credits of a person's answer as
// stored.
func titleCredits(p tmdb.Person) []store.TitleCredit {
	out := []store.TitleCredit{}
	title := func(m tmdb.PersonTitle) (store.TitleCredit, bool) {
		f := store.TitleCredit{TMDBID: m.ID, Title: m.Title, OriginalTitle: m.OriginalTitle, ReleaseDate: m.ReleaseDate, PosterPath: m.PosterPath}
		switch m.MediaType {
		case tmdb.MediaMovie:
			f.Type = store.TitleTypeMovie
		case tmdb.MediaTV:
			f.Type = store.TitleTypeSeries
			n := m.EpisodeCount
			f.Episodes = &n
		default:
			return f, false
		}
		return f, m.ID > 0
	}
	for _, c := range p.CombinedCredits.Cast {
		f, ok := title(c.PersonTitle)
		if !ok {
			continue
		}
		f.Kind, f.Department, f.Job, f.Character = store.CreditCast, store.CastDepartment, store.CastJob, c.Character
		out = append(out, f)
	}
	for _, c := range p.CombinedCredits.Crew {
		f, ok := title(c.PersonTitle)
		if !ok {
			continue
		}
		f.Kind, f.Department, f.Job = store.CreditCrew, c.Department, c.Job
		out = append(out, f)
	}
	return out
}

// titleKey tells the titles of a filmography apart: a movie and a series may
// share a TMDB id.
type titleKey struct {
	typ    string
	tmdbID int
}

// keyOf is a credit's title key; a snapshot from before series were kept
// has no type and lists only movies.
func keyOf(c store.TitleCredit) titleKey {
	if c.Type == "" {
		return titleKey{store.TitleTypeMovie, c.TMDBID}
	}
	return titleKey{c.Type, c.TMDBID}
}

// groupFilmography groups a person's credits: acting first, then the key jobs
// in the table's order (Screenplay and Writer are one group, and so on), then
// every other job by department and name. Inside a group newest first, no date
// last; a title with several jobs of one group is listed once with all of
// them. seasons are an actor's seasons of the catalog's series, by TMDB id.
func groupFilmography(credits []store.TitleCredit, known map[titleKey]store.KnownTMDB, seasons map[int]int) []FilmographyGroup {
	type item struct {
		movie      store.TitleCredit
		characters []string
		jobs       map[string]bool
		episodes   *int
	}
	type group struct {
		FilmographyGroup
		order [3]int // acting 0, key jobs 1 + table group, other jobs 2
		dept  string
		items map[titleKey]*item
		list  []*item
	}
	groups := map[string]*group{}
	var keys []string
	for _, c := range credits {
		var key string
		var order [3]int
		label := c.Job
		switch {
		case c.Kind == store.CreditCast:
			key, label = "cast", store.CastJob
		default:
			if g, _, ok := keyJob(keyJobs, c.Job); ok {
				key, order, label = "key/"+strconv.Itoa(g), [3]int{1, g, 0}, keyJobs[g][0]
			} else {
				key, order = "job/"+c.Department+"/"+c.Job, [3]int{2, departmentRank(c.Department), 0}
			}
		}
		g := groups[key]
		if g == nil {
			g = &group{FilmographyGroup: FilmographyGroup{Job: label, Department: c.Department}, order: order, dept: c.Department, items: map[titleKey]*item{}}
			groups[key] = g
			keys = append(keys, key)
		}
		tk := keyOf(c)
		it := g.items[tk]
		if it == nil {
			it = &item{movie: c, jobs: map[string]bool{}}
			g.items[tk] = it
			g.list = append(g.list, it)
		}
		// TMDB lists a series once per character or job, each with its own
		// count: the item shows the largest, not a sum that counts an
		// episode twice.
		if c.Episodes != nil && (it.episodes == nil || *c.Episodes > *it.episodes) {
			n := *c.Episodes
			it.episodes = &n
		}
		if c.Kind == store.CreditCast {
			if c.Character != "" && !slices.Contains(it.characters, c.Character) {
				it.characters = append(it.characters, c.Character)
			}
		} else {
			it.jobs[c.Job] = true
		}
	}
	slices.SortStableFunc(keys, func(a, b string) int {
		ga, gb := groups[a], groups[b]
		if c := slices.Compare(ga.order[:], gb.order[:]); c != 0 {
			return c
		}
		return cmp.Compare(ga.Job, gb.Job)
	})
	out := make([]FilmographyGroup, 0, len(keys))
	for _, k := range keys {
		g := groups[k]
		// Newest first; no date last; a stable tie-break so the order never jumps.
		sort.SliceStable(g.list, func(i, j int) bool {
			a, b := g.list[i].movie, g.list[j].movie
			if (a.ReleaseDate == "") != (b.ReleaseDate == "") {
				return b.ReleaseDate == ""
			}
			if a.ReleaseDate != b.ReleaseDate {
				return a.ReleaseDate > b.ReleaseDate
			}
			return a.Title < b.Title
		})
		for _, it := range g.list {
			f := it.movie
			tk := keyOf(f)
			kind := publicid.TMDBMovie
			if tk.typ == store.TitleTypeSeries {
				kind = publicid.TMDBSeries
			}
			pid, ok := publicid.For(kind, f.TMDBID)
			if !ok {
				continue // an id out of range can't be opened
			}
			fi := FilmographyItem{
				Title: FilmographyTitle{
					Type: tk.typ, PublicID: pid, Title: f.Title, OriginalTitle: f.OriginalTitle,
					Year: YearOf(f.ReleaseDate), PosterPath: f.PosterPath, Entry: known[tk].Entry,
				},
				Character: strings.Join(it.characters, " / "),
				Episodes:  it.episodes,
			}
			if n, ok := seasons[f.TMDBID]; ok && tk.typ == store.TitleTypeSeries && f.Kind == store.CreditCast {
				fi.Seasons = &n
			}
			for j := range it.jobs {
				fi.Jobs = append(fi.Jobs, j)
			}
			slices.SortFunc(fi.Jobs, func(a, b string) int {
				_, ra, oka := keyJob(keyJobs, a)
				_, rb, okb := keyJob(keyJobs, b)
				switch {
				case oka && okb && ra != rb:
					return cmp.Compare(ra, rb)
				case oka != okb:
					if oka {
						return -1
					}
					return 1
				}
				return cmp.Compare(a, b)
			})
			g.Items = append(g.Items, fi)
		}
		out = append(out, g.FilmographyGroup)
	}
	return out
}

func departmentRank(d string) int {
	if i := slices.Index(departmentOrder, d); i >= 0 {
		return i
	}
	return len(departmentOrder)
}

// ListedPerson is a person in the administrator's list of people.
type ListedPerson struct {
	store.PersonRow
	Name         string // in the language asked for, else English, else another language (store.TextLangs)
	OriginalName string // the English spelling when the shown name differs, else ""
}

// PeoplePage is one page of the whole people catalog, newest first, for the
// administrator: total people matching query, and how many people overall
// have their page loaded.
func (s *Service) PeoplePage(ctx context.Context, query, lang string, offset, limit int) (people []ListedPerson, total, loaded int, err error) {
	rows, total, loaded, err := s.Store.PeoplePage(ctx, query, offset, limit)
	if err != nil {
		return nil, 0, 0, err
	}
	for _, r := range rows {
		texts := make(map[string]store.PersonText, len(r.Names))
		for l, n := range r.Names {
			texts[l] = store.PersonText{Name: n}
		}
		lp := ListedPerson{PersonRow: r, Name: pickText(texts, lang, func(t store.PersonText) string { return t.Name })}
		if en := r.Names["en"]; lang != "en" && en != "" && en != lp.Name {
			lp.OriginalName = en
		}
		people = append(people, lp)
	}
	return people, total, loaded, nil
}
