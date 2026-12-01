package mdblistfake_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"framepage/internal/mdblist/mdblistfake"
	"framepage/internal/tmdb/tmdbfake"
)

func do(t *testing.T, method, path, body string) (*http.Response, []byte) {
	t.Helper()
	rec := httptest.NewRecorder()
	mdblistfake.Handler().ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	res := rec.Result()
	return res, rec.Body.Bytes()
}

func TestKeysAreDistinctAndKeyShaped(t *testing.T) {
	seen := map[string]bool{}
	for _, k := range []string{mdblistfake.ValidKey, mdblistfake.RejectedKey, mdblistfake.BrokenKey, mdblistfake.BusyKey} {
		if len(k) != 32 || seen[k] {
			t.Fatalf("bad or repeated key %q", k)
		}
		seen[k] = true
	}
}

func TestKnownMoviesExistInFakeTMDB(t *testing.T) {
	known := map[int]bool{}
	for _, m := range tmdbfake.Movies {
		known[m.ID] = true
	}
	for id := range mdblistfake.Movies {
		if !known[id] {
			t.Errorf("fake MDBList knows movie %d that the fake TMDB doesn't", id)
		}
	}
}

func TestUserKeyChecks(t *testing.T) {
	for key, want := range map[string]int{
		mdblistfake.ValidKey: 200, mdblistfake.RejectedKey: 403, mdblistfake.BrokenKey: 503, mdblistfake.BusyKey: 429, "": 403,
	} {
		res, _ := do(t, "GET", "/user?apikey="+key, "")
		if res.StatusCode != want {
			t.Errorf("key %q: status %d, want %d", key, res.StatusCode, want)
		}
	}
	if res, _ := do(t, "GET", "/user?apikey="+mdblistfake.BusyKey, ""); res.Header.Get("Retry-After") != "60" {
		t.Error("busy answer has no Retry-After")
	}
}

func TestBatchAnswersOnlyKnownMovies(t *testing.T) {
	res, body := do(t, "POST", "/tmdb/movie/?apikey="+mdblistfake.ValidKey, `{"ids":[157336,27205,329865]}`)
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	var items []struct {
		IDs     struct{ TMDB int }
		Ratings []struct{ Source string }
	}
	if err := json.Unmarshal(body, &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].IDs.TMDB != 157336 || items[1].IDs.TMDB != 27205 {
		t.Fatalf("items = %+v, want Interstellar and Inception only", items)
	}
	if len(items[0].Ratings) < 5 {
		t.Errorf("Interstellar has %d ratings, want every source", len(items[0].Ratings))
	}
	if res, _ := do(t, "POST", "/tmdb/movie/?apikey="+mdblistfake.RejectedKey, `{"ids":[1]}`); res.StatusCode != 403 {
		t.Errorf("rejected key: status %d", res.StatusCode)
	}
	if res, _ := do(t, "POST", "/tmdb/movie/?apikey="+mdblistfake.ValidKey, `nonsense`); res.StatusCode != 400 {
		t.Errorf("bad body: status %d", res.StatusCode)
	}
	if res, _ := do(t, "GET", "/nothing", ""); res.StatusCode != 404 {
		t.Errorf("unknown path: status %d", res.StatusCode)
	}
}
