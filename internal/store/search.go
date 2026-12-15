package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// PersonHit is a person of the catalog as the search lists them.
type PersonHit struct {
	ID            int64
	PublicID      string
	TMDBID        int // 0 for an author TMDB doesn't know
	OpenLibraryID int // 0 for a person who isn't an author on Open Library
	AniListID     int // 0 for a person who is not on AniList
	ProfilePath   string
	KnownFor      string            // TMDB's department ("Acting", "Directing", …; "Writing" for an author)
	Names         map[string]string // per language; a language without a name is absent
	Titles        int               // distinct catalog movies and series with a credit of theirs
	Books         int               // distinct catalog books they wrote
	Manga         int               // distinct catalog manga they made
}

const personHitColumns = `p.id, p.public_id, COALESCE(p.tmdb_id, 0), COALESCE(p.openlibrary_id, 0), COALESCE(p.anilist_id, 0), p.profile_path, p.known_for,
	(SELECT COUNT(DISTINCT c.title_id) FROM credits c JOIN titles t ON t.id = c.title_id WHERE c.person_id = p.id AND t.type IN ('movie', 'series')),
	(SELECT COUNT(DISTINCT c.title_id) FROM credits c JOIN titles t ON t.id = c.title_id WHERE c.person_id = p.id AND t.type = 'book'),
	(SELECT COUNT(DISTINCT c.title_id) FROM credits c JOIN titles t ON t.id = c.title_id WHERE c.person_id = p.id AND t.type = 'manga')`

// SearchPeople finds people of the catalog by their names in any language:
// every word must be the start of a word of a name (like SearchTitles). The
// best matches of the index come first; the search ranks them further.
func (s *Store) SearchPeople(ctx context.Context, query string, limit int) ([]PersonHit, error) {
	q := ftsQuery(query)
	if q == "" {
		return nil, nil
	}
	return s.peopleWhere(ctx, `FROM people_fts f JOIN people p ON p.id = f.rowid WHERE people_fts MATCH ? ORDER BY bm25(people_fts), p.id LIMIT ?`, q, limit)
}

// PeopleByTMDB returns the catalog's people with the given TMDB ids, by TMDB id.
func (s *Store) PeopleByTMDB(ctx context.Context, ids []int) (map[int]PersonHit, error) {
	return s.peopleByColumn(ctx, "tmdb_id", ids, func(p PersonHit) int { return p.TMDBID })
}

// PeopleByOpenLibrary returns the catalog's people with the given Open
// Library author numbers, by number.
func (s *Store) PeopleByOpenLibrary(ctx context.Context, ids []int) (map[int]PersonHit, error) {
	return s.peopleByColumn(ctx, "openlibrary_id", ids, func(p PersonHit) int { return p.OpenLibraryID })
}

// PeopleByAniList returns the catalog's people with the given AniList ids, by id.
func (s *Store) PeopleByAniList(ctx context.Context, ids []int) (map[int]PersonHit, error) {
	return s.peopleByColumn(ctx, "anilist_id", ids, func(p PersonHit) int { return p.AniListID })
}

func (s *Store) peopleByColumn(ctx context.Context, column string, ids []int, key func(PersonHit) int) (map[int]PersonHit, error) {
	out := map[int]PersonHit{}
	if len(ids) == 0 {
		return out, nil
	}
	args := make([]any, len(ids))
	marks := make([]string, len(ids))
	for i, id := range ids {
		args[i] = id
		marks[i] = "?"
	}
	hits, err := s.peopleWhere(ctx, `FROM people p WHERE p.`+column+` IN (`+strings.Join(marks, ",")+`)`, args...)
	if err != nil {
		return nil, err
	}
	for _, h := range hits {
		out[key(h)] = h
	}
	return out, nil
}

// peopleWhere reads people (personHitColumns) with their names; from is the
// rest of the query after the columns.
func (s *Store) peopleWhere(ctx context.Context, from string, args ...any) ([]PersonHit, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+personHitColumns+` `+from, args...)
	if err != nil {
		return nil, fmt.Errorf("search people: %w", err)
	}
	defer rows.Close()
	var out []PersonHit
	idx := map[int64]int{}
	for rows.Next() {
		var h PersonHit
		if err := rows.Scan(&h.ID, &h.PublicID, &h.TMDBID, &h.OpenLibraryID, &h.AniListID, &h.ProfilePath, &h.KnownFor, &h.Titles, &h.Books, &h.Manga); err != nil {
			return nil, err
		}
		h.Names = map[string]string{}
		idx[h.ID] = len(out)
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	ids := make([]any, 0, len(out))
	marks := make([]string, 0, len(out))
	for _, h := range out {
		ids = append(ids, h.ID)
		marks = append(marks, "?")
	}
	names, err := s.db.QueryContext(ctx, `SELECT person_id, lang, name FROM person_texts WHERE person_id IN (`+strings.Join(marks, ",")+`)`, ids...)
	if err != nil {
		return nil, err
	}
	defer names.Close()
	for names.Next() {
		var id int64
		var lang, name string
		if err := names.Scan(&id, &lang, &name); err != nil {
			return nil, err
		}
		if name != "" {
			out[idx[id]].Names[lang] = name
		}
	}
	return out, names.Err()
}

// KnownWorks returns, per person, up to n of their titles in the catalog
// (movies, series, books and manga) with their texts: the ones with the most votes
// first (a manga: the most popular on AniList; books have none: then the newest), what a search row names a
// person by. A person with both gets the best of the screen and the best
// book first, then the next ones.
func (s *Store) KnownWorks(ctx context.Context, personIDs []int64, n int) (map[int64][]Title, error) {
	out := map[int64][]Title{}
	if len(personIDs) == 0 {
		return out, nil
	}
	args := make([]any, 0, len(personIDs)+1)
	marks := make([]string, len(personIDs))
	for i, id := range personIDs {
		args = append(args, id)
		marks[i] = "?"
	}
	args = append(args, n)
	// A person's own credits on a title (not a season's or an episode's);
	// one row per title, whatever they did on it.
	rows, err := s.db.QueryContext(ctx, `
		SELECT person_id, `+titleColumns+` FROM (
			SELECT c.person_id, c.title_id,
				ROW_NUMBER() OVER (PARTITION BY c.person_id, t.type = 'book' ORDER BY COALESCE(t.vote_count, (SELECT m.popularity FROM manga m WHERE m.title_id = t.id), 0) DESC, t.year DESC, t.id) AS n
			FROM (SELECT DISTINCT person_id, title_id FROM credits
				WHERE person_id IN (`+strings.Join(marks, ",")+`) AND season_id IS NULL AND episode_id IS NULL) c
			JOIN titles t ON t.id = c.title_id
		) w JOIN titles t ON t.id = w.title_id
		WHERE w.n <= ? ORDER BY person_id, w.n, t.type = 'book'`, args...)
	if err != nil {
		return nil, fmt.Errorf("known works: %w", err)
	}
	defer rows.Close()
	var all []Title
	var owners []int64
	for rows.Next() {
		var pid int64
		t, err := scanTitleAfter(rows, &pid)
		if err != nil {
			return nil, err
		}
		all = append(all, t)
		owners = append(owners, pid)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// A title several people share is loaded once (loadTexts fills one copy per id), then given to each of them.
	seen := map[int64]int{}
	var unique []Title
	for _, t := range all {
		if _, ok := seen[t.ID]; !ok {
			seen[t.ID] = len(unique)
			unique = append(unique, t)
		}
	}
	if err := s.loadTexts(ctx, unique); err != nil {
		return nil, err
	}
	for i, t := range all {
		if len(out[owners[i]]) < n {
			out[owners[i]] = append(out[owners[i]], unique[seen[t.ID]])
		}
	}
	return out, nil
}

// scanTitleAfter scans a row of one leading column (into first) followed by titleColumns.
func scanTitleAfter(rows *sql.Rows, first any) (Title, error) {
	return scanTitle(prefixScanner{rows, first})
}

type prefixScanner struct {
	rows  *sql.Rows
	first any
}

func (p prefixScanner) Scan(dest ...any) error {
	return p.rows.Scan(append([]any{p.first}, dest...)...)
}
