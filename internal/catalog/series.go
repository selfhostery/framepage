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

	"framepage/internal/publicid"
	"framepage/internal/store"
	"framepage/internal/tmdb"
)

// SeriesPreview is what the series page shows. Like a movie's Preview it
// always comes from the catalog: a series that isn't there yet is imported
// from TMDB first (every language, every season and episode).
type SeriesPreview struct {
	Title   store.Title
	Info    store.SeriesInfo
	Seasons []store.Season      // in number order, Specials (0) first
	Entry   *store.LibraryEntry // the user's library entry, nil if not in their library
	Credits []store.CreditRow   // SummarizeSeries turns them into an answer's fields
	Videos  []store.Video       // MainTrailer and VideosIn pick from them
	// OnServers are the servers the user can open where the whole series is.
	OnServers []ServerLink
	// Server is what the user did with it on their media servers (see
	// Preview); the progress is of an episode.
	Server store.TitleServerInfo
	// Suggestions are the user's open suggestions from the media servers.
	Suggestions []SuggestionView
	// Progress is the user's, with the up next episode's texts in UpNext;
	// SeasonWatched counts their watched episodes per season number.
	Progress      Progress
	UpNext        *store.Episode
	SeasonWatched map[int]int
}

// SeasonView is one season with its episodes and when the user watched them.
type SeasonView struct {
	Title    store.Title
	Season   store.Season
	Episodes []store.Episode
	Watched  map[int64]time.Time // by episode id
	// ServerProgress is the user's plays in progress on their media
	// servers, by episode number.
	ServerProgress map[int]store.ServerProgress
	// Credits are the season's own cast and crew (SummarizeSeason).
	Credits []store.CreditRow
}

// EpisodeCredits are the people of one episode: the season's cast (TMDB
// counts them in every episode of the season) and the episode's own guest
// stars and crew (SummarizeEpisode).
type EpisodeCredits struct {
	Season  []store.CreditRow
	Episode []store.CreditRow
}

// Series returns a series by its public id for the series page. A series the
// catalog lacks is imported from TMDB first (the id encodes the TMDB id), the
// only time this waits on TMDB. A malformed id, or one of another kind, is
// ErrNotFound.
func (s *Service) Series(ctx context.Context, accountID int64, publicID string) (SeriesPreview, error) {
	t, err := s.seriesOrImport(ctx, publicID)
	if err != nil {
		return SeriesPreview{}, err
	}
	ts := []store.Title{t}
	if err := s.Store.ApplyPosterChoices(ctx, accountID, ts); err != nil {
		return SeriesPreview{}, err
	}
	p := SeriesPreview{Title: ts[0]}
	if p.Info, err = s.Store.SeriesInfoOf(ctx, t.ID); err != nil {
		return SeriesPreview{}, err
	}
	if p.Seasons, err = s.Store.SeasonsOf(ctx, t.ID); err != nil {
		return SeriesPreview{}, err
	}
	if p.Credits, err = s.Store.CreditsOf(ctx, t.ID); err != nil {
		return SeriesPreview{}, err
	}
	if p.Videos, err = s.Store.VideosOf(ctx, t.ID); err != nil {
		return SeriesPreview{}, err
	}
	w, err := s.SeriesProgress(ctx, accountID, t.ID)
	if err != nil {
		return SeriesPreview{}, err
	}
	if p.OnServers, err = s.onServers(ctx, accountID, t); err != nil {
		return SeriesPreview{}, err
	}
	if p.Server, err = s.Store.TitleServerInfo(ctx, accountID, store.TitleTypeSeries, t.TMDBID); err != nil {
		return SeriesPreview{}, err
	}
	if p.Suggestions, err = s.TitleSuggestions(ctx, accountID, t.ID); err != nil {
		return SeriesPreview{}, err
	}
	p.Entry, p.Progress = w.Entry, w.Progress
	if len(w.Episodes) > 0 {
		p.UpNext = &w.Episodes[0]
	}
	refs, err := s.Store.EpisodeRefsOf(ctx, []int64{t.ID})
	if err != nil {
		return SeriesPreview{}, err
	}
	watched, err := s.Store.WatchedOf(ctx, accountID, []int64{t.ID})
	if err != nil {
		return SeriesPreview{}, err
	}
	p.SeasonWatched = map[int]int{}
	for _, e := range refs[t.ID] {
		if _, ok := watched[t.ID][e.ID]; ok {
			p.SeasonWatched[e.SeasonNumber]++
		}
	}
	return p, nil
}

// Season returns one season of a series with its episodes. Like Series, it
// imports a series the catalog lacks (a season's address can be the first
// one opened). ErrNotFound when the series has no such season.
func (s *Service) Season(ctx context.Context, accountID int64, publicID string, number int) (SeasonView, error) {
	t, err := s.seriesOrImport(ctx, publicID)
	if err != nil {
		return SeasonView{}, err
	}
	seasons, err := s.Store.SeasonsOf(ctx, t.ID)
	if err != nil {
		return SeasonView{}, err
	}
	i := slices.IndexFunc(seasons, func(se store.Season) bool { return se.Number == number })
	if i < 0 {
		return SeasonView{}, ErrNotFound
	}
	eps, err := s.Store.EpisodesOf(ctx, t.ID, number)
	if err != nil {
		return SeasonView{}, err
	}
	w, err := s.Store.WatchedOf(ctx, accountID, []int64{t.ID})
	if err != nil {
		return SeasonView{}, err
	}
	progress, err := s.Store.EpisodeServerProgress(ctx, accountID, t.TMDBID, number)
	if err != nil {
		return SeasonView{}, err
	}
	credits, err := s.Store.SeasonCreditsOf(ctx, t.ID, number)
	if err != nil {
		return SeasonView{}, err
	}
	return SeasonView{Title: t, Season: seasons[i], Episodes: eps, Watched: w[t.ID], ServerProgress: progress, Credits: credits}, nil
}

// SeasonCredits returns the full credits of a season of a series in the
// catalog. It never imports (the season page has already): ErrNotFound for a
// series the catalog lacks, ErrNoSeason for a season it doesn't have.
func (s *Service) SeasonCredits(ctx context.Context, publicID string, number int) ([]store.CreditRow, error) {
	id, err := s.titleIDOf(ctx, publicID, store.TitleTypeSeries)
	if err != nil {
		return nil, err
	}
	if err := s.hasSeason(ctx, id, number); err != nil {
		return nil, err
	}
	return s.Store.SeasonCreditsOf(ctx, id, number)
}

// EpisodeCredits returns the people of an episode of a series in the
// catalog; it never imports. ErrNotFound for a series the catalog lacks,
// ErrNoSeason or ErrNoEpisode for a season or an episode it doesn't have.
func (s *Service) EpisodeCredits(ctx context.Context, publicID string, season, episode int) (EpisodeCredits, error) {
	id, err := s.titleIDOf(ctx, publicID, store.TitleTypeSeries)
	if err != nil {
		return EpisodeCredits{}, err
	}
	if err := s.hasSeason(ctx, id, season); err != nil {
		return EpisodeCredits{}, err
	}
	eps, err := s.Store.EpisodesOf(ctx, id, season)
	if err != nil {
		return EpisodeCredits{}, err
	}
	if !slices.ContainsFunc(eps, func(e store.Episode) bool { return e.Number == episode }) {
		return EpisodeCredits{}, ErrNoEpisode
	}
	var out EpisodeCredits
	if out.Season, err = s.Store.SeasonCreditsOf(ctx, id, season); err != nil {
		return EpisodeCredits{}, err
	}
	if out.Episode, err = s.Store.EpisodeCreditsOf(ctx, id, season, episode); err != nil {
		return EpisodeCredits{}, err
	}
	return out, nil
}

// hasSeason is ErrNoSeason when the series has no season number.
func (s *Service) hasSeason(ctx context.Context, titleID int64, number int) error {
	seasons, err := s.Store.SeasonsOf(ctx, titleID)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(seasons, func(se store.Season) bool { return se.Number == number }) {
		return ErrNoSeason
	}
	return nil
}

// SeriesCredits returns the full credits of a series in the catalog. It never
// imports (the series page has already); ErrNotFound otherwise.
func (s *Service) SeriesCredits(ctx context.Context, publicID string) ([]store.CreditRow, error) {
	return s.creditsOf(ctx, publicID, store.TitleTypeSeries)
}

// seriesOrImport loads a series from the catalog by its public id, or imports
// it from TMDB when the id is a TMDB series'.
func (s *Service) seriesOrImport(ctx context.Context, publicID string) (store.Title, error) {
	t, err := s.Store.TitleByPublicID(ctx, publicID)
	if errors.Is(err, store.ErrNotFound) {
		k, tmdbID, ok := publicid.Parse(publicID)
		if !ok || k != publicid.TMDBSeries {
			return store.Title{}, ErrNotFound
		}
		return s.fetchAndSaveSeries(ctx, tmdbID)
	}
	if err == nil && t.Type != store.TitleTypeSeries {
		return store.Title{}, ErrNotFound
	}
	if err == nil {
		s.refreshSoon(t)
	}
	return t, err
}

// fetchAndSaveSeries imports a series; several people opening the same new
// series at once share one import, as for movies.
func (s *Service) fetchAndSaveSeries(ctx context.Context, tmdbID int) (store.Title, error) {
	ctx = context.WithoutCancel(ctx)
	v, err, _ := s.imports.Do("tv/"+strconv.Itoa(tmdbID), func() (any, error) {
		if t, err := s.Store.TitleByTMDB(ctx, store.TitleTypeSeries, tmdbID); !errors.Is(err, store.ErrNotFound) {
			return t, err
		}
		return s.importSeries(ctx, tmdbID)
	})
	if err = firstImportError(err); err != nil {
		return store.Title{}, err
	}
	return v.(store.Title), nil
}

func (s *Service) importSeries(ctx context.Context, tmdbID int) (store.Title, error) {
	key, err := s.key(ctx)
	if err != nil {
		return store.Title{}, err
	}
	answers := map[string]tmdb.Series{}
	for _, lang := range Languages {
		a, err := s.TMDB.Series(ctx, key, tmdbID, lang)
		if errors.Is(err, tmdb.ErrNotFound) {
			return store.Title{}, ErrNotFound
		}
		if err != nil {
			return store.Title{}, err
		}
		if a.ID != tmdbID {
			return store.Title{}, fmt.Errorf("tmdb answered for series %d (%s) with id %d: %w %w", tmdbID, lang, a.ID, errWrongAnswer, tmdb.ErrUnavailable)
		}
		answers[lang] = a
	}
	t := seriesFromTMDB(answers)
	var videosErr error
	t.Videos, t.VideosChecked, videosErr = s.seriesVideosFromTMDB(ctx, key, tmdbID, t.OriginalLanguage, answers)
	now := s.Now()
	info := store.SeriesInfo{Status: t.Series.Status, LastAirDate: t.Series.LastAirDate, NextAirDate: t.Series.NextAirDate}
	t.RefreshDueAt = now.Add(RefreshInterval(t.Type, t.ReleaseDate, &info, now))
	if incomplete(videosErr) {
		t.RefreshDueAt = now // still due: the next round asks again
	}
	saved, err := s.Store.ImportTitle(ctx, t, seriesCreditsFromTMDB(answers), now)
	if err == nil && incomplete(videosErr) {
		err = incompleteError{videosErr}
	}
	return saved, err
}

// seriesVideosFromTMDB is videosFromTMDB for a series, except that a failed
// request for the original language keeps the videos in the catalog's languages
// (they are saved as they are, and the error says the rest is missing).
func (s *Service) seriesVideosFromTMDB(ctx context.Context, key tmdb.Key, tmdbID int, original string, answers map[string]tmdb.Series) ([]store.Video, bool, error) {
	var all []tmdb.Video
	for _, lang := range Languages {
		all = append(all, answers[lang].Videos.Results...)
	}
	if original != "" && !slices.Contains(Languages, original) {
		more, err := s.TMDB.SeriesVideos(ctx, key, tmdbID, original)
		if err != nil {
			slog.Warn("videos in the original language not imported with a series", "tmdbId", tmdbID, "err", err)
			return storedVideos(all), true, err
		}
		all = append(all, more...)
	}
	return storedVideos(all), true, nil
}

// placeholderName matches what TMDB calls an episode it has no name for in a
// language ("Episode 5", "Эпизод 5", "Folge 5"): such a name is stored as ""
// so another language's real name is shown instead.
var placeholderName = regexp.MustCompile(`^(Episode|Эпизод|Серия|Folge) \d+$`)

// seriesFromTMDB builds the title with its series data from the answers in
// every language. Language-neutral fields come from the English answer.
func seriesFromTMDB(answers map[string]tmdb.Series) store.Title {
	en, ok := answers["en"]
	if !ok {
		for _, lang := range Languages {
			if a, ok := answers[lang]; ok {
				en = a
				break
			}
		}
	}
	t := store.Title{
		Type: store.TitleTypeSeries, TMDBID: en.ID, OriginalTitle: en.OriginalName, OriginalLanguage: en.OriginalLanguage,
		ReleaseDate: en.FirstAirDate, Year: YearOf(en.FirstAirDate), PosterPath: en.PosterPath, BackdropPath: en.BackdropPath,
		Countries: en.OriginCountry, Companies: en.CompanyNames(), Releases: map[string]store.Release{}, FactsChecked: true,
		Texts: map[string]store.TitleText{},
	}
	if t.Countries == nil {
		t.Countries = []string{}
	}
	if en.ExternalIDs.IMDbID != "" {
		id := en.ExternalIDs.IMDbID
		t.IMDbID = &id
	}
	if en.VoteCount > 0 {
		avg, n := en.VoteAverage, en.VoteCount
		t.VoteAverage, t.VoteCount = &avg, &n
	}
	for _, r := range en.ContentRatings.Results {
		if r.Country != "" && r.Rating != "" {
			t.Releases[r.Country] = store.Release{Certification: r.Rating}
		}
	}
	for lang, a := range answers {
		t.Texts[lang] = store.TitleText{Title: a.Name, Overview: a.Overview, Genres: a.GenreNames(),
			PosterPath: a.PosterPath, BackdropPath: a.BackdropPath}
	}

	in := &store.SeriesInput{Status: en.Status, Kind: en.Type, LastAirDate: en.LastAirDate, Networks: en.NetworkNames()}
	if en.NextEpisodeToAir != nil {
		in.NextAirDate = en.NextEpisodeToAir.AirDate
	}
	runtimes := map[int]int{}
	for _, sum := range en.Seasons {
		se := store.SeasonInput{Number: sum.SeasonNumber, AirDate: sum.AirDate, EpisodeCount: sum.EpisodeCount,
			Texts: map[string]store.SeasonText{}}
		if d, ok := en.SeasonDetails[sum.SeasonNumber]; ok {
			se.TMDBID = d.ID
			if d.AirDate != "" {
				se.AirDate = d.AirDate
			}
			if d.VoteAverage > 0 {
				v := d.VoteAverage
				se.VoteAverage = &v
			}
			se.EpisodeCount = len(d.Episodes)
			for _, e := range d.Episodes {
				if e.ID <= 0 {
					continue
				}
				ep := store.EpisodeInput{Number: e.EpisodeNumber, TMDBID: e.ID, AirDate: e.AirDate, StillPath: e.StillPath,
					Kind: e.EpisodeType, Texts: map[string]store.EpisodeText{}}
				if e.Runtime > 0 {
					r := e.Runtime
					ep.Runtime = &r
					if sum.SeasonNumber > 0 {
						runtimes[r]++
					}
				}
				if e.VoteCount > 0 {
					avg, n := e.VoteAverage, e.VoteCount
					ep.VoteAverage, ep.VoteCount = &avg, &n
				}
				se.Episodes = append(se.Episodes, ep)
			}
		}
		if sum.SeasonNumber > 0 {
			in.SeasonCount++
			in.EpisodeCount += se.EpisodeCount
		}
		se.Credits = seasonCreditsFromTMDB(answers, sum.SeasonNumber)
		for j := range se.Episodes {
			se.Episodes[j].Credits = episodeCreditsFromTMDB(answers, sum.SeasonNumber, se.Episodes[j].TMDBID)
		}
		in.Seasons = append(in.Seasons, se)
	}
	// Texts of seasons and episodes, from each language's own answer.
	for lang, a := range answers {
		for i := range in.Seasons {
			se := &in.Seasons[i]
			d, ok := a.SeasonDetails[se.Number]
			if !ok {
				continue
			}
			se.Texts[lang] = store.SeasonText{Name: d.Name, Overview: d.Overview, PosterPath: d.PosterPath}
			byID := map[int]tmdb.Episode{}
			for _, e := range d.Episodes {
				byID[e.ID] = e
			}
			for j := range se.Episodes {
				e, ok := byID[se.Episodes[j].TMDBID]
				if !ok {
					continue
				}
				name := strings.TrimSpace(e.Name)
				if placeholderName.MatchString(name) {
					name = ""
				}
				se.Episodes[j].Texts[lang] = store.EpisodeText{Name: name, Overview: e.Overview}
			}
		}
	}
	// The usual episode length: TMDB's own when it gives one, else the most
	// common runtime of the regular episodes (the shorter one on a tie).
	if len(en.EpisodeRunTime) > 0 && en.EpisodeRunTime[0] > 0 {
		r := en.EpisodeRunTime[0]
		t.Runtime = &r
	} else {
		best, count := 0, 0
		for r, n := range runtimes {
			if n > count || (n == count && r < best) {
				best, count = r, n
			}
		}
		if best > 0 {
			t.Runtime = &best
		}
	}
	t.Series = in
	return t
}

// creditsBuilder gathers the credits of one title, season or episode from
// the answers in every language: the first answer that lists a credit (English
// first, see englishFirst) sets its place; each language adds its names and
// characters.
type creditsBuilder struct {
	out   []store.CreditInput
	index map[string]int // a credit's key → its place in out
}

func (b *creditsBuilder) add(key string, c store.CreditInput, lang, name, character string) {
	if b.index == nil {
		b.index = map[string]int{}
	}
	i, ok := b.index[key]
	if !ok {
		c.Person.Names = map[string]string{}
		c.Characters = map[string]string{}
		b.out = append(b.out, c)
		i = len(b.out) - 1
		b.index[key] = i
	}
	if b.out[i].Person.ProfilePath == "" {
		b.out[i].Person.ProfilePath = c.Person.ProfilePath
	}
	if name != "" {
		b.out[i].Person.Names[lang] = name
	}
	if c.Kind == store.CreditCast {
		b.out[i].Characters[lang] = character
	}
}

// aggregate adds TMDB's cast and crew over episodes (a series' or a
// season's): the cast with every character they played (most episodes first,
// joined with " / ") and their episode count, the crew with one credit per
// job; crew positions start at pos.
func (b *creditsBuilder) aggregate(lang string, ac tmdb.AggregateCredits, pos int) {
	for _, c := range ac.Cast {
		if c.ID <= 0 {
			continue
		}
		roles := slices.Clone(c.Roles)
		slices.SortStableFunc(roles, func(a, b tmdb.Role) int { return b.EpisodeCount - a.EpisodeCount })
		var chars []string
		for _, r := range roles {
			if r.Character != "" && !slices.Contains(chars, r.Character) {
				chars = append(chars, r.Character)
			}
		}
		n := c.TotalEpisodeCount
		b.add("cast/"+strconv.Itoa(c.ID), store.CreditInput{
			Person: store.PersonInput{TMDBID: c.ID, ProfilePath: c.ProfilePath, KnownFor: c.KnownFor},
			Kind:   store.CreditCast, Department: store.CastDepartment, Job: store.CastJob, Position: c.Order, Episodes: &n,
		}, lang, c.Name, strings.Join(chars, " / "))
	}
	for _, c := range ac.Crew {
		if c.ID <= 0 {
			continue
		}
		for _, j := range c.Jobs {
			if j.Job == "" {
				continue
			}
			n := j.EpisodeCount
			b.add("crew/"+strconv.Itoa(c.ID)+"/"+c.Department+"/"+j.Job, store.CreditInput{
				Person: store.PersonInput{TMDBID: c.ID, ProfilePath: c.ProfilePath, KnownFor: c.KnownFor},
				Kind:   store.CreditCrew, Department: c.Department, Job: j.Job, Position: pos, Episodes: &n,
			}, lang, c.Name, "")
			pos++
		}
	}
}

// done returns the credits; a person with several credits gets the data of
// all of them.
func (b *creditsBuilder) done() []store.CreditInput {
	people := map[int]store.PersonInput{}
	for _, c := range b.out {
		p, ok := people[c.Person.TMDBID]
		if !ok {
			p = store.PersonInput{TMDBID: c.Person.TMDBID, Names: map[string]string{}}
		}
		for lang, n := range c.Person.Names {
			if p.Names[lang] == "" {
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
	for i := range b.out {
		b.out[i].Person = people[b.out[i].Person.TMDBID]
	}
	return b.out
}

// englishFirst is Languages with English first: its answer sets the order.
func englishFirst() []string {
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
	return langs
}

// seriesCreditsFromTMDB turns the per-language answers about one series into
// the credits to store: the creators (crew, job "Creator"), then TMDB's cast
// and crew over all seasons (see creditsBuilder.aggregate). The structure
// comes from the English answer; names and characters from each language's.
func seriesCreditsFromTMDB(answers map[string]tmdb.Series) []store.CreditInput {
	var b creditsBuilder
	for _, lang := range englishFirst() {
		a, ok := answers[lang]
		if !ok {
			continue
		}
		for i, c := range a.CreatedBy {
			if c.ID <= 0 {
				continue
			}
			b.add("creator/"+strconv.Itoa(c.ID), store.CreditInput{
				// No known-for department: TMDB gives none here, and a guess
				// would replace the person's own (an actor who created it).
				Person: store.PersonInput{TMDBID: c.ID, ProfilePath: c.ProfilePath},
				Kind:   store.CreditCrew, Department: "Writing", Job: "Creator", Position: i,
			}, lang, c.Name, "")
		}
		b.aggregate(lang, a.AggregateCredits, len(a.CreatedBy))
	}
	return b.done()
}

// seasonCreditsFromTMDB is a season's cast and crew over its episodes.
func seasonCreditsFromTMDB(answers map[string]tmdb.Series, number int) []store.CreditInput {
	var b creditsBuilder
	for _, lang := range englishFirst() {
		if d, ok := answers[lang].SeasonDetails[number]; ok {
			b.aggregate(lang, d.AggregateCredits, 0)
		}
	}
	return b.done()
}

// episodeCreditsFromTMDB is an episode's guest stars (cast with the job
// store.GuestJob, in TMDB's order) and crew (in TMDB's list order). An actor
// listed twice keeps both roles, like a movie's cast.
func episodeCreditsFromTMDB(answers map[string]tmdb.Series, season, episodeTMDBID int) []store.CreditInput {
	var b creditsBuilder
	for _, lang := range englishFirst() {
		d, ok := answers[lang].SeasonDetails[season]
		if !ok {
			continue
		}
		i := slices.IndexFunc(d.Episodes, func(e tmdb.Episode) bool { return e.ID == episodeTMDBID })
		if i < 0 {
			continue
		}
		e := d.Episodes[i]
		seen := map[int]int{}
		for _, g := range e.GuestStars {
			if g.ID <= 0 {
				continue
			}
			n := seen[g.ID]
			seen[g.ID]++
			b.add("guest/"+strconv.Itoa(g.ID)+"/"+strconv.Itoa(n), store.CreditInput{
				Person: store.PersonInput{TMDBID: g.ID, ProfilePath: g.ProfilePath, KnownFor: g.KnownFor},
				Kind:   store.CreditCast, Department: store.CastDepartment, Job: store.GuestJob, Position: g.Order,
			}, lang, g.Name, g.Character)
		}
		for j, c := range e.Crew {
			if c.ID <= 0 || c.Job == "" {
				continue
			}
			b.add("crew/"+strconv.Itoa(c.ID)+"/"+c.Department+"/"+c.Job, store.CreditInput{
				Person: store.PersonInput{TMDBID: c.ID, ProfilePath: c.ProfilePath, KnownFor: c.KnownFor},
				Kind:   store.CreditCrew, Department: c.Department, Job: c.Job, Position: j,
			}, lang, c.Name, "")
		}
	}
	return b.done()
}

// SeasonText is a season's texts in one language, falling back in the order
// of store.TextLangs; a season with no name gets none (clients name it by number).
func SeasonText(se store.Season, lang string) store.SeasonText {
	var out store.SeasonText
	for _, l := range store.TextLangs(lang) {
		tx := se.Texts[l]
		if out.Name == "" {
			out.Name = tx.Name
		}
		if out.Overview == "" {
			out.Overview = tx.Overview
		}
		if out.PosterPath == "" {
			out.PosterPath = tx.PosterPath
		}
	}
	return out
}

// EpisodeText is an episode's texts in one language, with the same fallback.
func EpisodeText(e store.Episode, lang string) store.EpisodeText {
	var out store.EpisodeText
	for _, l := range store.TextLangs(lang) {
		tx := e.Texts[l]
		if out.Name == "" {
			out.Name = tx.Name
		}
		if out.Overview == "" {
			out.Overview = tx.Overview
		}
	}
	return out
}
