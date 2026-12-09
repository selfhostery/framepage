package server

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"framepage/internal/catalog"
	"framepage/internal/store"
)

// Suggestions from the media servers and the bell (docs/media-servers.md):
// the open suggestions of a title come with the movie and the series; the
// user accepts or declines them here, and the bell counts what waits.

// suggestionJSON is an open suggestion for a title. A list suggestion has
// status (what the title becomes) and episodes (to tick; [] for a movie);
// a rating suggestion has rating (0.5 to 10, null: remove the rating).
type suggestionJSON struct {
	ID      int64  `json:"id"`
	Version int    `json:"version"`
	Kind    string `json:"kind"`
	Status  string `json:"status,omitempty"`
	// Episodes are always there for a list suggestion (omitempty would drop
	// an empty one): see toSuggestionsJSON.
	Episodes *[]episodeNumberJSON `json:"episodes,omitempty"`
	// "null" is kept: only a missing value is left out.
	Rating  json.RawMessage `json:"rating,omitempty"`
	Server  *string         `json:"server"`
	EventAt time.Time       `json:"eventAt"`
}

type episodeNumberJSON struct {
	Season int `json:"season"`
	Number int `json:"number"`
}

func toSuggestionsJSON(in []catalog.SuggestionView) []suggestionJSON {
	out := make([]suggestionJSON, 0, len(in))
	for _, sg := range in {
		j := suggestionJSON{ID: sg.ID, Version: sg.Version, Kind: sg.Kind, EventAt: sg.EventAt, Server: strPtr(sg.ServerName)}
		if sg.Kind == store.SuggestRating {
			j.Rating = json.RawMessage("null")
			if v := ratingFromHalves(sg.Rating); v != nil {
				j.Rating = json.RawMessage(strconv.FormatFloat(*v, 'f', -1, 64))
			}
		} else {
			j.Status = sg.Status
			eps := make([]episodeNumberJSON, 0, len(sg.EpisodeNumbers))
			for _, e := range sg.EpisodeNumbers {
				eps = append(eps, episodeNumberJSON{Season: e.Season, Number: e.Number})
			}
			j.Episodes = &eps
		}
		out = append(out, j)
	}
	return out
}

type suggestionRefJSON struct {
	ID      int64 `json:"id"`
	Version int   `json:"version"`
}

type applySuggestionsRequest struct {
	Accept  []suggestionRefJSON `json:"accept"`
	Decline []suggestionRefJSON `json:"decline"`
}

type skippedSuggestionJSON struct {
	ID     int64  `json:"id"`
	Reason string `json:"reason"`
}

type applySuggestionsJSON struct {
	Added    int                     `json:"added"`
	Changed  int                     `json:"changed"`
	Rated    int                     `json:"rated"`
	Declined int                     `json:"declined"`
	Skipped  []skippedSuggestionJSON `json:"skipped"`
}

// maxSuggestionAnswers bounds one request's answers.
const maxSuggestionAnswers = 1000

// handleApplySuggestions accepts and declines the user's suggestions in one
// transaction. A suggestion that changed since the user saw it (another
// version), is no longer open or isn't theirs is left as it is and listed
// in skipped, as is a rating the list doesn't allow now.
func (s *server) handleApplySuggestions(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	var req applySuggestionsRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.Accept)+len(req.Decline) == 0 {
		writeValidation(w, map[string]string{"accept": "required"})
		return
	}
	if len(req.Accept)+len(req.Decline) > maxSuggestionAnswers {
		writeValidation(w, map[string]string{"accept": "too_long"})
		return
	}
	seen := map[int64]bool{}
	refs := func(field string, in []suggestionRefJSON) ([]store.SuggestionRef, bool) {
		out := make([]store.SuggestionRef, 0, len(in))
		for _, x := range in {
			if x.ID <= 0 || x.Version <= 0 || seen[x.ID] {
				writeValidation(w, map[string]string{field: "invalid"})
				return nil, false
			}
			seen[x.ID] = true
			out = append(out, store.SuggestionRef{ID: x.ID, Version: x.Version})
		}
		return out, true
	}
	accept, ok := refs("accept", req.Accept)
	if !ok {
		return
	}
	decline, ok := refs("decline", req.Decline)
	if !ok {
		return
	}
	res, err := s.movies.ApplySuggestions(r.Context(), u.ID, accept, decline)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	out := applySuggestionsJSON{Added: res.Added, Changed: res.Changed, Rated: res.Rated, Declined: res.Declined,
		Skipped: make([]skippedSuggestionJSON, 0, len(res.Skipped))}
	for _, sk := range res.Skipped {
		out.Skipped = append(out.Skipped, skippedSuggestionJSON{ID: sk.ID, Reason: sk.Reason})
	}
	writeJSON(w, http.StatusOK, out)
}

// bellTitleJSON is a title with suggestions, as the bell names it.
type bellTitleJSON struct {
	ID         string `json:"id"`
	Type       string `json:"type"` // "movie" or "series"
	Title      string `json:"title"`
	Year       *int   `json:"year"`
	PosterPath string `json:"posterPath"` // "" when there is none
}

type bellSuggestionsJSON struct {
	// Titles counts the titles with open suggestions; Recent are the newest
	// of them.
	Titles int             `json:"titles"`
	Recent []bellTitleJSON `json:"recent"`
}

type notificationJSON struct {
	ID        int64     `json:"id"`
	Kind      string    `json:"kind"`
	CreatedAt time.Time `json:"createdAt"`
}

type bellJSON struct {
	// Count is what waits: the titles with suggestions and the
	// notifications.
	Count         int                 `json:"count"`
	Suggestions   bellSuggestionsJSON `json:"suggestions"`
	Notifications []notificationJSON  `json:"notifications"`
}

// handleNotifications is the bell: what waits for the user's decision.
func (s *server) handleNotifications(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	b, err := s.movies.Bell(r.Context(), u.ID)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	lang := langOf(r)
	out := bellJSON{
		Count:         b.SuggestionTitles + len(b.Notifications),
		Suggestions:   bellSuggestionsJSON{Titles: b.SuggestionTitles, Recent: make([]bellTitleJSON, 0, len(b.Titles))},
		Notifications: make([]notificationJSON, 0, len(b.Notifications)),
	}
	for _, t := range b.Titles {
		tx := t.Text(lang)
		out.Suggestions.Recent = append(out.Suggestions.Recent, bellTitleJSON{ID: t.PublicID, Type: t.Type, Title: tx.Title,
			Year: t.Year, PosterPath: tx.PosterPath})
	}
	for _, n := range b.Notifications {
		out.Notifications = append(out.Notifications, notificationJSON{ID: n.ID, Kind: n.Kind, CreatedAt: n.CreatedAt})
	}
	writeJSON(w, http.StatusOK, out)
}
