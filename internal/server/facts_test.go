package server

import (
	"net/http"
	"reflect"
	"testing"
)

type releaseBody struct {
	Country       string  `json:"country"`
	Date          *string `json:"date"`
	Certification *string `json:"certification"`
}

type factsBody struct {
	OriginalLanguage *string      `json:"originalLanguage"`
	Budget           *int64       `json:"budget"`
	Revenue          *int64       `json:"revenue"`
	Companies        []string     `json:"companies"`
	Release          *releaseBody `json:"release"`
}

func movieFacts(t *testing.T, c *client, tmdbID int, lang string) factsBody {
	t.Helper()
	resp := c.do(t, http.MethodGet, "/api/movies/"+pidOf(tmdbID)+"?lang="+lang, nil)
	expectStatus(t, resp, http.StatusOK)
	var out factsBody
	decode(t, resp, &out)
	return out
}

func TestMovieAnswerHasItsFacts(t *testing.T) {
	_, _, account := movieEnv(t)
	en := movieFacts(t, account, 157336, "en")
	if en.OriginalLanguage == nil || *en.OriginalLanguage != "en" || en.Budget == nil || *en.Budget != 165000000 ||
		en.Revenue == nil || *en.Revenue != 701729206 ||
		!reflect.DeepEqual(en.Companies, []string{"Legendary Pictures", "Syncopy", "Lynda Obst Productions"}) {
		t.Fatalf("facts: %+v", en)
	}
	// The release follows the language: the United States for en, Russia for ru.
	if r := en.Release; r == nil || r.Country != "US" || r.Date == nil || *r.Date != "2014-11-05" || r.Certification == nil || *r.Certification != "PG-13" {
		t.Fatalf("en release: %+v", r)
	}
	ru := movieFacts(t, account, 157336, "ru")
	if r := ru.Release; r == nil || r.Country != "RU" || r.Date == nil || *r.Date != "2014-11-06" || r.Certification == nil || *r.Certification != "12+" {
		t.Fatalf("ru release: %+v", r)
	}
	if ru.Budget == nil || *ru.Budget != 165000000 {
		t.Fatalf("the money doesn't depend on the language: %+v", ru)
	}
}

func TestMovieWithNoFactsHasNullsAndAnEmptyList(t *testing.T) {
	_, _, account := movieEnv(t)
	for _, lang := range []string{"en", "ru"} {
		f := movieFacts(t, account, 496243, lang)
		if f.Budget != nil || f.Revenue != nil || f.Release != nil || f.Companies == nil || len(f.Companies) != 0 ||
			f.OriginalLanguage == nil || *f.OriginalLanguage != "ko" {
			t.Fatalf("%s: %+v", lang, f)
		}
	}
}
