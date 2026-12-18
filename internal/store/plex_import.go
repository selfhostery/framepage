package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// The import page of a Plex account (docs/media-servers.md, "Import from
// Plex"): every movie and series of the libraries the account reads, what
// the account did with it in Plex, and the user's own entries. catalog
// compares them; the import applies the user's picks in one transaction.

// PlexImportLibrary is a library the account reads, a tab of the page.
type PlexImportLibrary struct {
	ServerID   int64
	ServerName string
	Key, Title string
	Type       string // "movie" or "show"
}

// PlexImportItem is a movie or series of a library the account reads.
type PlexImportItem struct {
	ID         int64
	ServerID   int64
	LibraryKey string
	Type       string // "movie" or "show"
	Title      string
	Year       int
	File       string
	// Match is how it was matched ("" while it waits to be).
	Match      string
	Reason     string
	Candidates []MediaCandidate
	TMDBID     int
	Ignored    bool
	// TitleID is its title in the catalog; 0 while the catalog lacks it.
	TitleID int64
}

// TitleType is the item's type of title: "movie" or "series".
func (it PlexImportItem) TitleType() string {
	if it.Type == "show" {
		return TitleTypeSeries
	}
	return TitleTypeMovie
}

// Matched tells whether the item is matched to a TMDB title.
func (it PlexImportItem) Matched() bool {
	return it.Match == "ids" || it.Match == "found" || it.Match == "search"
}

// PlexImportFacts is what the account did with a title in Plex.
type PlexImportFacts struct {
	// A movie: watched (a play or a mark, in the state or the history), and
	// started (a play in progress: ViewOffset of Duration, in ms).
	Watched, Started     bool
	ViewOffset, Duration int64
	// WatchedAt: the newest play, start or mark; zero when none.
	WatchedAt time.Time
	// A series: its episodes watched or started.
	Episodes []PlexEpisode
	// The account's rating of the title (0 to 10, halves kept), the newest.
	Rating  *float64
	RatedAt time.Time
	// Plays: the plays of the title in the user's watch history from the
	// servers the account reads.
	Plays int
}

// PlexImport is everything the import page of an account is computed from.
type PlexImport struct {
	Libraries []PlexImportLibrary
	Items     []PlexImportItem
	Facts     map[TitleKey]*PlexImportFacts
	// Entries are the user's library entries, by title.
	Entries map[int64]LibraryEntry
	// Categories are the categories of the items' titles in the catalog,
	// by title, in the order of their type's set.
	Categories map[int64][]string
	// Names are the items' titles' names in the catalog, by title.
	Names map[int64]PlexImportName
}

// PlexImportName is a title's name and year in the catalog.
type PlexImportName struct {
	Original string
	Year     *int
	// Texts are the title's names by language.
	Texts map[string]string
}

// In is the title's name in lang, falling back as texts do (TextLangs),
// then to its original name.
func (n PlexImportName) In(lang string) string {
	for _, l := range TextLangs(lang) {
		if t := n.Texts[l]; t != "" {
			return t
		}
	}
	return n.Original
}

// readLibrariesOf selects the libraries the account (?) reads now, on
// servers that answer it.
const readLibrariesOf = `
	SELECT la.server_id, la.library_key FROM media_library_access la
	JOIN media_server_access x ON x.server_id = la.server_id AND x.media_server_account_id = la.media_server_account_id
	WHERE la.media_server_account_id = ? AND x.error IS NULL`

// PlexImportOf reads the import page's data of the user's account, from the
// database only. ErrNotFound: not the user's account.
func (s *Store) PlexImportOf(ctx context.Context, accountID, mediaServerAccountID int64) (PlexImport, error) {
	out := PlexImport{Facts: map[TitleKey]*PlexImportFacts{}, Entries: map[int64]LibraryEntry{}, Categories: map[int64][]string{}, Names: map[int64]PlexImportName{}}
	// One snapshot.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	var ok bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM media_server_accounts WHERE id = ? AND account_id = ?)`,
		mediaServerAccountID, accountID).Scan(&ok); err != nil {
		return out, err
	}
	if !ok {
		return out, ErrNotFound
	}

	lrows, err := tx.QueryContext(ctx, `
		WITH libs AS (`+readLibrariesOf+`)
		SELECT l.server_id, sv.name, l.key, l.title, l.type FROM libs
		JOIN media_libraries l ON l.server_id = libs.server_id AND l.key = libs.library_key
		JOIN media_servers sv ON sv.id = l.server_id
		ORDER BY sv.name COLLATE NOCASE, sv.id, l.title COLLATE NOCASE, l.key`, mediaServerAccountID)
	if err != nil {
		return out, fmt.Errorf("import libraries: %w", err)
	}
	for lrows.Next() {
		var l PlexImportLibrary
		if err := lrows.Scan(&l.ServerID, &l.ServerName, &l.Key, &l.Title, &l.Type); err != nil {
			lrows.Close()
			return out, err
		}
		out.Libraries = append(out.Libraries, l)
	}
	lrows.Close()
	if err := lrows.Err(); err != nil {
		return out, err
	}

	irows, err := tx.QueryContext(ctx, `
		WITH libs AS (`+readLibrariesOf+`)
		SELECT i.id, i.server_id, i.library_key, i.type, i.title, COALESCE(i.year, 0), COALESCE(i.file, ''),
			COALESCE(i.match, ''), COALESCE(i.match_reason, ''), COALESCE(i.match_hint, ''), COALESCE(i.tmdb_id, 0),
			EXISTS (SELECT 1 FROM media_item_ignores g WHERE g.account_id = ? AND g.item_id = i.id),
			COALESCE((SELECT t.id FROM titles t WHERE t.type = CASE i.type WHEN 'show' THEN 'series' ELSE 'movie' END
				AND t.tmdb_id = i.tmdb_id AND `+matchedItem+`), 0)
		FROM libs JOIN media_server_items i ON i.server_id = libs.server_id AND i.library_key = libs.library_key
		WHERE i.type IN ('movie', 'show')
		ORDER BY i.title COLLATE NOCASE, i.year, i.id`, mediaServerAccountID, accountID)
	if err != nil {
		return out, fmt.Errorf("import items: %w", err)
	}
	for irows.Next() {
		var it PlexImportItem
		var hint string
		if err := irows.Scan(&it.ID, &it.ServerID, &it.LibraryKey, &it.Type, &it.Title, &it.Year, &it.File,
			&it.Match, &it.Reason, &hint, &it.TMDBID, &it.Ignored, &it.TitleID); err != nil {
			irows.Close()
			return out, err
		}
		if hint != "" && it.Match == "none" {
			if err := json.Unmarshal([]byte(hint), &it.Candidates); err != nil {
				irows.Close()
				return out, fmt.Errorf("media server item %d: candidates: %w", it.ID, err)
			}
		}
		out.Items = append(out.Items, it)
	}
	irows.Close()
	if err := irows.Err(); err != nil {
		return out, err
	}

	if err := plexImportNames(ctx, tx, mediaServerAccountID, out.Names); err != nil {
		return out, err
	}
	if err := plexImportCategories(ctx, tx, mediaServerAccountID, out.Categories); err != nil {
		return out, err
	}
	if err := plexImportStates(ctx, tx, mediaServerAccountID, out.Facts); err != nil {
		return out, err
	}
	if err := plexImportPlays(ctx, tx, accountID, mediaServerAccountID, out.Facts); err != nil {
		return out, err
	}
	for _, f := range out.Facts {
		for i := range f.Episodes {
			if f.Episodes[i].Watched {
				f.Episodes[i].Started = false
			}
		}
		if f.Watched {
			f.Started = false
		}
	}

	erows, err := tx.QueryContext(ctx, `SELECT `+entryColumns+` FROM library_entries e WHERE e.account_id = ?`, accountID)
	if err != nil {
		return out, fmt.Errorf("import entries: %w", err)
	}
	for erows.Next() {
		e, err := scanLibraryEntry(erows)
		if err != nil {
			erows.Close()
			return out, err
		}
		out.Entries[e.TitleID] = e
	}
	erows.Close()
	if err := erows.Err(); err != nil {
		return out, err
	}
	return out, tx.Commit()
}

// plexImportCategories reads the categories of the catalog's titles of the
// matched items of the libraries the account reads.
func plexImportCategories(ctx context.Context, tx *sql.Tx, mediaServerAccountID int64, out map[int64][]string) error {
	rows, err := tx.QueryContext(ctx, `
		WITH libs AS (`+readLibrariesOf+`)
		SELECT DISTINCT t.id, t.type, c.category
		FROM libs JOIN media_server_items i ON i.server_id = libs.server_id AND i.library_key = libs.library_key
		JOIN titles t ON t.type = CASE i.type WHEN 'show' THEN 'series' ELSE 'movie' END AND t.tmdb_id = i.tmdb_id
		JOIN title_categories c ON c.title_id = t.id
		WHERE i.type IN ('movie', 'show') AND `+matchedItem, mediaServerAccountID)
	if err != nil {
		return fmt.Errorf("import categories: %w", err)
	}
	defer rows.Close()
	types := map[int64]string{}
	for rows.Next() {
		var id int64
		var typ, c string
		if err := rows.Scan(&id, &typ, &c); err != nil {
			return err
		}
		types[id] = typ
		out[id] = append(out[id], c)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for id, cs := range out {
		out[id] = SortCategories(types[id], cs)
	}
	return nil
}

// plexImportNames reads the names (in every language) and years of the
// titles the account's read libraries are matched to.
func plexImportNames(ctx context.Context, tx *sql.Tx, mediaServerAccountID int64, out map[int64]PlexImportName) error {
	rows, err := tx.QueryContext(ctx, `
		WITH libs AS (`+readLibrariesOf+`),
		ids AS (
			SELECT DISTINCT t.id FROM libs JOIN media_server_items i ON i.server_id = libs.server_id AND i.library_key = libs.library_key
			JOIN titles t ON t.type = CASE i.type WHEN 'show' THEN 'series' ELSE 'movie' END AND t.tmdb_id = i.tmdb_id
			WHERE i.type IN ('movie', 'show') AND `+matchedItem+`)
		SELECT t.id, t.original_title, t.year, x.lang, x.title
		FROM ids JOIN titles t ON t.id = ids.id
		LEFT JOIN title_texts x ON x.title_id = t.id`, mediaServerAccountID)
	if err != nil {
		return fmt.Errorf("import names: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var original string
		var year sql.NullInt64
		var lang, name sql.NullString
		if err := rows.Scan(&id, &original, &year, &lang, &name); err != nil {
			return err
		}
		n, ok := out[id]
		if !ok {
			n = PlexImportName{Original: original, Texts: map[string]string{}}
			if year.Valid {
				y := int(year.Int64)
				n.Year = &y
			}
		}
		if lang.Valid {
			n.Texts[lang.String] = name.String
		}
		out[id] = n
	}
	return rows.Err()
}

// factsOf is the facts of a title, made when first asked.
func factsOf(m map[TitleKey]*PlexImportFacts, k TitleKey) *PlexImportFacts {
	f := m[k]
	if f == nil {
		f = &PlexImportFacts{}
		m[k] = f
	}
	return f
}

// episodeOf is the episode of a series' facts by season and number.
func (f *PlexImportFacts) episodeOf(season, number int, tmdb int64) *PlexEpisode {
	for i := range f.Episodes {
		if e := &f.Episodes[i]; e.Season == season && e.Number == number {
			if e.TMDBID == 0 {
				e.TMDBID = tmdb
			}
			return e
		}
	}
	f.Episodes = append(f.Episodes, PlexEpisode{Season: season, Number: number, TMDBID: tmdb})
	return &f.Episodes[len(f.Episodes)-1]
}

// plexImportStates reads the account's states of the matched items of the
// libraries it reads into the facts.
func plexImportStates(ctx context.Context, tx *sql.Tx, mediaServerAccountID int64, facts map[TitleKey]*PlexImportFacts) error {
	rows, err := tx.QueryContext(ctx, `
		WITH libs AS (`+readLibrariesOf+`)
		SELECT i.type, CASE WHEN i.type = 'episode' THEN sh.tmdb_id ELSE i.tmdb_id END,
			COALESCE(CASE WHEN i.type = 'episode' THEN i.tmdb_id END, 0), COALESCE(i.season, 0), COALESCE(i.number, 0),
			st.view_count, st.view_offset, COALESCE(st.duration, 0), st.last_viewed_at, st.rating, st.rated_at
		FROM media_server_item_states st JOIN media_server_items i ON i.id = st.item_id
		JOIN libs ON libs.server_id = i.server_id AND libs.library_key = i.library_key
		LEFT JOIN media_server_items sh ON sh.id = i.show_item_id
		WHERE st.media_server_account_id = ?
			AND ((i.type IN ('movie', 'show') AND `+matchedItem+`)
				OR (i.type = 'episode' AND sh.match IN ('ids', 'found', 'search')))`, mediaServerAccountID, mediaServerAccountID)
	if err != nil {
		return fmt.Errorf("import states: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var typ string
		var tmdb int
		var episodeTMDB int64
		var season, number, count int
		var offset, duration int64
		var viewed, ratedAt sql.NullString
		var rating sql.NullFloat64
		if err := rows.Scan(&typ, &tmdb, &episodeTMDB, &season, &number, &count, &offset, &duration, &viewed, &rating, &ratedAt); err != nil {
			return err
		}
		var at time.Time
		if viewed.Valid {
			if at, err = parseTime(viewed.String); err != nil {
				return err
			}
		}
		key := TitleKey{Type: TitleTypeSeries, TMDBID: tmdb}
		if typ == "movie" {
			key.Type = TitleTypeMovie
		}
		f := factsOf(facts, key)
		if at.After(f.WatchedAt) {
			f.WatchedAt = at
		}
		switch typ {
		case "movie":
			f.Watched = f.Watched || count > 0
			if offset > 0 && count == 0 && duration > 0 && (!f.Started || offset > f.ViewOffset) {
				f.ViewOffset, f.Duration = offset, duration
			}
			f.Started = f.Started || (offset > 0 && count == 0)
		case "episode":
			e := f.episodeOf(season, number, episodeTMDB)
			e.Watched = e.Watched || count > 0
			e.Started = e.Started || (offset > 0 && count == 0)
			if at.After(e.LastAt) {
				e.LastAt = at
			}
		}
		if typ != "episode" && rating.Valid {
			var rat time.Time
			if ratedAt.Valid {
				if rat, err = parseTime(ratedAt.String); err != nil {
					return err
				}
			}
			if f.Rating == nil || rat.After(f.RatedAt) {
				v := rating.Float64
				f.Rating, f.RatedAt = &v, rat
			}
		}
	}
	return rows.Err()
}

// plexImportPlays reads the user's plays from the servers whose libraries
// the account reads into the facts: a play counts as watched also after
// Plex was told "unwatched" (nothing goes backwards).
func plexImportPlays(ctx context.Context, tx *sql.Tx, accountID, mediaServerAccountID int64, facts map[TitleKey]*PlexImportFacts) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT title_type, tmdb_id, COALESCE(season, 0), COALESCE(number, 0), COALESCE(episode_tmdb_id, 0), COUNT(*), MAX(watched_at)
		FROM watch_events WHERE account_id = ? AND tmdb_id IS NOT NULL
			AND server_id IN (SELECT DISTINCT server_id FROM (`+readLibrariesOf+`))
		GROUP BY 1, 2, 3, 4, 5`, accountID, mediaServerAccountID)
	if err != nil {
		return fmt.Errorf("import plays: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var typ, last string
		var tmdb, season, number, count int
		var episodeTMDB int64
		if err := rows.Scan(&typ, &tmdb, &season, &number, &episodeTMDB, &count, &last); err != nil {
			return err
		}
		at, err := parseTime(last)
		if err != nil {
			return err
		}
		f := factsOf(facts, TitleKey{Type: typ, TMDBID: tmdb})
		f.Plays += count
		if at.After(f.WatchedAt) {
			f.WatchedAt = at
		}
		if typ == TitleTypeSeries {
			if number == 0 {
				continue
			}
			e := f.episodeOf(season, number, episodeTMDB)
			e.Watched = true
			if at.After(e.LastAt) {
				e.LastAt = at
			}
		} else {
			f.Watched = true
		}
	}
	return rows.Err()
}

// PlexImportMissingTitles lists the matched movies and series of the
// libraries the account reads that the catalog lacks.
func (s *Store) PlexImportMissingTitles(ctx context.Context, mediaServerAccountID int64) ([]TitleKey, error) {
	rows, err := s.db.QueryContext(ctx, `
		WITH libs AS (`+readLibrariesOf+`)
		SELECT DISTINCT CASE i.type WHEN 'show' THEN 'series' ELSE 'movie' END, i.tmdb_id
		FROM libs JOIN media_server_items i ON i.server_id = libs.server_id AND i.library_key = libs.library_key
		WHERE i.type IN ('movie', 'show') AND i.tmdb_id IS NOT NULL AND `+matchedItem+`
			AND NOT EXISTS (SELECT 1 FROM titles t WHERE t.type = CASE i.type WHEN 'show' THEN 'series' ELSE 'movie' END AND t.tmdb_id = i.tmdb_id)
		ORDER BY 1, 2`, mediaServerAccountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TitleKey
	for rows.Next() {
		var k TitleKey
		if err := rows.Scan(&k.Type, &k.TMDBID); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// TitlesByIDs reads the titles with their texts, in no particular order.
func (s *Store) TitlesByIDs(ctx context.Context, ids []int64) ([]Title, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	args, marks := idArgs(ids)
	rows, err := s.db.QueryContext(ctx, `SELECT `+titleColumns+` FROM titles t WHERE t.id IN (`+marks+`)`, args...)
	if err != nil {
		return nil, err
	}
	var out []Title
	for rows.Next() {
		t, err := scanTitle(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, s.loadTexts(ctx, out)
}

// PlexImportChange is what the import does to one title of the user's
// library, as catalog worked it out.
type PlexImportChange struct {
	TitleID int64
	// Status: the entry's status (a title not in the library is added with
	// it); "" keeps the entry's.
	Status string
	// Episodes are the episodes to tick (a series).
	Episodes []int64
	// Rating, when not nil, is the rating to set (half points, 1 to 20).
	Rating *int
}

// PlexImportResult is what the import did.
type PlexImportResult struct {
	Added, Updated, Rated int
}

// ErrImportChanged: the library changed while the import was worked out
// (a title it adds is there now, or one it changes is gone); nothing was
// changed.
var ErrImportChanged = errors.New("store: the library changed meanwhile")

// ApplyPlexImport applies the import's changes in one transaction: episodes
// ticked, titles added or their status changed, ratings set. A status that
// allows no rating (Plan to watch) takes the rating away, as by hand. had
// tells which titles were in the library when the changes were worked out:
// when that changed meanwhile, nothing is applied (ErrImportChanged).
func (s *Store) ApplyPlexImport(ctx context.Context, accountID int64, changes []PlexImportChange, had map[int64]bool, now time.Time) (PlexImportResult, error) {
	var res PlexImportResult
	at := formatTime(now)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	// Write first, so the write lock is taken at once.
	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET id = id WHERE id = ?`, accountID); err != nil {
		return res, err
	}
	for _, c := range changes {
		var status string
		var rating sql.NullInt64
		err := tx.QueryRowContext(ctx, `SELECT status, rating FROM library_entries WHERE account_id = ? AND title_id = ?`,
			accountID, c.TitleID).Scan(&status, &rating)
		exists := err == nil
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return res, err
		}
		if exists != had[c.TitleID] {
			return PlexImportResult{}, ErrImportChanged
		}
		for _, id := range c.Episodes {
			// Only episodes of this series.
			if _, err := tx.ExecContext(ctx, `INSERT INTO episode_watches (account_id, episode_id, watched_at)
				SELECT ?, id, ? FROM episodes WHERE id = ? AND title_id = ?
				ON CONFLICT (account_id, episode_id) DO NOTHING`, accountID, at, id, c.TitleID); err != nil {
				return res, fmt.Errorf("tick episodes: %w", err)
			}
		}
		next := status
		if c.Status != "" {
			next = c.Status
		}
		var r any
		if rating.Valid {
			r = rating.Int64
		}
		if c.Rating != nil {
			r = *c.Rating
		}
		if !RatingAllowed(next) {
			r = nil
		}
		if !exists {
			if _, err := tx.ExecContext(ctx, `INSERT INTO library_entries (account_id, title_id, status, rating, added_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?)`, accountID, c.TitleID, next, r, at, at); err != nil {
				return res, err
			}
			if err := forgetRemoval(ctx, tx, accountID, c.TitleID); err != nil {
				return res, err
			}
			res.Added++
		} else {
			if _, err := tx.ExecContext(ctx, `UPDATE library_entries SET status = ?, rating = ?, updated_at = ?
				WHERE account_id = ? AND title_id = ?`, next, r, at, accountID, c.TitleID); err != nil {
				return res, err
			}
			if next != status || len(c.Episodes) > 0 {
				res.Updated++
			}
		}
		if c.Rating != nil && RatingAllowed(next) && (!rating.Valid || int(rating.Int64) != *c.Rating) {
			res.Rated++
		}
	}
	return res, tx.Commit()
}
