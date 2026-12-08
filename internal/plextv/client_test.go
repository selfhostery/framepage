package plextv_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"framepage/internal/mediaserver"
	"framepage/internal/mediaserver/plex"
	"framepage/internal/mediaserver/plex/plexfake"
	"framepage/internal/plextv"
)

var info = plex.ClientInfo{ID: "framepage-test-client", Product: "Framepage", Device: "Framepage test"}

type recorder struct {
	mu   sync.Mutex
	reqs []*http.Request
}

func start(t *testing.T) (*plextv.Client, *httptest.Server, *recorder) {
	t.Helper()
	rec := &recorder{}
	h := plexfake.New().Handler()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.mu.Lock()
		rec.reqs = append(rec.reqs, r.Clone(context.Background()))
		rec.mu.Unlock()
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return plextv.New(srv.URL+"/plextv", "https://app.plex.example", info), srv, rec
}

func TestPINSignIn(t *testing.T) {
	c, _, rec := start(t)
	ctx := context.Background()
	pin, err := c.CreatePIN(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if pin.ID == 0 || pin.Code == "" || pin.ExpiresAt.IsZero() {
		t.Errorf("PIN %+v", pin)
	}
	auth := c.AuthURL(pin, "https://framepage.example/settings/media")
	want := "https://app.plex.example/auth#?clientID=framepage-test-client&code=" + pin.Code +
		"&context%5Bdevice%5D%5Bproduct%5D=Framepage&forwardUrl=" + url.QueryEscape("https://framepage.example/settings/media")
	if auth != want {
		t.Errorf("AuthURL\n got %s\nwant %s", auth, want)
	}
	if got := c.AuthURL(pin, ""); strings.Contains(got, "forwardUrl") {
		t.Errorf("no forward address: %s", got)
	}
	// The fake allows it on the first poll, for the owner.
	token, err := c.CheckPIN(ctx, pin)
	if err != nil || token != plexfake.OwnerToken {
		t.Fatalf("CheckPIN: %v", err)
	}
	if _, err := c.CheckPIN(ctx, plextv.PIN{ID: pin.ID, Code: "wrong"}); !errors.Is(err, plextv.ErrPINExpired) {
		t.Errorf("wrong code: %v", err)
	}
	if _, err := c.CheckPIN(ctx, plextv.PIN{ID: 1, Code: pin.Code}); !errors.Is(err, plextv.ErrPINExpired) {
		t.Errorf("unknown PIN: %v", err)
	}
	for _, r := range rec.reqs {
		if r.Header.Get("X-Plex-Client-Identifier") != info.ID || r.Header.Get("X-Plex-Product") != info.Product ||
			r.Header.Get("X-Plex-Device-Name") != info.Device || r.Header.Get("Accept") != "application/json" {
			t.Errorf("headers of %s: %v", r.URL.Path, r.Header)
		}
	}
}

func TestUserAndPing(t *testing.T) {
	c, _, rec := start(t)
	ctx := context.Background()
	u, err := c.User(ctx, plexfake.OwnerToken)
	if err != nil || u.ID != plexfake.OwnerID || u.Username != "owner" || u.Title != "Owner" || u.UUID == "" {
		t.Errorf("user %+v, %v", u, err)
	}
	if err := c.Ping(ctx, plexfake.OwnerToken); err != nil {
		t.Errorf("ping: %v", err)
	}
	_, err = c.User(ctx, plexfake.FriendHomeToken) // a server's token, not an account's
	if !errors.Is(err, plextv.ErrUnauthorized) || strings.Contains(err.Error(), plexfake.FriendHomeToken) {
		t.Errorf("refused token: %v", err)
	}
	if err := c.Ping(ctx, ""); !errors.Is(err, plextv.ErrUnauthorized) {
		t.Errorf("ping without token: %v", err)
	}
	for _, r := range rec.reqs {
		if strings.Contains(r.URL.String(), plexfake.OwnerToken) {
			t.Errorf("token in the address %s", r.URL.Path)
		}
	}
}

func TestResources(t *testing.T) {
	c, srv, _ := start(t)
	ctx := context.Background()
	servers, err := c.Resources(ctx, plexfake.OwnerToken)
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 2 {
		t.Fatalf("servers (the phone left out): %+v", servers)
	}
	home, other := servers[0], servers[1]
	if home.MachineID != plexfake.HomeMachineID || !home.Owned || home.OwnerID != 0 || home.AccessToken != plexfake.OwnerToken || home.Name == "" {
		t.Errorf("home server: %+v", home)
	}
	if other.MachineID != plexfake.OtherMachineID || other.Owned || other.OwnerID != plexfake.FriendID || other.AccessToken != plexfake.OwnerOtherToken {
		t.Errorf("shared server: %+v", other)
	}
	// The plain http connection over the internet is dropped; the local one
	// reaches the fake server.
	cands := plex.Candidates(home.Connections)
	if len(home.Connections) != 2 || len(cands) != 1 || !cands[0].Local {
		t.Fatalf("connections %+v, candidates %+v", home.Connections, cands)
	}
	pc, err := plex.New(cands[0].URI, home.AccessToken, plex.Options{Info: info, MachineID: home.MachineID})
	if err != nil {
		t.Fatal(err)
	}
	id, err := pc.Identity(ctx)
	if err != nil || id.MachineID != home.MachineID {
		t.Errorf("identity through the candidate: %+v, %v", id, err)
	}
	if !strings.HasPrefix(cands[0].URI, srv.URL) {
		t.Errorf("candidate %s is not the fake at %s", cands[0].URI, srv.URL)
	}

	friend, err := c.Resources(ctx, plexfake.FriendToken)
	if err != nil || len(friend) != 2 || friend[0].AccessToken != plexfake.FriendHomeToken || friend[0].Owned || !friend[1].Owned {
		t.Errorf("friend's servers: %+v, %v", friend, err)
	}
	if _, err := c.Resources(ctx, "nope"); !errors.Is(err, plextv.ErrUnauthorized) {
		t.Errorf("refused: %v", err)
	}
}

func TestSharedServers(t *testing.T) {
	c, _, _ := start(t)
	ctx := context.Background()
	shares, err := c.SharedServers(ctx, plexfake.OwnerToken, plexfake.HomeMachineID)
	if err != nil {
		t.Fatal(err)
	}
	if len(shares) != 1 || shares[0].UserID != plexfake.FriendID || shares[0].AccessToken != plexfake.FriendHomeToken ||
		!slices.Equal(shares[0].LibraryKeys, []string{plexfake.LibMovies, plexfake.LibTV}) {
		t.Errorf("shares: %+v", shares)
	}
	if _, err := c.SharedServers(ctx, plexfake.FriendToken, plexfake.HomeMachineID); !errors.Is(err, plextv.ErrForbidden) {
		t.Errorf("not the owner: %v", err)
	}
	if _, err := c.SharedServers(ctx, plexfake.OwnerToken, "unknown"); !errors.Is(err, plextv.ErrNotFound) {
		t.Errorf("unknown server: %v", err)
	}
}

func TestHomeUsers(t *testing.T) {
	c, _, _ := start(t)
	ctx := context.Background()
	users, err := c.HomeUsers(ctx, plexfake.OwnerToken)
	if err != nil || len(users) != 2 || !users[0].Admin || users[1].ID != plexfake.KidID || !users[1].Restricted || users[1].Protected {
		t.Fatalf("home users: %+v, %v", users, err)
	}
	tok, err := c.SwitchHomeUser(ctx, plexfake.OwnerToken, plexfake.KidID, "")
	if err != nil || tok != plexfake.KidToken {
		t.Fatalf("switch: %v", err)
	}
	if u, err := c.User(ctx, tok); err != nil || u.ID != plexfake.KidID {
		t.Errorf("the kid's token: %+v, %v", u, err)
	}
	if _, err := c.SwitchHomeUser(ctx, plexfake.FriendToken, plexfake.KidID, ""); !errors.Is(err, plextv.ErrNotFound) {
		t.Errorf("someone else's home: %v", err)
	}
	if users, err := c.HomeUsers(ctx, plexfake.FriendToken); err != nil || len(users) != 0 {
		t.Errorf("no home: %+v, %v", users, err)
	}
}

func TestUnavailable(t *testing.T) {
	gone := httptest.NewServer(http.NotFoundHandler())
	addr := gone.URL
	gone.Close()
	c := plextv.New(addr, "", info)
	_, err := c.User(context.Background(), plexfake.OwnerToken)
	if !errors.Is(err, plextv.ErrUnavailable) || strings.Contains(err.Error(), "127.0.0.1") || strings.Contains(err.Error(), plexfake.OwnerToken) {
		t.Errorf("plex.tv down: %v", err)
	}
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/user" {
			_, _ = w.Write([]byte("{not json"))
			return
		}
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer broken.Close()
	c = plextv.New(broken.URL, "", info)
	if _, err := c.User(context.Background(), "x"); !errors.Is(err, plextv.ErrUnavailable) {
		t.Errorf("not JSON: %v", err)
	}
	if _, err := c.CreatePIN(context.Background()); !errors.Is(err, plextv.ErrUnavailable) {
		t.Errorf("502: %v", err)
	}
	// plain http to plex.tv over the internet is refused too.
	c = plextv.New("http://203.0.113.10", "", info)
	if err := c.Ping(context.Background(), "x"); !errors.Is(err, mediaserver.ErrAddressNotAllowed) {
		t.Errorf("http over the internet: %v", err)
	}
}
