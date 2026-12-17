package server

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"framepage/internal/mediaserver/plex/plexfake"
)

const (
	interstellarID = 157336
)

// Suggestions from Plex and the bell (docs/media-servers.md, "Sync rules"):
// what Plex would change in the library comes as a suggestion, and only the
// user's answer changes the library.

type suggestionBody struct {
	ID       int64            `json:"id"`
	Version  int              `json:"version"`
	Kind     string           `json:"kind"`
	Status   string           `json:"status"`
	Episodes []map[string]int `json:"episodes"`
	Rating   json.RawMessage  `json:"rating"`
	Server   *string          `json:"server"`
	EventAt  string           `json:"eventAt"`
}

type titleSuggestions struct {
	Entry *struct {
		Status string   `json:"status"`
		Rating *float64 `json:"rating"`
	} `json:"entry"`
	Progress *struct {
		Watched int `json:"watched"`
	} `json:"progress"`
	Suggestions []suggestionBody `json:"suggestions"`
}

// suggestionsOf reads a title's page (an API path) as c.
func suggestionsOf(t *testing.T, c *client, path string) titleSuggestions {
	t.Helper()
	resp := c.do(t, http.MethodGet, path, nil)
	expectStatus(t, resp, http.StatusOK)
	var b titleSuggestions
	if err := json.Unmarshal(readMediaBody(t, resp), &b); err != nil {
		t.Fatal(err)
	}
	if b.Suggestions == nil {
		t.Fatalf("%s: suggestions is null, want []", path)
	}
	return b
}

func movieSuggestions(t *testing.T, c *client, tmdbID int) titleSuggestions {
	t.Helper()
	return suggestionsOf(t, c, "/api/movies/"+pidOf(tmdbID))
}

// only answers the one suggestion of the kind, failing when there are
// others or none.
func only(t *testing.T, b titleSuggestions, kind string) suggestionBody {
	t.Helper()
	var found []suggestionBody
	for _, s := range b.Suggestions {
		if s.Kind == kind {
			found = append(found, s)
		}
	}
	if len(found) != 1 {
		t.Fatalf("want one %s suggestion, got %+v", kind, b.Suggestions)
	}
	return found[0]
}

func noSuggestions(t *testing.T, b titleSuggestions, what string) {
	t.Helper()
	if len(b.Suggestions) != 0 {
		t.Fatalf("%s: want no suggestions, got %+v", what, b.Suggestions)
	}
}

type applyBody struct {
	Added, Changed, Rated, Declined int
	Skipped                         []struct {
		ID     int64  `json:"id"`
		Reason string `json:"reason"`
	}
}

type ref struct {
	ID      int64 `json:"id"`
	Version int   `json:"version"`
}

func refOf(s suggestionBody) ref { return ref{s.ID, s.Version} }

func apply(t *testing.T, c *client, accept, decline []ref) applyBody {
	t.Helper()
	body := map[string]any{}
	if accept != nil {
		body["accept"] = accept
	}
	if decline != nil {
		body["decline"] = decline
	}
	resp := c.do(t, http.MethodPost, "/api/me/media/suggestions/apply", body)
	expectStatus(t, resp, http.StatusOK)
	var b applyBody
	if err := json.Unmarshal(readMediaBody(t, resp), &b); err != nil {
		t.Fatal(err)
	}
	return b
}

type bellBody struct {
	Count       int `json:"count"`
	Suggestions struct {
		Titles int `json:"titles"`
		Recent []struct {
			ID    string `json:"id"`
			Type  string `json:"type"`
			Title string `json:"title"`
		} `json:"recent"`
	} `json:"suggestions"`
	Notifications []any `json:"notifications"`
}

func bell(t *testing.T, c *client) bellBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/me/notifications", nil)
	expectStatus(t, resp, http.StatusOK)
	var b bellBody
	if err := json.Unmarshal(readMediaBody(t, resp), &b); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestAPlayInPlexIsASuggestionUntilAccepted(t *testing.T) {
	env, _, anna, boris := serverEnv(t)
	if b := bell(t, anna); b.Count != 0 || b.Suggestions.Titles != 0 || len(b.Suggestions.Recent) != 0 || b.Notifications == nil {
		t.Fatalf("an empty bell: %+v", b)
	}

	played := time.Date(2026, 3, 12, 20, 15, 0, 0, time.UTC)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyArrival, 0, played)
	env.syncNow(t, anna)

	// Nothing in her library changed; the suggestion waits.
	b := movieSuggestions(t, anna, arrivalID)
	if b.Entry != nil {
		t.Fatalf("Plex added the movie by itself: %+v", b.Entry)
	}
	s := only(t, b, "library")
	if s.Status != "completed" || len(s.Episodes) != 0 || s.Episodes == nil || s.Server == nil || *s.Server != "Example Home" ||
		!sameTime(t, s.EventAt, played.Format(time.RFC3339)) || s.Version != 1 || s.Rating != nil {
		t.Fatalf("the suggestion: %+v", s)
	}
	if g := bell(t, anna); g.Count != 1 || g.Suggestions.Titles != 1 || len(g.Suggestions.Recent) != 1 ||
		g.Suggestions.Recent[0].ID != pidOf(arrivalID) || g.Suggestions.Recent[0].Type != "movie" || g.Suggestions.Recent[0].Title == "" {
		t.Fatalf("the bell: %+v", g)
	}
	// Boris has nothing, and can't answer Anna's suggestion.
	if g := bell(t, boris); g.Count != 0 {
		t.Fatalf("Boris' bell: %+v", g)
	}
	noSuggestions(t, movieSuggestions(t, boris, arrivalID), "Boris")
	if r := apply(t, boris, []ref{refOf(s)}, nil); r.Added != 0 || len(r.Skipped) != 1 || r.Skipped[0].Reason != "changed" {
		t.Fatalf("Boris accepting Anna's suggestion: %+v", r)
	}
	if movieSuggestions(t, anna, arrivalID).Entry != nil {
		t.Fatal("Boris' answer changed Anna's library")
	}

	// Polling again changes nothing.
	env.poll(t)
	if again := only(t, movieSuggestions(t, anna, arrivalID), "library"); again.ID != s.ID || again.Version != 1 {
		t.Fatalf("after another poll: %+v", again)
	}

	if r := apply(t, anna, []ref{refOf(s)}, nil); r.Added != 1 || r.Changed != 0 || r.Declined != 0 || len(r.Skipped) != 0 {
		t.Fatalf("accepting: %+v", r)
	}
	b = movieSuggestions(t, anna, arrivalID)
	if b.Entry == nil || b.Entry.Status != "completed" || b.Entry.Rating != nil {
		t.Fatalf("after accepting: %+v", b.Entry)
	}
	noSuggestions(t, b, "after accepting")
	if g := bell(t, anna); g.Count != 0 {
		t.Fatalf("the bell after accepting: %+v", g)
	}
	// Answering it again does nothing.
	if r := apply(t, anna, []ref{refOf(s)}, nil); r.Added != 0 || len(r.Skipped) != 1 || r.Skipped[0].ID != s.ID {
		t.Fatalf("accepting twice: %+v", r)
	}
}

func TestMoviesGoForwardOnlyAndTheUsersChangeTakesTheSuggestionAway(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	at := time.Date(2026, 4, 1, 20, 0, 0, 0, time.UTC)
	// Started: add it as Watching.
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyTotalRecall, 0.4, at)
	env.syncNow(t, anna)
	s := only(t, movieSuggestions(t, anna, recallID), "library")
	if s.Status != "watching" {
		t.Fatalf("a started movie: %+v", s)
	}
	apply(t, anna, []ref{refOf(s)}, nil)
	if b := movieSuggestions(t, anna, recallID); b.Entry == nil || b.Entry.Status != "watching" {
		t.Fatalf("after accepting: %+v", b.Entry)
	}

	// Finished: Watching → Watched.
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyTotalRecall, 0, at.Add(time.Hour))
	env.syncNow(t, anna)
	s = only(t, movieSuggestions(t, anna, recallID), "library")
	if s.Status != "completed" {
		t.Fatalf("a finished movie: %+v", s)
	}
	// She marks it watched herself: the suggestion is done.
	patchEntry(t, anna, pidOf(recallID), map[string]any{"status": "completed"}, http.StatusOK)
	noSuggestions(t, movieSuggestions(t, anna, recallID), "after her own change")

	// Marked unwatched in Plex, or started again: nothing goes backwards.
	if err := env.plex.Unwatch(plexfake.Control{Server: plexfake.Home, Account: "owner", Key: plexfake.KeyTotalRecall}); err != nil {
		t.Fatal(err)
	}
	env.syncNow(t, anna)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyTotalRecall, 0.3, at.Add(2*time.Hour))
	env.syncNow(t, anna)
	b := movieSuggestions(t, anna, recallID)
	noSuggestions(t, b, "a rewatch of a watched movie")
	if b.Entry.Status != "completed" {
		t.Fatalf("the status: %+v", b.Entry)
	}

	// A user's other value is shown, never hidden: Dropped → Watched.
	addToLibrary(t, anna, inceptionID, "dropped", http.StatusCreated)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInception, 0, at.Add(3*time.Hour))
	env.syncNow(t, anna)
	if s := only(t, movieSuggestions(t, anna, inceptionID), "library"); s.Status != "completed" {
		t.Fatalf("Dropped: %+v", s)
	}
}

func TestADeclinedSuggestionComesBackOnlyWithANewEvent(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	at := time.Date(2026, 5, 1, 20, 0, 0, 0, time.UTC)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInception, 0, at)
	env.syncNow(t, anna)
	s := only(t, movieSuggestions(t, anna, inceptionID), "library")
	if r := apply(t, anna, nil, []ref{refOf(s)}); r.Declined != 1 {
		t.Fatalf("declining: %+v", r)
	}
	noSuggestions(t, movieSuggestions(t, anna, inceptionID), "declined")

	// The same play read again, the hourly check, a rating elsewhere: not new.
	env.poll(t)
	env.syncNow(t, anna)
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyArrival, f64(6), at)
	env.syncNow(t, anna)
	b := movieSuggestions(t, anna, inceptionID)
	noSuggestions(t, b, "after polling again")
	if b.Entry != nil {
		t.Fatalf("declined, yet in the library: %+v", b.Entry)
	}

	// A new play is new: it comes back.
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInception, 0, at.Add(24*time.Hour))
	env.syncNow(t, anna)
	again := only(t, movieSuggestions(t, anna, inceptionID), "library")
	if again.ID == s.ID || again.Status != "completed" || !sameTime(t, again.EventAt, at.Add(24*time.Hour).Format(time.RFC3339)) {
		t.Fatalf("after a new play: %+v (declined %+v)", again, s)
	}
}

func TestRatingsFromPlexAreSuggested(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	addToLibrary(t, anna, arrivalID, "completed", http.StatusCreated)
	patchEntry(t, anna, pidOf(arrivalID), map[string]any{"rating": 6}, http.StatusOK)
	at := time.Date(2026, 6, 1, 20, 0, 0, 0, time.UTC)

	// The same rating as hers: nothing to suggest.
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyArrival, f64(6), at)
	env.syncNow(t, anna)
	noSuggestions(t, movieSuggestions(t, anna, arrivalID), "the same rating")

	// Changed in Plex: 6 → 8.
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyArrival, f64(8), at.Add(time.Hour))
	env.syncNow(t, anna)
	s := only(t, movieSuggestions(t, anna, arrivalID), "rating")
	if string(s.Rating) != "8" {
		t.Fatalf("the rating: %+v", s)
	}
	if r := apply(t, anna, []ref{refOf(s)}, nil); r.Rated != 1 {
		t.Fatalf("accepting: %+v", r)
	}
	if b := movieSuggestions(t, anna, arrivalID); b.Entry.Rating == nil || *b.Entry.Rating != 8 || b.Entry.Status != "completed" {
		t.Fatalf("after accepting: %+v", b.Entry)
	}

	// Changed again (a half point too) and declined.
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyArrival, f64(9.5), at.Add(2*time.Hour))
	env.syncNow(t, anna)
	s = only(t, movieSuggestions(t, anna, arrivalID), "rating")
	if string(s.Rating) != "9.5" {
		t.Fatalf("the changed rating: %+v", s)
	}
	apply(t, anna, nil, []ref{refOf(s)})
	env.syncNow(t, anna)
	noSuggestions(t, movieSuggestions(t, anna, arrivalID), "declined")

	// Removed in Plex: the hourly check sees it, and "remove here too?".
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyArrival, nil, time.Time{})
	env.syncNow(t, anna)
	s = only(t, movieSuggestions(t, anna, arrivalID), "rating")
	if string(s.Rating) != "null" {
		t.Fatalf("a removed rating: %+v", s)
	}
	apply(t, anna, []ref{refOf(s)}, nil)
	if b := movieSuggestions(t, anna, arrivalID); b.Entry.Rating != nil || b.Entry.Status != "completed" {
		t.Fatalf("after removing: %+v", b.Entry)
	}
}

func TestARatingWaitsForAStatusThatAllowsIt(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	addToLibrary(t, anna, recallID, "planning", http.StatusCreated)
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyTotalRecall, f64(7), time.Date(2026, 6, 2, 20, 0, 0, 0, time.UTC))
	env.syncNow(t, anna)
	noSuggestions(t, movieSuggestions(t, anna, recallID), "Plan to watch")
	env.poll(t)
	noSuggestions(t, movieSuggestions(t, anna, recallID), "Plan to watch, polled again")

	// She starts watching it: the rating comes.
	patchEntry(t, anna, pidOf(recallID), map[string]any{"status": "watching"}, http.StatusOK)
	s := only(t, movieSuggestions(t, anna, recallID), "rating")
	if string(s.Rating) != "7" {
		t.Fatalf("the rating: %+v", s)
	}
	// Back to Plan to watch: a rating can't be accepted then.
	patchEntry(t, anna, pidOf(recallID), map[string]any{"status": "planning"}, http.StatusOK)
	noSuggestions(t, movieSuggestions(t, anna, recallID), "Plan to watch again")
	if r := apply(t, anna, []ref{refOf(s)}, nil); r.Rated != 0 || len(r.Skipped) != 1 {
		t.Fatalf("an old rating suggestion: %+v", r)
	}

	// A rating that comes with the library suggestion: accepted together.
	at := time.Date(2026, 6, 3, 20, 0, 0, 0, time.UTC)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInterstellar, 0, at)
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyInterstellar, f64(9), at.Add(time.Minute))
	env.syncNow(t, anna)
	b := movieSuggestions(t, anna, interstellarID)
	library, rating := only(t, b, "library"), only(t, b, "rating")
	// The rating alone, before the title is in the library, can't be applied.
	if r := apply(t, anna, []ref{refOf(rating)}, nil); r.Rated != 0 || len(r.Skipped) != 1 || r.Skipped[0].Reason != "not_allowed" {
		t.Fatalf("a rating without an entry: %+v", r)
	}
	if r := apply(t, anna, []ref{refOf(rating), refOf(library)}, nil); r.Added != 1 || r.Rated != 1 || len(r.Skipped) != 0 {
		t.Fatalf("both: %+v", r)
	}
	b = movieSuggestions(t, anna, interstellarID)
	if b.Entry == nil || b.Entry.Status != "completed" || b.Entry.Rating == nil || *b.Entry.Rating != 9 {
		t.Fatalf("after accepting both: %+v", b.Entry)
	}
	noSuggestions(t, b, "both accepted")

	// The library suggestion declined: the rating it allowed goes, and waits
	// for a status that allows one.
	addToLibrary(t, anna, arrivalID, "planning", http.StatusCreated)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyArrival, 0, at)
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyArrival, f64(8), at.Add(time.Minute))
	env.syncNow(t, anna)
	b = movieSuggestions(t, anna, arrivalID)
	only(t, b, "rating")
	apply(t, anna, nil, []ref{refOf(only(t, b, "library"))})
	noSuggestions(t, movieSuggestions(t, anna, arrivalID), "the library declined")
	patchEntry(t, anna, pidOf(arrivalID), map[string]any{"status": "watching"}, http.StatusOK)
	if s := only(t, movieSuggestions(t, anna, arrivalID), "rating"); string(s.Rating) != "8" {
		t.Fatalf("the rating that waited: %+v", s)
	}
}

func TestOlderPlaysDontBringARemovedTitleBack(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	at := time.Date(2026, 7, 1, 20, 0, 0, 0, time.UTC)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInception, 0, at)
	env.syncNow(t, anna)
	apply(t, anna, []ref{refOf(only(t, movieSuggestions(t, anna, inceptionID), "library"))}, nil)

	// She removes it; the old play doesn't bring it back, even when
	// something else happens to it in Plex.
	resp := anna.do(t, http.MethodDelete, "/api/library/"+pidOf(inceptionID), nil)
	expectStatus(t, resp, http.StatusOK)
	resp.Body.Close()
	env.plexRate(t, plexfake.Home, "owner", plexfake.KeyInception, f64(8), at.Add(time.Hour))
	env.syncNow(t, anna)
	noSuggestions(t, movieSuggestions(t, anna, inceptionID), "removed")

	// A play after the removal: add it again.
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyInception, 0, env.now().Add(time.Minute))
	env.syncNow(t, anna)
	b := movieSuggestions(t, anna, inceptionID)
	library := only(t, b, "library")
	if library.Status != "completed" {
		t.Fatalf("add it again: %+v", library)
	}
	// The rating comes with it.
	rating := only(t, b, "rating")
	if r := apply(t, anna, []ref{refOf(library), refOf(rating)}, nil); r.Added != 1 || r.Rated != 1 {
		t.Fatalf("accepting: %+v", r)
	}
}

func TestEpisodesOfASeriesAreOneSuggestion(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	path := "/api/series/" + seriesPid(severanceID)
	resp := anna.do(t, http.MethodPost, "/api/library", map[string]any{"id": seriesPid(severanceID), "status": "dropped"})
	expectStatus(t, resp, http.StatusCreated)
	resp.Body.Close()

	at := time.Date(2026, 8, 1, 20, 0, 0, 0, time.UTC)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeySev101, 0, at)
	env.syncNow(t, anna)
	first := only(t, suggestionsOf(t, anna, path), "library")
	if first.Status != "watching" || len(first.Episodes) != 1 || first.Episodes[0]["season"] != 1 || first.Episodes[0]["number"] != 1 {
		t.Fatalf("one episode: %+v", first)
	}

	// The next episode joins the same suggestion, with a new version.
	env.plexPlay(t, plexfake.Home, "owner", "19", 0, at.Add(time.Hour))
	env.syncNow(t, anna)
	b := suggestionsOf(t, anna, path)
	s := only(t, b, "library")
	if s.ID != first.ID || s.Version != 2 || s.Status != "watching" || len(s.Episodes) != 2 || s.Episodes[1]["number"] != 2 {
		t.Fatalf("two episodes: %+v", s)
	}
	if b.Entry == nil || b.Entry.Status != "dropped" || b.Progress == nil || b.Progress.Watched != 0 {
		t.Fatalf("nothing changed yet: %+v %+v", b.Entry, b.Progress)
	}
	if g := bell(t, anna); g.Suggestions.Titles != 1 || g.Suggestions.Recent[0].Type != "series" {
		t.Fatalf("the bell counts titles: %+v", g)
	}

	// The version she saw first is not applied.
	if r := apply(t, anna, []ref{refOf(first)}, nil); r.Changed != 0 || len(r.Skipped) != 1 || r.Skipped[0].Reason != "changed" {
		t.Fatalf("an old version: %+v", r)
	}
	if r := apply(t, anna, []ref{refOf(s)}, nil); r.Changed != 1 {
		t.Fatalf("accepting: %+v", r)
	}
	b = suggestionsOf(t, anna, path)
	if b.Entry == nil || b.Entry.Status != "watching" || b.Progress == nil || b.Progress.Watched != 2 {
		t.Fatalf("after accepting: %+v %+v", b.Entry, b.Progress)
	}
	noSuggestions(t, b, "accepted")

	// Unticking by hand doesn't bring it back without something new.
	resp = anna.do(t, http.MethodDelete, path+"/seasons/1/episodes/2/watched", nil)
	expectStatus(t, resp, http.StatusOK)
	resp.Body.Close()
	env.syncNow(t, anna)
	noSuggestions(t, suggestionsOf(t, anna, path), "unticked by hand")
}

func TestATitleTheCatalogCantImportWaits(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	// Breaking Bad is not in the fake TMDB: no suggestion, and nothing breaks.
	// Severance, read after it, is imported all the same.
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyBB101, 0, time.Date(2026, 9, 1, 20, 0, 0, 0, time.UTC))
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeySev101, 0, time.Date(2026, 9, 1, 21, 0, 0, 0, time.UTC))
	env.syncNow(t, anna)
	if g := bell(t, anna); g.Count != 1 || len(g.Suggestions.Recent) != 1 || g.Suggestions.Recent[0].ID != seriesPid(severanceID) {
		t.Fatalf("the bell: %+v", g)
	}
	var waiting int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM media_server_item_states WHERE library_event_at IS NOT NULL`).Scan(&waiting); err != nil {
		t.Fatal(err)
	}
	if waiting == 0 {
		t.Fatal("the play was forgotten; it should wait for its title")
	}
}

func TestApplyingSuggestionsRefusesBadAnswers(t *testing.T) {
	_, _, anna, _ := serverEnv(t)
	for _, tc := range []struct {
		body  map[string]any
		field string
		code  string
	}{
		{map[string]any{}, "accept", "required"},
		{map[string]any{"accept": []ref{}, "decline": []ref{}}, "accept", "required"},
		{map[string]any{"accept": []ref{{0, 1}}}, "accept", "invalid"},
		{map[string]any{"decline": []ref{{1, 0}}}, "decline", "invalid"},
		{map[string]any{"accept": []ref{{1, 1}}, "decline": []ref{{1, 1}}}, "decline", "invalid"},
	} {
		resp := anna.do(t, http.MethodPost, "/api/me/media/suggestions/apply", tc.body)
		if f := expectValidation(t, resp); f[tc.field] != tc.code {
			t.Fatalf("%v: fields %v, want %s: %s", tc.body, f, tc.field, tc.code)
		}
	}
	resp := anna.do(t, http.MethodPost, "/api/me/media/suggestions/apply", map[string]any{"accept": []ref{{1, 1}}, "extra": 1})
	expectStatus(t, resp, http.StatusBadRequest)
	resp.Body.Close()
}

func TestNoSuggestionsForABlockedAccount(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyArrival, 0, time.Date(2026, 10, 1, 20, 0, 0, 0, time.UTC))
	env.syncNow(t, anna)
	only(t, movieSuggestions(t, anna, arrivalID), "library")
	// As if the play were new and Anna were blocked meanwhile.
	var accountID int64
	if err := env.db.QueryRow(`SELECT id FROM accounts WHERE email = 'anna@example.com'`).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`DELETE FROM media_suggestions`,
		`UPDATE media_server_item_states SET library_event_at = last_viewed_at WHERE view_count > 0`,
		`UPDATE accounts SET blocked_at = '2026-10-02T00:00:00.000Z' WHERE email = 'anna@example.com'`,
	} {
		if _, err := env.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	count := func() int {
		var n int
		if err := env.db.QueryRow(`SELECT COUNT(*) FROM media_suggestions`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	env.suggestPending(accountID)
	if n := count(); n != 0 {
		t.Fatalf("a blocked user got %d suggestions", n)
	}
	if _, err := env.db.Exec(`UPDATE accounts SET blocked_at = NULL`); err != nil {
		t.Fatal(err)
	}
	env.suggestPending(accountID)
	if n := count(); n != 1 {
		t.Fatalf("unblocked: %d suggestions, want 1", n)
	}
}

func TestThePollLeavesImportsToTheImportJob(t *testing.T) {
	// Read first without a TMDB key: the catalog has none of her titles.
	env := newTestEnv(t)
	admin := env.setupAdmin(t)
	anna, _ := accountWithClient(t, env, admin, "anna@example.com", newPassword())
	env.plex.SignInAs("owner")
	connectPlex(t, anna)
	env.sync(t)
	withMovieKey(t, admin)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyArrival, 0, time.Date(2026, 9, 1, 20, 0, 0, 0, time.UTC))
	resp := anna.do(t, http.MethodPost, "/api/me/media/sync", nil)
	expectStatus(t, resp, http.StatusAccepted)
	resp.Body.Close()
	// The sync and its poll don't ask TMDB: Arrival isn't in the catalog yet.
	env.media.SyncDue(context.Background(), slog.New(slog.DiscardHandler), time.Hour)
	var n int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM titles WHERE tmdb_id = ?`, arrivalID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if g := bell(t, anna); n != 0 || g.Count != 0 {
		t.Fatalf("after the poll: %d titles, the bell %+v", n, g)
	}
	// The import job imports it and makes the suggestion.
	env.movies.ImportForSuggestions(context.Background(), slog.New(slog.DiscardHandler))
	if g := bell(t, anna); g.Count != 1 {
		t.Fatalf("after the import job: %+v", g)
	}
}

func TestNoPlexTokenInTheSuggestionsOrTheirLog(t *testing.T) {
	env, _, anna, _ := serverEnv(t)
	var accountID int64
	if err := env.db.QueryRow(`SELECT id FROM accounts WHERE email = 'anna@example.com'`).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	// A title that is imported, and one the catalog can't import (logged).
	at := time.Date(2026, 9, 1, 20, 0, 0, 0, time.UTC)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyArrival, 0, at)
	env.plexPlay(t, plexfake.Home, "owner", plexfake.KeyBB101, 0, at)
	env.syncNow(t, anna)
	var logged bytes.Buffer
	env.movies.SuggestPending(context.Background(), slog.New(slog.DiscardHandler), accountID)
	env.movies.ImportForSuggestions(context.Background(), slog.New(slog.NewTextHandler(&logged, nil)))
	if logged.Len() == 0 {
		t.Fatal("the title that can't be imported was not logged")
	}
	var stored strings.Builder
	rows, err := env.db.Query(`SELECT proposal || event_at || COALESCE(server_id, '') FROM media_suggestions`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		stored.WriteString(s)
	}
	if stored.Len() == 0 {
		t.Fatal("no suggestion was stored")
	}
	for _, s := range plexSecrets() {
		if strings.Contains(logged.String(), s) || strings.Contains(stored.String(), s) {
			t.Fatalf("a Plex token is in the log or a suggestion:\n%s\n%s", logged.String(), stored.String())
		}
	}
	// The answers: every helper reads them with readMediaBody, which fails on a token.
	only(t, movieSuggestions(t, anna, arrivalID), "library")
	bell(t, anna)
}
