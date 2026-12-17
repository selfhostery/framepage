package plex_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"framepage/internal/mediaserver"
	"framepage/internal/mediaserver/plex"
	"framepage/internal/mediaserver/plex/plexfake"
)

var info = plex.ClientInfo{ID: "framepage-test-client", Product: "Framepage", Device: "Framepage test", Version: "dev"}

// recorder keeps the requests the fake got, to check headers and addresses.
type recorder struct {
	mu   sync.Mutex
	reqs []*http.Request
}

func (rec *recorder) wrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.mu.Lock()
		rec.reqs = append(rec.reqs, r.Clone(context.Background()))
		rec.mu.Unlock()
		h.ServeHTTP(w, r)
	})
}

// start runs a fake Plex whose clock starts at a fixed time.
func start(t *testing.T) (*plexfake.Fake, *httptest.Server, *recorder) {
	t.Helper()
	f := plexfake.New()
	now := time.Unix(1796800000, 0)
	f.Now = func() time.Time { return now }
	rec := &recorder{}
	srv := httptest.NewServer(rec.wrap(f.Handler()))
	t.Cleanup(srv.Close)
	return f, srv, rec
}

func client(t *testing.T, srv *httptest.Server, server, token string) *plex.Client {
	t.Helper()
	machine := plexfake.HomeMachineID
	if server == plexfake.Other {
		machine = plexfake.OtherMachineID
	}
	c, err := plex.New(srv.URL+"/plex/"+server, token, plex.Options{Info: info, MachineID: machine})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestIdentityAndHeaders(t *testing.T) {
	_, srv, rec := start(t)
	c := client(t, srv, plexfake.Home, plexfake.OwnerToken)
	id, err := c.Identity(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if id.MachineID != plexfake.HomeMachineID || id.Version == "" {
		t.Errorf("identity %+v", id)
	}
	if _, err := c.Libraries(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, r := range rec.reqs {
		if strings.Contains(r.URL.String(), plexfake.OwnerToken) {
			t.Errorf("token in the address: %s", r.URL.Path)
		}
		// /identity goes without the token: an address is checked before
		// the token is sent there.
		wantToken := plexfake.OwnerToken
		if strings.HasSuffix(r.URL.Path, "/identity") {
			wantToken = ""
		}
		if r.Header.Get("X-Plex-Token") != wantToken || r.Header.Get("Accept") != "application/json" ||
			r.Header.Get("X-Plex-Client-Identifier") != info.ID || r.Header.Get("X-Plex-Product") != info.Product ||
			r.Header.Get("X-Plex-Device-Name") != info.Device || r.Header.Get("X-Plex-Version") != info.Version {
			t.Errorf("headers of %s: %v", r.URL.Path, r.Header)
		}
	}
}

func TestLibrariesFollowAccess(t *testing.T) {
	_, srv, _ := start(t)
	owner, err := client(t, srv, plexfake.Home, plexfake.OwnerToken).Libraries(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// Music and photos are listed too: the user sees them, Framepage doesn't read them.
	if len(owner) != 5 || owner[0].Title != "Movies" || owner[0].Type != mediaserver.TypeMovie ||
		owner[2].Type != mediaserver.TypeShow || owner[0].UUID == "" || owner[0].ScannedAt.IsZero() || owner[0].Changed == 0 ||
		owner[3].Type != "artist" || owner[4].Type != "photo" {
		t.Errorf("owner's libraries: %+v", owner)
	}
	friend, err := client(t, srv, plexfake.Home, plexfake.FriendHomeToken).Libraries(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(friend) != 2 || friend[0].Key != plexfake.LibMovies || friend[1].Key != plexfake.LibTV {
		t.Errorf("friend's libraries (no Family Movies): %+v", friend)
	}
	// Not shared: as if it weren't there.
	_, _, err = client(t, srv, plexfake.Home, plexfake.FriendHomeToken).LibraryItems(context.Background(), plexfake.LibFamily, mediaserver.TypeMovie, mediaserver.Page{})
	if !errors.Is(err, mediaserver.ErrNotFound) {
		t.Errorf("friend opening Family Movies: %v", err)
	}
}

func TestLibrarySizes(t *testing.T) {
	_, srv, _ := start(t)
	c := client(t, srv, plexfake.Home, plexfake.OwnerToken)
	libs, err := c.Libraries(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][2]int{}
	for _, l := range libs {
		size, episodes, err := c.LibrarySize(context.Background(), l)
		if err != nil {
			t.Fatalf("%s: %v", l.Title, err)
		}
		got[l.Title] = [2]int{size, episodes}
	}
	want := map[string][2]int{"Movies": {8, 0}, "Family Movies": {2, 0}, "TV Shows": {2, 7}, "Music": {1240, 0}, "Photos": {3812, 0}}
	for title, w := range want {
		if got[title] != w {
			t.Errorf("%s: %v, want %v (all: %v)", title, got[title], w, got)
		}
	}
}

func TestLibraryItemsPaged(t *testing.T) {
	_, srv, _ := start(t)
	c := client(t, srv, plexfake.Home, plexfake.OwnerToken)
	ctx := context.Background()
	var all []mediaserver.Item
	for start := 0; ; start += 3 {
		page, total, err := c.LibraryItems(ctx, plexfake.LibMovies, mediaserver.TypeMovie, mediaserver.Page{Start: start, Size: 3})
		if err != nil {
			t.Fatal(err)
		}
		if total != 8 {
			t.Fatalf("total %d, want 8", total)
		}
		all = append(all, page...)
		if len(page) < 3 {
			break
		}
	}
	if len(all) != 8 {
		t.Fatalf("%d movies over the pages, want 8", len(all))
	}
	byKey := map[string]mediaserver.Item{}
	for _, it := range all {
		byKey[it.Key] = it
	}
	dune := byKey[plexfake.KeyDune]
	if dune.Title != "Dune" || dune.Year != 2021 || dune.LibraryKey != plexfake.LibMovies || dune.Type != mediaserver.TypeMovie ||
		dune.IDs != (mediaserver.IDs{TMDB: 438631, IMDb: "tt1160419", TVDB: 6187}) || !strings.HasPrefix(dune.GUID, "plex://movie/") ||
		dune.Duration != 2*time.Minute || dune.AddedAt.IsZero() || dune.UpdatedAt.IsZero() ||
		dune.File != "/media/movies/Dune (2021)/Dune.mkv" {
		t.Errorf("Dune: %+v", dune)
	}
	if home := byKey[plexfake.KeyHomeVideo]; !home.IDs.Empty() || home.GUID != "local://"+plexfake.KeyHomeVideo {
		t.Errorf("home video: %+v", home)
	}
	if byKey[plexfake.KeyTotalRecall].IDs.TMDB == byKey[plexfake.KeyTotalRecall2].IDs.TMDB {
		t.Error("the two Total Recalls have the same id")
	}

	eps, total, err := c.LibraryItems(ctx, plexfake.LibTV, mediaserver.TypeEpisode, mediaserver.Page{})
	if err != nil || total != 7 || len(eps) != 7 {
		t.Fatalf("episodes: %d of %d, %v", len(eps), total, err)
	}
	pilot := eps[0]
	if pilot.Key != plexfake.KeyBB101 || pilot.ShowKey != plexfake.KeyBreakingBad || pilot.Season != 1 || pilot.Number != 1 ||
		pilot.IDs.TMDB != 62085 || pilot.LibraryKey != plexfake.LibTV {
		t.Errorf("pilot: %+v", pilot)
	}
	shows, _, err := c.LibraryItems(ctx, plexfake.LibTV, mediaserver.TypeShow, mediaserver.Page{})
	if err != nil || len(shows) != 2 || shows[0].State.Leaves != 5 || shows[0].IDs.TMDB != 1396 {
		t.Errorf("shows: %+v, %v", shows, err)
	}
	if _, _, err := c.LibraryItems(ctx, "../identity", mediaserver.TypeMovie, mediaserver.Page{}); !errors.Is(err, mediaserver.ErrNotFound) {
		t.Errorf("a key that is not a number: %v", err)
	}
}

func TestStatesChangedSince(t *testing.T) {
	f, srv, _ := start(t)
	ctx := context.Background()
	c := client(t, srv, plexfake.Home, plexfake.OwnerToken)
	// Before anything happened, nothing changed.
	if items, total, err := c.ChangedSince(ctx, mediaserver.ChangeViewed, mediaserver.TypeMovie, time.Time{}, mediaserver.Page{}); err != nil || total != 0 || len(items) != 0 {
		t.Fatalf("nothing played yet: %d, %v", total, err)
	}
	must(t, f.Play(plexfake.Control{Server: plexfake.Home, Account: "owner", Key: plexfake.KeyInterstellar, At: 1000}))
	must(t, f.Play(plexfake.Control{Server: plexfake.Home, Account: "owner", Key: plexfake.KeyInterstellar, At: 2000}))
	must(t, f.Play(plexfake.Control{Server: plexfake.Home, Account: "owner", Key: plexfake.KeyArrival, Progress: 0.5, At: 3000}))
	must(t, f.Play(plexfake.Control{Server: plexfake.Home, Account: "owner", Key: plexfake.KeyBB101, At: 1500}))
	rating := 7.5
	must(t, f.Rate(plexfake.Control{Server: plexfake.Home, Account: "owner", Key: plexfake.KeyDune, Rating: &rating, At: 2500}))
	// The friend's plays are theirs only.
	must(t, f.Play(plexfake.Control{Server: plexfake.Home, Account: "friend", Key: plexfake.KeyInception, At: 2000}))

	movies, total, err := c.ChangedSince(ctx, mediaserver.ChangeViewed, mediaserver.TypeMovie, time.Unix(2000, 0), mediaserver.Page{})
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(movies) != 2 {
		t.Fatalf("viewed since 2000 (inclusive): %+v", movies)
	}
	for _, m := range movies {
		switch m.Key {
		case plexfake.KeyInterstellar:
			if m.State.ViewCount != 2 || m.State.LastViewedAt != time.Unix(2000, 0).UTC() || m.State.ViewOffset != 0 {
				t.Errorf("Interstellar: %+v", m.State)
			}
		case plexfake.KeyArrival:
			if m.State.ViewCount != 0 || m.State.ViewOffset != time.Minute {
				t.Errorf("Arrival half played: %+v", m.State)
			}
		default:
			t.Errorf("unexpected %s", m.Title)
		}
	}
	eps, _, err := c.ChangedSince(ctx, mediaserver.ChangeViewed, mediaserver.TypeEpisode, time.Unix(1000, 0), mediaserver.Page{})
	if err != nil || len(eps) != 1 || eps[0].Key != plexfake.KeyBB101 || eps[0].State.ViewCount != 1 {
		t.Errorf("episodes: %+v, %v", eps, err)
	}
	rated, _, err := c.ChangedSince(ctx, mediaserver.ChangeRated, mediaserver.TypeMovie, time.Unix(2500, 0), mediaserver.Page{})
	if err != nil || len(rated) != 1 || rated[0].State.Rating == nil || *rated[0].State.Rating != 7.5 ||
		rated[0].State.LastRatedAt != time.Unix(2500, 0).UTC() {
		t.Errorf("rated: %+v, %v", rated, err)
	}
	if rated, _, _ := c.ChangedSince(ctx, mediaserver.ChangeRated, mediaserver.TypeMovie, time.Unix(2501, 0), mediaserver.Page{}); len(rated) != 0 {
		t.Errorf("rated after 2501: %+v", rated)
	}
	// The show counts its watched episodes.
	shows, err := c.ItemsByKey(ctx, []string{plexfake.KeyBreakingBad})
	if err != nil || len(shows) != 1 || shows[0].State.ViewedLeaves != 1 || shows[0].State.Leaves != 5 {
		t.Errorf("Breaking Bad: %+v, %v", shows, err)
	}

	friend := client(t, srv, plexfake.Home, plexfake.FriendHomeToken)
	theirs, _, err := friend.ChangedSince(ctx, mediaserver.ChangeViewed, mediaserver.TypeMovie, time.Time{}, mediaserver.Page{})
	if err != nil || len(theirs) != 1 || theirs[0].Key != plexfake.KeyInception {
		t.Errorf("friend's plays: %+v, %v", theirs, err)
	}

	// A rating removed in Plex is gone from the item.
	must(t, f.Rate(plexfake.Control{Server: plexfake.Home, Account: "owner", Key: plexfake.KeyDune}))
	again, err := c.ItemsByKey(ctx, []string{plexfake.KeyDune})
	if err != nil || len(again) != 1 || again[0].State.Rating != nil || !again[0].State.LastRatedAt.IsZero() {
		t.Errorf("Dune after removing the rating: %+v, %v", again, err)
	}
}

func TestItemsByKey(t *testing.T) {
	f, srv, _ := start(t)
	ctx := context.Background()
	c := client(t, srv, plexfake.Home, plexfake.OwnerToken)
	items, err := c.ItemsByKey(ctx, []string{plexfake.KeyDune, "999", plexfake.KeySev101})
	if err != nil || len(items) != 2 || items[0].Key != plexfake.KeyDune || items[1].Type != mediaserver.TypeEpisode ||
		items[0].LibraryKey != plexfake.LibMovies || items[1].IDs.TMDB != 4101 {
		t.Errorf("items: %+v, %v", items, err)
	}
	if items, err := c.ItemsByKey(ctx, []string{"998", "999"}); err != nil || len(items) != 0 {
		t.Errorf("none there: %+v, %v", items, err)
	}
	must(t, f.Delete(plexfake.Control{Server: plexfake.Home, Key: plexfake.KeyDune}))
	if items, err := c.ItemsByKey(ctx, []string{plexfake.KeyDune}); err != nil || len(items) != 0 {
		t.Errorf("deleted: %+v, %v", items, err)
	}
	if _, err := c.ItemsByKey(ctx, []string{"1/../2"}); err == nil {
		t.Error("a key that is not a number was sent")
	}
	// More keys than one request takes.
	keys := make([]string, 0, 250)
	for i := range 250 {
		keys = append(keys, strconv.Itoa(1000+i)) // not on the server
	}
	keys = append(keys, plexfake.KeyArrival)
	if items, err := c.ItemsByKey(ctx, keys); err != nil || len(items) != 1 {
		t.Errorf("many keys: %d items, %v", len(items), err)
	}
}

func TestPlaysSince(t *testing.T) {
	f, srv, _ := start(t)
	ctx := context.Background()
	must(t, f.Play(plexfake.Control{Server: plexfake.Home, Account: "owner", Key: plexfake.KeyInterstellar, At: 1000}))
	must(t, f.Play(plexfake.Control{Server: plexfake.Home, Account: "friend", Key: plexfake.KeyBB101, At: 3000}))
	must(t, f.Play(plexfake.Control{Server: plexfake.Home, Account: "owner", Key: plexfake.KeyInterstellar, At: 2000}))
	// A manual mark counts, but is not in the history.
	must(t, f.Play(plexfake.Control{Server: plexfake.Home, Account: "owner", Key: plexfake.KeyArrival, Manual: true, At: 2500}))

	owner := client(t, srv, plexfake.Home, plexfake.OwnerToken)
	plays, total, err := owner.PlaysSince(ctx, time.Time{}, "", mediaserver.Page{})
	if err != nil || total != 3 || len(plays) != 3 {
		t.Fatalf("history: %+v (%d), %v", plays, total, err)
	}
	if plays[0].ViewedAt != time.Unix(1000, 0).UTC() || plays[1].ViewedAt != time.Unix(2000, 0).UTC() || plays[2].ViewedAt != time.Unix(3000, 0).UTC() {
		t.Errorf("not oldest first: %+v", plays)
	}
	ep := plays[2]
	if ep.ItemKey != plexfake.KeyBB101 || ep.Type != mediaserver.TypeEpisode || ep.ShowTitle != "Breaking Bad" || ep.Season != 1 ||
		ep.Number != 1 || ep.AccountID != "31337002" || ep.LibraryKey != plexfake.LibTV || ep.ID != "2" {
		t.Errorf("episode play: %+v", ep)
	}
	mine, total, err := owner.PlaysSince(ctx, time.Unix(2000, 0), "1", mediaserver.Page{Size: 10})
	if err != nil || total != 1 || len(mine) != 1 || mine[0].AccountID != "1" || mine[0].ItemKey != plexfake.KeyInterstellar {
		t.Errorf("owner's plays since 2000: %+v, %v", mine, err)
	}
	page, total, err := owner.PlaysSince(ctx, time.Time{}, "", mediaserver.Page{Start: 1, Size: 1})
	if err != nil || total != 3 || len(page) != 1 || page[0].ViewedAt != time.Unix(2000, 0).UTC() {
		t.Errorf("second page: %+v (%d), %v", page, total, err)
	}

	// A deleted item keeps its history rows, without a key.
	must(t, f.Delete(plexfake.Control{Server: plexfake.Home, Key: plexfake.KeyBreakingBad}))
	plays, _, err = owner.PlaysSince(ctx, time.Unix(3000, 0), "", mediaserver.Page{})
	if err != nil || len(plays) != 1 || plays[0].ItemKey != "" || plays[0].Title != "Pilot" || plays[0].ShowTitle != "Breaking Bad" {
		t.Errorf("after delete: %+v, %v", plays, err)
	}

	// Only the owner reads the history.
	friend := client(t, srv, plexfake.Home, plexfake.FriendHomeToken)
	if _, _, err := friend.PlaysSince(ctx, time.Time{}, "", mediaserver.Page{}); !errors.Is(err, mediaserver.ErrForbidden) {
		t.Errorf("friend reading the history: %v", err)
	}
	if _, _, err := owner.PlaysSince(ctx, time.Time{}, "1 OR 1", mediaserver.Page{}); err == nil {
		t.Error("an account id that is not a number was sent")
	}
}

func TestAccounts(t *testing.T) {
	_, srv, _ := start(t)
	accts, err := client(t, srv, plexfake.Home, plexfake.OwnerToken).Accounts(context.Background())
	if err != nil || len(accts) != 4 || accts[0].ID != "1" || accts[1].ID != "31337002" || accts[3].ID != "31337004" {
		t.Errorf("accounts: %+v, %v", accts, err)
	}
	if _, err := client(t, srv, plexfake.Home, plexfake.FriendHomeToken).Accounts(context.Background()); !errors.Is(err, mediaserver.ErrForbidden) {
		t.Errorf("friend: %v", err)
	}
}

func TestErrors(t *testing.T) {
	_, srv, _ := start(t)
	ctx := context.Background()
	// The owner's own token is not a token for the friend's server.
	bad := client(t, srv, plexfake.Other, plexfake.OwnerToken)
	_, err := bad.Libraries(ctx)
	if !errors.Is(err, mediaserver.ErrUnauthorized) {
		t.Errorf("wrong token: %v", err)
	}
	if strings.Contains(err.Error(), plexfake.OwnerToken) {
		t.Error("token in the error")
	}
	if libs, err := client(t, srv, plexfake.Other, plexfake.OwnerOtherToken).Libraries(ctx); err != nil || len(libs) != 1 {
		t.Errorf("the owner on the friend's server: %+v, %v", libs, err)
	}

	gone := httptest.NewServer(http.NotFoundHandler())
	addr := gone.URL
	gone.Close()
	c, err := plex.New(addr, plexfake.OwnerToken, plex.Options{Info: info, MachineID: "m1"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Identity(ctx)
	if !errors.Is(err, mediaserver.ErrUnavailable) || strings.Contains(err.Error(), "127.0.0.1") || strings.Contains(err.Error(), plexfake.OwnerToken) {
		t.Errorf("server down: %v", err)
	}

	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/identity" {
			_, _ = w.Write([]byte("<html>not json</html>"))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer broken.Close()
	c, _ = plex.New(broken.URL, "", plex.Options{Info: info})
	if _, err := c.Identity(ctx); !errors.Is(err, mediaserver.ErrUnavailable) {
		t.Errorf("not JSON: %v", err)
	}
	if _, err := c.Libraries(ctx); !errors.Is(err, mediaserver.ErrUnavailable) {
		t.Errorf("500: %v", err)
	}

	if _, err := plex.New("http://203.0.113.10:32400", plexfake.OwnerToken, plex.Options{}); !errors.Is(err, mediaserver.ErrAddressNotAllowed) {
		t.Errorf("plain http over the internet: %v", err)
	}
}

func TestItemURL(t *testing.T) {
	_, srv, _ := start(t)
	got := client(t, srv, plexfake.Home, plexfake.OwnerToken).ItemURL("42")
	want := "https://app.plex.tv/desktop/#!/server/" + plexfake.HomeMachineID + "/details?key=%2Flibrary%2Fmetadata%2F42"
	if got != want {
		t.Errorf("ItemURL = %s, want %s", got, want)
	}
	if got := plex.WebURL("http://fake/", "abc", "7"); got != "http://fake/desktop/#!/server/abc/details?key=%2Flibrary%2Fmetadata%2F7" {
		t.Errorf("WebURL = %s", got)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// On a home network an address can pass to another device. Every new plain
// http connection asks /identity first, without the token; when another
// machine answers, nothing more goes over that connection, and the token
// never reaches it.
func TestNewConnectionIsCheckedBeforeTheToken(t *testing.T) {
	const machine = "expected-machine"
	token := "tok-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	var (
		mu       sync.Mutex
		conns    = map[string]bool{} // remote addresses seen
		leaked   bool
		impostor bool
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		conns[r.RemoteAddr] = true
		id := machine
		if impostor {
			id = "another-device"
			if r.Header.Get("X-Plex-Token") != "" {
				leaked = true
			}
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/identity" {
			_, _ = w.Write([]byte(`{"MediaContainer":{"machineIdentifier":"` + id + `"}}`))
			return
		}
		if r.Header.Get("X-Plex-Token") != token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"MediaContainer":{"Directory":[{"key":"1","type":"movie","title":"Movies","uuid":"u1"}]}}`))
	}))
	defer srv.Close()
	ctx := context.Background()

	if _, err := plex.New(srv.URL, token, plex.Options{Info: info}); !errors.Is(err, mediaserver.ErrAddressNotAllowed) {
		t.Errorf("plain http with a token and no machine id: %v", err)
	}
	c, err := plex.New(srv.URL, token, plex.Options{Info: info, MachineID: machine})
	if err != nil {
		t.Fatal(err)
	}
	if libs, err := c.Libraries(ctx); err != nil || len(libs) != 1 {
		t.Fatalf("the right server: %+v, %v", libs, err)
	}

	// Another device takes the address; the client has to connect again.
	mu.Lock()
	impostor = true
	mu.Unlock()
	srv.CloseClientConnections()
	if _, err := c.Libraries(ctx); !errors.Is(err, mediaserver.ErrWrongServer) {
		t.Errorf("another device at the address: %v", err)
	}
	if _, err := c.Identity(ctx); !errors.Is(err, mediaserver.ErrWrongServer) {
		t.Errorf("identity from another device: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if leaked {
		t.Error("the token went to another device")
	}
	if len(conns) < 2 {
		t.Errorf("no new connection was made: %d", len(conns))
	}
}
