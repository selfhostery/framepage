package plex

import (
	"net/netip"
	"net/url"
	"slices"

	"framepage/internal/mediaserver"
)

// Connection is one address of a server, as plex.tv's resources list them.
type Connection struct {
	URI      string // "https://192-168-1-5.abc.plex.direct:32400"
	Protocol string // "https" or "http"
	Address  string // the IP address behind it
	Port     int
	Local    bool // in the server's own network
	Relay    bool // through Plex's relay
	IPv6     bool
}

// Candidates orders a server's connections for trying, and drops the ones
// Framepage must not use (docs/media-servers.md, "Connections"): https first
// (local, then remote, then relay), then plain http, but only to an address
// of the user's own networks (mediaserver.LocalAddr) — never over the
// internet. The first one that answers is kept.
func Candidates(conns []Connection) []Connection {
	var out []Connection
	for _, c := range conns {
		if usable(c) {
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b Connection) int { return rank(a) - rank(b) })
	return out
}

func usable(c Connection) bool {
	u, err := url.Parse(c.URI)
	if err != nil || u.Host == "" {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
		// Only a literal local address: a name could resolve anywhere.
		// (The HTTP client checks the address again when it connects.)
		ip, err := netip.ParseAddr(u.Hostname())
		return err == nil && mediaserver.LocalAddr(ip)
	}
	return false
}

func rank(c Connection) int {
	u, _ := url.Parse(c.URI)
	r := 0
	if u.Scheme != "https" {
		r += 10
	}
	switch {
	case c.Relay:
		r += 2
	case !c.Local:
		r++
	}
	return r
}
