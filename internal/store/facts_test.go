package store

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestFactsAreSavedWithTheImportAndByTheBackfill(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	// An older import: no facts, waiting for the backfill; defaults read back.
	old := importMovie(t, s, 1, "Old", nil)
	if old.FactsChecked || old.Budget != nil || old.Revenue != nil || len(old.Companies) != 0 || len(old.Releases) != 0 {
		t.Fatalf("old: %+v", old)
	}
	if ref, ok, err := s.NextWithoutFactsCheck(ctx, 0); err != nil || !ok || ref.ID != old.ID || ref.TMDBID != 1 {
		t.Fatalf("next: %+v %v %v", ref, ok, err)
	}
	budget := int64(165000000)
	facts := Facts{Budget: &budget, Companies: []string{"A", "B"},
		Releases: map[string]Release{"RU": {Date: "2014-11-06", Certification: "12+"}, "US": {Certification: "PG-13"}}}
	if err := s.SaveFacts(ctx, old.ID, facts, now); err != nil {
		t.Fatal(err)
	}
	got, err := s.TitleByID(ctx, old.ID)
	if err != nil || !got.FactsChecked || got.Budget == nil || *got.Budget != budget || got.Revenue != nil ||
		!reflect.DeepEqual(got.Companies, facts.Companies) || !reflect.DeepEqual(got.Releases, facts.Releases) {
		t.Fatalf("saved: %+v %v", got, err)
	}
	if _, ok, _ := s.NextWithoutFactsCheck(ctx, 0); ok {
		t.Fatal("still waiting")
	}
	if err := s.SaveFacts(ctx, 9999, facts, now); err != ErrNotFound {
		t.Fatalf("unknown title: %v", err)
	}

	// An import with facts sets them all; a later save without facts (not
	// fetched) leaves them alone, one with facts replaces them.
	rev := int64(5)
	in := Title{Type: TitleTypeMovie, TMDBID: 2, OriginalTitle: "New", Texts: map[string]TitleText{"en": {Title: "New"}},
		Revenue: &rev, Companies: []string{"C"}, Releases: map[string]Release{"US": {Date: "2020-01-02"}}, FactsChecked: true}
	saved, err := s.UpsertTitle(ctx, in, now)
	if err != nil || !saved.FactsChecked || saved.Revenue == nil || *saved.Revenue != 5 || saved.Budget != nil ||
		saved.Releases["US"].Date != "2020-01-02" {
		t.Fatalf("import: %+v %v", saved, err)
	}
	in.Revenue, in.Companies, in.Releases, in.FactsChecked = nil, nil, nil, false
	again, err := s.UpsertTitle(ctx, in, now)
	if err != nil || !again.FactsChecked || again.Revenue == nil || *again.Revenue != 5 || len(again.Companies) != 1 {
		t.Fatalf("refresh without facts: %+v %v", again, err)
	}
}
