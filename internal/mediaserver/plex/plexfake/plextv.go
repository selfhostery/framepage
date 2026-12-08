package plexfake

import (
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type account struct {
	id             int
	username, name string
}

var plexTVAccounts = map[string]account{
	OwnerToken:  {OwnerID, "owner", "Owner"},
	FriendToken: {FriendID, "friend", "Friend"},
	KidToken:    {KidID, "", "Kid"},
}

// plexTV serves the fake plex.tv under /plextv.
func (f *Fake) plexTV(mux *http.ServeMux) {
	const p = "/plextv"
	// A PIN is allowed on the first poll, for the owner's account (or the
	// one SignInAs chose).
	mux.HandleFunc("POST "+p+"/api/v2/pins", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Plex-Client-Identifier") == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"errors": []map[string]any{{"code": 1000, "message": "X-Plex-Client-Identifier is missing"}}})
			return
		}
		f.mu.Lock()
		id := f.nextPIN
		f.nextPIN++
		pn := &pin{id: id, code: fakeID("pin " + strconv.Itoa(id))[:12]}
		f.pins[id] = pn
		f.mu.Unlock()
		writeJSON(w, http.StatusCreated, f.pinJSON(pn, nil))
	})
	mux.HandleFunc("GET "+p+"/api/v2/pins/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.Atoi(r.PathValue("id"))
		f.mu.Lock()
		pn := f.pins[id]
		tok := f.pinToken
		f.mu.Unlock()
		if pn == nil || r.URL.Query().Get("code") != pn.code {
			writeJSON(w, http.StatusNotFound, map[string]any{"errors": []map[string]any{{"code": 1020, "message": "Code not found or expired"}}})
			return
		}
		writeJSON(w, http.StatusOK, f.pinJSON(pn, &tok))
	})
	user := func(w http.ResponseWriter, r *http.Request) (account, bool) {
		a, ok := plexTVAccounts[token(r)]
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"errors": []map[string]any{{"code": 1001, "message": "User could not be authenticated"}}})
		}
		return a, ok
	}
	mux.HandleFunc("GET "+p+"/api/v2/user", func(w http.ResponseWriter, r *http.Request) {
		a, ok := user(w, r)
		if !ok {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": a.id, "uuid": fakeID("uuid " + a.name)[:16],
			"username": a.username, "title": a.name, "email": strings.ToLower(a.name) + "@example.com"})
	})
	mux.HandleFunc("GET "+p+"/api/v2/ping", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := user(w, r); ok {
			writeJSON(w, http.StatusOK, map[string]any{"pong": true})
		}
	})
	mux.HandleFunc("GET "+p+"/api/v2/resources", func(w http.ResponseWriter, r *http.Request) {
		a, ok := user(w, r)
		if !ok {
			return
		}
		// A device that is not a server, which clients leave out.
		out := []map[string]any{{"name": "Phone", "provides": "client,player", "clientIdentifier": fakeID("phone"),
			"owned": true, "accessToken": nil, "connections": []any{}}}
		f.mu.Lock()
		defer f.mu.Unlock()
		for _, name := range []string{Home, Other} {
			s := f.servers[name]
			var tok string
			for t, acct := range s.tokens {
				if (acct == "1" && s.ownerPlexID == a.id) || acct == strconv.Itoa(a.id) {
					tok = t
				}
			}
			if tok == "" {
				continue
			}
			out = append(out, f.resourceJSON(r, name, s, a, tok))
		}
		writeJSON(w, http.StatusOK, out)
	})
	// The owner's sharing of a server (an old endpoint: XML).
	mux.HandleFunc("GET "+p+"/api/servers/{machine}/shared_servers", func(w http.ResponseWriter, r *http.Request) {
		a, ok := user(w, r)
		if !ok {
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		var s *server
		for _, srv := range f.servers {
			if srv.machineID == r.PathValue("machine") {
				s = srv
			}
		}
		if s == nil {
			http.NotFound(w, r)
			return
		}
		if s.ownerPlexID != a.id {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		var b strings.Builder
		fmt.Fprintf(&b, `<MediaContainer friendlyName="myPlex" identifier="com.plexapp.plugins.myplex" machineIdentifier=%q size="%d">`, s.machineID, len(s.shared))
		for _, id := range sortedAccounts(s.shared) {
			var tok string
			for t, acct := range s.tokens {
				if acct == id {
					tok = t
				}
			}
			fmt.Fprintf(&b, "\n"+`<SharedServer id="%s" username="account%s" email="account%s@example.com" userID="%s" accessToken="%s" name="%s" owned="0" allowSync="0">`,
				id, id, id, id, tok, s.name)
			for _, l := range s.libs {
				shared := "0"
				if s.canOpen(id, l.key) {
					shared = "1"
				}
				fmt.Fprintf(&b, "\n"+`<Section id="%s" key="%s" title="%s" type="%s" shared="%s"/>`, l.key, l.key, l.title, l.typ, shared)
			}
			b.WriteString("\n</SharedServer>")
		}
		b.WriteString("\n</MediaContainer>\n")
		writeXML(w, b.String())
	})
	// Plex Home (old endpoints: XML). Only the owner has one: themselves
	// and a managed user without a PIN.
	mux.HandleFunc("GET "+p+"/api/home/users", func(w http.ResponseWriter, r *http.Request) {
		a, ok := user(w, r)
		if !ok {
			return
		}
		if a.id != OwnerID {
			writeXML(w, `<MediaContainer friendlyName="myPlex" identifier="com.plexapp.plugins.myplex" size="0"></MediaContainer>`)
			return
		}
		writeXML(w, fmt.Sprintf(`<MediaContainer friendlyName="myPlex" identifier="com.plexapp.plugins.myplex" size="2">
<User id="%d" uuid="%s" admin="1" guest="0" restricted="0" protected="0" title="Owner" username="owner"/>
<User id="%d" uuid="%s" admin="0" guest="0" restricted="1" protected="0" title="Kid" username=""/>
</MediaContainer>`, OwnerID, fakeID("uuid Owner")[:16], KidID, fakeID("uuid Kid")[:16]))
	})
	mux.HandleFunc("POST "+p+"/api/home/users/{id}/switch", func(w http.ResponseWriter, r *http.Request) {
		a, ok := user(w, r)
		if !ok {
			return
		}
		var tok string
		switch r.PathValue("id") {
		case strconv.Itoa(KidID):
			tok = KidToken
		case strconv.Itoa(OwnerID):
			tok = OwnerToken
		}
		if a.id != OwnerID || tok == "" {
			http.NotFound(w, r)
			return
		}
		writeXML(w, fmt.Sprintf(`<user id="%s" authenticationToken="%s"/>`, r.PathValue("id"), tok))
	})
}

func (f *Fake) pinJSON(pn *pin, tok *string) map[string]any {
	now := f.Now().UTC()
	return map[string]any{"id": pn.id, "code": pn.code, "product": "Framepage", "trusted": false,
		"createdAt": now.Format(time.RFC3339), "expiresAt": now.Add(15 * time.Minute).Format(time.RFC3339),
		"expiresIn": 900, "authToken": tok}
}

// resourceJSON is a server as plex.tv lists it for an account. Its usable
// connection points at this fake (the address the request came to); a
// second one, plain http over the internet, must be left out by clients.
func (f *Fake) resourceJSON(r *http.Request, name string, s *server, a account, tok string) map[string]any {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	// The address the request came to, as an IP: real local connections
	// are IP addresses, and clients use plain http only to a literal local
	// one.
	hostport := r.Host
	if la, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr); ok {
		hostport = la.String()
	}
	host, portStr, _ := net.SplitHostPort(hostport)
	port, _ := strconv.Atoi(portStr)
	owned := s.ownerPlexID == a.id
	var ownerID any
	if !owned {
		ownerID = s.ownerPlexID
	}
	return map[string]any{
		"name": s.name, "product": "Plex Media Server", "productVersion": "1.43.5.11079-b3b13e506",
		"provides": "server", "clientIdentifier": s.machineID, "owned": owned, "home": false, "ownerId": ownerID,
		"accessToken": tok, "sourceTitle": nil,
		"connections": []map[string]any{
			{"protocol": "http", "address": "203.0.113.10", "port": 32400, "uri": "http://203.0.113.10:32400",
				"local": false, "relay": false, "IPv6": false},
			{"protocol": scheme, "address": host, "port": port,
				"uri": scheme + "://" + hostport + "/plex/" + name, "local": true, "relay": false, "IPv6": strings.Contains(host, ":")},
		},
	}
}
