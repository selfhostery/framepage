package server

import (
	"errors"
	"net/http"
	"strconv"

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
		Genres: nonNil(tx.Genres), Countries: nonNil(t.Countries), OriginalLanguage: strPtr(t.OriginalLanguage),
		Networks: nonNil(p.Info.Networks), Companies: nonNil(t.Companies), AgeRating: toAgeRatingJSON(t, lang),
		Overview: strPtr(tx.Overview), BackdropPath: strPtr(tx.BackdropPath),
		VoteAverage: t.VoteAverage, VoteCount: t.VoteCount, IMDbID: t.IMDbID,
		PosterCustom: t.PosterChoices[lang] != "",
		Cast:         toSeriesCastJSON(sum.Cast), Makers: toMakersJSON(sum.Makers), CastCount: sum.CastCount, CrewCount: sum.CrewCount,
		Trailer:    toTrailerJSON(catalog.MainTrailer(p.Videos, lang, t.OriginalLanguage)),
		VideoCount: len(catalog.VideosIn(p.Videos, lang, t.OriginalLanguage)),
		Seasons:    make([]seasonSummaryJSON, 0, len(p.Seasons)),
	}
	for _, se := range p.Seasons {
		out.Seasons = append(out.Seasons, toSeasonSummaryJSON(se, lang))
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
	u, _ := currentUser(r)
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
	v, err := s.movies.Season(r.Context(), id, number)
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
	for _, e := range v.Episodes {
		tx := catalog.EpisodeText(e, lang)
		out.Episodes = append(out.Episodes, episodeJSON{Number: e.Number, Name: strPtr(tx.Name), Overview: strPtr(tx.Overview),
			AirDate: strPtr(e.AirDate), Runtime: e.Runtime, StillPath: strPtr(e.StillPath),
			VoteAverage: e.VoteAverage, VoteCount: e.VoteCount, Kind: strPtr(e.Kind)})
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
	full := catalog.FullCredits(rows, langOf(r))
	out := struct {
		Cast        []seriesCastJSON `json:"cast"`
		Departments []departmentJSON `json:"departments"`
	}{Cast: toSeriesCastJSON(full.Cast), Departments: toCreditsJSON(full).Departments}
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
