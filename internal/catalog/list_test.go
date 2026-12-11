package catalog

import (
	"context"
	"testing"
	"time"

	"framepage/internal/store"
)

// listStore answers ListEntries only; other methods are never called here.
type listStore struct {
	Store
	items []store.ListItem
}

func (l listStore) ListEntries(context.Context, int64, string) ([]store.ListItem, error) {
	return append([]store.ListItem(nil), l.items...), nil
}

// Nothing is on a media server here.
func (l listStore) MediaOnServerTitles(context.Context, int64, string) (map[int64]bool, bool, error) {
	return map[int64]bool{}, false, nil
}

// No action since adding: every item's activity is its added time.
func (l listStore) ListActivity(context.Context, int64, string) (map[int64]time.Time, error) {
	out := map[int64]time.Time{}
	for _, it := range l.items {
		out[it.TitleID] = it.AddedAt
	}
	return out, nil
}

// Nothing is in progress on a media server either.
func (l listStore) MovieServerProgress(context.Context, int64) (map[int]store.ServerProgress, error) {
	return map[int]store.ServerProgress{}, nil
}

func intp(n int) *int { return &n }

// item builds a list item; ids grow with "added" time, items are given newest first.
func item(id int64, ru, en string, year *int, rating *int, status string) store.ListItem {
	return store.ListItem{
		Entry: store.Entry{TitleID: id, Status: status, Rating: rating, AddedAt: time.Unix(id, 0)},
		Title: store.Title{ID: id, Year: year, Texts: map[string]store.TitleText{"ru": {Title: ru}, "en": {Title: en}}},
	}
}

func ids(items []store.ListItem) []int64 {
	out := make([]int64, len(items))
	for i, it := range items {
		out[i] = it.TitleID
	}
	return out
}

func equal(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestListSorts(t *testing.T) {
	// Newest first, as the store returns them.
	svc := &Service{Store: listStore{items: []store.ListItem{
		item(6, "Ёлки", "Elves", nil, nil, "planning"),
		item(5, "Еж", "Egg", intp(2000), intp(15), "completed"),
		item(4, "Ель", "Elm", intp(2000), intp(15), "completed"),
		item(3, "яблоко", "apple", intp(2010), nil, "dropped"),
		item(2, "Арбуз", "Zebra", nil, intp(20), "planning"),
		item(1, "Ёж", "Banana", intp(1999), intp(2), "completed"),
	}}}
	cases := []struct {
		name string
		opts ListOptions
		want []int64
	}{
		{"default is newest first", ListOptions{}, []int64{6, 5, 4, 3, 2, 1}},
		{"year: newest first, none last, ties newest added first", ListOptions{Sort: "year"}, []int64{3, 5, 4, 1, 6, 2}},
		{"rating: high first, none last, ties newest added first", ListOptions{Sort: "rating"}, []int64{2, 5, 4, 1, 6, 3}},
		// Russian collation: Ё counts as Е at the first level (Еж, Ёж, Ёлки, Ель) and case is ignored.
		{"title ru", ListOptions{Sort: "title", Lang: "ru"}, []int64{2, 5, 1, 6, 4, 3}},
		{"title en, case-insensitive", ListOptions{Sort: "title", Lang: "en"}, []int64{3, 1, 5, 4, 6, 2}},
		{"filter keeps the sort", ListOptions{Status: "completed", Sort: "rating"}, []int64{5, 4, 1}},
	}
	for _, c := range cases {
		res, err := svc.List(context.Background(), 1, c.opts)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := ids(res.Items); !equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
		if res.Counts["all"] != 6 || res.Counts["completed"] != 3 || res.Counts["planning"] != 2 || res.Counts["dropped"] != 1 || len(res.Counts) != 5 {
			t.Errorf("%s: counts %v", c.name, res.Counts)
		}
	}
}

func TestListRejectsUnknownStatusAndSort(t *testing.T) {
	svc := &Service{Store: listStore{}}
	if _, err := svc.List(context.Background(), 1, ListOptions{Status: "x"}); err != ErrBadStatus {
		t.Fatalf("status: %v", err)
	}
	if _, err := svc.List(context.Background(), 1, ListOptions{Sort: "x"}); err != ErrBadSort {
		t.Fatalf("sort: %v", err)
	}
}
