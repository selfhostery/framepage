package plexfake

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"
)

// Control is the body of the test controls (POST /fake/plex/play, /rate,
// /unwatch, /delete, /match, /clear-history, /forget, /slow, /sign-in-as, as JSON).
type Control struct {
	Server string `json:"server"` // "home" or "other"
	// "owner" or "friend" (plex.tv accounts); not for delete. Sign-in-as:
	// the account that enters the next codes ("owner", "friend", "kid").
	Account string `json:"account"`
	Key     string `json:"key"` // the item's ratingKey
	// Play: how far it was played, 0 to 1; 0 or 1 is a finished play.
	Progress float64 `json:"progress"`
	// Play: a manual "mark as watched": counts, but no history row.
	Manual bool `json:"manual"`
	// Rate: 0 to 10, or null to remove the rating.
	Rating *float64 `json:"rating"`
	// At is the Unix time of the play or the rating; 0 for now.
	At int64 `json:"at"`
	// Match: the item's new guid ("" for "local://<key>", as Plex has for an
	// item it couldn't match), its Guid list (empty: none) and, when given,
	// its year (0: none).
	GUID  string   `json:"guid"`
	GUIDs []string `json:"guids"`
	Year  *int     `json:"year"`
	// Slow: how long, in milliseconds, the servers wait before they answer
	// (0: at once), so a test can watch a sync run or check that connecting
	// doesn't wait for the servers.
	Delay int `json:"delay"`
}

func (f *Fake) controls(mux *http.ServeMux) {
	mux.HandleFunc("GET /fake/plex/tokens", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, KnownTokens())
	})
	control := func(name string, apply func(*Fake, Control) error) {
		mux.HandleFunc("POST /fake/plex/"+name, func(w http.ResponseWriter, r *http.Request) {
			var c Control
			body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
			if err := json.Unmarshal(body, &c); err != nil {
				controlError(w, "bad_json", "the body is not JSON")
				return
			}
			if err := apply(f, c); err != nil {
				controlError(w, "invalid", err.Error())
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
	}
	control("play", (*Fake).Play)
	control("rate", (*Fake).Rate)
	control("unwatch", (*Fake).Unwatch)
	control("clear-history", (*Fake).ClearHistory)
	control("delete", (*Fake).Delete)
	control("match", (*Fake).Match)
	control("forget", (*Fake).Forget)
	control("slow", (*Fake).Slow)
	control("sign-in-as", func(f *Fake, c Control) error {
		switch c.Account {
		case "owner", "friend", "kid":
			f.SignInAs(c.Account)
			return nil
		}
		return errors.New("unknown account")
	})
}

// controlError answers a refused control in the project's error shape.
func controlError(w http.ResponseWriter, code, message string) {
	writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"code": code, "message": message}})
}

// target finds the server, the item and the server's id of the account.
func (f *Fake) target(c Control, needAccount bool) (*server, *item, string, error) {
	s := f.servers[c.Server]
	if s == nil {
		return nil, nil, "", errors.New("unknown server")
	}
	it := s.items[c.Key]
	if it == nil {
		return nil, nil, "", errors.New("unknown item")
	}
	if !needAccount {
		return s, it, "", nil
	}
	var plexID int
	switch c.Account {
	case "owner":
		plexID = OwnerID
	case "friend":
		plexID = FriendID
	default:
		return nil, nil, "", errors.New("unknown account")
	}
	acct := strconv.Itoa(plexID)
	if plexID == s.ownerPlexID {
		acct = "1"
	}
	if !s.canOpen(acct, it.lib) {
		return nil, nil, "", errors.New("the account can't open this item")
	}
	return s, it, acct, nil
}

func (f *Fake) at(c Control) int64 {
	if c.At > 0 {
		return c.At
	}
	return f.Now().Unix()
}

// Play plays a movie or an episode, as a player reporting to Plex would: a
// finished play (Progress 0 or 1) counts and makes a history row (unless
// Manual); a play in progress keeps its position.
func (f *Fake) Play(c Control) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, it, acct, err := f.target(c, true)
	if err != nil {
		return err
	}
	if it.typ == "show" {
		return errors.New("play an episode, not a show")
	}
	if c.Progress < 0 || c.Progress > 1 {
		return errors.New("progress is 0 to 1")
	}
	at := f.at(c)
	st := s.setState(acct, it.key)
	st.lastViewedAt = at
	if c.Progress > 0 && c.Progress < 1 {
		st.viewOffset = int64(c.Progress * float64(it.duration))
		return nil
	}
	st.viewCount++
	st.viewOffset = 0
	if !c.Manual {
		s.lastHistory++ // grows, also after the history is cleared
		row := historyRow{id: s.lastHistory, itemKey: it.key, it: *it, viewedAt: at, accountID: acct}
		if sh := s.items[it.show]; sh != nil {
			row.showTitle = sh.title
		}
		s.history = append(s.history, row)
	}
	return nil
}

// Rate sets the account's rating of an item, or removes it (Rating nil).
func (f *Fake) Rate(c Control) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, it, acct, err := f.target(c, true)
	if err != nil {
		return err
	}
	st := s.setState(acct, it.key)
	if c.Rating == nil {
		st.rating, st.lastRatedAt = nil, 0
		return nil
	}
	if *c.Rating < 0 || *c.Rating > 10 {
		return errors.New("rating is 0 to 10")
	}
	v := *c.Rating
	st.rating, st.lastRatedAt = &v, f.at(c)
	return nil
}

// Unwatch marks an item unwatched for the account, as Plex's unscrobble:
// its view count, last view and progress go; the history keeps its rows.
func (f *Fake) Unwatch(c Control) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, it, acct, err := f.target(c, true)
	if err != nil {
		return err
	}
	st := s.setState(acct, it.key)
	st.viewCount, st.lastViewedAt, st.viewOffset = 0, 0, 0
	return nil
}

// ClearHistory empties a server's watch history, as deleting it in Plex
// does; the accounts' states (view counts, last views) stay. Only Server is
// read.
func (f *Fake) ClearHistory(c Control) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.servers[c.Server]
	if s == nil {
		return errors.New("unknown server")
	}
	s.history = nil
	return nil
}

// Delete removes an item (a show with its episodes) from the server: it is
// gone from every list, and its history rows lose their item key.
func (f *Fake) Delete(c Control) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, it, _, err := f.target(c, false)
	if err != nil {
		return err
	}
	gone := map[string]bool{it.key: true}
	for k, e := range s.items {
		if e.show == it.key {
			gone[k] = true
		}
	}
	for k := range gone {
		delete(s.items, k)
		for _, states := range s.states {
			delete(states, k)
		}
	}
	for i := range s.history {
		if gone[s.history[i].itemKey] {
			s.history[i].itemKey = ""
		}
	}
	return nil
}

// Match changes what Plex says an item is, as "Fix Match" or "Unmatch" in
// Plex would (or an old agent, whose guid names one id and which has no Guid
// list): its guid, its outside ids and, when given, its year. A movie or a
// show only.
func (f *Fake) Match(c Control) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, it, _, err := f.target(c, false)
	if err != nil {
		return err
	}
	if it.typ == "episode" {
		return errors.New("match a movie or a show, not an episode")
	}
	if c.Year != nil && *c.Year < 0 {
		return errors.New("year is 0 or more")
	}
	it.guid = c.GUID
	if it.guid == "" {
		it.guid = "local://" + it.key
	}
	it.guids = append([]string(nil), c.GUIDs...)
	if c.Year != nil {
		it.year = *c.Year
	}
	return nil
}

// Forget clears what every account watched and rated on every server, and
// the servers' histories (the libraries stay): a test that connects starts
// from a Plex nobody used. History ids go on growing, as Plex's do.
func (f *Fake) Forget(Control) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.servers {
		s.states = map[string]map[string]*state{}
		s.history = nil
	}
	return nil
}

// Slow makes the servers wait c.Delay milliseconds before they answer any
// request, their identity too; 0 makes them answer at once again.
func (f *Fake) Slow(c Control) error {
	if c.Delay < 0 || c.Delay > 10_000 {
		return errors.New("delay is 0 to 10000 ms")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.delay = time.Duration(c.Delay) * time.Millisecond
	return nil
}

// Unshare stops sharing a server with a plex.tv account ("friend"), as its
// owner would in Plex: plex.tv no longer lists the account on it.
func (f *Fake) Unshare(server, account string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.servers[server]
	if s == nil || account != "friend" {
		return errors.New("unknown server or account")
	}
	delete(s.shared, strconv.Itoa(FriendID))
	return nil
}
