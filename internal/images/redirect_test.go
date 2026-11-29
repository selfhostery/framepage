package images

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSameOriginRefusesSchemeDowngrade(t *testing.T) {
	via := []*http.Request{httptest.NewRequest(http.MethodGet, "https://img.example.com/a.jpg", nil)}
	via[0].URL.Scheme, via[0].URL.Host = "https", "img.example.com"
	next := func(u string) *http.Request {
		r, _ := http.NewRequest(http.MethodGet, u, nil)
		return r
	}
	if err := sameOrigin(next("http://img.example.com/a.jpg"), via); err == nil {
		t.Error("HTTPS to HTTP must be refused")
	}
	if err := sameOrigin(next("https://other.example.com/a.jpg"), via); err == nil {
		t.Error("another host must be refused")
	}
	if err := sameOrigin(next("https://img.example.com/b.jpg"), via); err != nil {
		t.Errorf("same origin: %v", err)
	}
}
