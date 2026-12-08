package mediaserver

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"
)

// The rule for addresses (docs/media-servers.md, "Connections"): https
// wherever a server offers it; plain http only to addresses of the user's own
// networks, never over the internet, since a token travels with every request.

// ownNetworks are the ranges plain http may go to, besides loopback,
// private and link-local addresses (netip knows those).
var ownNetworks = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT (Tailscale and others)
}

// LocalAddr is true for an address of the user's own networks: loopback,
// private ranges (10/8, 172.16/12, 192.168/16, fc00::/7), link-local and
// 100.64/10.
func LocalAddr(ip netip.Addr) bool {
	ip = ip.Unmap()
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
		return true
	}
	for _, p := range ownNetworks {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// AllowedURL checks an address before it is used: https always; http when
// the host is a local address (LocalAddr) or a name (a name is checked again
// when it is resolved: the client from NewHTTPClient refuses to connect over
// http to anything but a local address). Anything else is
// ErrAddressNotAllowed.
func AllowedURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ErrAddressNotAllowed
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if ip, err := netip.ParseAddr(u.Hostname()); err == nil && !LocalAddr(ip) {
			return ErrAddressNotAllowed
		}
		return nil
	}
	return ErrAddressNotAllowed
}

// VerifyConn checks a new plain http connection before any request goes over
// it (see NewHTTPClientVerified). address is the dialled "host:port".
type VerifyConn func(ctx context.Context, conn net.Conn, address string) error

// NewHTTPClient returns the HTTP client for media servers. It keeps the
// address rule where it can't be fooled, at connect time: a plain http
// request connects only to a local address, whatever a name resolved to, and
// goes through no proxy. It follows no redirects (a token must not be sent
// elsewhere).
func NewHTTPClient(timeout time.Duration) *http.Client {
	return NewHTTPClientVerified(timeout, nil)
}

// NewHTTPClientVerified is NewHTTPClient that also runs verify on every new
// plain http connection before it is used (https has its certificate). On
// a home network an address can pass to another device at any time, so a
// check made over an earlier connection says nothing about the next one.
func NewHTTPClientVerified(timeout time.Duration, verify VerifyConn) *http.Client {
	secure := http.DefaultTransport.(*http.Transport).Clone()
	plain := http.DefaultTransport.(*http.Transport).Clone()
	plain.Proxy = nil
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil || !LocalAddr(ap.Addr()) {
				return ErrAddressNotAllowed
			}
			return nil
		},
	}
	plain.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := dialer.DialContext(ctx, network, address)
		if err != nil || verify == nil {
			return conn, err
		}
		if err := verify(ctx, conn, address); err != nil {
			conn.Close()
			return nil, err
		}
		return conn, nil
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: guard{plain: plain, secure: secure},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// guard sends https through the usual transport and http through the one
// that connects only to local addresses.
type guard struct {
	plain, secure http.RoundTripper
}

func (g guard) RoundTrip(r *http.Request) (*http.Response, error) {
	switch r.URL.Scheme {
	case "https":
		return g.secure.RoundTrip(r)
	case "http":
		return g.plain.RoundTrip(r)
	}
	return nil, ErrAddressNotAllowed
}

// RequestError turns an error of http.Client.Do into ErrAddressNotAllowed or
// ErrUnavailable, without the address (it may carry a server's name) or
// anything else from the request. A cancelled context stays as it is.
func RequestError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, ErrAddressNotAllowed):
		return ErrAddressNotAllowed
	case errors.Is(err, ErrWrongServer):
		return ErrWrongServer
	case ctx.Err() != nil:
		return ctx.Err()
	}
	return ErrUnavailable
}
