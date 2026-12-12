package catalog

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"framepage/internal/publicid"
	"framepage/internal/store"
	"framepage/internal/tmdb"
)

// PersonPage is a person's page in one language: the person, their texts and
// the filmography grouped by job, with the user's own status on the movies.
type PersonPage struct {
	Person       store.Person
	Name         string
	OriginalName string // the English spelling when the shown name differs, else ""
	Biography    string // "" when there is none
	Groups       []FilmographyGroup
	MyTotal      int // the person's movies in the user's library
	MyCompleted  int // of them, completed
}

// FilmographyMovie is a movie of a filmography. It may not be in the catalog: its
// public id is made from the TMDB id, so opening it imports it.
type FilmographyMovie struct {
	PublicID      string
	Title         string
	OriginalTitle string
	Year          *int
	PosterPath    string
	Entry         *store.LibraryEntry // the user's library entry, nil if not in their library (or not in the catalog)
}

// FilmographyItem is a movie in a group, with the character (acting) or all the
// person's jobs on it in that group (crew).
type FilmographyItem struct {
	Movie     FilmographyMovie
	Character string
	Jobs      []string
}

// FilmographyGroup is what a person did, with their movies, newest first.
type FilmographyGroup struct {
	Job        string // "Actor", a key job's first name ("Screenplay") or TMDB's job name
	Department string
	Items      []FilmographyItem
}

// Person returns a person by their public id for their page. A person whose
// details the catalog doesn't have yet (not known at all, or known only from a
// movie's credits) is imported from TMDB first, the only time this waits on
// TMDB, like a movie's first open. A malformed id is ErrNotFound.
func (s *Service) Person(ctx context.Context, accountID int64, publicID, lang string) (PersonPage, error) {
	p, err := s.personOrImport(ctx, publicID)
	if err != nil {
		return PersonPage{}, err
	}
	items := p.Filmography[lang]
	if items == nil {
		for _, l := range []string{"en", "ru"} {
			if items = p.Filmography[l]; items != nil {
				break
			}
		}
	}
	ids := make([]int, 0, len(items))
	seen := map[int]bool{}
	for _, it := range items {
		if !seen[it.TMDBID] {
			seen[it.TMDBID] = true
			ids = append(ids, it.TMDBID)
		}
	}
	// One query for every movie of the filmography.
	known, err := s.Store.LookupTMDB(ctx, accountID, store.TitleTypeMovie, ids)
	if err != nil {
		return PersonPage{}, err
	}
	page := PersonPage{
		Person:    p,
		Name:      pickText(p.Texts, lang, func(t store.PersonText) string { return t.Name }),
		Biography: pickText(p.Texts, lang, func(t store.PersonText) string { return t.Biography }),
		Groups:    groupFilmography(items, known),
	}
	if en := p.Texts["en"].Name; lang != "en" && en != "" && en != page.Name {
		page.OriginalName = en
	}
	for id := range seen {
		if e := known[id].Entry; e != nil {
			page.MyTotal++
			if e.Status == store.StatusCompleted {
				page.MyCompleted++
			}
		}
	}
	return page, nil
}

// pickText returns the non-empty text in lang, else English, else Russian.
func pickText(texts map[string]store.PersonText, lang string, field func(store.PersonText) string) string {
	for _, l := range []string{lang, "en", "ru"} {
		if v := field(texts[l]); v != "" {
			return v
		}
	}
	return ""
}

// personOrImport loads a person with their details from the catalog, or
// imports them from TMDB (one import of a person at a time).
func (s *Service) personOrImport(ctx context.Context, publicID string) (store.Person, error) {
	k, tmdbID, ok := publicid.Parse(publicID)
	if !ok || k != publicid.TMDBPerson {
		return store.Person{}, ErrNotFound
	}
	p, err := s.Store.PersonByPublicID(ctx, publicID)
	if err == nil && p.DetailsAt != nil {
		return p, nil
	}
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return store.Person{}, err
	}
	// The shared import must not fail because the first caller went away.
	ctx = context.WithoutCancel(ctx)
	v, err, _ := s.personImports.Do(strconv.Itoa(tmdbID), func() (any, error) {
		// A caller that missed the details just before another import saved them.
		if p, err := s.Store.PersonByPublicID(ctx, publicID); err == nil && p.DetailsAt != nil {
			return p, nil
		} else if err != nil && !errors.Is(err, store.ErrNotFound) {
			return store.Person{}, err
		}
		if err := s.importPerson(ctx, tmdbID); err != nil {
			return store.Person{}, err
		}
		return s.Store.PersonByPublicID(ctx, publicID)
	})
	if err != nil {
		return store.Person{}, err
	}
	return v.(store.Person), nil
}

// importPerson fetches a person from TMDB in every language and stores their
// details, texts and filmography.
func (s *Service) importPerson(ctx context.Context, tmdbID int) error {
	key, err := s.key(ctx)
	if err != nil {
		return err
	}
	d := store.PersonDetails{TMDBID: tmdbID, Texts: map[string]store.PersonText{}, Filmography: map[string][]store.MovieCredit{}}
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
			d.PlaceOfBirth, d.IMDbID = p.PlaceOfBirth, p.IMDbID
		}
		d.Texts[lang] = store.PersonText{Name: p.Name, Biography: strings.TrimSpace(p.Biography)}
		d.Filmography[lang] = movieCredits(p)
	}
	return s.Store.SavePerson(ctx, d, s.Now())
}

// movieCredits is the movie credits of a person's answer as stored.
func movieCredits(p tmdb.Person) []store.MovieCredit {
	out := []store.MovieCredit{}
	movie := func(m tmdb.PersonMovie) store.MovieCredit {
		return store.MovieCredit{TMDBID: m.ID, Title: m.Title, OriginalTitle: m.OriginalTitle, ReleaseDate: m.ReleaseDate, PosterPath: m.PosterPath}
	}
	for _, c := range p.MovieCredits.Cast {
		if c.ID <= 0 {
			continue
		}
		f := movie(c.PersonMovie)
		f.Kind, f.Department, f.Job, f.Character = store.CreditCast, store.CastDepartment, store.CastJob, c.Character
		out = append(out, f)
	}
	for _, c := range p.MovieCredits.Crew {
		if c.ID <= 0 {
			continue
		}
		f := movie(c.PersonMovie)
		f.Kind, f.Department, f.Job = store.CreditCrew, c.Department, c.Job
		out = append(out, f)
	}
	return out
}

// groupFilmography groups a person's credits: acting first, then the key jobs
// in the table's order (Screenplay and Writer are one group, and so on), then
// every other job by department and name. Inside a group newest first, no date
// last; a movie with several jobs of one group is listed once with all of them.
func groupFilmography(credits []store.MovieCredit, known map[int]store.KnownTMDB) []FilmographyGroup {
	type item struct {
		movie      store.MovieCredit
		characters []string
		jobs       map[string]bool
	}
	type group struct {
		FilmographyGroup
		order [3]int // acting 0, key jobs 1 + table group, other jobs 2
		dept  string
		items map[int]*item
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
			g = &group{FilmographyGroup: FilmographyGroup{Job: label, Department: c.Department}, order: order, dept: c.Department, items: map[int]*item{}}
			groups[key] = g
			keys = append(keys, key)
		}
		it := g.items[c.TMDBID]
		if it == nil {
			it = &item{movie: c, jobs: map[string]bool{}}
			g.items[c.TMDBID] = it
			g.list = append(g.list, it)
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
			pid, ok := publicid.For(publicid.TMDBMovie, f.TMDBID)
			if !ok {
				continue // an id out of range can't be opened
			}
			fi := FilmographyItem{
				Movie: FilmographyMovie{
					PublicID: pid, Title: f.Title, OriginalTitle: f.OriginalTitle,
					Year: YearOf(f.ReleaseDate), PosterPath: f.PosterPath, Entry: known[f.TMDBID].Entry,
				},
				Character: strings.Join(it.characters, " / "),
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
	Name         string // in the language asked for, else English, else Russian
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
