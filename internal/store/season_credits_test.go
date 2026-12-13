package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func castOf(tmdbID int, name, character string, position int) CreditInput {
	return CreditInput{Person: PersonInput{TMDBID: tmdbID, Names: map[string]string{"en": name}},
		Kind: CreditCast, Department: CastDepartment, Job: CastJob, Position: position,
		Characters: map[string]string{"en": character}}
}

func names(rows []CreditRow) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, r.Names["en"]+"/"+r.Job)
	}
	return out
}

// A season's and an episode's credits are kept apart from the series' own,
// replaced as a whole by every import, and gone with an episode TMDB drops;
// one person on the series, a season and an episode is one row of people.
func TestSeasonAndEpisodeCreditsAreReplacedByAnImport(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	ep1, ep2 := episode(11, 1, "A"), episode(12, 2, "B")
	ep1.Credits = []CreditInput{
		{Person: PersonInput{TMDBID: 3, Names: map[string]string{"en": "Guest"}}, Kind: CreditCast, Department: CastDepartment,
			Job: GuestJob, Characters: map[string]string{"en": "Visitor", "ru": "Гость"}},
		{Person: PersonInput{TMDBID: 2, Names: map[string]string{"en": "Director"}}, Kind: CreditCrew, Department: "Directing", Job: "Director"},
	}
	ep2.Credits = []CreditInput{{Person: PersonInput{TMDBID: 2}, Kind: CreditCrew, Department: "Directing", Job: "Director"}}
	t1 := seriesTitle(SeasonInput{Number: 1, Episodes: []EpisodeInput{ep1, ep2},
		Credits: []CreditInput{castOf(1, "Lead", "Hero", 0), castOf(4, "Season Only", "Rival", 1)}})
	saved, err := s.ImportTitle(ctx, t1, []CreditInput{castOf(1, "Lead", "Hero", 0)}, now)
	if err != nil {
		t.Fatal(err)
	}
	own, err := s.CreditsOf(ctx, saved.ID)
	if err != nil || len(own) != 1 {
		t.Fatalf("series credits: %v %v", names(own), err)
	}
	season, err := s.SeasonCreditsOf(ctx, saved.ID, 1)
	if err != nil || len(season) != 2 || season[1].Names["en"] != "Season Only" || season[0].PersonID != own[0].PersonID {
		t.Fatalf("season credits: %v %v", names(season), err)
	}
	e1, err := s.EpisodeCreditsOf(ctx, saved.ID, 1, 1)
	if err != nil || len(e1) != 2 || e1[0].Job != GuestJob || e1[0].Characters["ru"] != "Гость" || e1[1].Job != "Director" {
		t.Fatalf("episode credits: %+v %v", e1, err)
	}
	if none, err := s.SeasonCreditsOf(ctx, saved.ID, 7); err != nil || len(none) != 0 {
		t.Fatalf("no such season: %v %v", none, err)
	}
	seasons, err := s.PersonSeasons(ctx, e1[0].PersonID)
	if err != nil || seasons[7] != 1 {
		t.Fatalf("a guest star's seasons: %v %v", seasons, err)
	}

	// The refresh: episode A is gone, the season's cast changed, the series'
	// own credits come with it.
	ep2.Credits = []CreditInput{{Person: PersonInput{TMDBID: 5, Names: map[string]string{"en": "New Director"}}, Kind: CreditCrew, Department: "Directing", Job: "Director"}}
	t2 := seriesTitle(SeasonInput{Number: 1, Episodes: []EpisodeInput{ep2}, Credits: []CreditInput{castOf(1, "Lead", "Hero", 0)}})
	if _, err := s.ImportTitle(ctx, t2, []CreditInput{castOf(1, "Lead", "Hero", 0)}, now); err != nil {
		t.Fatal(err)
	}
	if season, _ := s.SeasonCreditsOf(ctx, saved.ID, 1); len(season) != 1 {
		t.Fatalf("season after refresh: %v", names(season))
	}
	if e2, _ := s.EpisodeCreditsOf(ctx, saved.ID, 1, 2); len(e2) != 1 || e2[0].Names["en"] != "New Director" {
		t.Fatalf("episode after refresh: %v", names(e2))
	}
	var left int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM credits WHERE title_id = ?`, saved.ID).Scan(&left); err != nil || left != 3 {
		t.Fatalf("credits left: %d %v", left, err)
	}
	if own, _ := s.CreditsOf(ctx, saved.ID); len(own) != 1 {
		t.Fatalf("series credits after refresh: %v", names(own))
	}
}

// 0038: the credits gain their season and episode; series in the catalog
// become due for the refresh (which brings their seasons' people); people's
// filmography snapshots, movies only, go, so their pages are imported again.
func TestMigrationForSeasonCredits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	ctx := context.Background()
	old, err := openUpTo(ctx, path, 37)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO titles (id, public_id, type, tmdb_id, original_title, created_at, refreshed_at, refresh_due_at) VALUES
			(1, 'aaaaaaaaaa', 'movie', 1, 'A', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', '2027-01-01T00:00:00Z'),
			(2, 'bbbbbbbbbb', 'series', 2, 'B', '2026-01-01T00:00:00Z', '2026-02-01T00:00:00Z', '2027-01-01T00:00:00Z')`,
		`INSERT INTO people (id, public_id, tmdb_id, details_at, created_at) VALUES (1, 'cccccccccc', 9, '2026', '2026'), (2, 'dddddddddd', 8, NULL, '2026')`,
		`INSERT INTO credits (title_id, person_id, kind, department, job, position) VALUES (1, 1, 'cast', 'Acting', 'Actor', 0)`,
		`INSERT INTO person_filmography (person_id, lang, items, fetched_at) VALUES (1, 'en', '[]', '2026')`,
	} {
		if _, err := old.db.ExecContext(ctx, q); err != nil {
			t.Fatalf("%.60s: %v", q, err)
		}
	}
	old.Close()

	s := openTemp(t, path)
	count := func(q string) int {
		t.Helper()
		var n int
		if err := s.db.QueryRowContext(ctx, q).Scan(&n); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return n
	}
	if n := count(`SELECT count(*) FROM credits WHERE season_id IS NULL AND episode_id IS NULL`); n != 1 {
		t.Fatalf("credits: %d", n)
	}
	if n := count(`SELECT count(*) FROM titles WHERE id = 2 AND refresh_due_at = '2026-02-01T00:00:00Z'`); n != 1 {
		t.Fatal("the series is not due for the refresh")
	}
	if n := count(`SELECT count(*) FROM titles WHERE id = 1 AND refresh_due_at = '2027-01-01T00:00:00Z'`); n != 1 {
		t.Fatal("the movie's refresh moved")
	}
	if n := count(`SELECT count(*) FROM person_filmography`) + count(`SELECT count(*) FROM people WHERE details_at IS NOT NULL`); n != 0 {
		t.Fatalf("filmography snapshots left: %d", n)
	}
}
