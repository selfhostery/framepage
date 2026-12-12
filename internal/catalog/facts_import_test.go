package catalog_test

import (
	"context"
	"strings"
	"testing"

	"framepage/internal/store"
)

func TestImportStoresTheFacts(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, true)
	in, err := e.svc.Movie(ctx, e.account.ID, pid(157336))
	if err != nil {
		t.Fatal(err)
	}
	m := in.Title
	if !m.FactsChecked || m.Budget == nil || *m.Budget != 165000000 || m.Revenue == nil || *m.Revenue != 701729206 ||
		strings.Join(m.Companies, "|") != "Legendary Pictures|Syncopy|Lynda Obst Productions" ||
		m.Releases["RU"] != (store.Release{Date: "2014-11-06", Certification: "12+"}) ||
		m.Releases["US"] != (store.Release{Date: "2014-11-05", Certification: "PG-13"}) {
		t.Fatalf("facts: %+v", m)
	}
	// A movie with nothing known is still marked as fetched.
	none, err := e.svc.Movie(ctx, e.account.ID, pid(496243))
	if err != nil || !none.Title.FactsChecked || none.Title.Budget != nil || none.Title.Revenue != nil ||
		len(none.Title.Companies) != 0 || len(none.Title.Releases) != 0 {
		t.Fatalf("none: %+v %v", none.Title, err)
	}
}
