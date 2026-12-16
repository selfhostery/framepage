package tmdbfake

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMovieImagesHonourLanguage(t *testing.T) {
	srv := httptest.NewServer(Handler())
	defer srv.Close()
	type image struct {
		FilePath string  `json:"file_path"`
		ISO      *string `json:"iso_639_1"`
	}
	get := func(path string) (int, []image) {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+ValidToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var body struct {
			Posters []image `json:"posters"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&body)
		return resp.StatusCode, body.Posters
	}
	if code, p := get("/3/movie/157336/images"); code != 200 || len(p) != 8 {
		t.Fatalf("all: %d, %d posters", code, len(p))
	}
	if code, p := get("/3/movie/157336/images?include_image_language=en"); code != 200 || len(p) != 3 || p[0].FilePath != "/interstellar.jpg" {
		t.Fatalf("en: %d %+v", code, p)
	}
	if _, p := get("/3/movie/157336/images?include_image_language=ru"); len(p) != 2 {
		t.Fatalf("ru: %+v", p)
	}
	if _, p := get("/3/movie/157336/images?include_image_language=de"); len(p) != 1 || p[0].FilePath != "/interstellar-de.jpg" {
		t.Fatalf("de: %+v", p)
	}
	if _, p := get("/3/movie/157336/images?include_image_language=en,null"); len(p) != 4 {
		t.Fatalf("en,null: %+v", p)
	}
	if code, p := get("/3/movie/129/images?include_image_language=en"); code != 200 || len(p) != 1 || p[0].FilePath != "/spirited.jpg" {
		t.Fatalf("spirited: %d %+v", code, p)
	}
	if code, _ := get("/3/movie/1/images"); code != 404 {
		t.Fatalf("unknown movie: %d", code)
	}
}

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
	if got != KnownKeys() || got.Token == "" || got.APIKey == "" || got.MDBList == "" {
		t.Fatalf("keys = %+v", got)
	}
	seen := map[string]bool{}
	for _, k := range []string{got.Token, got.APIKey, got.Rejected, got.Broken, got.Busy,
		got.MDBList, got.MDBListRejected, got.MDBListBroken, got.MDBListBusy} {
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

func TestSearchAndDetailsAreLocalized(t *testing.T) {
	srv := httptest.NewServer(Handler())
	defer srv.Close()
	get := func(path string) map[string]any {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+ValidToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var body map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		return body
	}
	// The Russian yo and the case don't matter when searching.
	res := get("/3/search/movie?query=%D0%A3%D0%9D%D0%95%D0%A1%D0%81%D0%9D%D0%9D%D0%AB%D0%95&language=ru-RU")["results"].([]any)
	if len(res) != 1 || res[0].(map[string]any)["title"] != "Унесённые призраками" {
		t.Fatalf("search: %v", res)
	}
	en := get("/3/movie/129?language=en-US&append_to_response=credits")
	ru := get("/3/movie/129?language=ru-RU&append_to_response=credits")
	if en["poster_path"] == ru["poster_path"] || en["title"] != "Spirited Away" || ru["title"] != "Унесённые призраками" {
		t.Fatalf("posters and titles must differ by language: %v / %v", en["poster_path"], ru["poster_path"])
	}
	if _, ok := get("/3/movie/129")["credits"]; ok {
		t.Fatal("credits only when asked for")
	}
}

func TestImages(t *testing.T) {
	srv := httptest.NewServer(Handler())
	defer srv.Close()
	for file, want := range map[string]struct {
		status int
		prefix string
	}{
		"interstellar.jpg": {http.StatusOK, "image/png"},
		ImageMissing:       {http.StatusNotFound, ""},
		ImageBroken:        {http.StatusOK, "text/html"},
	} {
		resp, err := http.Get(srv.URL + "/t/p/w92/" + file)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want.status || !strings.HasPrefix(resp.Header.Get("Content-Type"), want.prefix) {
			t.Errorf("%s: %d %s", file, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
	}
}
