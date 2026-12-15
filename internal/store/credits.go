package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"framepage/internal/publicid"
)

// Credit kinds.
const (
	CreditCast = "cast"
	CreditCrew = "crew"
)

// What a cast credit's department and job are (TMDB gives crew their own).
// An episode's guest star is cast with the job GuestJob.
const (
	CastDepartment = "Acting"
	CastJob        = "Actor"
	GuestJob       = "Guest Star"
)

// PersonInput is a person as an import brings them: the same person on every
// movie is one row, found by the TMDB id.
type PersonInput struct {
	TMDBID      int
	ProfilePath string
	KnownFor    string            // TMDB department
	Names       map[string]string // language → name
}

// CreditInput is one credit of a movie being imported: a person and one job.
type CreditInput struct {
	Person     PersonInput
	Kind       string // CreditCast or CreditCrew
	Department string
	Job        string
	Position   int               // billing order for cast; the order in TMDB's list for crew
	Characters map[string]string // language → character (cast only)
	Episodes   *int              // how many episodes (series only), nil for a movie
}

// CreditRow is a stored credit with its person, every language's texts kept
// so the caller picks one (see Title.Text for the same idea).
type CreditRow struct {
	PersonID    int64
	PersonPub   string // the person's public id
	ProfilePath string
	KnownFor    string
	Names       map[string]string
	Kind        string
	Department  string
	Job         string
	Position    int
	Characters  map[string]string
	Episodes    *int // series only
}

// importedPeople maps TMDB ids to people.id within one import, so a person
// on the title, its seasons and episodes is upserted once.
type importedPeople map[int]int64

// replaceCredits makes credits the title's own whole set (not its seasons'
// or episodes', see saveSeries): the old ones go, people are upserted by TMDB
// id (a person stays when a title loses them).
func replaceCredits(ctx context.Context, tx *sql.Tx, titleID int64, credits []CreditInput, now time.Time, people importedPeople) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM credits WHERE title_id = ? AND season_id IS NULL AND episode_id IS NULL`, titleID); err != nil {
		return fmt.Errorf("delete credits: %w", err)
	}
	return insertCredits(ctx, tx, titleID, nil, nil, credits, now, people)
}

// insertCredits adds credits of a title, of one of its seasons (seasonID) or
// of one of its episodes (episodeID).
func insertCredits(ctx context.Context, tx *sql.Tx, titleID int64, seasonID, episodeID *int64, credits []CreditInput, now time.Time, people importedPeople) error {
	for _, c := range credits {
		pid, ok := people[c.Person.TMDBID]
		if !ok {
			var err error
			if pid, err = upsertPerson(ctx, tx, c.Person, now); err != nil {
				return err
			}
			people[c.Person.TMDBID] = pid
		}
		var id int64
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO credits (title_id, season_id, episode_id, person_id, kind, department, job, position, episodes)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			RETURNING id`, titleID, seasonID, episodeID, pid, c.Kind, c.Department, c.Job, c.Position, c.Episodes).Scan(&id); err != nil {
			return fmt.Errorf("insert credit: %w", err)
		}
		for lang, character := range c.Characters {
			if _, err := tx.ExecContext(ctx, `INSERT INTO credit_texts (credit_id, lang, character) VALUES (?, ?, ?)`,
				id, lang, character); err != nil {
				return fmt.Errorf("insert credit text: %w", err)
			}
		}
	}
	return nil
}

// upsertPerson saves a person and their names. A photo or department a later
// import lacks does not wipe the one already known.
func upsertPerson(ctx context.Context, tx *sql.Tx, p PersonInput, now time.Time) (int64, error) {
	pub, ok := publicid.For(publicid.TMDBPerson, p.TMDBID)
	if !ok {
		return 0, fmt.Errorf("person with TMDB id %d has no public id", p.TMDBID)
	}
	var id int64
	err := tx.QueryRowContext(ctx, `
		INSERT INTO people (public_id, tmdb_id, profile_path, known_for, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (tmdb_id) DO UPDATE SET
			profile_path = CASE WHEN excluded.profile_path <> '' THEN excluded.profile_path ELSE people.profile_path END,
			known_for = CASE WHEN excluded.known_for <> '' THEN excluded.known_for ELSE people.known_for END
		RETURNING id`, pub, p.TMDBID, p.ProfilePath, p.KnownFor, formatTime(now)).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("upsert person: %w", err)
	}
	for lang, name := range p.Names {
		if name == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO person_texts (person_id, lang, name) VALUES (?, ?, ?)
			ON CONFLICT (person_id, lang) DO UPDATE SET name = excluded.name`, id, lang, name); err != nil {
			return 0, fmt.Errorf("upsert person text: %w", err)
		}
	}
	return id, nil
}

// directorNames lists the names, in every language, of a movie's directors,
// a series' creators or a book's authors, for the search index (not the directors of a
// series' episodes).
func directorNames(ctx context.Context, tx *sql.Tx, titleID int64) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT pt.name FROM credits c JOIN person_texts pt ON pt.person_id = c.person_id
		WHERE c.title_id = ? AND c.season_id IS NULL AND c.episode_id IS NULL
			AND c.kind = 'crew' AND c.job IN ('Director', 'Creator', 'Author') ORDER BY c.position, pt.lang`, titleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// CreditsOf returns a title's own credits (a series': over all its seasons):
// cast in billing order, then crew in TMDB's order.
func (s *Store) CreditsOf(ctx context.Context, titleID int64) ([]CreditRow, error) {
	return s.creditsWhere(ctx, `c.title_id = ? AND c.season_id IS NULL AND c.episode_id IS NULL`, titleID)
}

// SeasonCreditsOf returns the credits of a season of a series, in the order
// of CreditsOf; none for a season the series doesn't have.
func (s *Store) SeasonCreditsOf(ctx context.Context, titleID int64, number int) ([]CreditRow, error) {
	return s.creditsWhere(ctx, `c.season_id = (SELECT id FROM seasons WHERE title_id = ? AND number = ?)`, titleID, number)
}

// EpisodeCreditsOf returns an episode's guest stars and crew, in the order
// of CreditsOf; none for an episode the series doesn't have.
func (s *Store) EpisodeCreditsOf(ctx context.Context, titleID int64, season, number int) ([]CreditRow, error) {
	return s.creditsWhere(ctx, `c.episode_id = (SELECT id FROM episodes WHERE title_id = ? AND season_number = ? AND number = ?)`,
		titleID, season, number)
}

// creditsWhere reads the credits that cond (on credits c) picks, with every
// language's names and characters.
func (s *Store) creditsWhere(ctx context.Context, cond string, args ...any) ([]CreditRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.person_id, p.public_id, p.profile_path, p.known_for, c.kind, c.department, c.job, c.position, c.episodes
		FROM credits c JOIN people p ON p.id = c.person_id
		WHERE `+cond+` ORDER BY c.kind, c.position, c.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("credits: %w", err)
	}
	defer rows.Close()
	var out []CreditRow
	var ids []int64
	for rows.Next() {
		var id int64
		var r CreditRow
		var episodes sql.NullInt64
		if err := rows.Scan(&id, &r.PersonID, &r.PersonPub, &r.ProfilePath, &r.KnownFor, &r.Kind, &r.Department, &r.Job, &r.Position, &episodes); err != nil {
			return nil, err
		}
		if episodes.Valid {
			n := int(episodes.Int64)
			r.Episodes = &n
		}
		out = append(out, r)
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if len(out) == 0 {
		return nil, nil
	}

	names := map[int64]map[string]string{}
	nrows, err := s.db.QueryContext(ctx, `
		SELECT person_id, lang, name FROM person_texts
		WHERE person_id IN (SELECT c.person_id FROM credits c WHERE `+cond+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("credit names: %w", err)
	}
	defer nrows.Close()
	for nrows.Next() {
		var id int64
		var lang, name string
		if err := nrows.Scan(&id, &lang, &name); err != nil {
			return nil, err
		}
		if names[id] == nil {
			names[id] = map[string]string{}
		}
		names[id][lang] = name
	}
	if err := nrows.Err(); err != nil {
		return nil, err
	}

	chars := map[int64]map[string]string{}
	crows, err := s.db.QueryContext(ctx, `
		SELECT ct.credit_id, ct.lang, ct.character FROM credit_texts ct JOIN credits c ON c.id = ct.credit_id
		WHERE `+cond, args...)
	if err != nil {
		return nil, fmt.Errorf("credit characters: %w", err)
	}
	defer crows.Close()
	for crows.Next() {
		var id int64
		var lang, ch string
		if err := crows.Scan(&id, &lang, &ch); err != nil {
			return nil, err
		}
		if chars[id] == nil {
			chars[id] = map[string]string{}
		}
		chars[id][lang] = ch
	}
	if err := crows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Names = names[out[i].PersonID]
		out[i].Characters = chars[ids[i]]
	}
	return out, nil
}

// TitleRef is a title in the catalog by its two ids and its type.
type TitleRef struct {
	ID            int64
	TMDBID        int // movies and series
	OpenLibraryID int // books
	Type          string
}
