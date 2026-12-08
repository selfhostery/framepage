package plex

import (
	"slices"
	"testing"
)

func TestCandidates(t *testing.T) {
	conns := []Connection{
		{URI: "http://203.0.113.10:32400", Protocol: "http", Address: "203.0.113.10"}, // internet over http: never
		{URI: "https://203-0-113-10.abc.plex.direct:8443", Protocol: "https", Address: "203.0.113.10", Relay: true},
		{URI: "http://192.168.1.5:32400", Protocol: "http", Address: "192.168.1.5", Local: true},
		{URI: "https://203-0-113-10.abc.plex.direct:32400", Protocol: "https", Address: "203.0.113.10"},
		{URI: "https://192-168-1-5.abc.plex.direct:32400", Protocol: "https", Address: "192.168.1.5", Local: true},
		{URI: "http://100.101.102.103:32400", Protocol: "http", Address: "100.101.102.103"}, // Tailscale
		{URI: "http://plex.example.com:32400", Protocol: "http", Local: true},               // a name over http
		{URI: "http://[fd00::5]:32400", Protocol: "http", Address: "fd00::5", Local: true, IPv6: true},
		{URI: "not a url", Protocol: "https"},
	}
	var got []string
	for _, c := range Candidates(conns) {
		got = append(got, c.URI)
	}
	want := []string{
		"https://192-168-1-5.abc.plex.direct:32400",  // https, local
		"https://203-0-113-10.abc.plex.direct:32400", // https, remote
		"https://203-0-113-10.abc.plex.direct:8443",  // https, relay
		"http://192.168.1.5:32400",                   // then plain http to own networks
		"http://[fd00::5]:32400",
		"http://100.101.102.103:32400",
	}
	if !slices.Equal(got, want) {
		t.Errorf("Candidates:\n got %q\nwant %q", got, want)
	}
	if len(Candidates(nil)) != 0 {
		t.Error("no connections, no candidates")
	}
}
