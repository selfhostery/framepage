package server

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"framepage/internal/catalog"
	"framepage/internal/store"
)

// seriesCastJSON is an actor of a series: castJSON with their episode count.
type seriesCastJSON struct {
	castJSON
	Episodes *int `json:"episodes"` // null when unknown
}

// ageRatingJSON is a title's age rating in one country.
type ageRatingJSON struct {
	Country string `json:"country"`
	Rating  string `json:"rating"`
}

// seasonSummaryJSON is one season in a series' answer.
type seasonSummaryJSON struct {
	Number       int      `json:"number"` // 0 = Specials
	Name         *string  `json:"name"`
	PosterPath   *string  `json:"posterPath"`
	AirDate      *string  `json:"airDate"`
	EpisodeCount int      `json:"episodeCount"`
	VoteAverage  *float64 `json:"voteAverage"`
	WatchedCount int      `json:"watchedCount"` // the user's watched episodes of the season
}

// upNextJSON is the episode a user watches next.
type upNextJSON struct {
	Season    int     `json:"season"`
	Episode   int     `json:"episode"`
	Name      *string `json:"name"`
	AirDate   *string `json:"airDate"`
	StillPath *string `json:"stillPath"`
}

// progressJSON is a user's progress in a series (regular episodes only).
type progressJSON struct {
	Watched int         `json:"watched"`
	Aired   int         `json:"aired"`
	Total   int         `json:"total"`
	UpNext  *upNextJSON `json:"upNext"` // null: nothing aired is left to watch
}

func toProgressJSON(p catalog.Progress, next *store.Episode, lang string) *progressJSON {
	out := &progressJSON{Watched: p.Watched, Aired: p.Aired, Total: p.Total}
	if p.UpNext != nil {
		u := &upNextJSON{Season: p.UpNext.SeasonNumber, Episode: p.UpNext.Number, AirDate: strPtr(p.UpNext.AirDate)}
		if next != nil {
			u.Name, u.StillPath = strPtr(catalog.EpisodeText(*next, lang).Name), strPtr(next.StillPath)
		}
		out.UpNext = u
	}
	return out
}

// seriesJSON is GET /api/series/{id}: a series with its details and seasons,
// texts in one language. Every field is always there; what is not known is
// null (or []).
type seriesJSON struct {
	movieSummaryJSON
	TMDBID           int                 `json:"tmdbId"`
	FirstAirDate     *string             `json:"firstAirDate"`
	LastAirDate      *string             `json:"lastAirDate"`
	NextAirDate      *string             `json:"nextAirDate"`
	Status           *string             `json:"status"`
	Kind             *string             `json:"kind"`
	SeasonCount      int                 `json:"seasonCount"`
	EpisodeCount     int                 `json:"episodeCount"`
	EpisodeRuntime   *int                `json:"episodeRuntime"`
	Genres           []string            `json:"genres"`
	Categories       []string            `json:"categories"`
	CategoriesManual bool                `json:"categoriesManual"`
	Countries        []string            `json:"countries"`
	OriginalLanguage *string             `json:"originalLanguage"`
	Networks         []string            `json:"networks"`
	Companies        []string            `json:"companies"`
	AgeRating        *ageRatingJSON      `json:"ageRating"`
	Overview         *string             `json:"overview"`
	BackdropPath     *string             `json:"backdropPath"`
	VoteAverage      *float64            `json:"voteAverage"`
	VoteCount        *int                `json:"voteCount"`
	IMDbID           *string             `json:"imdbId"`
	PosterCustom     bool                `json:"posterCustom"`
	Cast             []seriesCastJSON    `json:"cast"`
	Makers           []makerJSON         `json:"makers"`
	CastCount        int                 `json:"castCount"`
	CrewCount        int                 `json:"crewCount"`
	Trailer          *videoJSON          `json:"trailer"`
	VideoCount       int                 `json:"videoCount"`
	Seasons          []seasonSummaryJSON `json:"seasons"`
	Progress         *progressJSON       `json:"progress"`
	// OnServers: see movieJSON; for a series, the whole series.
	OnServers []onServerJSON `json:"onServers"`
	// See movieJSON: the series' rating there; the newest episode in
	// progress; the plays of its episodes.
	ServerRating   *serverRatingJSON   `json:"serverRating"`
	ServerProgress *serverProgressJSON `json:"serverProgress"`
	Watches        watchesJSON         `json:"watches"`
	// Suggestions: see movieJSON.
	Suggestions []suggestionJSON `json:"suggestions"`
}

// episodeJSON is one episode of a season.
type episodeJSON struct {
	Number      int      `json:"number"`
	Name        *string  `json:"name"` // null: TMDB has no name in any language
	Overview    *string  `json:"overview"`
	AirDate     *string  `json:"airDate"` // null: not known yet
	Runtime     *int     `json:"runtime"`
	StillPath   *string  `json:"stillPath"`
	VoteAverage *float64 `json:"voteAverage"`
	VoteCount   *int     `json:"voteCount"`
	Kind        *string  `json:"kind"` // standard, finale, mid_season
	// WatchedAt is when the user marked it watched; null when they haven't.
	WatchedAt *time.Time `json:"watchedAt"`
	// ServerProgress is a play of it in progress on the user's media
	// servers; null when none.
	ServerProgress *serverProgressJSON `json:"serverProgress"`
}

// seasonJSON is GET /api/series/{id}/seasons/{number}.
type seasonJSON struct {
	Series struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	} `json:"series"`
	seasonSummaryJSON
	Overview *string       `json:"overview"`
	Episodes []episodeJSON `json:"episodes"`
	// The season's own cast and crew, as a series has them (see seriesJSON).
	Cast      []seriesCastJSON `json:"cast"`
	Makers    []makerJSON      `json:"makers"`
	CastCount int              `json:"castCount"`
	CrewCount int              `json:"crewCount"`
}

// seriesCreditsJSON is the full credits of a series or of a season.
type seriesCreditsJSON struct {
	Cast        []seriesCastJSON `json:"cast"`
	Departments []departmentJSON `json:"departments"`
}

func toSeriesCreditsJSON(rows []store.CreditRow, lang string) seriesCreditsJSON {
	full := catalog.FullCredits(rows, lang)
	return seriesCreditsJSON{Cast: toSeriesCastJSON(full.Cast), Departments: toCreditsJSON(full).Departments}
}

// episodeCreditsJSON is the people of an episode: the season's cast, the
// episode's guest stars, who directed and wrote it, and its whole crew.
type episodeCreditsJSON struct {
	Cast        []seriesCastJSON `json:"cast"`
	GuestStars  []castJSON       `json:"guestStars"`
	Makers      []makerJSON      `json:"makers"`
	Departments []departmentJSON `json:"departments"`
}

func toSeriesCastJSON(c []catalog.CastEntry) []seriesCastJSON {
	out := make([]seriesCastJSON, 0, len(c))
	for _, e := range c {
		out = append(out, seriesCastJSON{castJSON: castJSON{Person: toPersonJSON(e.Person), Character: strPtr(e.Character)}, Episodes: e.Episodes})
	}
	return out
}

// toAgeRatingJSON picks the age rating of the language's country.
func toAgeRatingJSON(t store.Title, lang string) *ageRatingJSON {
	country := "US"
	if lang == "ru" {
		country = "RU"
	}
	r, ok := t.Releases[country]
	if !ok || r.Certification == "" {
		return nil
	}
	return &ageRatingJSON{Country: country, Rating: r.Certification}
}

func toSeasonSummaryJSON(se store.Season, lang string) seasonSummaryJSON {
	tx := catalog.SeasonText(se, lang)
	return seasonSummaryJSON{Number: se.Number, Name: strPtr(tx.Name), PosterPath: strPtr(tx.PosterPath),
		AirDate: strPtr(se.AirDate), EpisodeCount: se.EpisodeCount, VoteAverage: se.VoteAverage}
}

func toSeriesJSON(p catalog.SeriesPreview, lang string) seriesJSON {
	t := p.Title
	tx := t.Text(lang)
	sum := catalog.SummarizeSeries(p.Credits, lang)
	out := seriesJSON{
		movieSummaryJSON: toSummaryJSON(t, lang, p.Entry),
		TMDBID:           t.TMDBID, FirstAirDate: strPtr(t.ReleaseDate), LastAirDate: strPtr(p.Info.LastAirDate),
		NextAirDate: strPtr(p.Info.NextAirDate), Status: strPtr(p.Info.Status), Kind: strPtr(p.Info.Kind),
		SeasonCount: p.Info.SeasonCount, EpisodeCount: p.Info.EpisodeCount, EpisodeRuntime: t.Runtime,
		Genres: nonNil(tx.Genres), Categories: nonNil(t.Categories), CategoriesManual: t.CategoriesManual, Countries: nonNil(t.Countries), OriginalLanguage: strPtr(t.OriginalLanguage),
		Networks: nonNil(p.Info.Networks), Companies: nonNil(t.Companies), AgeRating: toAgeRatingJSON(t, lang),
		Overview: strPtr(tx.Overview), BackdropPath: strPtr(tx.BackdropPath),
		VoteAverage: t.VoteAverage, VoteCount: t.VoteCount, IMDbID: t.IMDbID,
		PosterCustom: t.PosterChoices[lang] != "",
		Cast:         toSeriesCastJSON(sum.Cast), Makers: toMakersJSON(sum.Makers), CastCount: sum.CastCount, CrewCount: sum.CrewCount,
		Trailer:      toTrailerJSON(catalog.MainTrailer(p.Videos, lang, t.OriginalLanguage)),
		VideoCount:   len(catalog.VideosIn(p.Videos, lang, t.OriginalLanguage)),
		Seasons:      make([]seasonSummaryJSON, 0, len(p.Seasons)),
		Progress:     toProgressJSON(p.Progress, p.UpNext, lang),
		OnServers:    toOnServersJSON(p.OnServers),
		ServerRating: toServerRatingJSON(p.Server.Rating), ServerProgress: toServerProgressJSON(p.Server.Progress),
		Watches: toWatchesJSON(p.Server), Suggestions: toSuggestionsJSON(p.Suggestions),
	}
	for _, se := range p.Seasons {
		sj := toSeasonSummaryJSON(se, lang)
		sj.WatchedCount = p.SeasonWatched[se.Number]
		out.Seasons = append(out.Seasons, sj)
	}
	return out
}

// writeSeriesError answers for a failed series lookup.
func (s *server) writeSeriesError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, catalog.ErrNotFound) {
		writeError(w, http.StatusNotFound, "series_not_found", "no such series")
		return
	}
	if !s.writeTMDBError(w, err) {
		s.internalError(w, r, err)
	}
}

// GET /api/series/{id}?lang=… → the series for its page, always from the
// catalog: the first time anyone opens a series the catalog lacks, it is
// imported from TMDB with all its seasons and episodes (the only wait on TMDB).
func (s *server) handleSeries(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	p, err := s.movies.Series(r.Context(), u.ID, r.PathValue("id"))
	if err != nil {
		s.writeSeriesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toSeriesJSON(p, langOf(r)))
}

// GET /api/series/{id}/seasons/{number}?lang=… → one season with its episodes.
// Imports the series like handleSeries when the catalog lacks it.
func (s *server) handleSeason(w http.ResponseWriter, r *http.Request) {
	number, err := strconv.Atoi(r.PathValue("number"))
	if err != nil || number < 0 {
		writeError(w, http.StatusNotFound, "season_not_found", "no such season")
		return
	}
	id := r.PathValue("id")
	u, _ := currentAccount(r)
	v, err := s.movies.Season(r.Context(), u.ID, id, number)
	if errors.Is(err, catalog.ErrNotFound) {
		// Tell a missing series from a missing season of a series we have.
		switch _, serr := s.movies.SeriesCredits(r.Context(), id); {
		case serr == nil:
			writeError(w, http.StatusNotFound, "season_not_found", "no such season")
			return
		case !errors.Is(serr, catalog.ErrNotFound):
			s.internalError(w, r, serr)
			return
		}
	}
	if err != nil {
		s.writeSeriesError(w, r, err)
		return
	}
	lang := langOf(r)
	out := seasonJSON{seasonSummaryJSON: toSeasonSummaryJSON(v.Season, lang), Episodes: make([]episodeJSON, 0, len(v.Episodes))}
	out.Series.ID, out.Series.Title = v.Title.PublicID, v.Title.Text(lang).Title
	out.Overview = strPtr(catalog.SeasonText(v.Season, lang).Overview)
	sum := catalog.SummarizeSeason(v.Credits, lang)
	out.Cast, out.Makers, out.CastCount, out.CrewCount = toSeriesCastJSON(sum.Cast), toMakersJSON(sum.Makers), sum.CastCount, sum.CrewCount
	for _, e := range v.Episodes {
		tx := catalog.EpisodeText(e, lang)
		ej := episodeJSON{Number: e.Number, Name: strPtr(tx.Name), Overview: strPtr(tx.Overview),
			AirDate: strPtr(e.AirDate), Runtime: e.Runtime, StillPath: strPtr(e.StillPath),
			VoteAverage: e.VoteAverage, VoteCount: e.VoteCount, Kind: strPtr(e.Kind)}
		if at, ok := v.Watched[e.ID]; ok {
			ej.WatchedAt = &at
			out.WatchedCount++
		}
		if p, ok := v.ServerProgress[e.Number]; ok {
			ej.ServerProgress = toServerProgressJSON(&p)
		}
		out.Episodes = append(out.Episodes, ej)
	}
	writeJSON(w, http.StatusOK, out)
}

// GET /api/series/{id}/credits?lang=… → the full cast and the crew by
// department, as for a movie. Never imports: a series the catalog lacks is 404.
func (s *server) handleSeriesCredits(w http.ResponseWriter, r *http.Request) {
	rows, err := s.movies.SeriesCredits(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeSeriesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toSeriesCreditsJSON(rows, langOf(r)))
}

// writeSeasonError answers the errors of a season's and an episode's
// endpoints that never import.
func (s *server) writeSeasonError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, catalog.ErrNoSeason):
		writeError(w, http.StatusNotFound, "season_not_found", "no such season")
	case errors.Is(err, catalog.ErrNoEpisode):
		writeError(w, http.StatusNotFound, "episode_not_found", "no such episode")
	default:
		s.writeSeriesError(w, r, err)
	}
}

// GET /api/series/{id}/seasons/{number}/credits → a season's full credits,
// read from the catalog (the season page has imported the series).
func (s *server) handleSeasonCredits(w http.ResponseWriter, r *http.Request) {
	number := numberParam(r, "number")
	if number < 0 {
		writeError(w, http.StatusNotFound, "season_not_found", "no such season")
		return
	}
	rows, err := s.movies.SeasonCredits(r.Context(), r.PathValue("id"), number)
	if err != nil {
		s.writeSeasonError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toSeriesCreditsJSON(rows, langOf(r)))
}

// GET /api/series/{id}/seasons/{number}/episodes/{episode}/credits → the
// people of an episode, read from the catalog.
func (s *server) handleEpisodeCredits(w http.ResponseWriter, r *http.Request) {
	season, episode := numberParam(r, "number"), numberParam(r, "episode")
	if season < 0 {
		writeError(w, http.StatusNotFound, "season_not_found", "no such season")
		return
	}
	if episode < 1 {
		writeError(w, http.StatusNotFound, "episode_not_found", "no such episode")
		return
	}
	c, err := s.movies.EpisodeCredits(r.Context(), r.PathValue("id"), season, episode)
	if err != nil {
		s.writeSeasonError(w, r, err)
		return
	}
	lang := langOf(r)
	p := catalog.SummarizeEpisode(c, lang)
	out := episodeCreditsJSON{Cast: toSeriesCastJSON(p.Cast), GuestStars: make([]castJSON, 0, len(p.Guests)),
		Makers: toMakersJSON(p.Makers), Departments: toCreditsJSON(catalog.Full{Departments: p.Departments}).Departments}
	for _, g := range p.Guests {
		out.GuestStars = append(out.GuestStars, castJSON{Person: toPersonJSON(g.Person), Character: strPtr(g.Character)})
	}
	writeJSON(w, http.StatusOK, out)
}

// GET /api/series/{id}/videos?lang=… → the series' videos, as for a movie.
func (s *server) handleSeriesVideos(w http.ResponseWriter, r *http.Request) {
	list, err := s.movies.SeriesVideos(r.Context(), r.PathValue("id"), langOf(r))
	if err != nil {
		s.writeSeriesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toVideosJSON(list))
}

// watchResultJSON answers marking episodes: the user's library entry (the status may
// have changed, or the series may have been added) and their progress.
type watchResultJSON struct {
	Entry    *entryJSON    `json:"entry"`
	Progress *progressJSON `json:"progress"`
	// AllWatched: the series is over and every episode is watched, but its
	// status is not Watched yet; the client offers it.
	AllWatched bool `json:"allWatched"`
	// NotAllWatched: the series is Watched, but not every aired episode is
	// after unmarking; the client offers Watching.
	NotAllWatched bool `json:"notAllWatched"`
}

// writeWatch marks or unmarks the target and answers with the result.
func (s *server) writeWatch(w http.ResponseWriter, r *http.Request, tgt catalog.WatchTarget, watched bool) {
	u, _ := currentAccount(r)
	if !libraryTypeOr422(w, u, r.PathValue("id")) {
		return
	}
	res, err := s.movies.SetWatched(r.Context(), u.ID, r.PathValue("id"), tgt, watched)
	switch {
	case errors.Is(err, catalog.ErrNoSeason):
		writeError(w, http.StatusNotFound, "season_not_found", "no such season")
		return
	case errors.Is(err, catalog.ErrNoEpisode):
		writeError(w, http.StatusNotFound, "episode_not_found", "no such episode")
		return
	case errors.Is(err, catalog.ErrNotAired):
		writeValidation(w, problems{"episode": problemNotAllowed})
		return
	case err != nil:
		s.writeSeriesError(w, r, err)
		return
	}
	var next *store.Episode
	if len(res.Episodes) > 0 {
		next = &res.Episodes[0]
	}
	writeJSON(w, http.StatusOK, watchResultJSON{Entry: optEntryJSON(res.Entry), Progress: toProgressJSON(res.Progress, next, langOf(r)), AllWatched: res.AllWatched, NotAllWatched: res.NotAllWatched})
}

// numberParam reads a season or episode number from the address; -1 when it
// isn't one.
func numberParam(r *http.Request, name string) int {
	n, err := strconv.Atoi(r.PathValue(name))
	if err != nil || n < 0 {
		return -1
	}
	return n
}

// PUT|DELETE /api/series/{id}/seasons/{number}/episodes/{episode}/watched →
// mark one episode watched, or not.
func (s *server) handleEpisodeWatched(w http.ResponseWriter, r *http.Request) {
	season, episode := numberParam(r, "number"), numberParam(r, "episode")
	if season < 0 || episode < 1 {
		writeError(w, http.StatusNotFound, "episode_not_found", "no such episode")
		return
	}
	s.writeWatch(w, r, catalog.WatchTarget{Season: season, Episode: episode}, r.Method == http.MethodPut)
}

// PUT|DELETE /api/series/{id}/seasons/{number}/watched → mark every aired
// episode of the season watched, or unmark them all.
func (s *server) handleSeasonWatched(w http.ResponseWriter, r *http.Request) {
	season := numberParam(r, "number")
	if season < 0 {
		writeError(w, http.StatusNotFound, "season_not_found", "no such season")
		return
	}
	s.writeWatch(w, r, catalog.WatchTarget{Season: season}, r.Method == http.MethodPut)
}

// POST /api/series/{id}/watched-up-to {"season": 2, "episode": 5} → mark that
// episode and every aired regular episode before it watched.
func (s *server) handleWatchedUpTo(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Season  *int `json:"season"`
		Episode *int `json:"episode"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	p := problems{}
	switch {
	case req.Season == nil:
		p.add("season", problemRequired)
	case *req.Season < 1: // Specials have no order to mark "up to"
		p.add("season", problemInvalid)
	}
	switch {
	case req.Episode == nil:
		p.add("episode", problemRequired)
	case *req.Episode < 1:
		p.add("episode", problemInvalid)
	}
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	s.writeWatch(w, r, catalog.WatchTarget{Season: *req.Season, Episode: *req.Episode, UpTo: true}, true)
}
