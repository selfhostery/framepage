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
	TeenToken:   {TeenID, "", "Teen"},
}

// plexTV serves the fake plex.tv under /plextv.
func (f *Fake) plexTV(mux *http.ServeMux) {
	const p = "/plextv"
	// A PIN is allowed on the first poll, for the owner's account (or the
	// one SignInAs chose). Without "strong" its code is four characters, as
	// plex.tv/link takes; with it, a long one.
	mux.HandleFunc("POST "+p+"/api/v2/pins", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Plex-Client-Identifier") == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"errors": []map[string]any{{"code": 1000, "message": "X-Plex-Client-Identifier is missing"}}})
			return
		}
		f.mu.Lock()
		id := f.nextPIN
		f.nextPIN++
		code := strings.ToUpper(fakeID("pin " + strconv.Itoa(id))[:4])
		if r.URL.Query().Get("strong") == "true" {
			code = fakeID("pin " + strconv.Itoa(id))[:12]
		}
		pn := &pin{id: id, code: code}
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
	// Plex Home (old endpoints: XML). Only the owner has one: themselves,
	// a managed user without a PIN (Kid) and one with a PIN (Teen). Every
	// other account has none.
	mux.HandleFunc("GET "+p+"/api/home/users", func(w http.ResponseWriter, r *http.Request) {
		a, ok := user(w, r)
		if !ok {
			return
		}
		if a.id != OwnerID {
			writeXML(w, `<MediaContainer friendlyName="myPlex" identifier="com.plexapp.plugins.myplex" size="0"></MediaContainer>`)
			return
		}
		writeXML(w, fmt.Sprintf(`<MediaContainer friendlyName="myPlex" identifier="com.plexapp.plugins.myplex" size="3">
<User id="%d" uuid="%s" admin="1" guest="0" restricted="0" protected="0" title="Owner" username="owner"/>
<User id="%d" uuid="%s" admin="0" guest="0" restricted="1" protected="0" title="Kid" username=""/>
<User id="%d" uuid="%s" admin="0" guest="0" restricted="1" protected="1" title="Teen" username=""/>
</MediaContainer>`, OwnerID, fakeID("uuid Owner")[:16], KidID, fakeID("uuid Kid")[:16], TeenID, fakeID("uuid Teen")[:16]))
	})
	// The switch to a profile of the owner's Home: its token, with the
	// profile's PIN when it has one (a wrong or missing PIN: 401).
	mux.HandleFunc("POST "+p+"/api/home/users/{id}/switch", func(w http.ResponseWriter, r *http.Request) {
		a, ok := user(w, r)
		if !ok {
			return
		}
		var tok, pin string
		switch r.PathValue("id") {
		case strconv.Itoa(KidID):
			tok = KidToken
		case strconv.Itoa(TeenID):
			tok, pin = TeenToken, TeenPIN
		case strconv.Itoa(OwnerID):
			tok = OwnerToken
		}
		if a.id != OwnerID || tok == "" {
			http.NotFound(w, r)
			return
		}
		if pin != "" && r.URL.Query().Get("pin") != pin {
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?><errors><error code="1041" message="Invalid PIN"/></errors>`)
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
		"provides": "server", "clientIdentifier": s.machineID, "owned": owned, "home": !owned && (a.id == KidID || a.id == TeenID), "ownerId": ownerID,
		"accessToken": tok, "sourceTitle": nil,
		"connections": []map[string]any{
			{"protocol": "http", "address": "203.0.113.10", "port": 32400, "uri": "http://203.0.113.10:32400",
				"local": false, "relay": false, "IPv6": false},
			{"protocol": scheme, "address": host, "port": port,
				"uri": scheme + "://" + hostport + "/plex/" + name, "local": true, "relay": false, "IPv6": strings.Contains(host, ":")},
		},
	}
}
