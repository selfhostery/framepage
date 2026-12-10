// Package plexfake is a fake Plex for tests: plex.tv (PIN sign-in, the
// account, its servers, Plex Home with its profiles) and two Plex Media Servers, so
// tests never reach the real ones. docs/media-servers.md ("Tests") is its
// plan; the answers have the shapes the test Plex gave.
//
// One Handler serves everything under these paths:
//
//	/plextv/…        plex.tv (api/v2/pins, user, ping, resources; api/home/users and the switch to a profile)
//	/plex/home/…     the owner's server: Movies, Family Movies (not shared with the friend), TV Shows
//	/plex/other/…    the friend's server, shared with the owner
//	/fake/plex/…     test controls: POST play, rate, delete, match, sign-in-as; GET tokens
//
// The state (plays, ratings, deleted items) lives in the Fake and changes
// only through the controls.
package plexfake

import (
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Fake is one fake Plex with its state.
type Fake struct {
	mu      sync.Mutex
	servers map[string]*server
	pins    map[int]*pin
	nextPIN int
	// pinToken is the account a PIN signs in (the owner unless a test says).
	pinToken string
	// Now is the clock of plays and ratings without a time of their own.
	Now func() time.Time

	// delay is how long the servers wait before they answer (Slow).
	delay time.Duration
}

type server struct {
	name, machineID string
	ownerPlexID     int
	libs            []library
	items           map[string]*item
	nextKey         int
	// tokens maps an access token to the server's account id: "1" is the
	// owner, others are plex.tv ids.
	tokens map[string]string
	// shared lists the libraries each account other than the owner can open.
	shared  map[string][]string
	states  map[string]map[string]*state // account → item key → state
	history []historyRow
	// lastHistory is the id of the newest history row, kept when the history is cleared.
	lastHistory int
}

type state struct {
	viewCount    int
	lastViewedAt int64
	viewOffset   int64
	rating       *float64
	lastRatedAt  int64
}

type historyRow struct {
	id        int
	itemKey   string // "" once the item is deleted
	it        item   // a copy, so the row keeps its title after a delete
	showTitle string
	viewedAt  int64
	accountID string
}

type pin struct {
	id   int
	code string
}

// New returns a fake Plex in its starting state.
func New() *Fake {
	f := &Fake{servers: map[string]*server{}, pins: map[int]*pin{}, nextPIN: 7001, pinToken: OwnerToken, Now: time.Now}
	libs, items := homeLibrary()
	f.servers[Home] = newServer("Example Home", HomeMachineID, OwnerID, libs, items,
		map[string]string{OwnerToken: "1", FriendHomeToken: strconv.Itoa(FriendID),
			KidHomeToken: strconv.Itoa(KidID), TeenHomeToken: strconv.Itoa(TeenID)},
		map[string][]string{strconv.Itoa(FriendID): {LibMovies, LibTV},
			strconv.Itoa(KidID): {LibFamily}, strconv.Itoa(TeenID): {LibMovies, LibTV}})
	libs, items = otherLibrary()
	f.servers[Other] = newServer("Example Friend", OtherMachineID, FriendID, libs, items,
		map[string]string{FriendToken: "1", OwnerOtherToken: strconv.Itoa(OwnerID)},
		map[string][]string{strconv.Itoa(OwnerID): {"1"}})
	return f
}

func newServer(name, machineID string, owner int, libs []library, items []item, tokens map[string]string, shared map[string][]string) *server {
	s := &server{name: name, machineID: machineID, ownerPlexID: owner, libs: libs, items: map[string]*item{},
		tokens: tokens, shared: shared, states: map[string]map[string]*state{}}
	for i := range items {
		it := items[i]
		s.items[it.key] = &it
		if n, _ := strconv.Atoi(it.key); n >= s.nextKey {
			s.nextKey = n + 1
		}
	}
	return s
}

// SignInAs makes the next PIN polls sign in the given plex.tv account
// ("owner", "friend" or "kid") instead of the owner: as if that account
// entered the code on plex.tv/link.
func (f *Fake) SignInAs(account string) {
	tok := map[string]string{"owner": OwnerToken, "friend": FriendToken, "kid": KidToken}[account]
	if tok == "" {
		panic("plexfake: unknown account " + account)
	}
	f.mu.Lock()
	f.pinToken = tok
	f.mu.Unlock()
}

// Tokens is what GET /fake/plex/tokens answers.
type Tokens struct {
	Owner      string `json:"owner"`
	Friend     string `json:"friend"`
	Kid        string `json:"kid"`
	Teen       string `json:"teen"`
	FriendHome string `json:"friendHome"`
	KidHome    string `json:"kidHome"`
	TeenHome   string `json:"teenHome"`
	// TeenPIN is the PIN of the teen's Plex Home profile.
	TeenPIN      string `json:"teenPin"`
	OwnerOther   string `json:"ownerOther"`
	HomeMachine  string `json:"homeMachine"`
	OtherMachine string `json:"otherMachine"`
}

// KnownTokens returns the tokens and machine ids of the fake.
func KnownTokens() Tokens {
	return Tokens{Owner: OwnerToken, Friend: FriendToken, Kid: KidToken, Teen: TeenToken, FriendHome: FriendHomeToken,
		KidHome: KidHomeToken, TeenHome: TeenHomeToken, TeenPIN: TeenPIN,
		OwnerOther: OwnerOtherToken, HomeMachine: HomeMachineID, OtherMachine: OtherMachineID}
}

// Handler serves plex.tv, both servers and the controls (paths above).
func (f *Fake) Handler() http.Handler {
	mux := http.NewServeMux()
	f.plexTV(mux)
	for name := range f.servers {
		f.serverRoutes(mux, name)
	}
	f.controls(mux)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	return mux
}

// token reads X-Plex-Token from the header, or from the query as Plex also
// accepts.
func token(r *http.Request) string {
	if t := r.Header.Get("X-Plex-Token"); t != "" {
		return t
	}
	return r.URL.Query().Get("X-Plex-Token")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeXML(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/xml")
	_, _ = io.WriteString(w, `<?xml version="1.0" encoding="UTF-8"?>`+"\n"+body)
}

// container wraps an answer of a server the way Plex does.
func container(fields map[string]any) map[string]any {
	return map[string]any{"MediaContainer": fields}
}

// paging applies X-Plex-Container-Start and -Size (query or headers) and
// says whether they were given (Plex sends totalSize only then).
func paging(r *http.Request, n int) (start, end int, paged bool) {
	get := func(name string) string {
		if v := r.URL.Query().Get(name); v != "" {
			return v
		}
		return r.Header.Get(name)
	}
	start, end = 0, n
	if v, err := strconv.Atoi(get("X-Plex-Container-Start")); err == nil {
		start, paged = min(max(v, 0), n), true
	}
	if v, err := strconv.Atoi(get("X-Plex-Container-Size")); err == nil {
		end, paged = start+min(max(v, 0), n-start), true // no overflow on a huge size
	}
	return start, end, paged
}

// atLeast reads a "field>=value" filter (the query key is "field>").
func atLeast(r *http.Request, field string) (int64, bool) {
	v := r.URL.Query().Get(field + ">")
	if v == "" {
		return 0, false
	}
	n, err := strconv.ParseInt(v, 10, 64)
	return n, err == nil
}

// sortedKeys orders item keys as numbers.
func sortedKeys(m map[string]*item) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, _ := strconv.Atoi(keys[i])
		b, _ := strconv.Atoi(keys[j])
		return a < b
	})
	return keys
}

func splitKeys(s string) []string {
	var out []string
	for _, k := range strings.Split(s, ",") {
		if k = strings.TrimSpace(k); k != "" {
			out = append(out, k)
		}
	}
	return out
}
