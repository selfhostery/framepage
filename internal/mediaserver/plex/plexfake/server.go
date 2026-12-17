package plexfake

import (
	"cmp"
	"net/http"
	"slices"
	"strconv"
	"time"
)

// serverRoutes serves one fake Plex Media Server under /plex/{name}.
func (f *Fake) serverRoutes(mux *http.ServeMux, name string) {
	p := "/plex/" + name
	// wait holds an answer for the delay Slow set; false: the client left.
	wait := func(r *http.Request) bool {
		f.mu.Lock()
		delay := f.delay
		f.mu.Unlock()
		if delay <= 0 {
			return true
		}
		select {
		case <-time.After(delay):
			return true
		case <-r.Context().Done():
			return false
		}
	}
	handle := func(pattern string, h func(w http.ResponseWriter, r *http.Request, s *server, account string)) {
		mux.HandleFunc("GET "+p+pattern, func(w http.ResponseWriter, r *http.Request) {
			if !wait(r) {
				return
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			s := f.servers[name]
			account, ok := s.tokens[token(r)]
			if !ok {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			h(w, r, s, account)
		})
	}
	// /identity answers without a token, as Plex does; late too under Slow,
	// as an address that is slow to answer.
	mux.HandleFunc("GET "+p+"/identity", func(w http.ResponseWriter, r *http.Request) {
		if !wait(r) {
			return
		}
		writeJSON(w, http.StatusOK, container(map[string]any{
			"size": 0, "claimed": true, "machineIdentifier": f.servers[name].machineID, "version": "1.43.5.11079-b3b13e506"}))
	})
	handle("/library/sections", func(w http.ResponseWriter, r *http.Request, s *server, account string) {
		dirs := []map[string]any{}
		for _, l := range s.libs {
			if s.canOpen(account, l.key) {
				dirs = append(dirs, map[string]any{"key": l.key, "uuid": l.uuid, "type": l.typ, "title": l.title,
					"scannedAt": added + 60, "updatedAt": added, "contentChangedAt": 100})
			}
		}
		writeJSON(w, http.StatusOK, container(map[string]any{"size": len(dirs), "Directory": dirs}))
	})
	handle("/library/sections/{key}/all", func(w http.ResponseWriter, r *http.Request, s *server, account string) {
		lib := r.PathValue("key")
		if !s.hasLibrary(lib) || !s.canOpen(account, lib) {
			http.NotFound(w, r)
			return
		}
		// Without a type, a library lists what it holds (movies or shows).
		typ := s.libraryType(lib)
		if t := r.URL.Query().Get("type"); t != "" {
			typ = typeName(t)
		}
		if typ == "track" || typ == "photo" {
			// Music and photos are only counted, never listed.
			n := 0
			for _, l := range s.libs {
				if l.key == lib && (l.typ == "artist") == (typ == "track") {
					n = l.size
				}
			}
			writeJSON(w, http.StatusOK, container(map[string]any{"size": 0, "totalSize": n, "offset": 0,
				"librarySectionID": mustAtoi(lib)}))
			return
		}
		var list []*item
		for _, k := range sortedKeys(s.items) {
			if it := s.items[k]; it.lib == lib && it.typ == typ {
				list = append(list, it)
			}
		}
		s.writeItems(w, r, account, list, map[string]any{"librarySectionID": mustAtoi(lib)}, false)
	})
	handle("/library/all", func(w http.ResponseWriter, r *http.Request, s *server, account string) {
		typ := typeName(r.URL.Query().Get("type"))
		viewed, byViewed := atLeast(r, "lastViewedAt")
		rated, byRated := atLeast(r, "lastRatedAt")
		var list []*item
		for _, k := range sortedKeys(s.items) {
			it := s.items[k]
			if it.typ != typ || !s.canOpen(account, it.lib) {
				continue
			}
			st := s.state(account, it.key)
			if byViewed && (st.lastViewedAt == 0 || st.lastViewedAt < viewed) {
				continue
			}
			if byRated && (st.lastRatedAt == 0 || st.lastRatedAt < rated) {
				continue
			}
			list = append(list, it)
		}
		// Sorted by the time asked about, oldest first, as Plex does.
		switch r.URL.Query().Get("sort") {
		case "lastViewedAt:asc":
			slices.SortStableFunc(list, func(a, b *item) int {
				return cmp.Compare(s.state(account, a.key).lastViewedAt, s.state(account, b.key).lastViewedAt)
			})
		case "lastRatedAt:asc":
			slices.SortStableFunc(list, func(a, b *item) int {
				return cmp.Compare(s.state(account, a.key).lastRatedAt, s.state(account, b.key).lastRatedAt)
			})
		}
		s.writeItems(w, r, account, list, map[string]any{}, true)
	})
	handle("/library/metadata/{keys}", func(w http.ResponseWriter, r *http.Request, s *server, account string) {
		var list []*item
		for _, k := range splitKeys(r.PathValue("keys")) {
			if it, ok := s.items[k]; ok && s.canOpen(account, it.lib) {
				list = append(list, it)
			}
		}
		if len(list) == 0 {
			http.NotFound(w, r)
			return
		}
		s.writeItems(w, r, account, list, map[string]any{}, true)
	})
	handle("/status/sessions/history/all", func(w http.ResponseWriter, r *http.Request, s *server, account string) {
		if account != "1" { // only the owner reads the history
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		q := r.URL.Query()
		since, bySince := atLeast(r, "viewedAt")
		var rows []historyRow
		for _, h := range s.history {
			if (bySince && h.viewedAt < since) || (q.Has("accountID") && q.Get("accountID") != h.accountID) {
				continue
			}
			rows = append(rows, h)
		}
		desc := q.Get("sort") == "viewedAt:desc"
		slices.SortStableFunc(rows, func(a, b historyRow) int {
			if desc {
				a, b = b, a
			}
			return cmp.Or(cmp.Compare(a.viewedAt, b.viewedAt), cmp.Compare(a.id, b.id))
		})
		start, end, paged := paging(r, len(rows))
		out := []map[string]any{}
		for _, h := range rows[start:end] {
			out = append(out, historyJSON(h))
		}
		fields := map[string]any{"size": len(out)}
		if paged {
			fields["totalSize"], fields["offset"] = len(rows), start
		}
		if len(out) > 0 {
			fields["Metadata"] = out
		}
		writeJSON(w, http.StatusOK, container(fields))
	})
	handle("/accounts", func(w http.ResponseWriter, r *http.Request, s *server, account string) {
		if account != "1" {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		accounts := []map[string]any{{"id": 1, "key": "/accounts/1", "name": "Owner"}}
		for _, id := range sortedAccounts(s.shared) {
			accounts = append(accounts, map[string]any{"id": mustAtoi(id), "key": "/accounts/" + id, "name": "Account " + id})
		}
		writeJSON(w, http.StatusOK, container(map[string]any{"size": len(accounts), "Account": accounts}))
	})
}

func sortedAccounts(m map[string][]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func mustAtoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func typeName(n string) string {
	switch n {
	case "1":
		return "movie"
	case "2":
		return "show"
	case "4":
		return "episode"
	case "10":
		return "track"
	case "13":
		return "photo"
	}
	return ""
}

func (s *server) hasLibrary(key string) bool {
	return s.libraryType(key) != ""
}

func (s *server) libraryType(key string) string {
	for _, l := range s.libs {
		if l.key == key {
			return l.typ
		}
	}
	return ""
}

func (s *server) canOpen(account, lib string) bool {
	return account == "1" || slices.Contains(s.shared[account], lib)
}

// state is the account's state of an item (a zero one when there is none).
func (s *server) state(account, key string) *state {
	if st := s.states[account][key]; st != nil {
		return st
	}
	return &state{}
}

func (s *server) setState(account, key string) *state {
	if s.states[account] == nil {
		s.states[account] = map[string]*state{}
	}
	st := s.states[account][key]
	if st == nil {
		st = &state{}
		s.states[account][key] = st
	}
	return st
}

// writeItems answers a list of items, paged when the request asks, with the
// account's state on each.
func (s *server) writeItems(w http.ResponseWriter, r *http.Request, account string, list []*item, fields map[string]any, withLibrary bool) {
	start, end, paged := paging(r, len(list))
	guids := r.URL.Query().Get("includeGuids") == "1"
	out := []map[string]any{}
	for _, it := range list[start:end] {
		out = append(out, s.itemJSON(account, it, guids, withLibrary))
	}
	fields["size"] = len(out)
	if paged {
		fields["totalSize"], fields["offset"] = len(list), start
	}
	if len(out) > 0 {
		fields["Metadata"] = out
	}
	writeJSON(w, http.StatusOK, container(fields))
}

func (s *server) itemJSON(account string, it *item, guids, withLibrary bool) map[string]any {
	m := map[string]any{
		"ratingKey": it.key, "key": "/library/metadata/" + it.key, "guid": it.guid, "type": it.typ,
		"title": it.title, "addedAt": it.added, "updatedAt": it.added + 30,
	}
	if it.year != 0 {
		m["year"] = it.year
	}
	if it.duration != 0 {
		m["duration"] = it.duration
	}
	if it.typ == "movie" {
		// The file, as Plex lists it under Media → Part.
		folder := it.title
		if it.year != 0 {
			folder += " (" + strconv.Itoa(it.year) + ")"
		}
		m["Media"] = []map[string]any{{"Part": []map[string]any{{"file": "/media/movies/" + folder + "/" + it.title + ".mkv"}}}}
	}
	if withLibrary {
		m["librarySectionID"] = mustAtoi(it.lib)
	}
	if guids && len(it.guids) > 0 {
		list := []map[string]any{}
		for _, g := range it.guids {
			list = append(list, map[string]any{"id": g})
		}
		m["Guid"] = list
	}
	if it.typ == "episode" {
		sh := s.items[it.show]
		m["grandparentRatingKey"], m["grandparentKey"] = it.show, "/library/metadata/"+it.show
		m["parentIndex"], m["index"] = it.season, it.number
		if sh != nil {
			m["grandparentTitle"] = sh.title
			m["year"] = sh.year
		}
	}
	// The state: Plex leaves out what is unset.
	st := s.state(account, it.key)
	if st.viewCount > 0 {
		m["viewCount"] = st.viewCount
	}
	if st.lastViewedAt > 0 {
		m["lastViewedAt"] = st.lastViewedAt
	}
	if st.viewOffset > 0 {
		m["viewOffset"] = st.viewOffset
	}
	if st.rating != nil {
		m["userRating"], m["lastRatedAt"] = *st.rating, st.lastRatedAt
	}
	if it.typ == "show" {
		leaves, viewed := 0, 0
		for _, e := range s.items {
			if e.show == it.key {
				leaves++
				if s.state(account, e.key).viewCount > 0 {
					viewed++
				}
			}
		}
		m["leafCount"], m["viewedLeafCount"] = leaves, viewed
	}
	return m
}

func historyJSON(h historyRow) map[string]any {
	m := map[string]any{
		"historyKey": "/status/sessions/history/" + strconv.Itoa(h.id), "librarySectionID": h.it.lib,
		"type": h.it.typ, "title": h.it.title, "viewedAt": h.viewedAt, "accountID": mustAtoi(h.accountID), "deviceID": 2,
	}
	if h.itemKey != "" {
		m["ratingKey"], m["key"] = h.itemKey, "/library/metadata/"+h.itemKey
	} else {
		m["ratingKey"], m["key"] = nil, nil
	}
	if h.it.typ == "episode" {
		m["parentIndex"], m["index"] = h.it.season, h.it.number
		m["grandparentKey"] = "/library/metadata/" + h.it.show
		m["grandparentTitle"] = h.showTitle
	}
	return m
}
