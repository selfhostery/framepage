package mediaserver

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestLocalAddr(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1":          true,
		"::1":                true,
		"10.1.2.3":           true,
		"172.16.0.1":         true,
		"172.31.255.255":     true,
		"192.168.1.5":        true,
		"169.254.10.1":       true, // link-local
		"fe80::1":            true,
		"100.64.0.1":         true, // carrier-grade NAT, Tailscale
		"100.127.255.254":    true,
		"fd12:3456::1":       true, // unique local
		"::ffff:192.168.1.5": true,
		"172.32.0.1":         false,
		"100.128.0.1":        false,
		"100.63.255.255":     false,
		"8.8.8.8":            false,
		"203.0.113.10":       false,
		"2001:db8::1":        false,
		"0.0.0.0":            false,
	}
	for s, want := range cases {
		if got := LocalAddr(netip.MustParseAddr(s)); got != want {
			t.Errorf("LocalAddr(%s) = %v, want %v", s, got, want)
		}
	}
}

func TestAllowedURL(t *testing.T) {
	cases := map[string]bool{
		"https://192-168-1-5.abc.plex.direct:32400": true,
		"https://203.0.113.10:32400":                true, // https goes anywhere
		"http://192.168.1.5:32400":                  true,
		"http://[fd00::5]:32400":                    true,
		"http://100.101.102.103:32400":              true,
		"http://plex:32400":                         true, // a name: checked when it connects
		"http://203.0.113.10:32400":                 false,
		"http://[2001:db8::1]:32400":                false,
		"ftp://192.168.1.5":                         false,
		"192.168.1.5:32400":                         false,
		"":                                          false,
	}
	for u, want := range cases {
		if got := AllowedURL(u) == nil; got != want {
			t.Errorf("AllowedURL(%q) allowed = %v, want %v", u, got, want)
		}
	}
}

func TestHTTPClientConnectsOverHTTPOnlyToLocalAddresses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	c := NewHTTPClient(5 * time.Second)
	resp, err := c.Get(srv.URL) // 127.0.0.1
	if err != nil {
		t.Fatalf("loopback over http: %v", err)
	}
	resp.Body.Close()

	// localhost is a name; it resolves to loopback, which is allowed.
	resp, err = c.Get(strings.Replace(srv.URL, "127.0.0.1", "localhost", 1))
	if err != nil {
		t.Fatalf("localhost over http: %v", err)
	}
	resp.Body.Close()

	// A public address is refused before anything is sent (documentation
	// range: nothing would answer anyway).
	ctx := context.Background()
	_, err = c.Get("http://203.0.113.10:32400/identity")
	if !errors.Is(err, ErrAddressNotAllowed) {
		t.Fatalf("public address over http: %v, want ErrAddressNotAllowed", err)
	}
	if got := RequestError(ctx, err); got != ErrAddressNotAllowed {
		t.Errorf("RequestError = %v", got)
	}
}

func TestHTTPClientFollowsNoRedirects(t *testing.T) {
	var followed bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { followed = true }))
	defer target.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer srv.Close()
	resp, err := NewHTTPClient(5 * time.Second).Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || followed {
		t.Errorf("status %d, followed %v; want the redirect itself", resp.StatusCode, followed)
	}
}

func TestRequestErrorHidesTheAddress(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	addr := srv.URL
	srv.Close() // nothing answers now
	_, err := NewHTTPClient(2 * time.Second).Get(addr + "/library?X-Plex-Token=abc")
	if err == nil {
		t.Fatal("no error from a closed server")
	}
	got := RequestError(context.Background(), err)
	if got != ErrUnavailable || strings.Contains(got.Error(), "127.0.0.1") {
		t.Errorf("RequestError = %v, want ErrUnavailable without the address", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := RequestError(ctx, err); !errors.Is(got, context.Canceled) {
		t.Errorf("cancelled: %v", got)
	}
}
