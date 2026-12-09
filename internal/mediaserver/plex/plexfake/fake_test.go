package plexfake

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTokensAreDerived(t *testing.T) {
	tokens := []string{OwnerToken, FriendToken, KidToken, FriendHomeToken, OwnerOtherToken}
	seen := map[string]bool{}
	for _, tok := range tokens {
		if len(tok) != 20 || seen[tok] {
			t.Errorf("token %q: wrong length or not unique", tok)
		}
		seen[tok] = true
	}
	if len(HomeMachineID) != 40 || HomeMachineID == OtherMachineID {
		t.Error("machine ids")
	}

	srv := httptest.NewServer(New().Handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/fake/plex/tokens")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var got Tokens
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil || got != KnownTokens() {
		t.Errorf("GET /fake/plex/tokens: %+v, %v", got, err)
	}
}

func TestControlsOverHTTP(t *testing.T) {
	f := New()
	srv := httptest.NewServer(f.Handler())
	defer srv.Close()
	post := func(path, body string) int {
		resp, err := http.Post(srv.URL+"/fake/plex/"+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			// A refusal says why, in the project's error shape.
			var e struct {
				Error struct{ Code, Message string } `json:"error"`
			}
			if resp.Header.Get("Content-Type") != "application/json" ||
				json.NewDecoder(resp.Body).Decode(&e) != nil || e.Error.Code == "" || e.Error.Message == "" {
				t.Errorf("POST %s %s: the error is not JSON with a code", path, body)
			}
		}
		return resp.StatusCode
	}
	cases := []struct {
		path, body string
		status     int
	}{
		{"play", `{"server":"home","account":"owner","key":"5"}`, http.StatusNoContent},
		{"play", `{"server":"home","account":"owner","key":"5","progress":0.4}`, http.StatusNoContent},
		{"play", `{"server":"home","account":"friend","key":"9"}`, http.StatusBadRequest}, // Family Movies isn't shared with them
		{"play", `{"server":"home","account":"owner","key":"11"}`, http.StatusBadRequest}, // a show
		{"play", `{"server":"home","account":"owner","key":"5","progress":2}`, http.StatusBadRequest},
		{"play", `{"server":"nowhere","account":"owner","key":"5"}`, http.StatusBadRequest},
		{"play", `{"server":"home","account":"nobody","key":"5"}`, http.StatusBadRequest},
		{"play", `not json`, http.StatusBadRequest},
		{"rate", `{"server":"other","account":"owner","key":"1","rating":8}`, http.StatusNoContent},
		{"rate", `{"server":"other","account":"owner","key":"1","rating":11}`, http.StatusBadRequest},
		{"rate", `{"server":"other","account":"owner","key":"1","rating":null}`, http.StatusNoContent},
		{"match", `{"server":"home","key":"7","guids":[],"year":0}`, http.StatusNoContent},
		{"match", `{"server":"home","key":"12"}`, http.StatusBadRequest}, // an episode
		{"match", `{"server":"home","key":"7","year":-1}`, http.StatusBadRequest},
		{"delete", `{"server":"home","key":"17"}`, http.StatusNoContent},
		{"delete", `{"server":"home","key":"18"}`, http.StatusBadRequest}, // went with its show
	}
	for _, c := range cases {
		if got := post(c.path, c.body); got != c.status {
			t.Errorf("POST %s %s: %d, want %d", c.path, c.body, got, c.status)
		}
	}
	s := f.servers[Home]
	if st := s.state("1", KeyInterstellar); st.viewCount != 1 || st.viewOffset != 48000 || len(s.history) != 1 {
		t.Errorf("Interstellar: %+v, %d history rows", st, len(s.history))
	}
}

func TestLibraryWithoutType(t *testing.T) {
	srv := httptest.NewServer(New().Handler())
	defer srv.Close()
	for lib, want := range map[string]string{LibMovies: `"title":"Arrival"`, LibTV: `"title":"Breaking Bad"`} {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/plex/home/library/sections/"+lib+"/all?includeGuids=1", nil)
		req.Header.Set("X-Plex-Token", OwnerToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var body strings.Builder
		_, _ = io.Copy(&body, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !strings.Contains(body.String(), want) || strings.Contains(body.String(), `"type":"episode"`) {
			t.Errorf("library %s without a type: %d %.200s", lib, resp.StatusCode, body.String())
		}
	}
}

func TestServerNeedsAToken(t *testing.T) {
	srv := httptest.NewServer(New().Handler())
	defer srv.Close()
	for _, path := range []string{"/plex/home/library/sections", "/plex/other/accounts", "/plextv/api/v2/user"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s without a token: %d", path, resp.StatusCode)
		}
	}
	// The token works in the query too, as on a real server.
	resp, err := http.Get(srv.URL + "/plex/home/library/sections?X-Plex-Token=" + OwnerToken)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("token in the query: %d", resp.StatusCode)
	}
}

func TestHugePageSize(t *testing.T) {
	srv := httptest.NewServer(New().Handler())
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/plex/home/library/all?type=1&X-Plex-Container-Start=2&X-Plex-Container-Size=9223372036854775807", nil)
	req.Header.Set("X-Plex-Token", OwnerToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		MediaContainer struct {
			Size      int `json:"size"`
			TotalSize int `json:"totalSize"`
		}
	}
	err = json.NewDecoder(resp.Body).Decode(&body)
	resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusOK || body.MediaContainer.TotalSize != 10 || body.MediaContainer.Size != 8 {
		t.Errorf("huge page: %d %+v %v", resp.StatusCode, body, err)
	}
}
