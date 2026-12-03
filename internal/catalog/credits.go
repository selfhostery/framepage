package catalog

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sort"
	"strconv"
	"time"

	"framepage/internal/store"
	"framepage/internal/tmdb"
)

// CastOnMoviePage is how many actors a movie's answer carries; the rest are
// in the full list.
const CastOnMoviePage = 12

// keyJobs are the jobs that make a person one of the movie's "makers", in the
// order they are shown. The jobs of a group count as one rank for ordering the
// people (a screenplay and a writer are both "writing"); a person's own jobs
// are listed in this table's order. It lives in the code, not the database, so
// it can change without a migration.
var keyJobs = [][]string{
	{"Director"},
	{"Screenplay", "Writer"},
	{"Story", "Novel"},
	{"Original Music Composer"},
	{"Director of Photography"},
	{"Producer"},
}

// departmentOrder is the order of crew departments in the full list; every
// other department follows, alphabetically.
var departmentOrder = []string{
	"Directing", "Writing", "Production", "Sound", "Camera", "Editing", "Art",
	"Costume & Make-Up", "Visual Effects",
}

// seriesKeyJobs are keyJobs for a series: its creators and composer. A
// series has a director, writer and producers per episode, too many to be
// its makers; they are in the full list.
var seriesKeyJobs = [][]string{
	{"Creator"},
	{"Original Music Composer"},
}

// keyJob finds a job in a key jobs table: its group and its place in the whole table.
func keyJob(table [][]string, job string) (group, rank int, ok bool) {
	rank = 0
	for g, jobs := range table {
		for _, j := range jobs {
			if j == job {
				return g, rank, true
			}
			rank++
		}
	}
	return 0, 0, false
}

// Person is a person as an answer shows them, in one language.
type Person struct {
	ID          string // public id
	Name        string
	ProfilePath string // "" when TMDB has no photo
}

// CastEntry is an actor and the character, in billing order.
type CastEntry struct {
	Person    Person
	Character string // "" when unknown
	Episodes  *int   // how many episodes (series only)
}

// CrewEntry is a person with their jobs (all of their key jobs, or all of
// their jobs in one department).
type CrewEntry struct {
	Person Person
	Jobs   []string // TMDB's English job names
}

// Department is a group of crew in the full list.
type Department struct {
	Name   string
	People []CrewEntry
}

// Summary is what a movie's answer carries: the first actors, the makers and
// how many people the full list has.
type Summary struct {
	Cast      []CastEntry
	Makers    []CrewEntry
	CastCount int // distinct people in the cast
	CrewCount int // distinct people in the crew
}

// Full is the full credits of a movie.
type Full struct {
	Cast        []CastEntry // in billing order
	Departments []Department
}

// pick returns the text in lang, else English, else Russian.
func pick(texts map[string]string, lang string) string {
	for _, l := range []string{lang, "en", "ru"} {
		if v := texts[l]; v != "" {
			return v
		}
	}
	return ""
}

func personOf(r store.CreditRow, lang string) Person {
	return Person{ID: r.PersonPub, Name: pick(r.Names, lang), ProfilePath: r.ProfilePath}
}

func castOf(rows []store.CreditRow, lang string) []CastEntry {
	var out []CastEntry
	for _, r := range rows {
		if r.Kind == store.CreditCast {
			out = append(out, CastEntry{Person: personOf(r, lang), Character: pick(r.Characters, lang), Episodes: r.Episodes})
		}
	}
	return out
}

// Makers merges the key crew: one entry per person with all their key jobs
// (in the table's order), people ordered by their first key job, ties by
// their place in TMDB's list.
func Makers(rows []store.CreditRow, lang string) []CrewEntry {
	return makersBy(keyJobs, rows, lang)
}

// SeriesMakers is Makers for a series: its creators and composer.
func SeriesMakers(rows []store.CreditRow, lang string) []CrewEntry {
	return makersBy(seriesKeyJobs, rows, lang)
}

func makersBy(table [][]string, rows []store.CreditRow, lang string) []CrewEntry {
	type maker struct {
		row   store.CreditRow
		jobs  map[int]string // rank → job
		group int
		pos   int
	}
	byPerson := map[int64]*maker{}
	var order []int64
	for _, r := range rows {
		if r.Kind != store.CreditCrew {
			continue
		}
		g, rank, ok := keyJob(table, r.Job)
		if !ok {
			continue
		}
		m := byPerson[r.PersonID]
		if m == nil {
			m = &maker{row: r, jobs: map[int]string{}, group: g, pos: r.Position}
			byPerson[r.PersonID] = m
			order = append(order, r.PersonID)
		}
		m.jobs[rank] = r.Job
		if g < m.group || (g == m.group && r.Position < m.pos) {
			m.group, m.pos = g, r.Position
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := byPerson[order[i]], byPerson[order[j]]
		if a.group != b.group {
			return a.group < b.group
		}
		return a.pos < b.pos
	})
	out := make([]CrewEntry, 0, len(order))
	for _, id := range order {
		m := byPerson[id]
		ranks := make([]int, 0, len(m.jobs))
		for rank := range m.jobs {
			ranks = append(ranks, rank)
		}
		sort.Ints(ranks)
		jobs := make([]string, len(ranks))
		for i, rank := range ranks {
			jobs[i] = m.jobs[rank]
		}
		out = append(out, CrewEntry{Person: personOf(m.row, lang), Jobs: jobs})
	}
	return out
}

// Departments groups the crew by department in the fixed order, each person
// once per department with all their jobs there, people in TMDB's order.
func Departments(rows []store.CreditRow, lang string) []Department {
	type entry struct {
		CrewEntry
		pos int
	}
	byDept := map[string][]*entry{}
	index := map[[2]any]*entry{} // (department, person) → entry
	for _, r := range rows {
		if r.Kind != store.CreditCrew {
			continue
		}
		k := [2]any{r.Department, r.PersonID}
		e := index[k]
		if e == nil {
			e = &entry{CrewEntry: CrewEntry{Person: personOf(r, lang)}, pos: r.Position}
			index[k] = e
			byDept[r.Department] = append(byDept[r.Department], e)
		}
		if !slices.Contains(e.Jobs, r.Job) {
			e.Jobs = append(e.Jobs, r.Job)
		}
		e.pos = min(e.pos, r.Position)
	}
	names := make([]string, 0, len(byDept))
	for d := range byDept {
		names = append(names, d)
	}
	rank := func(d string) int {
		if i := slices.Index(departmentOrder, d); i >= 0 {
			return i
		}
		return len(departmentOrder)
	}
	sort.Slice(names, func(i, j int) bool {
		if ri, rj := rank(names[i]), rank(names[j]); ri != rj {
			return ri < rj
		}
		return names[i] < names[j]
	})
	out := make([]Department, 0, len(names))
	for _, d := range names {
		es := byDept[d]
		sort.SliceStable(es, func(i, j int) bool { return es[i].pos < es[j].pos })
		dep := Department{Name: d, People: make([]CrewEntry, len(es))}
		for i, e := range es {
			dep.People[i] = e.CrewEntry
		}
		out = append(out, dep)
	}
	return out
}

// Summarize is what a movie's answer carries from its credits.
func Summarize(rows []store.CreditRow, lang string) Summary {
	return summarize(rows, Makers(rows, lang), lang)
}

// SummarizeSeries is Summarize for a series (SeriesMakers).
func SummarizeSeries(rows []store.CreditRow, lang string) Summary {
	return summarize(rows, SeriesMakers(rows, lang), lang)
}

func summarize(rows []store.CreditRow, makers []CrewEntry, lang string) Summary {
	cast := castOf(rows, lang)
	s := Summary{Cast: cast, Makers: makers}
	if len(s.Cast) > CastOnMoviePage {
		s.Cast = s.Cast[:CastOnMoviePage]
	}
	people := map[string]map[int64]bool{store.CreditCast: {}, store.CreditCrew: {}}
	for _, r := range rows {
		people[r.Kind][r.PersonID] = true
	}
	s.CastCount, s.CrewCount = len(people[store.CreditCast]), len(people[store.CreditCrew])
	return s
}

// FullCredits is every credit of a movie in lang.
func FullCredits(rows []store.CreditRow, lang string) Full {
	return Full{Cast: castOf(rows, lang), Departments: Departments(rows, lang)}
}

// Directors lists the names of a movie's directors in lang, in TMDB's order.
func Directors(rows []store.CreditRow, lang string) []string {
	var out []string
	seen := map[int64]bool{}
	for _, r := range rows {
		if r.Kind == store.CreditCrew && r.Job == "Director" && !seen[r.PersonID] {
			seen[r.PersonID] = true
			out = append(out, pick(r.Names, lang))
		}
	}
	return out
}

// Credits returns the full credits of a movie that is in the catalog. It
// never imports: the movie page has already done that. ErrNotFound for a
// malformed id or a movie the catalog lacks.
func (s *Service) Credits(ctx context.Context, publicID string) ([]store.CreditRow, error) {
	return s.creditsOf(ctx, publicID, store.TitleTypeMovie)
}

func (s *Service) creditsOf(ctx context.Context, publicID, typ string) ([]store.CreditRow, error) {
	id, err := s.titleIDOf(ctx, publicID, typ)
	if err != nil {
		return nil, err
	}
	return s.Store.CreditsOf(ctx, id)
}

// creditsFromTMDB turns the per-language answers about one movie into the
// credits to store. The structure (who, which job, in what order) comes from
// the first answer that has it, English first; names and characters come from
// each language's own answer. A cast credit is told apart by the person and
// how many times they were listed before; a crew credit by person,
// department and job (TMDB lists some twice).
func creditsFromTMDB(answers map[string]tmdb.Movie) []store.CreditInput {
	langs := slices.Clone(Languages)
	slices.SortStableFunc(langs, func(a, b string) int {
		switch {
		case a == "en" && b != "en":
			return -1
		case b == "en" && a != "en":
			return 1
		}
		return 0
	})

	var out []store.CreditInput
	index := map[string]int{}
	person := func(id int, profile, knownFor string) store.PersonInput {
		return store.PersonInput{TMDBID: id, ProfilePath: profile, KnownFor: knownFor}
	}
	add := func(key string, c store.CreditInput, lang, name, character string) {
		i, ok := index[key]
		if !ok {
			index[key] = len(out)
			c.Person.Names = map[string]string{}
			c.Characters = map[string]string{}
			out = append(out, c)
			i = len(out) - 1
		}
		if out[i].Person.ProfilePath == "" {
			out[i].Person.ProfilePath = c.Person.ProfilePath
		}
		out[i].Person.Names[lang] = name
		if c.Kind == store.CreditCast {
			out[i].Characters[lang] = character
		}
	}
	for _, lang := range langs {
		m, ok := answers[lang]
		if !ok {
			continue
		}
		seen := map[int]int{} // cast: person → times listed so far in this answer
		for _, c := range m.Credits.Cast {
			if c.ID <= 0 {
				continue
			}
			n := seen[c.ID]
			seen[c.ID]++
			p := person(c.ID, c.ProfilePath, c.KnownFor)
			add("cast/"+strconv.Itoa(c.ID)+"/"+strconv.Itoa(n), store.CreditInput{
				Person: p, Kind: store.CreditCast, Department: store.CastDepartment, Job: store.CastJob, Position: c.Order,
			}, lang, c.Name, c.Character)
		}
		for i, c := range m.Credits.Crew {
			if c.ID <= 0 {
				continue
			}
			p := person(c.ID, c.ProfilePath, c.KnownFor)
			add("crew/"+strconv.Itoa(c.ID)+"/"+c.Department+"/"+c.Job, store.CreditInput{
				Person: p, Kind: store.CreditCrew, Department: c.Department, Job: c.Job, Position: i,
			}, lang, c.Name, "")
		}
	}
	// One person may have several credits (two jobs, two roles), each seen in
	// some languages only: give every credit the person's data from all of them.
	people := map[int]store.PersonInput{}
	for _, c := range out {
		p, ok := people[c.Person.TMDBID]
		if !ok {
			p = store.PersonInput{TMDBID: c.Person.TMDBID, Names: map[string]string{}}
		}
		for lang, n := range c.Person.Names {
			if n != "" && p.Names[lang] == "" {
				p.Names[lang] = n
			}
		}
		if p.ProfilePath == "" {
			p.ProfilePath = c.Person.ProfilePath
		}
		if p.KnownFor == "" {
			p.KnownFor = c.Person.KnownFor
		}
		people[c.Person.TMDBID] = p
	}
	for i := range out {
		out[i].Person = people[out[i].Person.TMDBID]
	}
	return out
}

// Reimport fetches a movie from TMDB again in every language and saves it with
// its credits, like the import on first open (and shares it: one import of a
// movie at a time).
func (s *Service) Reimport(ctx context.Context, tmdbID int) error {
	ctx = context.WithoutCancel(ctx)
	_, err, _ := s.imports.Do(strconv.Itoa(tmdbID), func() (any, error) {
		return s.importMovie(ctx, tmdbID)
	})
	return err
}

// BackfillCredits fills in the credits of catalog movies that have none
// (imported before credits were kept): one movie at a time, pause between
// them, through the same import as a new movie, until none is missing. It does
// nothing without a TMDB key, stops when ctx ends or TMDB is in trouble (the
// next start tries again), and logs only what it did or what failed.
func (s *Service) BackfillCredits(ctx context.Context, pause time.Duration, log *slog.Logger) {
	if ok, err := s.HasKey(ctx); err != nil {
		if ctx.Err() == nil {
			log.Error("credits backfill", "err", err)
		}
		return
	} else if !ok {
		return
	}
	s.backfillMu.Lock()
	defer s.backfillMu.Unlock()
	if s.backfillTried == nil {
		s.backfillTried = map[int64]bool{}
	}
	next := func(ctx context.Context, after int64) (store.TitleRef, bool, error) {
		for {
			ref, ok, err := s.Store.NextWithoutCredits(ctx, after)
			if err != nil || !ok || !s.backfillTried[ref.ID] {
				return ref, ok, err
			}
			after = ref.ID // tried in an earlier run: TMDB has no credits for it, or it fails on its own
		}
	}
	backfillCredits(ctx, pause, log, next, func(ctx context.Context, ref store.TitleRef) error {
		err := s.Reimport(ctx, ref.TMDBID)
		if err == nil || movieOnly(err) {
			s.backfillTried[ref.ID] = true
		}
		return err
	})
}

// movieOnly reports whether an import failed because of that one movie (TMDB
// doesn't have it, or answered about another one). Anything else — the key,
// the rate limit, TMDB or the database in trouble — may hit every movie, so the
// run stops and the movie is tried again next time.
func movieOnly(err error) bool {
	return errors.Is(err, ErrNotFound) || errors.Is(err, tmdb.ErrNotFound) || errors.Is(err, errWrongAnswer)
}

// backfillCredits is the credits job's loop, see backfillLoop.
func backfillCredits(ctx context.Context, pause time.Duration, log *slog.Logger,
	next func(ctx context.Context, afterID int64) (store.TitleRef, bool, error),
	fill func(ctx context.Context, ref store.TitleRef) error) {
	backfillLoop(ctx, "credits backfill", pause, log, next, fill)
}

// backfillLoop is the loop of a background job: next finds the movie after an
// id, fill does the job for it; what names the job in the log. Going by
// increasing id means a movie TMDB gives nothing for is not tried again in the
// same run.
func backfillLoop(ctx context.Context, what string, pause time.Duration, log *slog.Logger,
	next func(ctx context.Context, afterID int64) (store.TitleRef, bool, error),
	fill func(ctx context.Context, ref store.TitleRef) error) {
	filled, failed := 0, 0
	defer func() {
		if filled > 0 || failed > 0 {
			log.Info(what, "filled", filled, "failed", failed)
		}
	}()
	var after int64
	for first := true; ; first = false {
		ref, ok, err := next(ctx, after)
		if err != nil {
			if ctx.Err() == nil {
				log.Error(what+": looking for a movie", "err", err)
			}
			return
		}
		if !ok {
			return
		}
		after = ref.ID
		if !first {
			select {
			case <-ctx.Done():
				return
			case <-time.After(pause):
			}
		}
		err = fill(ctx, ref)
		switch {
		case err == nil:
			filled++
		case ctx.Err() != nil:
			return
		case movieOnly(err):
			// A problem of this one movie (TMDB no longer has it, or answers
			// about another one): leave it and go on with the others.
			failed++
			log.Warn(what+": movie skipped", "titleId", ref.ID, "err", err)
		default:
			// The key, the rate limit, TMDB or the database in trouble may
			// affect every movie: stop, the next run tries again.
			failed++
			log.Warn(what+" stopped", "titleId", ref.ID, "err", err)
			return
		}
	}
}
