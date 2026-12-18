package server

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"framepage/internal/catalog"
	"framepage/internal/media"
	"framepage/internal/store"
)

// Import from Plex (docs/media-servers.md, "Import from Plex"): the
// libraries an account reads, the import page and the import itself, and
// ignoring an item that isn't matched. Everything reads and writes the
// local database only; what is read from Plex is read in the background.

const (
	importPageSize    = 100
	maxImportPageSize = 500
	maxImportTitles   = 10000
	maxImportQuery    = 200
)

// PUT /api/me/media/server-accounts/{id}/libraries {libraries: [{server,
// key}]} → {accounts, syncing, unmatched}: the libraries of the account
// Framepage reads, all of them (the others are off at once). The first
// choice starts the account's first read; a library turned on later is read
// the same way; both in the background. A library of a type of titles the
// user turned off can't be turned on (422 type_off); one read already may
// stay on.
func (s *server) handleChooseMediaLibraries(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	id, ok := mediaServerAccountID(w, r)
	if !ok {
		return
	}
	var in struct {
		Libraries *[]struct {
			Server int64  `json:"server"`
			Key    string `json:"key"`
		} `json:"libraries"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Libraries == nil || len(*in.Libraries) == 0 {
		writeValidation(w, problems{"libraries": problemRequired})
		return
	}
	libs := make([]store.MediaLibraryRef, 0, len(*in.Libraries))
	for _, l := range *in.Libraries {
		if l.Server < 1 || l.Key == "" {
			writeValidation(w, problems{"libraries": problemInvalid})
			return
		}
		libs = append(libs, store.MediaLibraryRef{ServerID: l.Server, Key: l.Key})
	}
	err := s.media.ChooseLibraries(r.Context(), u.ID, id, libs, u.LibraryTypes)
	if errors.Is(err, media.ErrLibraryNotAllowed) {
		writeValidation(w, problems{"libraries": problemNotAllowed})
		return
	}
	if errors.Is(err, media.ErrLibraryTypeOff) {
		writeValidation(w, problems{"libraries": problemTypeOff})
		return
	}
	if err != nil {
		s.mediaError(w, r, err)
		return
	}
	s.writeMediaServerAccounts(w, r, u.ID)
}

type importLibraryJSON struct {
	Server unmatchedServerJSON `json:"server"`
	Key    string              `json:"key"`
	Title  string              `json:"title"`
	Type   string              `json:"type"`
	Counts importCountsJSON    `json:"counts"`
}

type importCountsJSON struct {
	New       int `json:"new"`
	Different int `json:"different"`
	Same      int `json:"same"`
	Unmatched int `json:"unmatched"`
}

type importPlexJSON struct {
	Status          string     `json:"status"`
	WatchedAt       *time.Time `json:"watchedAt"`
	Progress        *int       `json:"progress"`
	EpisodesWatched *int       `json:"episodesWatched"`
	EpisodesAired   *int       `json:"episodesAired"`
	Rating          *float64   `json:"rating"`
	Plays           int        `json:"plays"`
}

type importMineJSON struct {
	Status string   `json:"status"`
	Rating *float64 `json:"rating"`
}

// importItemJSON is a row of the import page: a matched title (titleId,
// plex, mine, defaultStatus…) or an item that isn't matched (reason,
// candidates, file, ignored).
type importItemJSON struct {
	ID             int64                `json:"id"`
	Type           string               `json:"type"`
	Title          string               `json:"title"`
	Year           *int                 `json:"year"`
	Category       string               `json:"category"`
	TitleID        *string              `json:"titleId"`
	PosterPath     string               `json:"posterPath"`
	Plex           *importPlexJSON      `json:"plex"`
	Mine           *importMineJSON      `json:"mine"`
	DefaultStatus  *string              `json:"defaultStatus"`
	Conflict       bool                 `json:"conflict"`
	HeldBack       bool                 `json:"heldBack"`
	EpisodesToTick int                  `json:"episodesToTick"`
	Reason         *string              `json:"reason"`
	Candidates     []mediaCandidateJSON `json:"candidates"`
	File           *string              `json:"file"`
	Ignored        bool                 `json:"ignored"`
}

func halvesJSON(v *int) *float64 {
	if v == nil {
		return nil
	}
	f := float64(*v) / 2
	return &f
}

// GET /api/me/media/server-accounts/{id}/import?server=&library=&filter=
// &q=&ignored=&offset=&limit= → the account's import page: its libraries
// (tabs) with the rows counted by category, and one page of the rows of a
// library and a category (the first library and new by default). From the
// database only; opening it marks the bell's "ready to import" of the
// account done. 409 import_not_ready while the libraries aren't chosen or
// are being read.
func (s *server) handlePlexImport(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	id, ok := mediaServerAccountID(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	p := problems{}
	f := catalog.ImportFilter{Limit: importPageSize, LibraryKey: q.Get("library"), Category: q.Get("filter"), Query: q.Get("q")}
	if f.Category == "" {
		f.Category = catalog.ImportNew
	} else if !slices.Contains(catalog.ImportCategories, f.Category) {
		p.add("filter", problemInvalid)
	}
	if v := q.Get("server"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 {
			p.add("server", problemInvalid)
		}
		f.ServerID = n
	}
	if (f.ServerID == 0) != (f.LibraryKey == "") {
		p.add("library", problemRequired)
	}
	switch q.Get("ignored") {
	case "", "0", "false":
	case "1", "true":
		f.Ignored = true
	default:
		p.add("ignored", problemInvalid)
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			p.add("offset", problemInvalid)
		}
		f.Offset = n
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxImportPageSize {
			p.add("limit", problemInvalid)
		}
		f.Limit = n
	}
	if len([]rune(f.Query)) > maxImportQuery {
		p.add("q", "too_long")
	}
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	page, err := s.movies.PlexImport(r.Context(), u.ID, id, u.LibraryTypes, f)
	if err != nil {
		s.importError(w, r, err)
		return
	}
	lang := langOf(r)
	out := struct {
		Libraries []importLibraryJSON `json:"libraries"`
		Server    *int64              `json:"server"`
		Library   *string             `json:"library"`
		Filter    string              `json:"filter"`
		Matching  int                 `json:"matching"`
		Ignored   int                 `json:"ignored"`
		NoKey     int                 `json:"noKey"`
		Waiting   int                 `json:"waiting"`
		Items     []importItemJSON    `json:"items"`
	}{Libraries: []importLibraryJSON{}, Filter: f.Category, Matching: page.Matching, Ignored: page.Ignored, NoKey: page.NoKey, Waiting: page.Waiting, Items: []importItemJSON{}}
	for _, l := range page.Libraries {
		out.Libraries = append(out.Libraries, importLibraryJSON{
			Server: unmatchedServerJSON{ID: l.ServerID, Name: l.ServerName}, Key: l.Key, Title: l.Title, Type: l.Type,
			Counts: importCountsJSON{New: l.Counts[catalog.ImportNew], Different: l.Counts[catalog.ImportDifferent],
				Same: l.Counts[catalog.ImportSame], Unmatched: l.Counts[catalog.ImportUnmatched]}})
	}
	if page.ServerID != 0 {
		sid, key := page.ServerID, page.LibraryKey
		out.Server, out.Library = &sid, &key
	}
	for _, row := range page.Rows {
		it := row.Item
		j := importItemJSON{ID: it.ID, Type: it.TitleType(), Title: it.Title, Year: nullInt(it.Year), Category: row.Category,
			Candidates: []mediaCandidateJSON{}}
		if row.Category == catalog.ImportUnmatched {
			j.Reason, j.File, j.Ignored = nullString(it.Reason), nullString(it.File), it.Ignored
			for _, c := range it.Candidates {
				j.Candidates = append(j.Candidates, mediaCandidateJSON{Title: c.Title, Year: nullInt(c.Year)})
			}
			out.Items = append(out.Items, j)
			continue
		}
		if row.Title != nil {
			pid := row.Title.PublicID
			j.TitleID = &pid
			j.PosterPath = row.Title.Text(lang).PosterPath
		}
		px := row.Plex
		pj := &importPlexJSON{Status: px.Status, WatchedAt: px.WatchedAt, Progress: px.Progress, Rating: halvesJSON(px.Rating), Plays: px.Plays}
		if it.Type == "show" {
			watched, aired := px.EpisodesWatched, px.EpisodesAired
			pj.EpisodesWatched, pj.EpisodesAired = &watched, &aired
		}
		j.Plex = pj
		if row.Mine != nil {
			j.Mine = &importMineJSON{Status: row.Mine.Status, Rating: halvesJSON(row.Mine.Rating)}
		}
		def := row.DefaultStatus
		j.DefaultStatus = &def
		j.Conflict, j.HeldBack = row.Conflict, row.HeldBack
		if row.Category != catalog.ImportSame {
			j.EpisodesToTick = len(row.Tick)
		}
		out.Items = append(out.Items, j)
	}
	writeJSON(w, http.StatusOK, out)
}

// importError answers the errors of the import page.
func (s *server) importError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, catalog.ErrNotFound), errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "media_server_account_not_found", "no such media server account")
	case errors.Is(err, catalog.ErrImportNotReady):
		writeError(w, http.StatusConflict, "import_not_ready", "the Plex account's libraries aren't chosen or are still being read")
	case errors.Is(err, catalog.ErrImportChanged):
		writeError(w, http.StatusConflict, "library_changed", "the library changed meanwhile; nothing was imported")
	case errors.Is(err, catalog.ErrImportTitle):
		writeValidation(w, problems{"titles": problemNotAllowed})
	case errors.Is(err, catalog.ErrImportLibrary):
		writeValidation(w, problems{"library": problemNotAllowed})
	case errors.Is(err, catalog.ErrImportStatus):
		writeValidation(w, problems{"titles": problemInvalid})
	default:
		s.internalError(w, r, err)
	}
}

// POST /api/me/media/server-accounts/{id}/import {statuses, ratings,
// titles: [{id, status, rating}]} → what was imported: the titles picked
// on the import page, worked out again on the server and applied in one
// transaction.
func (s *server) handleApplyPlexImport(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	id, ok := mediaServerAccountID(w, r)
	if !ok {
		return
	}
	var in struct {
		Statuses *bool `json:"statuses"`
		Ratings  *bool `json:"ratings"`
		Titles   *[]struct {
			ID     string  `json:"id"`
			Status *string `json:"status"`
			Rating *bool   `json:"rating"`
		} `json:"titles"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	p := problems{}
	if in.Statuses == nil {
		p.add("statuses", problemRequired)
	}
	if in.Ratings == nil {
		p.add("ratings", problemRequired)
	}
	switch {
	case in.Titles == nil || len(*in.Titles) == 0:
		p.add("titles", problemRequired)
	case len(*in.Titles) > maxImportTitles:
		p.add("titles", "too_long")
	}
	if len(p) > 0 {
		writeValidation(w, p)
		return
	}
	req := catalog.ImportRequest{Statuses: *in.Statuses, Ratings: *in.Ratings}
	for _, t := range *in.Titles {
		if t.ID == "" {
			writeValidation(w, problems{"titles": problemInvalid})
			return
		}
		pick := catalog.ImportPick{PublicID: t.ID, Rating: t.Rating == nil || *t.Rating}
		if t.Status != nil {
			pick.Status = *t.Status
		}
		req.Titles = append(req.Titles, pick)
	}
	res, err := s.movies.ApplyImport(r.Context(), u.ID, id, u.LibraryTypes, req)
	if err != nil {
		s.importError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"titles": res.Titles, "added": res.Added, "updated": res.Updated,
		"ratings": res.Rated, "plays": res.Plays, "movies": res.Movies, "series": res.Series, "different": res.Different})
}

// PUT /api/me/media/items/{id}/ignore → 204: ignores an item of the user's
// libraries that isn't matched (the import page leaves it out); DELETE
// shows it again.
func (s *server) handleIgnoreMediaItem(w http.ResponseWriter, r *http.Request) {
	u, _ := currentAccount(r)
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "media_item_not_found", "no such item")
		return
	}
	err = s.media.SetIgnored(r.Context(), u.ID, id, r.Method == http.MethodPut)
	if errors.Is(err, media.ErrItemNotFound) {
		writeError(w, http.StatusNotFound, "media_item_not_found", "no such item")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
