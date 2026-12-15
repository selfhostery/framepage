package openlibrary_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"framepage/internal/openlibrary"
	"framepage/internal/openlibrary/openlibraryfake"
)

// People's requests go before the background's: the background never takes
// the turns of the burst kept for them, and waits while one of theirs does.
func TestPeopleGoBeforeTheBackground(t *testing.T) {
	var mu sync.Mutex
	var order []string
	first := make(chan struct{}) // closed when the first request arrives
	var once sync.Once
	fake := openlibraryfake.Handler()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		order = append(order, r.URL.Query().Get("q"))
		mu.Unlock()
		once.Do(func() { close(first) })
		fake.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	const pace = 200 * time.Millisecond
	c := openlibrary.New(srv.URL, "test").Paced(pace)
	ctx := context.Background()
	bg := openlibrary.Background(ctx)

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
	// The background took what it may: one turn.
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

// Without a pace (the tests' client) the background isn't held back.
func TestUnlimitedBackground(t *testing.T) {
	srv := httptest.NewServer(openlibraryfake.Handler())
	t.Cleanup(srv.Close)
	c := openlibrary.New(srv.URL, "test").Unlimited()
	ctx, cancel := context.WithTimeout(openlibrary.Background(context.Background()), time.Second)
	defer cancel()
	for range 5 {
		if _, err := c.Search(ctx, "shining", 1); err != nil {
			t.Fatal(err)
		}
	}
}
