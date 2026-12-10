package server

import (
	"encoding/json"
	"net/http"
	"slices"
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
	// DeclineRest declines every other suggestion the sync screen showed
	// (read as of AsOf): its "Decline all", and Sync on the first connection.
	DeclineRest bool       `json:"declineRest"`
	AsOf        *time.Time `json:"asOf"`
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

// maxSuggestionAnswers bounds one request's answers (the web app sends
// more in several requests).
const maxSuggestionAnswers = 5000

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
	if req.DeclineRest && req.AsOf == nil {
		writeValidation(w, map[string]string{"asOf": "required"})
		return
	}
	if len(req.Accept)+len(req.Decline) == 0 && !req.DeclineRest {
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
	answers := store.SuggestionAnswers{Accept: accept, Decline: decline, DeclineRest: req.DeclineRest}
	if req.AsOf != nil {
		answers.AsOf = *req.AsOf
	}
	res, err := s.movies.ApplySuggestions(r.Context(), u.ID, answers)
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
	// Offer is an administrator's offer (kind link_offer); null otherwise.
	Offer *bellOfferJSON `json:"offer"`
	// Server and Account name what a media server's problem is about: the
	// server (server_down, link_paused) and the Plex account (plex_signin,
	// link_paused); null otherwise.
	Server  *string `json:"server"`
	Account *string `json:"account"`
}

// bellOfferJSON is an administrator's offer to link a Plex account, as the
// bell shows it: the link (answered with POST
// /api/me/media/accounts/{accountId}/accept or decline), the Plex account,
// its server and who offered it.
type bellOfferJSON struct {
	AccountID int64   `json:"accountId"`
	Account   string  `json:"account"`
	Server    string  `json:"server"`
	By        *string `json:"by"`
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
	var offers map[int64]store.MediaOffer
	for _, n := range b.Notifications {
		if n.Kind == "link_offer" && offers == nil {
			if offers, err = s.media.Offers(r.Context(), u.ID); err != nil {
				s.internalError(w, r, err)
				return
			}
		}
	}
	for _, n := range b.Notifications {
		j := notificationJSON{ID: n.ID, Kind: n.Kind, CreatedAt: n.CreatedAt, Server: nullString(n.Server), Account: nullString(n.Account)}
		if n.Kind == "link_offer" {
			o, ok := offers[n.RefID]
			if !ok || o.State != "offered" {
				// Withdrawn or answered meanwhile.
				out.Count--
				continue
			}
			j.Offer = &bellOfferJSON{AccountID: n.RefID, Account: o.AccountName, Server: o.ServerName, By: nullString(o.OfferedBy)}
		}
		out.Notifications = append(out.Notifications, j)
	}
	writeJSON(w, http.StatusOK, out)
}

// The sync screen (docs/media-servers.md, "Screens").

// suggestionRowJSON is an open suggestion as the sync screen shows it.
type suggestionRowJSON struct {
	suggestionJSON
	Group   string            `json:"group"`
	Title   bellTitleJSON     `json:"title"`
	Current suggestionNowJSON `json:"current"`
	// Library is the title's library on the server; null when unknown.
	Library *string `json:"library"`
	// RemovedAt: when the user removed the title from the list (a newer play
	// suggests adding it again); null when not.
	RemovedAt *time.Time `json:"removedAt"`
	// Progress: how far the movie was played in Plex, in percent, when a
	// play is in progress; null when not.
	Progress *int `json:"progress"`
}

// suggestionNowJSON is what the user has now: the status (null when the
// title is not in the list) and the rating.
type suggestionNowJSON struct {
	Status *string  `json:"status"`
	Rating *float64 `json:"rating"`
}

type suggestionGroupsJSON struct {
	Add      int `json:"add"`
	Status   int `json:"status"`
	Episodes int `json:"episodes"`
	Rating   int `json:"rating"`
}

type suggestionsPageJSON struct {
	// AsOf is the moment the list is read as of: the next pages and the
	// answers that decline the rest send it back.
	AsOf time.Time `json:"asOf"`
	// First: the first connection's suggestions wait (the bell said they are
	// ready); Sync declines the rows left unticked.
	First bool `json:"first"`
	// Reading: an account is read for the first time; its suggestions come
	// all together when it is done (the bell says so), no rows until then.
	Reading bool `json:"reading"`
	// Total and Titles count every open suggestion and their titles;
	// Matching the ones the filters match, Groups those by group (without
	// the group filter).
	Total    int                  `json:"total"`
	Titles   int                  `json:"titles"`
	Matching int                  `json:"matching"`
	Groups   suggestionGroupsJSON `json:"groups"`
	Items    []suggestionRowJSON  `json:"items"`
	// Next is the offset of the next page; null after the last.
	Next *int `json:"next"`
}

const (
	suggestionPageSize    = 200
	maxSuggestionPageSize = 500
	maxSuggestionQuery    = 200
)

// handleSuggestions is the sync screen: one page of the user's open
// suggestions, from the database only. Filters: type (movie, series),
// server and library, group, q (a part of the title); offset and limit;
// asOf, given back by the first page, keeps the list stable while the user
// looks at it.
func (s *server) handleSuggestions(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r)
	q := r.URL.Query()
	p := problems{}
	f := store.SuggestionFilter{Limit: suggestionPageSize, Type: q.Get("type"), Group: q.Get("group"),
		Query: q.Get("q"), LibraryKey: q.Get("library")}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			p.add("offset", problemInvalid)
		}
		f.Offset = n
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxSuggestionPageSize {
			p.add("limit", problemInvalid)
		}
		f.Limit = n
	}
	if f.Type != "" && f.Type != store.TitleTypeMovie && f.Type != store.TitleTypeSeries {
		p.add("type", problemInvalid)
	}
	if f.Group != "" && !slices.Contains(store.SuggestionGroups, f.Group) {
		p.add("group", problemInvalid)
	}
	if v := q.Get("server"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 {
			p.add("server", problemInvalid)
		}
		f.ServerID = n
	}
	if f.LibraryKey != "" && f.ServerID == 0 {
		p.add("server", "required")
	}
	if len([]rune(f.Query)) > maxSuggestionQuery {
		p.add("q", "too_long")
	}
	asOf := s.movies.Now().UTC().Truncate(time.Millisecond)
	if v := q.Get("asOf"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			p.add("asOf", problemInvalid)
		}
		asOf = t.UTC()
	}
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	f.AsOf = asOf
	page, err := s.movies.SuggestionsPage(r.Context(), u.ID, f)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	lang := langOf(r)
	out := suggestionsPageJSON{AsOf: asOf, First: page.First, Reading: page.Reading, Total: page.Total, Titles: page.Titles, Matching: page.Matching,
		Groups: suggestionGroupsJSON{Add: page.Groups[store.GroupAdd], Status: page.Groups[store.GroupStatus],
			Episodes: page.Groups[store.GroupEpisodes], Rating: page.Groups[store.GroupRating]},
		Items: make([]suggestionRowJSON, 0, len(page.Rows))}
	for _, row := range page.Rows {
		v := catalog.SuggestionView{Suggestion: row.Suggestion}
		for _, e := range row.EpisodeNumbers {
			v.EpisodeNumbers = append(v.EpisodeNumbers, catalog.EpisodeNumber{Season: e[0], Number: e[1]})
		}
		tx := row.Title.Text(lang)
		j := suggestionRowJSON{suggestionJSON: toSuggestionsJSON([]catalog.SuggestionView{v})[0], Group: row.Group,
			Title:   bellTitleJSON{ID: row.Title.PublicID, Type: row.Title.Type, Title: tx.Title, Year: row.Title.Year, PosterPath: tx.PosterPath},
			Current: suggestionNowJSON{Status: nullString(row.EntryStatus), Rating: ratingFromHalves(row.EntryRating)},
			Library: nullString(row.Library), Progress: row.Progress}
		if !row.RemovedAt.IsZero() {
			at := row.RemovedAt
			j.RemovedAt = &at
		}
		out.Items = append(out.Items, j)
	}
	if next := f.Offset + len(page.Rows); len(page.Rows) == f.Limit && next < page.Matching {
		out.Next = &next
	}
	writeJSON(w, http.StatusOK, out)
}
