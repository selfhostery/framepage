package tmdb

import (
	"context"
	"net/url"
)

// External sources Find looks up.
const (
	SourceIMDb     = "imdb_id"
	SourceWikidata = "wikidata_id" // people only
	SourceTVDB     = "tvdb_id"
)

// Found is what /find answers for an id in another catalog: the movies, the
// series and the people (their TMDB ids) with that id (usually one of them,
// or none).
type Found struct {
	Movies []SearchResult
	Series []SearchResult
	People []int
}

// Find looks up a movie, a series or a person by their id in another catalog
// (source SourceIMDb with "tt0816692" or "nm0000175", SourceTVDB with "81189",
// SourceWikidata with "Q39829"), with titles in lang
// ("ru"/"en"/"de"). Series come with the movie fields filled, like SearchSeries.
func (c *Client) Find(ctx context.Context, key Key, source, id, lang string) (Found, error) {
	var body struct {
		Movies []SearchResult `json:"movie_results"`
		Series []SearchResult `json:"tv_results"`
		People []struct {
			ID int `json:"id"`
		} `json:"person_results"`
	}
	err := c.get(ctx, key, "/find/"+url.PathEscape(id), map[string]string{
		"external_source": source, "language": tmdbLanguage(lang),
	}, &body)
	for i := range body.Movies {
		body.Movies[i].MediaType = MediaMovie
	}
	for i := range body.Series {
		body.Series[i].MediaType = MediaTV
		body.Series[i].asMovieFields()
	}
	var people []int
	for _, p := range body.People {
		if p.ID > 0 {
			people = append(people, p.ID)
		}
	}
	return Found{Movies: body.Movies, Series: body.Series, People: people}, err
}
