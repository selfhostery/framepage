package server

import (
	"errors"
	"net/http"

	"framepage/internal/anilist"
	"framepage/internal/catalog"
	"framepage/internal/store"
)

// mangaJSON is a manga with its details (GET /api/manga/{id}), texts in one
// language. Every field is always there; what is not known is null (or []).
// title is the English name, else the romaji; originalTitle the original
// (Japanese, Korean, …), else the romaji.
type mangaJSON struct {
	movieSummaryJSON
	// AniListID and AniListURL are for the link to the manga on AniList; the
	// number is not an id to use with this API.
	AniListID  int     `json:"anilistId"`
	AniListURL string  `json:"anilistUrl"`
	English    *string `json:"titleEnglish"`
	Romaji     *string `json:"titleRomaji"`
	Native     *string `json:"titleNative"`
	// Creators are its author and artist (Story, Art or Story & Art), in
	// AniList's order.
	Creators []mangaCreatorJSON `json:"creators"`
	// Format: manga or one_shot. Publication: finished, releasing,
	// not_yet_released, cancelled or hiatus (null when AniList doesn't say).
	Format      string   `json:"format"`
	Publication *string  `json:"publication"`
	StartDate   *string  `json:"startDate"` // YYYY-MM-DD, null unless AniList has the whole date
	EndYear     *int     `json:"endYear"`
	Chapters    *int     `json:"chapters"` // null while it is coming out, or when AniList doesn't know
	Volumes     *int     `json:"volumes"`
	Country     *string  `json:"country"` // where it comes from (ISO 3166-1), e.g. JP
	Genres      []string `json:"genres"`
	Tags        []string `json:"tags"` // the best fitting first, without spoilers, at most ten
	Overview    *string  `json:"overview"`
	// Categories: manga, manhwa, manhua, manfra or oel_manga (docs/title-categories.md).
	Categories       []string `json:"categories"`
	CategoriesManual bool     `json:"categoriesManual"`
}

// mangaCreatorJSON is a maker of a manga: the person and their job.
type mangaCreatorJSON struct {
	Person personJSON `json:"person"`
	Job    string     `json:"job"` // Story, Art or Story & Art
}

func toMangaJSON(p catalog.MangaPage, lang string) mangaJSON {
	t, m := p.Title, p.Info
	creators := make([]mangaCreatorJSON, 0, len(p.Creators))
	for i, c := range p.CreatorsIn(lang) {
		creators = append(creators, mangaCreatorJSON{Person: toPersonJSON(c), Job: p.Creators[i].Job})
	}
	var country *string
	if len(t.Countries) > 0 {
		country = &t.Countries[0]
	}
	return mangaJSON{
		movieSummaryJSON: toSummaryJSON(t, lang, p.Entry),
		AniListID:        t.AniListID, AniListURL: anilist.MangaURL(t.AniListID),
		English: strPtr(m.English), Romaji: strPtr(m.Romaji), Native: strPtr(m.Native),
		Creators: creators, Format: m.Format, Publication: strPtr(m.Publication), StartDate: strPtr(t.ReleaseDate),
		EndYear: m.EndYear, Chapters: m.Chapters, Volumes: m.Volumes, Country: country,
		Genres: nonNil(m.Genres), Tags: nonNil(m.Tags), Overview: strPtr(t.Text(lang).Overview),
		Categories: nonNil(t.Categories), CategoriesManual: t.CategoriesManual,
	}
}

// writeAniListError answers for AniList failures; false if err is something else.
func (s *server) writeAniListError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, anilist.ErrRateLimited):
		writeError(w, http.StatusTooManyRequests, "anilist_rate_limited", "AniList asks to slow down; try again in a minute")
	case errors.Is(err, anilist.ErrUnavailable):
		s.Logger.Warn("anilist unavailable", "err", err)
		writeError(w, http.StatusBadGateway, "anilist_unavailable", "AniList is not reachable right now")
	default:
		return false
	}
	return true
}

// GET /api/manga/{id}?lang=… → the manga for its page, always from the
// catalog: the first time anyone opens a manga the catalog lacks, it is
// imported from AniList (the only time it waits on AniList).
func (s *server) handleManga(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	p, err := s.movies.Manga(r.Context(), u.ID, r.PathValue("id"))
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		writeError(w, http.StatusNotFound, "manga_not_found", "no such manga")
		return
	case err != nil:
		s.writeSourceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toMangaJSON(p, langOf(r)))
}

// GET /api/search/manga?q=…&lang=… → {"anilist", "manga", "people"}: the
// catalog's manga and AniList's as one ranked list, and the people AniList
// found by their name. The same for every tab, so a phrase asks AniList once.
func (s *server) handleSearchManga(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	res, err := s.movies.SearchManga(r.Context(), u.ID, r.URL.Query().Get("q"), langOf(r))
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"anilist": res.AniList, "manga": hitsJSON(res.Manga), "people": hitsJSON(res.People)})
}

// personMangaJSON is a manga on a person's page, with the person's role on it.
type personMangaJSON struct {
	searchItemJSON
	Role string `json:"role"` // Story, Art, Story & Art, or AniList's name of another role
}

func toPersonMangaJSON(items []catalog.MangaItem) []personMangaJSON {
	out := make([]personMangaJSON, 0, len(items))
	for _, m := range items {
		out = append(out, personMangaJSON{searchItemJSON: searchItemJSON{movieSummaryJSON: movieSummaryJSON{
			ID: m.PublicID, Title: m.Title, OriginalTitle: m.OriginalTitle, Year: m.Year, PosterPath: m.CoverPath, Entry: optEntryJSON(m.Entry),
		}, Type: store.TitleTypeManga}, Role: m.Role})
	}
	return out
}
