package media

import (
	"testing"
	"time"
)

// The poll pages by the newest time read, not by an offset: an item that
// leaves the list while it is read doesn't make it skip another.
func TestKeysetMovesOnFromTheNewestTime(t *testing.T) {
	t0 := time.Date(2025, 3, 12, 20, 0, 0, 0, time.UTC)
	at := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }
	k := keyset{since: at(0)}
	k.next([]time.Time{at(1), at(2), at(2)})
	if !k.since.Equal(at(2)) || k.skip != 2 {
		t.Fatalf("after a page: %v %d", k.since, k.skip)
	}
	// A page all at that same time: the next starts after them.
	k.next([]time.Time{at(2), at(2)})
	if !k.since.Equal(at(2)) || k.skip != 4 {
		t.Fatalf("a page of one time: %v %d", k.since, k.skip)
	}
	k.next([]time.Time{at(2), at(5)})
	if !k.since.Equal(at(5)) || k.skip != 1 {
		t.Fatalf("moving on: %v %d", k.since, k.skip)
	}
	k.next(nil)
	if !k.since.Equal(at(5)) || k.skip != 1 {
		t.Fatalf("an empty page: %v %d", k.since, k.skip)
	}
}
