package tmdbfake

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAuthentication(t *testing.T) {
	srv := httptest.NewServer(Handler())
	defer srv.Close()

	bearer := func(k string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+k) }
	}
	param := func(k string) func(*http.Request) {
		return func(r *http.Request) { q := r.URL.Query(); q.Set("api_key", k); r.URL.RawQuery = q.Encode() }
	}
	cases := []struct {
		name   string
		setup  func(*http.Request)
		status int
	}{
		{"token", bearer(ValidToken), 200},
		{"api key", param(ValidAPIKey), 200},
		{"rejected", param(RejectedAPIKey), 401},
		{"wrong key", bearer("nope"), 401},
		{"no key", func(*http.Request) {}, 401},
		{"down", param(BrokenAPIKey), 503},
		{"busy", param(BusyAPIKey), 429},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req, _ := http.NewRequest(http.MethodGet, srv.URL+"/3/authentication", nil)
			c.setup(req)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != c.status {
				t.Fatalf("status = %d, want %d", resp.StatusCode, c.status)
			}
		})
	}
}

// UI tests learn the keys from the running fake.
func TestKeysEndpoint(t *testing.T) {
	srv := httptest.NewServer(Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/fake/keys")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var got Keys
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got != KnownKeys() || got.Token == "" || got.APIKey == "" {
		t.Fatalf("keys = %+v", got)
	}
	seen := map[string]bool{}
	for _, k := range []string{got.Token, got.APIKey, got.Rejected, got.Broken, got.Busy} {
		if seen[k] {
			t.Fatalf("two fake keys are the same: %q", k)
		}
		seen[k] = true
	}
}

func TestUnknownPathIsNotFound(t *testing.T) {
	srv := httptest.NewServer(Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/3/nothing")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}
