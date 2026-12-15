package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
)

// The API is described by api/openapi.yaml. These tests keep the spec and the
// code in sync: the spec must be valid, every response the API tests receive
// must match it, and every operation it describes must exist.

const specPath = "../../api/openapi.yaml"

var (
	specOnce   sync.Once
	specDoc    *openapi3.T
	specRouter routers.Router
	specErr    error
)

func init() {
	// Posters are binary: the checker must not try to read them as text.
	for _, t := range []string{"image/jpeg", "image/png", "image/webp"} {
		openapi3filter.RegisterBodyDecoder(t, openapi3filter.FileBodyDecoder)
	}
}

// loadSpec reads and parses the spec once per test binary.
func loadSpec(t testing.TB) (*openapi3.T, routers.Router) {
	t.Helper()
	specOnce.Do(func() {
		doc, err := openapi3.NewLoader().LoadFromFile(specPath)
		if err != nil {
			specErr = err
			return
		}
		if err := doc.Validate(context.Background()); err != nil {
			specErr = err
			return
		}
		r, err := legacy.NewRouter(doc)
		if err != nil {
			specErr = err
			return
		}
		specDoc, specRouter = doc, r
	})
	if specErr != nil {
		t.Fatalf("api/openapi.yaml: %v", specErr)
	}
	return specDoc, specRouter
}

func TestOpenAPISpecIsValid(t *testing.T) {
	loadSpec(t)
}

// specChecked wraps the handler (in tests only) so that every /api/ response
// is validated against the spec; failures are reported on t.
func specChecked(t *testing.T, next http.Handler) http.Handler {
	t.Helper()
	_, router := loadSpec(t)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		rec := httptest.NewRecorder()
		next.ServeHTTP(rec, r)
		res := rec.Result()
		body := rec.Body.Bytes()

		// Pass the answer through unchanged.
		for k, v := range res.Header {
			w.Header()[k] = v
		}
		w.WriteHeader(res.StatusCode)
		w.Write(body)

		if err := checkResponse(router, r, res, body); err != nil {
			t.Error(err)
		}
	})
}

// checkResponse returns why the response doesn't match the spec, or nil.
func checkResponse(router routers.Router, r *http.Request, res *http.Response, body []byte) error {
	// Look the route up by path only: the spec's server is "/".
	lookup := r.Clone(context.Background())
	lookup.URL.Scheme, lookup.URL.Host, lookup.Host = "", "", ""
	route, params, err := router.FindRoute(lookup)
	if err != nil {
		var e struct {
			Error struct{ Code string } `json:"error"`
		}
		_ = json.Unmarshal(body, &e)
		code := e.Error.Code
		// Unknown /api/... paths are answered by the catch-all on purpose.
		if res.StatusCode == http.StatusNotFound && code == "not_found" {
			return nil
		}
		// The guards in front of the router answer for any state-changing
		// method, also one the spec does not list for this path.
		// The router returns a new RouteError each time, so compare the reason.
		var re *routers.RouteError
		if errors.As(err, &re) && re.Reason == routers.ErrMethodNotAllowed.Error() &&
			(res.StatusCode == http.StatusForbidden && code == "cross_site" ||
				res.StatusCode == http.StatusUnsupportedMediaType && code == "json_required") {
			return nil
		}
		return fmt.Errorf("openapi: %s %s -> %d: not described in the spec (%v)", r.Method, r.URL.Path, res.StatusCode, err)
	}
	// ValidateResponse lets 301, 304, 307 and 308 through without looking at
	// IncludeResponseStatus, so check that the status is documented first.
	if route.Operation.Responses.Status(res.StatusCode) == nil {
		return fmt.Errorf("openapi: %s %s -> %d: status not documented for this operation", r.Method, r.URL.Path, res.StatusCode)
	}
	in := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{
			Request:    r,
			PathParams: params,
			Route:      route,
		},
		Status:  res.StatusCode,
		Header:  res.Header,
		Body:    io.NopCloser(bytes.NewReader(body)),
		Options: &openapi3filter.Options{IncludeResponseStatus: true},
	}
	if err := openapi3filter.ValidateResponse(context.Background(), in); err != nil {
		return fmt.Errorf("openapi: %s %s -> %d does not match the spec: %v", r.Method, r.URL.Path, res.StatusCode, err)
	}
	return nil
}

// The checker itself must catch what it is for: an extra field, a missing
// field, a wrong type, an undocumented status and an undocumented path.
func TestSpecCheckCatchesMismatches(t *testing.T) {
	_, router := loadSpec(t)
	cases := []struct {
		name, method, path string
		status             int
		body               string
		wantOK             bool
	}{
		{"matches", "GET", "/api/health", 200, `{"status":"ok","version":"dev"}`, true},
		{"extra field", "GET", "/api/health", 200, `{"status":"ok","version":"dev","debug":true}`, false},
		{"missing field", "GET", "/api/me", 200, `{"id":1,"email":"a@example.com","role":"admin","preferences":{"locale":null,"theme":"system","adminView":true}}`, false},
		{"wrong type", "GET", "/api/setup", 200, `{"needsSetup":"yes"}`, false},
		{"wrong enum", "GET", "/api/me", 200, `{"id":1,"email":"a@example.com","displayName":"","role":"root","preferences":{"locale":null,"theme":"system","adminView":true},"libraryTypes":["movie"],"libraryTypesChosen":true}`, false},
		{"missing preferences", "GET", "/api/me", 200, `{"id":1,"email":"a@example.com","displayName":"","role":"admin"}`, false},
		{"unknown theme", "GET", "/api/me", 200, `{"id":1,"email":"a@example.com","displayName":"","role":"admin","preferences":{"locale":null,"theme":"neon","adminView":true},"libraryTypes":["movie"],"libraryTypesChosen":true}`, false},
		{"unknown locale", "GET", "/api/me", 200, `{"id":1,"email":"a@example.com","displayName":"","role":"admin","preferences":{"locale":"de","theme":"dark","adminView":true},"libraryTypes":["movie"],"libraryTypesChosen":true}`, false},
		{"unknown library type", "GET", "/api/me", 200, `{"id":1,"email":"a@example.com","displayName":"","role":"admin","preferences":{"locale":null,"theme":"dark","adminView":true},"libraryTypes":["comics"],"libraryTypesChosen":true}`, false},
		{"null locale", "GET", "/api/me", 200, `{"id":1,"email":"a@example.com","displayName":"","role":"admin","preferences":{"locale":null,"theme":"dark","adminView":true},"libraryTypes":["movie"],"libraryTypesChosen":true}`, true},
		{"undocumented status", "GET", "/api/health", 418, `{"error":{"code":"teapot","message":"x"}}`, false},
		{"undocumented 304", "GET", "/api/health", 304, ``, false},
		{"undocumented redirect", "GET", "/api/health", 307, ``, false},
		{"undocumented path", "GET", "/api/nope", 200, `{}`, false},
		{"catch-all 404", "GET", "/api/nope", 404, `{"error":{"code":"not_found","message":"no such API endpoint"}}`, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(c.method, c.path, nil)
			res := &http.Response{StatusCode: c.status, Header: http.Header{"Content-Type": {"application/json; charset=utf-8"}}}
			err := checkResponse(router, r, res, []byte(c.body))
			if (err == nil) != c.wantOK {
				t.Fatalf("checkResponse = %v, want ok=%v", err, c.wantOK)
			}
		})
	}
}

// Every operation in the spec must exist in the server (not the catch-all 404).
func TestOpenAPIOperationsExist(t *testing.T) {
	doc, _ := loadSpec(t)
	ts := newTestServer(t)
	for path, item := range doc.Paths.Map() {
		for method := range item.Operations() {
			t.Run(method+" "+path, func(t *testing.T) {
				req, err := http.NewRequest(method, ts.URL+path, strings.NewReader("{}"))
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Content-Type", "application/json")
				resp, err := ts.Client().Do(req)
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				var e struct {
					Error struct{ Code string } `json:"error"`
				}
				json.NewDecoder(resp.Body).Decode(&e)
				if resp.StatusCode == http.StatusNotFound && e.Error.Code == "not_found" {
					t.Errorf("%s %s is in the spec but the server answers 404 not_found", method, path)
				}
				if resp.StatusCode == http.StatusMethodNotAllowed {
					t.Errorf("%s %s is in the spec but the server answers 405", method, path)
				}
			})
		}
	}
}

// Binary answers are checked too: an image of a kind the spec doesn't list fails.
func TestSpecCheckHandlesImages(t *testing.T) {
	_, router := loadSpec(t)
	r := httptest.NewRequest("GET", "/api/images/w92/a.jpg", nil)
	for contentType, wantOK := range map[string]bool{"image/jpeg": true, "image/png": true, "image/gif": false, "text/html": false} {
		res := &http.Response{StatusCode: 200, Header: http.Header{
			"Content-Type": {contentType}, "Cache-Control": {"private, max-age=31536000, immutable"},
		}}
		err := checkResponse(router, r, res, []byte("\x89PNG not really"))
		if (err == nil) != wantOK {
			t.Errorf("%s: checkResponse = %v, want ok=%v", contentType, err, wantOK)
		}
	}
	// A missing Cache-Control or a wrong one is a mismatch as well.
	res := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"image/jpeg"}, "Cache-Control": {"no-store"}}}
	if err := checkResponse(router, r, res, []byte("x")); err == nil {
		t.Error("a wrong Cache-Control must not match the spec")
	}
}
