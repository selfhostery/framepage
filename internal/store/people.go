package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"framepage/internal/publicid"
)

// FilmCredit is one line of a person's filmography snapshot: a movie TMDB lists
// for them and what they did on it. The movie may not be in the catalog.
type FilmCredit struct {
	TMDBID        int    `json:"tmdbId"`
	Title         string `json:"title"`
	OriginalTitle string `json:"originalTitle"`
	ReleaseDate   string `json:"releaseDate"` // YYYY-MM-DD, "" when unknown
	PosterPath    string `json:"posterPath"`
	Kind          string `json:"kind"` // CreditCast or CreditCrew
	Department    string `json:"department"`
	Job           string `json:"job"`
	Character     string `json:"character"` // cast only
}

// PersonText is a person's name and biography in one language.
type PersonText struct {
	Name      string
	Biography string
}

// PersonDetails is what the first open of a person's page brings from TMDB:
// the language-neutral facts, the texts and the filmography per language.
type PersonDetails struct {
	TMDBID       int
	ProfilePath  string
	KnownFor     string
	Birthday     string
	Deathday     string
	PlaceOfBirth string
	IMDbID       string
	Texts        map[string]PersonText
	Filmography  map[string][]FilmCredit
}

// Person is a person of the catalog with everything their page needs.
type Person struct {
	ID           int64
	PublicID     string
	TMDBID       int
	ProfilePath  string
	KnownFor     string
	Birthday     string
	Deathday     string
	PlaceOfBirth string
	IMDbID       string
	DetailsAt    *time.Time // nil until the page was first opened
	Texts        map[string]PersonText
	Filmography  map[string][]FilmCredit
}

// SavePerson stores a person's details, texts and filmography: the person is
// found by TMDB id (a movie's credits may have brought them already) and
// details_at is set, so later opens read the database. A photo or department
// TMDB leaves out now does not wipe the one already known.
func (s *Store) SavePerson(ctx context.Context, d PersonDetails, now time.Time) error {
	pub, ok := publicid.For(publicid.TMDBPerson, d.TMDBID)
	if !ok {
		return fmt.Errorf("person with TMDB id %d has no public id", d.TMDBID)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// The write comes first (see upsertTitle).
	var id int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO people (public_id, tmdb_id, profile_path, known_for, birthday, deathday, place_of_birth, imdb_id, details_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (tmdb_id) DO UPDATE SET
			profile_path = CASE WHEN excluded.profile_path <> '' THEN excluded.profile_path ELSE people.profile_path END,
			known_for = CASE WHEN excluded.known_for <> '' THEN excluded.known_for ELSE people.known_for END,
			birthday = excluded.birthday, deathday = excluded.deathday, place_of_birth = excluded.place_of_birth,
			imdb_id = excluded.imdb_id, details_at = excluded.details_at
		RETURNING id`,
		pub, d.TMDBID, d.ProfilePath, d.KnownFor, d.Birthday, d.Deathday, d.PlaceOfBirth, d.IMDbID,
		formatTime(now), formatTime(now)).Scan(&id)
	if err != nil {
		return fmt.Errorf("save person: %w", err)
	}
	for lang, t := range d.Texts {
		// A language TMDB has no name for keeps the name a movie's credits gave.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO person_texts (person_id, lang, name, biography) VALUES (?, ?, ?, ?)
			ON CONFLICT (person_id, lang) DO UPDATE SET
				name = CASE WHEN excluded.name <> '' THEN excluded.name ELSE person_texts.name END,
				biography = excluded.biography`, id, lang, t.Name, t.Biography); err != nil {
			return fmt.Errorf("save person text: %w", err)
		}
	}
	for lang, items := range d.Filmography {
		if items == nil {
			items = []FilmCredit{}
		}
		raw, err := json.Marshal(items)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO person_filmography (person_id, lang, items, fetched_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (person_id, lang) DO UPDATE SET items = excluded.items, fetched_at = excluded.fetched_at`,
			id, lang, string(raw), formatTime(now)); err != nil {
			return fmt.Errorf("save filmography: %w", err)
		}
	}
	return tx.Commit()
}

// PersonByPublicID loads a person with their texts and filmography; ErrNotFound
// when the catalog doesn't have them. DetailsAt is nil for a person who is in
// the catalog only from a movie's credits.
func (s *Store) PersonByPublicID(ctx context.Context, publicID string) (Person, error) {
	var p Person
	var details sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT id, public_id, tmdb_id, profile_path, known_for, birthday, deathday, place_of_birth, imdb_id, details_at
		FROM people WHERE public_id = ?`, publicID).Scan(
		&p.ID, &p.PublicID, &p.TMDBID, &p.ProfilePath, &p.KnownFor, &p.Birthday, &p.Deathday, &p.PlaceOfBirth, &p.IMDbID, &details)
	if errors.Is(err, sql.ErrNoRows) {
		return Person{}, ErrNotFound
	}
	if err != nil {
		return Person{}, err
	}
	if details.Valid {
		t, err := parseTime(details.String)
		if err != nil {
			return Person{}, fmt.Errorf("people.details_at: %w", err)
		}
		p.DetailsAt = &t
	}

	p.Texts = map[string]PersonText{}
	rows, err := s.db.QueryContext(ctx, `SELECT lang, name, biography FROM person_texts WHERE person_id = ?`, p.ID)
	if err != nil {
		return Person{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var lang string
		var t PersonText
		if err := rows.Scan(&lang, &t.Name, &t.Biography); err != nil {
			return Person{}, err
		}
		p.Texts[lang] = t
	}
	if err := rows.Err(); err != nil {
		return Person{}, err
	}

	p.Filmography = map[string][]FilmCredit{}
	frows, err := s.db.QueryContext(ctx, `SELECT lang, items FROM person_filmography WHERE person_id = ?`, p.ID)
	if err != nil {
		return Person{}, err
	}
	defer frows.Close()
	for frows.Next() {
		var lang, raw string
		if err := frows.Scan(&lang, &raw); err != nil {
			return Person{}, err
		}
		var items []FilmCredit
		if err := json.Unmarshal([]byte(raw), &items); err != nil {
			return Person{}, fmt.Errorf("person_filmography.items: %w", err)
		}
		p.Filmography[lang] = items
	}
	return p, frows.Err()
}
