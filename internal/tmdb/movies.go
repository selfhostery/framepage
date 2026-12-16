package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// Key is a stored TMDB key with its detected format.
type Key struct {
	Value  string
	Format KeyFormat
}

// ErrNotFound means TMDB has no such movie or person.
var ErrNotFound = errors.New("tmdb: not found")

// tmdbLanguage maps app locales to TMDB language codes.
func tmdbLanguage(lang string) string {
	switch lang {
	case "ru":
		return "ru-RU"
	case "de":
		return "de-DE"
	default:
		return "en-US"
	}
}

// SearchResult is one movie from /search/movie, or (SearchSeries,
// SearchMulti) a series: their fields are made the movie's, and MediaType
// says which it is.
type SearchResult struct {
	ID               int     `json:"id"`
	MediaType        string  `json:"media_type"` // "movie" or "tv"
	Title            string  `json:"title"`
	OriginalTitle    string  `json:"original_title"`
	OriginalLanguage string  `json:"original_language"`
	ReleaseDate      string  `json:"release_date"`
	Name             string  `json:"name"`           // a series' title
	OriginalName     string  `json:"original_name"`  // a series' original title
	FirstAirDate     string  `json:"first_air_date"` // a series' first episode
	PosterPath       string  `json:"poster_path"`
	BackdropPath     string  `json:"backdrop_path"`
	Overview         string  `json:"overview"`
	VoteAverage      float64 `json:"vote_average"`
	VoteCount        int     `json:"vote_count"`
	Popularity       float64 `json:"popularity"`
}

// Movie is /movie/{id} with credits.
type Movie struct {
	ID               int     `json:"id"`
	IMDbID           string  `json:"imdb_id"` // "tt…", "" or null when TMDB has none
	Title            string  `json:"title"`
	OriginalTitle    string  `json:"original_title"`
	OriginalLanguage string  `json:"original_language"`
	ReleaseDate      string  `json:"release_date"`
	Runtime          int     `json:"runtime"`
	Overview         string  `json:"overview"`
	PosterPath       string  `json:"poster_path"`
	BackdropPath     string  `json:"backdrop_path"`
	VoteAverage      float64 `json:"vote_average"`
	VoteCount        int     `json:"vote_count"`
	Genres           []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"genres"`
	ProductionCountries []struct {
		ISO string `json:"iso_3166_1"`
	} `json:"production_countries"`
	Budget              int64 `json:"budget"`  // US dollars, 0 = unknown
	Revenue             int64 `json:"revenue"` // US dollars, 0 = unknown
	ProductionCompanies []struct {
		Name string `json:"name"`
	} `json:"production_companies"`
	ReleaseDates struct {
		Results []CountryReleases `json:"results"`
	} `json:"release_dates"`
	Credits struct {
		Cast []CastMember `json:"cast"`
		Crew []CrewMember `json:"crew"`
	} `json:"credits"`
	// Videos are only the languages the request asked for (see Client.Movie).
	Videos struct {
		Results []Video `json:"results"`
	} `json:"videos"`
	// BelongsToCollection is the movie's franchise; nil when it has none.
	BelongsToCollection *struct {
		ID int `json:"id"`
	} `json:"belongs_to_collection"`
}

// Video is one video of a movie. Only YouTube ones are kept (Videos).
type Video struct {
	Key         string `json:"key"`
	Site        string `json:"site"`
	Type        string `json:"type"`
	Name        string `json:"name"`
	Official    bool   `json:"official"`
	PublishedAt string `json:"published_at"`
	Language    string `json:"iso_639_1"` // "" or null: no language
}

var youTubeKey = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// ValidVideoKey reports whether key is the shape of a YouTube video id.
func ValidVideoKey(key string) bool { return youTubeKey.MatchString(key) }

// YouTubeVideos keeps the videos that are on YouTube with a key of its shape:
// the key goes into addresses, so nothing else may through.
func YouTubeVideos(list []Video) []Video {
	out := make([]Video, 0, len(list))
	for _, v := range list {
		if v.Site == "YouTube" && ValidVideoKey(v.Key) {
			out = append(out, v)
		}
	}
	return out
}

// CountryReleases is a movie's releases in one country.
type CountryReleases struct {
	Country  string        `json:"iso_3166_1"`
	Releases []ReleaseDate `json:"release_dates"`
}

// ReleaseDate is one release. Type: 1 premiere, 2 theatrical (limited),
// 3 theatrical, 4 digital, 5 physical, 6 TV.
type ReleaseDate struct {
	Certification string `json:"certification"`
	Date          string `json:"release_date"` // "2024-02-29T00:00:00.000Z"
	Type          int    `json:"type"`
}

// CompanyNames lists the production companies' names in TMDB order.
func (m Movie) CompanyNames() []string {
	out := make([]string, 0, len(m.ProductionCompanies))
	for _, c := range m.ProductionCompanies {
		if c.Name != "" {
			out = append(out, c.Name)
		}
	}
	return out
}

// CastMember is one actor of a movie, in TMDB's billing order (Order).
type CastMember struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Character   string `json:"character"`
	Order       int    `json:"order"`
	ProfilePath string `json:"profile_path"`
	KnownFor    string `json:"known_for_department"`
}

// CrewMember is one crew credit of a movie: a person can have several.
type CrewMember struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Department  string `json:"department"`
	Job         string `json:"job"`
	ProfilePath string `json:"profile_path"`
	KnownFor    string `json:"known_for_department"`
}

// Directors lists the movie's directors in TMDB order.
func (m Movie) Directors() []string {
	var out []string
	for _, c := range m.Credits.Crew {
		if c.Job == "Director" {
			out = append(out, c.Name)
		}
	}
	return out
}

// GenreNames lists genre names in the language the movie was fetched in.
func (m Movie) GenreNames() []string {
	out := make([]string, 0, len(m.Genres))
	for _, g := range m.Genres {
		out = append(out, g.Name)
	}
	return out
}

// Countries lists production country codes.
func (m Movie) Countries() []string {
	out := make([]string, 0, len(m.ProductionCountries))
	for _, c := range m.ProductionCountries {
		out = append(out, c.ISO)
	}
	return out
}

// get performs an authenticated GET and decodes JSON into out.
func (c *Client) get(ctx context.Context, key Key, path string, params map[string]string, out any) error {
	req, err := c.request(ctx, key.Value, key.Format, path)
	if err != nil {
		return err
	}
	q := req.URL.Query()
	for k, v := range params {
		q.Set(k, v)
	}
	req.URL.RawQuery = q.Encode()
	resp, err := c.http.Do(req)
	if err != nil {
		return ErrUnavailable // never wrap: the URL may hold ?api_key=
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return ErrRejected
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusTooManyRequests:
		return ErrRateLimited
	default:
		return fmt.Errorf("%w (status %d)", ErrUnavailable, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("%w: bad response: %v", ErrUnavailable, err)
	}
	return nil
}

// SearchMovies returns the first page of TMDB movie search results in lang ("ru"/"en"/"de").
func (c *Client) SearchMovies(ctx context.Context, key Key, query, lang string) ([]SearchResult, error) {
	var body struct {
		Results []SearchResult `json:"results"`
	}
	err := c.get(ctx, key, "/search/movie", map[string]string{
		"query": query, "language": tmdbLanguage(lang), "include_adult": "false", "page": "1",
	}, &body)
	return body.Results, err
}

// Image is one poster from /movie/{id}/images.
type Image struct {
	FilePath string  `json:"file_path"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	ISO      *string `json:"iso_639_1"` // nil: no text on the image
}

// MoviePosters returns the movie's posters with text in lang ("ru"/"en"/"de"), in
// TMDB order. Textless posters and other languages are left out.
func (c *Client) MoviePosters(ctx context.Context, key Key, id int, lang string) ([]Image, error) {
	var body struct {
		Posters []Image `json:"posters"`
	}
	err := c.get(ctx, key, "/movie/"+strconv.Itoa(id)+"/images", map[string]string{"include_image_language": lang}, &body)
	if err != nil {
		return nil, err
	}
	out := make([]Image, 0, len(body.Posters))
	for _, p := range body.Posters {
		if p.ISO != nil && *p.ISO == lang && p.FilePath != "" {
			out = append(out, p)
		}
	}
	return out, nil
}

// VideoLanguages are the video languages every movie request asks for: TMDB
// answers only with videos in the request's own language (and English)
// unless told, and "null" is the videos with no language.
const VideoLanguages = "ru,en,de,null"

// Movie returns full details with credits, release dates and videos in lang
// ("ru"/"en"/"de"). The videos come in Russian, English, German and with no language; a
// movie in another original language needs Videos besides.
func (c *Client) Movie(ctx context.Context, key Key, id int, lang string) (Movie, error) {
	var m Movie
	err := c.get(ctx, key, "/movie/"+strconv.Itoa(id), map[string]string{
		"language": tmdbLanguage(lang), "append_to_response": "credits,release_dates,videos",
		"include_video_language": VideoLanguages,
	}, &m)
	return m, err
}

// Videos returns the movie's videos in the given languages (ISO 639-1 codes),
// YouTube ones only.
func (c *Client) Videos(ctx context.Context, key Key, id int, langs ...string) ([]Video, error) {
	var body struct {
		Results []Video `json:"results"`
	}
	err := c.get(ctx, key, "/movie/"+strconv.Itoa(id)+"/videos", map[string]string{
		"include_video_language": strings.Join(langs, ","),
	}, &body)
	if err != nil {
		return nil, err
	}
	return YouTubeVideos(body.Results), nil
}

// Person is /person/{id} with the movies and series they are credited on.
type Person struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	Biography    string `json:"biography"`
	Birthday     string `json:"birthday"`
	Deathday     string `json:"deathday"`
	PlaceOfBirth string `json:"place_of_birth"`
	IMDbID       string `json:"imdb_id"`
	ProfilePath  string `json:"profile_path"`
	KnownFor     string `json:"known_for_department"`
	// ExternalIDs tie the person to other catalogs: Wikidata to an author
	// on Open Library.
	ExternalIDs struct {
		WikidataID string `json:"wikidata_id"`
	} `json:"external_ids"`
	// CombinedCredits are the movies and the series together, each marked
	// with its MediaType.
	CombinedCredits struct {
		Cast []PersonCast `json:"cast"`
		Crew []PersonCrew `json:"crew"`
	} `json:"combined_credits"`
}

// PersonTitle is the movie or the series of one credit in a person's answer.
// A series' own fields (name, first air date) are copied to the movie ones
// when it is read, so callers read one set.
type PersonTitle struct {
	ID            int    `json:"id"`
	MediaType     string `json:"media_type"` // MediaMovie or MediaTV
	Title         string `json:"title"`
	OriginalTitle string `json:"original_title"`
	ReleaseDate   string `json:"release_date"`
	PosterPath    string `json:"poster_path"`
	Name          string `json:"name"`
	OriginalName  string `json:"original_name"`
	FirstAirDate  string `json:"first_air_date"`
	EpisodeCount  int    `json:"episode_count"` // series only
}

// PersonCast is a role the person played.
type PersonCast struct {
	PersonTitle
	Character string `json:"character"`
	Order     int    `json:"order"`
}

// PersonCrew is a job the person did.
type PersonCrew struct {
	PersonTitle
	Department string `json:"department"`
	Job        string `json:"job"`
}

func (t *PersonTitle) asMovieFields() {
	if t.MediaType != MediaTV {
		return
	}
	t.Title, t.OriginalTitle, t.ReleaseDate = t.Name, t.OriginalName, t.FirstAirDate
}

// Person returns a person's details with their movie and series credits in
// lang ("ru"/"en"/"de"); ErrNotFound when TMDB doesn't know them.
func (c *Client) Person(ctx context.Context, key Key, id int, lang string) (Person, error) {
	var p Person
	err := c.get(ctx, key, "/person/"+strconv.Itoa(id), map[string]string{
		"language": tmdbLanguage(lang), "append_to_response": "combined_credits,external_ids",
	}, &p)
	for i := range p.CombinedCredits.Cast {
		p.CombinedCredits.Cast[i].asMovieFields()
	}
	for i := range p.CombinedCredits.Crew {
		p.CombinedCredits.Crew[i].asMovieFields()
	}
	return p, err
}

// Collection is /collection/{id}: a franchise with its movies.
type Collection struct {
	ID           int              `json:"id"`
	Name         string           `json:"name"`
	Overview     string           `json:"overview"`
	PosterPath   string           `json:"poster_path"`
	BackdropPath string           `json:"backdrop_path"`
	Parts        []CollectionPart `json:"parts"`
}

// CollectionPart is one movie of a collection.
type CollectionPart struct {
	ID            int    `json:"id"`
	Title         string `json:"title"`
	OriginalTitle string `json:"original_title"`
	ReleaseDate   string `json:"release_date"` // "" when unknown
	PosterPath    string `json:"poster_path"`
}

// Collection returns a franchise with its movies in lang ("ru"/"en"/"de");
// ErrNotFound when TMDB doesn't know it.
func (c *Client) Collection(ctx context.Context, key Key, id int, lang string) (Collection, error) {
	var col Collection
	err := c.get(ctx, key, "/collection/"+strconv.Itoa(id), map[string]string{"language": tmdbLanguage(lang)}, &col)
	return col, err
}
