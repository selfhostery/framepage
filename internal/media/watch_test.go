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
	k := newKeyset(at(0))
	k.next([]string{"1", "2", "3"}, []time.Time{at(1), at(2), at(2)})
	if !k.since.Equal(at(2)) || len(k.seen) != 2 || k.start() != 0 {
		t.Fatalf("after a page: %v %v %d", k.since, k.seen, k.start())
	}
	// Item 2 lost its rating meanwhile: the next page starts at the same
	// time again, so item 4 of that time is not skipped.
	k.next([]string{"3", "4", "5"}, []time.Time{at(2), at(2), at(5)})
	if !k.since.Equal(at(5)) || len(k.seen) != 1 || !k.seen["5"] {
		t.Fatalf("moving on: %v %v", k.since, k.seen)
	}
	// More items of one second than a page holds: a page that brings
	// nothing new pages past what was read.
	k = newKeyset(at(0))
	k.next([]string{"1", "2"}, []time.Time{at(3), at(3)})
	k.next([]string{"1", "2"}, []time.Time{at(3), at(3)})
	if k.start() != 2 {
		t.Fatalf("a page of one second read again: start %d", k.start())
	}
	k.next([]string{"6", "7"}, []time.Time{at(3), at(3)})
	if k.start() != 0 || len(k.seen) != 4 {
		t.Fatalf("after paging past: start %d, %v", k.start(), k.seen)
	}
}
