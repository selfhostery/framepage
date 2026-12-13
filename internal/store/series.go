package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// TitleTypeSeries is a TV series: a title with seasons and episodes.
const TitleTypeSeries = "series"

// SeriesInput is what a series import saves besides the title row (see
// Title.Series): the series' own facts and every season with its episodes.
type SeriesInput struct {
	Status       string // TMDB's: Returning Series, Ended, Canceled, …
	Kind         string // TMDB's type: Scripted, Miniseries, …
	LastAirDate  string
	NextAirDate  string // "" = no next episode known
	SeasonCount  int    // regular seasons
	EpisodeCount int    // regular episodes
	Networks     []string
	Seasons      []SeasonInput
}

// SeasonInput is one season of an import.
type SeasonInput struct {
	Number       int // 0 = Specials
	TMDBID       int
	AirDate      string
	EpisodeCount int
	VoteAverage  *float64
	Texts        map[string]SeasonText // by language
	Episodes     []EpisodeInput
	Credits      []CreditInput // the season's cast and crew, with their episode counts
}

// SeasonText is what differs by language for a season.
type SeasonText struct {
	Name, Overview, PosterPath string
}

// EpisodeInput is one episode of an import.
type EpisodeInput struct {
	Number      int
	TMDBID      int
	AirDate     string
	Runtime     *int
	StillPath   string
	VoteAverage *float64
	VoteCount   *int
	Kind        string
	Texts       map[string]EpisodeText // by language
	Credits     []CreditInput          // the guest stars (job GuestJob) and the crew
}

// EpisodeText is what differs by language for an episode; Name is "" when
// TMDB has none in that language.
type EpisodeText struct {
	Name, Overview string
}

// SeriesInfo is a stored series' own facts.
type SeriesInfo struct {
	Status, Kind              string
	LastAirDate, NextAirDate  string
	SeasonCount, EpisodeCount int
	Networks                  []string
}

// Season is a stored season, with every language's texts.
type Season struct {
	Number       int
	AirDate      string
	EpisodeCount int
	VoteAverage  *float64
	Texts        map[string]SeasonText
}

// Episode is a stored episode, with every language's texts.
type Episode struct {
	ID           int64
	SeasonNumber int
	Number       int
	AirDate      string
	Runtime      *int
	StillPath    string
	VoteAverage  *float64
	VoteCount    *int
	Kind         string
	Texts        map[string]EpisodeText
}

// saveSeries writes a series' facts, seasons and episodes with their credits
// inside an import's transaction. Seasons and episodes TMDB no longer lists
// are deleted; an episode that is still there keeps its row (matched by its
// TMDB id), even if it moved to another number or season.
func saveSeries(ctx context.Context, tx *sql.Tx, titleID int64, in SeriesInput, now time.Time, people importedPeople) error {
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO series (title_id, status, kind, last_air_date, next_air_date, season_count, episode_count, networks)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (title_id) DO UPDATE SET status = excluded.status, kind = excluded.kind,
			last_air_date = excluded.last_air_date, next_air_date = excluded.next_air_date,
			season_count = excluded.season_count, episode_count = excluded.episode_count, networks = excluded.networks`,
		titleID, in.Status, in.Kind, in.LastAirDate, in.NextAirDate, in.SeasonCount, in.EpisodeCount, jsonList(in.Networks)); err != nil {
		return fmt.Errorf("save series: %w", err)
	}

	// The credits of seasons and episodes are replaced as a whole.
	if _, err := tx.ExecContext(ctx, `DELETE FROM credits WHERE title_id = ? AND (season_id IS NOT NULL OR episode_id IS NOT NULL)`, titleID); err != nil {
		return fmt.Errorf("delete season credits: %w", err)
	}
	// Seasons: replaced as a whole (only their own credits link to them).
	if _, err := tx.ExecContext(ctx, `DELETE FROM seasons WHERE title_id = ?`, titleID); err != nil {
		return fmt.Errorf("delete seasons: %w", err)
	}
	// Episodes: first those TMDB dropped, then the numbers of the rest are moved
	// out of the way (negative), so an upsert that renumbers never meets an old
	// number still held by another episode.
	keep := []any{titleID}
	marks := ""
	for _, s := range in.Seasons {
		for _, e := range s.Episodes {
			keep = append(keep, e.TMDBID)
			if marks != "" {
				marks += ","
			}
			marks += "?"
		}
	}
	dropped := `episodes WHERE title_id = ?`
	if marks != "" {
		dropped += ` AND tmdb_id NOT IN (` + marks + `)`
	}
	// The watched marks on them go too (ON DELETE CASCADE): said in the log,
	// since a user loses them. TMDB keeps an episode's id when it renumbers
	// it, so only episodes really removed take marks with them.
	var gone, watches int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM((SELECT COUNT(*) FROM episode_watches w WHERE w.episode_id = episodes.id)), 0)
		FROM `+dropped, keep...).Scan(&gone, &watches); err != nil {
		return fmt.Errorf("count dropped episodes: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM `+dropped, keep...); err != nil {
		return fmt.Errorf("delete episodes: %w", err)
	}
	if watches > 0 {
		slog.Warn("episodes TMDB no longer has were deleted with their watched marks",
			"titleId", titleID, "episodes", gone, "watchedMarks", watches)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE episodes SET number = -number - 1 WHERE title_id = ?`, titleID); err != nil {
		return fmt.Errorf("move episodes: %w", err)
	}

	for _, s := range in.Seasons {
		var seasonID int64
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO seasons (title_id, number, tmdb_id, air_date, episode_count, vote_average) VALUES (?, ?, ?, ?, ?, ?)
			RETURNING id`, titleID, s.Number, s.TMDBID, s.AirDate, s.EpisodeCount, s.VoteAverage).Scan(&seasonID); err != nil {
			return fmt.Errorf("insert season: %w", err)
		}
		for lang, t := range s.Texts {
			if _, err := tx.ExecContext(ctx, `INSERT INTO season_texts (season_id, lang, name, overview, poster_path) VALUES (?, ?, ?, ?, ?)`,
				seasonID, lang, t.Name, t.Overview, t.PosterPath); err != nil {
				return fmt.Errorf("insert season text: %w", err)
			}
		}
		if err := insertCredits(ctx, tx, titleID, &seasonID, nil, s.Credits, now, people); err != nil {
			return err
		}
		for _, e := range s.Episodes {
			var epID int64
			if err := tx.QueryRowContext(ctx, `
				INSERT INTO episodes (title_id, season_number, number, tmdb_id, air_date, runtime, still_path, vote_average, vote_count, kind)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT (tmdb_id) DO UPDATE SET title_id = excluded.title_id, season_number = excluded.season_number,
					number = excluded.number, air_date = excluded.air_date, runtime = excluded.runtime,
					still_path = excluded.still_path, vote_average = excluded.vote_average,
					vote_count = excluded.vote_count, kind = excluded.kind
				RETURNING id`, titleID, s.Number, e.Number, e.TMDBID, e.AirDate, e.Runtime, e.StillPath,
				e.VoteAverage, e.VoteCount, e.Kind).Scan(&epID); err != nil {
				return fmt.Errorf("upsert episode: %w", err)
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM episode_texts WHERE episode_id = ?`, epID); err != nil {
				return err
			}
			for lang, t := range e.Texts {
				if _, err := tx.ExecContext(ctx, `INSERT INTO episode_texts (episode_id, lang, name, overview) VALUES (?, ?, ?, ?)`,
					epID, lang, t.Name, t.Overview); err != nil {
					return fmt.Errorf("insert episode text: %w", err)
				}
			}
			if err := insertCredits(ctx, tx, titleID, nil, &epID, e.Credits, now, people); err != nil {
				return err
			}
		}
	}
	return nil
}

// SeriesInfoOf returns a series' own facts; ErrNotFound when the title is no
// series (or not in the catalog).
func (s *Store) SeriesInfoOf(ctx context.Context, titleID int64) (SeriesInfo, error) {
	infos, err := s.SeriesInfosOf(ctx, []int64{titleID})
	if err != nil {
		return SeriesInfo{}, err
	}
	in, ok := infos[titleID]
	if !ok {
		return SeriesInfo{}, ErrNotFound
	}
	return in, nil
}

// SeriesInfosOf returns the own facts of the given series in one query, by
// title id; titles that are no series are left out.
func (s *Store) SeriesInfosOf(ctx context.Context, titleIDs []int64) (map[int64]SeriesInfo, error) {
	out := map[int64]SeriesInfo{}
	if len(titleIDs) == 0 {
		return out, nil
	}
	args, marks := idArgs(titleIDs)
	rows, err := s.db.QueryContext(ctx, `
		SELECT title_id, status, kind, last_air_date, next_air_date, season_count, episode_count, networks
		FROM series WHERE title_id IN (`+marks+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("series infos: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var in SeriesInfo
		var networks string
		if err := rows.Scan(&id, &in.Status, &in.Kind, &in.LastAirDate, &in.NextAirDate,
			&in.SeasonCount, &in.EpisodeCount, &networks); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(networks), &in.Networks); err != nil {
			return nil, fmt.Errorf("series %d networks: %w", id, err)
		}
		out[id] = in
	}
	return out, rows.Err()
}

// SeasonsOf returns a series' seasons in number order (Specials, season 0,
// first), with their texts.
func (s *Store) SeasonsOf(ctx context.Context, titleID int64) ([]Season, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT s.number, s.air_date, s.episode_count, s.vote_average, t.lang, t.name, t.overview, t.poster_path
		FROM seasons s LEFT JOIN season_texts t ON t.season_id = s.id
		WHERE s.title_id = ? ORDER BY s.number, t.lang`, titleID)
	if err != nil {
		return nil, fmt.Errorf("seasons: %w", err)
	}
	defer rows.Close()
	out := []Season{}
	for rows.Next() {
		var se Season
		var avg sql.NullFloat64
		var lang, name, overview, poster sql.NullString
		if err := rows.Scan(&se.Number, &se.AirDate, &se.EpisodeCount, &avg, &lang, &name, &overview, &poster); err != nil {
			return nil, err
		}
		if n := len(out); n == 0 || out[n-1].Number != se.Number {
			if avg.Valid {
				v := avg.Float64
				se.VoteAverage = &v
			}
			se.Texts = map[string]SeasonText{}
			out = append(out, se)
		}
		if lang.Valid {
			out[len(out)-1].Texts[lang.String] = SeasonText{Name: name.String, Overview: overview.String, PosterPath: poster.String}
		}
	}
	return out, rows.Err()
}

// EpisodesOf returns the episodes of one season of a series in number order,
// with their texts; an empty list when the season has none.
func (s *Store) EpisodesOf(ctx context.Context, titleID int64, season int) ([]Episode, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT e.id, e.season_number, e.number, e.air_date, e.runtime, e.still_path, e.vote_average, e.vote_count, e.kind,
			t.lang, t.name, t.overview
		FROM episodes e LEFT JOIN episode_texts t ON t.episode_id = e.id
		WHERE e.title_id = ? AND e.season_number = ? ORDER BY e.number, t.lang`, titleID, season)
	if err != nil {
		return nil, fmt.Errorf("episodes: %w", err)
	}
	return scanEpisodes(rows)
}

// scanEpisodes reads episode rows joined with their texts, one row per
// language, an episode's rows together.
func scanEpisodes(rows *sql.Rows) ([]Episode, error) {
	defer rows.Close()
	out := []Episode{}
	for rows.Next() {
		var e Episode
		var runtime, votes sql.NullInt64
		var avg sql.NullFloat64
		var lang, name, overview sql.NullString
		if err := rows.Scan(&e.ID, &e.SeasonNumber, &e.Number, &e.AirDate, &runtime, &e.StillPath, &avg, &votes, &e.Kind,
			&lang, &name, &overview); err != nil {
			return nil, err
		}
		if n := len(out); n == 0 || out[n-1].ID != e.ID {
			if runtime.Valid {
				v := int(runtime.Int64)
				e.Runtime = &v
			}
			if avg.Valid {
				v := avg.Float64
				e.VoteAverage = &v
			}
			if votes.Valid {
				v := int(votes.Int64)
				e.VoteCount = &v
			}
			e.Texts = map[string]EpisodeText{}
			out = append(out, e)
		}
		if lang.Valid {
			out[len(out)-1].Texts[lang.String] = EpisodeText{Name: name.String, Overview: overview.String}
		}
	}
	return out, rows.Err()
}

// EpisodeRef is an episode by its numbers, without texts: what progress needs.
type EpisodeRef struct {
	ID           int64
	SeasonNumber int
	Number       int
	AirDate      string // "" = not known yet
	TMDBID       int64  // TMDB's id of the episode
}

// EpisodeRefsOf returns the episodes of the given series, each series' in
// season and number order.
func (s *Store) EpisodeRefsOf(ctx context.Context, titleIDs []int64) (map[int64][]EpisodeRef, error) {
	out := map[int64][]EpisodeRef{}
	if len(titleIDs) == 0 {
		return out, nil
	}
	args, marks := idArgs(titleIDs)
	rows, err := s.db.QueryContext(ctx, `
		SELECT title_id, id, season_number, number, air_date, tmdb_id FROM episodes
		WHERE title_id IN (`+marks+`) ORDER BY title_id, season_number, number`, args...)
	if err != nil {
		return nil, fmt.Errorf("episode refs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var titleID int64
		var e EpisodeRef
		if err := rows.Scan(&titleID, &e.ID, &e.SeasonNumber, &e.Number, &e.AirDate, &e.TMDBID); err != nil {
			return nil, err
		}
		out[titleID] = append(out[titleID], e)
	}
	return out, rows.Err()
}

// EpisodesByID loads episodes with their texts, in no particular order.
func (s *Store) EpisodesByID(ctx context.Context, ids []int64) ([]Episode, error) {
	if len(ids) == 0 {
		return []Episode{}, nil
	}
	args, marks := idArgs(ids)
	rows, err := s.db.QueryContext(ctx, `
		SELECT e.id, e.season_number, e.number, e.air_date, e.runtime, e.still_path, e.vote_average, e.vote_count, e.kind,
			t.lang, t.name, t.overview
		FROM episodes e LEFT JOIN episode_texts t ON t.episode_id = e.id
		WHERE e.id IN (`+marks+`) ORDER BY e.id, t.lang`, args...)
	if err != nil {
		return nil, fmt.Errorf("episodes by id: %w", err)
	}
	return scanEpisodes(rows)
}

// WatchedOf returns, for the given series, the user's watched episodes and
// when they were marked: series → episode id → time.
func (s *Store) WatchedOf(ctx context.Context, accountID int64, titleIDs []int64) (map[int64]map[int64]time.Time, error) {
	out := map[int64]map[int64]time.Time{}
	if len(titleIDs) == 0 {
		return out, nil
	}
	args, marks := idArgs(titleIDs)
	rows, err := s.db.QueryContext(ctx, `
		SELECT e.title_id, w.episode_id, w.watched_at FROM episode_watches w JOIN episodes e ON e.id = w.episode_id
		WHERE w.account_id = ? AND e.title_id IN (`+marks+`)`, append([]any{accountID}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("watched: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var titleID, episodeID int64
		var at string
		if err := rows.Scan(&titleID, &episodeID, &at); err != nil {
			return nil, err
		}
		t, err := parseTime(at)
		if err != nil {
			return nil, err
		}
		if out[titleID] == nil {
			out[titleID] = map[int64]time.Time{}
		}
		out[titleID][episodeID] = t
	}
	return out, rows.Err()
}

// SetWatched marks the episodes as watched by the user (an episode already
// marked keeps its time) or removes the marks, in one transaction.
func (s *Store) SetWatched(ctx context.Context, accountID int64, episodeIDs []int64, watched bool, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range episodeIDs {
		if watched {
			_, err = tx.ExecContext(ctx, `INSERT INTO episode_watches (account_id, episode_id, watched_at) VALUES (?, ?, ?)
				ON CONFLICT (account_id, episode_id) DO NOTHING`, accountID, id, formatTime(now))
		} else {
			_, err = tx.ExecContext(ctx, `DELETE FROM episode_watches WHERE account_id = ? AND episode_id = ?`, accountID, id)
		}
		if err != nil {
			return fmt.Errorf("set watched: %w", err)
		}
	}
	return tx.Commit()
}

func idArgs(ids []int64) ([]any, string) {
	args := make([]any, len(ids))
	marks := make([]string, len(ids))
	for i, id := range ids {
		args[i] = id
		marks[i] = "?"
	}
	return args, strings.Join(marks, ",")
}

// MarkWatched marks episodes as watched by the user and moves their entry for
// the series in the same transaction, so the marks and the status never part
// (and a status saved meanwhile by another request is read, not overwritten):
//   - no entry: the series is added as watching;
//   - planning, paused or dropped: it becomes watching.
//
// It never makes the entry completed: the last episode of a finished series
// only offers it to the user (docs/tv-series.md).
//
// An episode already marked keeps its time.
func (s *Store) MarkWatched(ctx context.Context, accountID, titleID int64, episodeIDs []int64, now time.Time) (LibraryEntry, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return LibraryEntry{}, err
	}
	defer tx.Rollback()
	// The writes come first, so the transaction holds the write lock before it
	// reads the entry (see upsertTitle).
	for _, id := range episodeIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO episode_watches (account_id, episode_id, watched_at) VALUES (?, ?, ?)
			ON CONFLICT (account_id, episode_id) DO NOTHING`, accountID, id, formatTime(now)); err != nil {
			return LibraryEntry{}, fmt.Errorf("mark watched: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO library_entries (account_id, title_id, status, added_at, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (account_id, title_id) DO NOTHING`, accountID, titleID, StatusWatching, formatTime(now), formatTime(now)); err != nil {
		return LibraryEntry{}, fmt.Errorf("add watching: %w", err)
	}
	if err := forgetRemoval(ctx, tx, accountID, titleID); err != nil {
		return LibraryEntry{}, err
	}
	var status string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM library_entries WHERE account_id = ? AND title_id = ?`, accountID, titleID).Scan(&status); err != nil {
		return LibraryEntry{}, err
	}
	next := status
	if status == StatusPlanning || status == StatusPaused || status == StatusDropped {
		next = StatusWatching
	}
	if next != status {
		if _, err := tx.ExecContext(ctx, `UPDATE library_entries SET status = ?, updated_at = ? WHERE account_id = ? AND title_id = ?`,
			next, formatTime(now), accountID, titleID); err != nil {
			return LibraryEntry{}, fmt.Errorf("update status: %w", err)
		}
	}
	// The entry as this transaction left it: read before the commit, so a
	// removal right after can't turn saved marks into an error.
	e, err := scanLibraryEntry(tx.QueryRowContext(ctx, `SELECT `+entryColumns+` FROM library_entries e WHERE e.account_id = ? AND e.title_id = ?`, accountID, titleID))
	if err != nil {
		return LibraryEntry{}, err
	}
	if err := tx.Commit(); err != nil {
		return LibraryEntry{}, err
	}
	return e, nil
}
