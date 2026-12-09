package tmdb

import (
	"context"
	"net/url"
)

// External sources Find looks up.
const (
	SourceIMDb = "imdb_id"
	SourceTVDB = "tvdb_id"
)

// Found is what /find answers for an id in another catalog: the movies and
// the series with that id (usually one of them, or none).
type Found struct {
	Movies []SearchResult
	Series []SearchResult
}

// Find looks up a movie or a series by its id in another catalog (source
// SourceIMDb with "tt0816692", SourceTVDB with "81189"), with titles in lang
// ("ru"/"en"). Series come with the movie fields filled, like SearchSeries.
func (c *Client) Find(ctx context.Context, key Key, source, id, lang string) (Found, error) {
	var body struct {
		Movies []SearchResult `json:"movie_results"`
		Series []SearchResult `json:"tv_results"`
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
	return Found{Movies: body.Movies, Series: body.Series}, err
}
