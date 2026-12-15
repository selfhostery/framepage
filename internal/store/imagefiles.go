package store

import (
	"context"
	"strings"
)

// ReferencedImageFiles returns the names (without the leading slash, e.g.
// "abc.jpg") of every TMDB image the database refers to, wherever it is kept:
// titles and title_texts (posters, backdrops), season_texts (posters),
// episodes (stills), people (photos), franchises (posters, backdrops),
// poster_choices (a user's own posters) and the JSON snapshots in
// person_filmography.items and franchise_texts.parts (posterPath of movies
// that may not be in the catalog), and person_books.items (coverPath of an
// author's books from Open Library) and person_manga.items (coverPath of a person's
// manga from AniList). The image cache keeps a file in any size
// for as long as its name is here.
func (s *Store) ReferencedImageFiles(ctx context.Context) (map[string]struct{}, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT poster_path FROM titles
		UNION SELECT backdrop_path FROM titles
		UNION SELECT poster_path FROM title_texts
		UNION SELECT backdrop_path FROM title_texts
		UNION SELECT poster_path FROM season_texts
		UNION SELECT still_path FROM episodes
		UNION SELECT profile_path FROM people
		UNION SELECT poster_path FROM franchises
		UNION SELECT backdrop_path FROM franchises
		UNION SELECT poster_path FROM poster_choices
		UNION SELECT json_extract(j.value, '$.posterPath') FROM person_filmography, json_each(person_filmography.items) AS j
		UNION SELECT json_extract(j.value, '$.posterPath') FROM franchise_texts, json_each(franchise_texts.parts) AS j
		UNION SELECT json_extract(j.value, '$.coverPath') FROM person_books, json_each(person_books.items) AS j
		UNION SELECT json_extract(j.value, '$.coverPath') FROM person_manga, json_each(person_manga.items) AS j`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := map[string]struct{}{}
	for rows.Next() {
		var p *string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		if p != nil {
			if name := strings.TrimPrefix(*p, "/"); name != "" {
				files[name] = struct{}{}
			}
		}
	}
	return files, rows.Err()
}

// ReferencedVideoThumbs returns the file names ("<key>.jpg") of the video
// thumbnails some title still lists.
func (s *Store) ReferencedVideoThumbs(ctx context.Context) (map[string]struct{}, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT key FROM title_videos`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := map[string]struct{}{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		files[k+".jpg"] = struct{}{}
	}
	return files, rows.Err()
}
