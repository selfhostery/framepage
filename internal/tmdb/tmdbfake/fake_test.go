package tmdbfake

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAuthentication(t *testing.T) {
	srv := httptest.NewServer(Handler())
	defer srv.Close()

	cases := []struct {
		name   string
		setup  func(*http.Request)
		status int
	}{
		{"bearer token", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+ValidKey) }, 200},
		{"api_key param", func(r *http.Request) { q := r.URL.Query(); q.Set("api_key", ValidKey); r.URL.RawQuery = q.Encode() }, 200},
		{"wrong key", func(r *http.Request) { r.Header.Set("Authorization", "Bearer nope") }, 401},
		{"no key", func(r *http.Request) {}, 401},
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
