package anilist_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"framepage/internal/anilist"
	"framepage/internal/anilist/anilistfake"
)

// queryOf is the search phrase of a GraphQL request, "" for other requests.
func queryOf(r *http.Request) string {
	b, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(b))
	var req struct {
		Variables map[string]any `json:"variables"`
	}
	_ = json.Unmarshal(b, &req)
	q, _ := req.Variables["q"].(string)
	return q
}

// People's requests go before the background's: the background never takes
// the turns of the burst kept for them, and waits while one of theirs does.
func TestPeopleGoBeforeTheBackground(t *testing.T) {
	var mu sync.Mutex
	var order []string
	first := make(chan struct{})
	var once sync.Once
	fake := anilistfake.Handler()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := queryOf(r)
		mu.Lock()
		order = append(order, q)
		mu.Unlock()
		once.Do(func() { close(first) })
		fake.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	c := anilist.New(srv.URL, "test").Paced(200 * time.Millisecond)
	ctx := context.Background()
	bg := anilist.Background(ctx)

	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.Search(bg, "background", 1); err != nil {
				t.Error(err)
			}
		}()
	}
	select {
	case <-first:
	case <-time.After(10 * time.Second):
		t.Fatal("the background sent nothing")
	}
	for _, q := range []string{"person one", "person two"} {
		if _, err := c.Search(ctx, q, 1); err != nil {
			t.Error(err)
		}
	}
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	if want := []string{"background", "person one", "person two", "background", "background"}; !slices.Equal(order, want) {
		t.Fatalf("order: %q", order)
	}
}

// After a 429 nothing is sent until AniList's Retry-After has passed.
func TestRateLimitLocksTheClient(t *testing.T) {
	var sent atomic.Int64
	fake := anilistfake.Handler()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent.Add(1)
		fake.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	c := anilist.New(srv.URL, "test").Unlimited()
	ctx := context.Background()
	if _, err := c.Manga(ctx, anilistfake.MangaBusy); !errors.Is(err, anilist.ErrRateLimited) {
		t.Fatalf("busy: %v", err)
	}
	if _, err := c.Manga(ctx, anilistfake.VagabondID); !errors.Is(err, anilist.ErrRateLimited) || sent.Load() != 1 {
		t.Fatalf("while locked: %v, %d sent", err, sent.Load())
	}
	time.Sleep(1100 * time.Millisecond) // the fake's Retry-After is 1
	if m, err := c.Manga(ctx, anilistfake.VagabondID); err != nil || m.Title.English != "Vagabond Tide" {
		t.Fatalf("after the wait: %+v %v", m, err)
	}
}

func TestMangaAndStaff(t *testing.T) {
	srv := httptest.NewServer(anilistfake.Handler())
	t.Cleanup(srv.Close)
	c := anilist.New(srv.URL, "test").Unlimited()
	ctx := context.Background()
	m, err := c.Manga(ctx, anilistfake.IronLotusID)
	if err != nil || m.Country != "KR" || m.Chapters == nil || *m.Chapters != 201 || len(m.Staff.Edges) != 3 ||
		m.StartDate.String() != "2018-03-04" || m.Cover.ExtraLarge == "" {
		t.Fatalf("iron lotus: %+v %v", m, err)
	}
	// A light novel is a book, not a manga.
	if _, err := c.Manga(ctx, anilistfake.StarfallID); !errors.Is(err, anilist.ErrNotFound) {
		t.Fatalf("novel: %v", err)
	}
	if _, err := c.Manga(ctx, 123456789); !errors.Is(err, anilist.ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
	if _, err := c.Manga(ctx, anilistfake.MangaUnavailable); !errors.Is(err, anilist.ErrUnavailable) {
		t.Fatalf("down: %v", err)
	}
	s, err := c.Staff(ctx, anilistfake.KanzakiID)
	if err != nil || s.Name.Full != "Rei Kanzaki" || len(s.Manga.Edges) != 2 || s.DateOfBirth.String() != "1960-11-03" {
		t.Fatalf("kanzaki: %+v %v", s, err)
	}
	// Only manga: a novelist's novels are left out.
	if s, err := c.Staff(ctx, anilistfake.AsuraID); err != nil || len(s.Manga.Edges) != 0 {
		t.Fatalf("asura: %+v %v", s, err)
	}
	// An impossible or partial date is no date.
	if s, err := c.Staff(ctx, anilistfake.HaleID); err != nil || s.DateOfDeath.String() != "" || s.DateOfBirth.String() != "" {
		t.Fatalf("hale: %+v %v", s, err)
	}
	if _, err := c.Staff(ctx, 123456789); !errors.Is(err, anilist.ErrNotFound) {
		t.Fatalf("unknown staff: %v", err)
	}
}

func TestSearch(t *testing.T) {
	srv := httptest.NewServer(anilistfake.Handler())
	t.Cleanup(srv.Close)
	c := anilist.New(srv.URL, "test").Unlimited()
	ctx := context.Background()
	r, err := c.Search(ctx, "lotus", 20)
	if err != nil || len(r.Manga) != 1 || r.Manga[0].ID != anilistfake.IronLotusID || len(r.People) != 0 {
		t.Fatalf("lotus: %+v %v", r, err)
	}
	// People are kept only when they made manga.
	if r, err := c.Search(ctx, "asura", 20); err != nil || len(r.People) != 0 {
		t.Fatalf("asura: %+v %v", r, err)
	}
	if r, err := c.Search(ctx, "kanzaki", 20); err != nil || len(r.People) != 1 || r.People[0].ID != anilistfake.KanzakiID {
		t.Fatalf("kanzaki: %+v %v", r, err)
	}
	if _, err := c.Search(ctx, anilistfake.QueryUnavailable, 20); !errors.Is(err, anilist.ErrUnavailable) {
		t.Fatalf("down: %v", err)
	}
}

func TestDateString(t *testing.T) {
	n := func(v int) *int { return &v }
	for _, c := range []struct {
		d    anilist.Date
		want string
	}{
		{anilist.Date{Year: n(1999), Month: n(4), Day: n(2)}, "1999-04-02"},
		{anilist.Date{Year: n(2016)}, ""},
		{anilist.Date{Year: n(2020), Month: n(2), Day: n(30)}, ""},
		{anilist.Date{}, ""},
	} {
		if got := c.d.String(); got != c.want {
			t.Errorf("%+v: %q, want %q", c.d, got, c.want)
		}
	}
}
