package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

// Suggestions (docs/media-servers.md, "Sync rules"): what Plex would change
// in a user's library waits in media_suggestions for the user's decision. The
// poll marks the states with something new (media_server_item_states.library_event_at
// and rating_event_at); internal/catalog turns them into suggestions by the
// rules and applies the ones the user accepts. Nothing here decides what is
// suggested.

// Kinds of suggestions.
const (
	SuggestLibrary = "library" // add the title, add it again or change its status, with the episodes to tick
	SuggestRating  = "rating"  // copy, change or remove the rating
)

// States of a suggestion.
const (
	SuggestionOpen     = "open"
	SuggestionAccepted = "accepted"
	SuggestionDeclined = "declined"
)

// TitleKey is a title by its type and TMDB id (it need not be in the
// catalog).
type TitleKey struct {
	Type   string
	TMDBID int
}

// PendingSuggestTitles lists the titles the user's usable accounts have
// something new for, whose items are matched (an episode by its series).
func (s *Store) PendingSuggestTitles(ctx context.Context, accountID int64) ([]TitleKey, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT CASE WHEN i.type = 'movie' THEN 'movie' ELSE 'series' END,
			CASE WHEN i.type = 'episode' THEN sh.tmdb_id ELSE i.tmdb_id END
		FROM media_server_item_states st JOIN media_server_accounts a ON a.id = st.media_server_account_id JOIN accounts u ON u.id = a.account_id
		JOIN media_server_items i ON i.id = st.item_id LEFT JOIN media_server_items sh ON sh.id = i.show_item_id
		WHERE a.account_id = ? AND (st.library_event_at IS NOT NULL OR st.rating_event_at IS NOT NULL) AND `+mediaServerAccountUsable+`
			AND CASE WHEN i.type = 'episode' THEN sh.match ELSE i.match END IN ('ids', 'found', 'search')
			AND CASE WHEN i.type = 'episode' THEN sh.tmdb_id ELSE i.tmdb_id END IS NOT NULL
		ORDER BY 1, 2`, accountID)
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

// AccountsWithPendingSuggestions lists the accounts (not blocked, with a usable
// account) that have something new waiting to become suggestions.
func (s *Store) AccountsWithPendingSuggestions(ctx context.Context) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT a.account_id FROM media_server_item_states st JOIN media_server_accounts a ON a.id = st.media_server_account_id JOIN accounts u ON u.id = a.account_id
		WHERE (st.library_event_at IS NOT NULL OR st.rating_event_at IS NOT NULL) AND `+mediaServerAccountUsable+` ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// PlexEpisode is an episode the user watched or started on a media server.
type PlexEpisode struct {
	TMDBID         int64 // TMDB's id of the episode; 0 when the server gave none
	Season, Number int
	Watched        bool // counted as watched (a play, or marked) at least once
	Started        bool // a play in progress, never finished
	LastAt         time.Time
	ServerID       int64
}

// suggestFlag is the new events of one state, as read.
type suggestFlag struct {
	account, item   int64
	library, rating sql.NullString
}

// PlexTitleFacts is what the user's media servers say about a title, as the
// rules of the suggestions need it.
type PlexTitleFacts struct {
	// A movie: watched (a play or a mark, in the state or the history) and
	// started (a play in progress).
	Watched, Started bool
	// A series: its episodes watched or started.
	Episodes []PlexEpisode
	// The newest play, start or mark, and its server (0 when unknown).
	EventAt  time.Time
	ServerID int64
	// Something new for the library or for the rating waits (the newest
	// rating event's time; zero when none).
	LibraryPending bool
	RatingPending  time.Time
	// The rating shown (the newest over all servers) and its server.
	Rating         *ServerRating
	RatingServerID int64

	flags []suggestFlag
}

// PlexTitleFacts reads what the user's usable accounts did with a title (by
// its type and TMDB id) on their servers, from the local database.
func (s *Store) PlexTitleFacts(ctx context.Context, accountID int64, titleType string, tmdbID int) (PlexTitleFacts, error) {
	var f PlexTitleFacts
	var from string
	var args []any
	if titleType == TitleTypeSeries {
		from = `media_server_items i LEFT JOIN media_server_items sh ON sh.id = i.show_item_id
			WHERE ((i.type = 'episode' AND sh.type = 'show' AND sh.tmdb_id = ? AND sh.match IN ('ids', 'found', 'search'))
				OR (i.type = 'show' AND i.tmdb_id = ? AND ` + matchedItem + `))`
		args = []any{tmdbID, tmdbID}
	} else {
		from = `media_server_items i WHERE i.type = 'movie' AND i.tmdb_id = ? AND ` + matchedItem
		args = []any{tmdbID}
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT st.media_server_account_id, st.item_id, i.type, COALESCE(i.tmdb_id, 0), COALESCE(i.season, 0), COALESCE(i.number, 0), i.server_id,
			st.view_count, st.view_offset, st.last_viewed_at, st.library_event_at, st.rating_event_at
		FROM media_server_item_states st JOIN media_server_accounts a ON a.id = st.media_server_account_id JOIN accounts u ON u.id = a.account_id
		JOIN (SELECT i.* FROM `+from+`) i ON i.id = st.item_id
		WHERE a.account_id = ? AND `+mediaServerAccountUsable+`
		ORDER BY st.item_id, st.media_server_account_id`, append(args, accountID)...)
	if err != nil {
		return f, err
	}
	defer rows.Close()
	episodes := map[[2]int]*PlexEpisode{}
	var order [][2]int
	episodeOf := func(season, number int, tmdb int64) *PlexEpisode {
		k := [2]int{season, number}
		e, ok := episodes[k]
		if !ok {
			e = &PlexEpisode{Season: season, Number: number}
			episodes[k] = e
			order = append(order, k)
		}
		if e.TMDBID == 0 {
			e.TMDBID = tmdb
		}
		return e
	}
	seen := func(at time.Time, server int64) {
		if at.After(f.EventAt) {
			f.EventAt, f.ServerID = at, server
		}
	}
	for rows.Next() {
		var fl suggestFlag
		var typ string
		var tmdb int64
		var season, number int
		var server int64
		var count int
		var offset int64
		var viewed sql.NullString
		if err := rows.Scan(&fl.account, &fl.item, &typ, &tmdb, &season, &number, &server, &count, &offset, &viewed, &fl.library, &fl.rating); err != nil {
			return f, err
		}
		if fl.library.Valid || fl.rating.Valid {
			f.flags = append(f.flags, fl)
		}
		if fl.library.Valid {
			f.LibraryPending = true
		}
		if fl.rating.Valid {
			at, err := parseTime(fl.rating.String)
			if err != nil {
				return f, err
			}
			if at.After(f.RatingPending) {
				f.RatingPending = at
			}
		}
		var at time.Time
		if viewed.Valid {
			if at, err = parseTime(viewed.String); err != nil {
				return f, err
			}
		}
		switch typ {
		case "movie":
			f.Watched = f.Watched || count > 0
			f.Started = f.Started || (offset > 0 && count == 0)
			seen(at, server)
		case "episode":
			e := episodeOf(season, number, tmdb)
			e.Watched = e.Watched || count > 0
			e.Started = e.Started || (offset > 0 && count == 0)
			if at.After(e.LastAt) {
				e.LastAt, e.ServerID = at, server
			}
			seen(at, server)
		}
	}
	if err := rows.Err(); err != nil {
		return f, err
	}
	rows.Close()

	// The history keeps plays after Plex was told "unwatched": they still
	// count (nothing goes backwards).
	plays, err := s.db.QueryContext(ctx, `
		SELECT COALESCE(season, 0), COALESCE(number, 0), COALESCE(episode_tmdb_id, 0), MAX(watched_at), COALESCE(server_id, 0)
		FROM watch_events WHERE account_id = ? AND title_type = ? AND tmdb_id = ?
		GROUP BY 1, 2, 3`, accountID, titleType, tmdbID)
	if err != nil {
		return f, err
	}
	defer plays.Close()
	for plays.Next() {
		var season, number int
		var tmdb, server int64
		var last string
		if err := plays.Scan(&season, &number, &tmdb, &last, &server); err != nil {
			return f, err
		}
		at, err := parseTime(last)
		if err != nil {
			return f, err
		}
		if titleType == TitleTypeSeries {
			if number == 0 {
				continue
			}
			e := episodeOf(season, number, tmdb)
			e.Watched = true
			if at.After(e.LastAt) {
				e.LastAt, e.ServerID = at, server
			}
		} else {
			f.Watched = true
		}
		seen(at, server)
	}
	if err := plays.Err(); err != nil {
		return f, err
	}
	for _, k := range order {
		e := *episodes[k]
		if e.Watched {
			e.Started = false
		}
		f.Episodes = append(f.Episodes, e)
	}
	if f.Watched {
		f.Started = false
	}
	f.Rating, f.RatingServerID, err = s.shownServerRating(ctx, accountID, titleType, tmdbID)
	return f, err
}

// ClearSuggestEvents forgets the new events read with the facts (the library's,
// the rating's or both) once the title's suggestions are made. An event
// that came after the facts were read stays.
func (s *Store) ClearSuggestEvents(ctx context.Context, f PlexTitleFacts, library, rating bool) error {
	if len(f.flags) == 0 || (!library && !rating) {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, fl := range f.flags {
		if library && fl.library.Valid {
			if _, err := tx.ExecContext(ctx, `UPDATE media_server_item_states SET library_event_at = NULL
				WHERE media_server_account_id = ? AND item_id = ? AND library_event_at = ?`, fl.account, fl.item, fl.library.String); err != nil {
				return err
			}
		}
		if rating && fl.rating.Valid {
			if _, err := tx.ExecContext(ctx, `UPDATE media_server_item_states SET rating_event_at = NULL
				WHERE media_server_account_id = ? AND item_id = ? AND rating_event_at = ?`, fl.account, fl.item, fl.rating.String); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// Suggestion is one change Plex suggests for one title.
type Suggestion struct {
	ID, AccountID, TitleID int64
	Kind                   string
	// The proposal. library: the status the title gets and the episodes to
	// tick; rating: the rating in half points (1 to 20), nil to remove it.
	Status   string
	Episodes []int64
	Rating   *int

	ServerID   int64  // 0 when unknown or gone
	ServerName string // "" then
	EventAt    time.Time
	Version    int
	State      string
	DecidedAt  time.Time
}

type libraryProposal struct {
	Status   string  `json:"status"`
	Episodes []int64 `json:"episodes"`
}

type ratingProposal struct {
	Rating *int `json:"rating"`
}

func (sg Suggestion) proposalJSON() (string, error) {
	var b []byte
	var err error
	if sg.Kind == SuggestRating {
		b, err = json.Marshal(ratingProposal{Rating: sg.Rating})
	} else {
		eps := sg.Episodes
		if eps == nil {
			eps = []int64{}
		}
		b, err = json.Marshal(libraryProposal{Status: sg.Status, Episodes: eps})
	}
	return string(b), err
}

// sameProposal reports whether two suggestions of one kind propose the same.
func sameProposal(a, b Suggestion) bool {
	if a.Kind == SuggestRating {
		return (a.Rating == nil) == (b.Rating == nil) && (a.Rating == nil || *a.Rating == *b.Rating)
	}
	return a.Status == b.Status && slices.Equal(a.Episodes, b.Episodes)
}

const suggestionColumns = `g.id, g.account_id, g.title_id, g.kind, g.proposal, COALESCE(g.server_id, 0), COALESCE(sv.name, ''),
	g.event_at, g.version, g.state, g.decided_at`

const suggestionFrom = `media_suggestions g LEFT JOIN media_servers sv ON sv.id = g.server_id`

// scanSuggestion reads suggestionColumns, then into extra the columns after them.
func scanSuggestion(row interface{ Scan(...any) error }, extra ...any) (Suggestion, error) {
	var sg Suggestion
	var proposal, eventAt string
	var decided sql.NullString
	dest := append([]any{&sg.ID, &sg.AccountID, &sg.TitleID, &sg.Kind, &proposal, &sg.ServerID, &sg.ServerName,
		&eventAt, &sg.Version, &sg.State, &decided}, extra...)
	if err := row.Scan(dest...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return sg, ErrNotFound
		}
		return sg, err
	}
	var err error
	if sg.EventAt, err = parseTime(eventAt); err != nil {
		return sg, err
	}
	if decided.Valid {
		if sg.DecidedAt, err = parseTime(decided.String); err != nil {
			return sg, err
		}
	}
	if sg.Kind == SuggestRating {
		var p ratingProposal
		if err := json.Unmarshal([]byte(proposal), &p); err != nil {
			return sg, fmt.Errorf("suggestion %d: %w", sg.ID, err)
		}
		sg.Rating = p.Rating
	} else {
		var p libraryProposal
		if err := json.Unmarshal([]byte(proposal), &p); err != nil {
			return sg, fmt.Errorf("suggestion %d: %w", sg.ID, err)
		}
		sg.Status, sg.Episodes = p.Status, p.Episodes
	}
	return sg, nil
}

// OpenSuggestions lists the user's open suggestions for a title, the library's
// first.
func (s *Store) OpenSuggestions(ctx context.Context, accountID, titleID int64) ([]Suggestion, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+suggestionColumns+` FROM `+suggestionFrom+`
		WHERE g.account_id = ? AND g.title_id = ? AND g.state = 'open' ORDER BY g.kind`, accountID, titleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Suggestion
	for rows.Next() {
		sg, err := scanSuggestion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sg)
	}
	return out, rows.Err()
}

// SuggestionWrite is what the rules made of a title for one kind: a
// proposal, or none (Proposal nil).
type SuggestionWrite struct {
	AccountID, TitleID int64
	Kind               string
	Proposal           *Suggestion // Status/Episodes or Rating; nil: nothing to suggest
	EventAt            time.Time
	ServerID           int64
	// Create allows a new open row; without it only an open row is
	// updated or deleted.
	Create bool
	// Allow decides, given the newest decided suggestion of the kind (nil
	// when none), whether the proposal may open a new row: the rule that a
	// declined suggestion comes back only with something new.
	Allow func(lastDecided *Suggestion) bool
}

// SaveSuggestion stores what the rules made, in one transaction: an open row
// is updated (its version grows when the proposal changes) or deleted when
// there is nothing to suggest any more; a new one is opened only when Create
// is set and Allow agrees. It answers whether anything changed.
func (s *Store) SaveSuggestion(ctx context.Context, w SuggestionWrite, now time.Time) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	// A no-op write first takes the write lock.
	if _, err := tx.ExecContext(ctx, `UPDATE media_suggestions SET version = version
		WHERE account_id = ? AND title_id = ? AND kind = ? AND state = 'open'`, w.AccountID, w.TitleID, w.Kind); err != nil {
		return false, err
	}
	open, err := scanSuggestion(tx.QueryRowContext(ctx, `SELECT `+suggestionColumns+` FROM `+suggestionFrom+`
		WHERE g.account_id = ? AND g.title_id = ? AND g.kind = ? AND g.state = 'open'`, w.AccountID, w.TitleID, w.Kind))
	hasOpen := err == nil
	if err != nil && !errors.Is(err, ErrNotFound) {
		return false, err
	}
	var server any
	if w.ServerID != 0 {
		server = w.ServerID
	}
	switch {
	case w.Proposal == nil:
		// An open row made from a newer event than this write saw stays (a
		// poll saved it meanwhile).
		if !hasOpen || open.EventAt.After(w.EventAt) {
			return false, nil
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM media_suggestions WHERE id = ?`, open.ID); err != nil {
			return false, err
		}
	case hasOpen:
		p := *w.Proposal
		p.Kind = w.Kind
		same := sameProposal(open, p)
		if same && !w.EventAt.After(open.EventAt) {
			return false, nil
		}
		proposal, err := p.proposalJSON()
		if err != nil {
			return false, err
		}
		eventAt := open.EventAt
		if w.EventAt.After(eventAt) {
			eventAt = w.EventAt
		}
		bump := 1
		if same {
			bump = 0
		}
		if _, err := tx.ExecContext(ctx, `UPDATE media_suggestions SET proposal = ?, event_at = ?, server_id = COALESCE(?, server_id),
			version = version + ?, updated_at = ? WHERE id = ?`,
			proposal, formatTime(eventAt), server, bump, formatTime(now), open.ID); err != nil {
			return false, err
		}
	default:
		if !w.Create {
			return false, nil
		}
		last, err := scanSuggestion(tx.QueryRowContext(ctx, `SELECT `+suggestionColumns+` FROM `+suggestionFrom+`
			WHERE g.account_id = ? AND g.title_id = ? AND g.kind = ? AND g.state <> 'open'
			ORDER BY g.event_at DESC, g.id DESC LIMIT 1`, w.AccountID, w.TitleID, w.Kind))
		var lastDecided *Suggestion
		switch {
		case err == nil:
			lastDecided = &last
		case !errors.Is(err, ErrNotFound):
			return false, err
		}
		if w.Allow != nil && !w.Allow(lastDecided) {
			return false, nil
		}
		// A removal saved while the proposal was made: only a newer event brings the title back.
		if w.Kind == SuggestLibrary {
			var newer bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM library_removals WHERE account_id = ? AND title_id = ? AND removed_at >= ?)`,
				w.AccountID, w.TitleID, formatTime(w.EventAt)).Scan(&newer); err != nil {
				return false, err
			}
			if newer {
				return false, nil
			}
		}
		p := *w.Proposal
		p.Kind = w.Kind
		proposal, err := p.proposalJSON()
		if err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO media_suggestions (account_id, title_id, kind, proposal, server_id, event_at, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			w.AccountID, w.TitleID, w.Kind, proposal, server, formatTime(w.EventAt), formatTime(now), formatTime(now)); err != nil {
			return false, err
		}
	}
	return true, tx.Commit()
}

// SuggestionRef names a suggestion as the user saw it.
type SuggestionRef struct {
	ID      int64
	Version int
}

// Why a suggestion was not applied.
const (
	SkipChanged    = "changed"     // it changed, was decided or is gone since the user saw it (or isn't theirs)
	SkipNotAllowed = "not_allowed" // a rating the library doesn't allow now (no entry, or Plan to watch)
)

// SkippedSuggestion is a suggestion that was left as it was.
type SkippedSuggestion struct {
	ID     int64
	Reason string
}

// ApplyResult is what applying the user's answers did.
type ApplyResult struct {
	Added, Changed, Rated, Declined int
	Skipped                         []SkippedSuggestion
	// Titles are the titles whose library or suggestions changed.
	Titles []int64
}

// SuggestionAnswers are the user's answers to suggestions.
type SuggestionAnswers struct {
	Accept, Decline []SuggestionRef
	// DeclineRest declines every other open suggestion the user was shown:
	// opened at or before AsOf and not changed since (the sync screen's
	// "Decline all", and Sync on the first connection).
	DeclineRest bool
	AsOf        time.Time
	// Types are the user's library types: a suggestion of another type is
	// neither accepted nor declined (SkipChanged), nor counted as open for
	// the first connection's notification. nil: every type.
	Types []string
}

// ApplySuggestions applies the user's answers in one transaction: the
// accepted suggestions change the library exactly as they propose (the library's
// first, then the ratings, so a rating can come with the status that
// allows it), the declined ones are closed. A suggestion that is not the
// user's own, not open, or of another version than the one the user saw is
// left as it is and listed (SkipChanged); so is a rating the library doesn't
// allow (SkipNotAllowed). With DeclineRest the rest the user saw is
// declined too, and the first connection's notification is done; it is
// done as well when nothing open is left.
func (s *Store) ApplySuggestions(ctx context.Context, accountID int64, a SuggestionAnswers, now time.Time) (ApplyResult, error) {
	accept, decline := a.Accept, a.Decline
	var res ApplyResult
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE media_suggestions SET version = version WHERE account_id = ? AND state = 'open'`, accountID); err != nil {
		return res, err
	}
	touched := map[int64]bool{}
	skip := func(id int64, reason string) {
		res.Skipped = append(res.Skipped, SkippedSuggestion{ID: id, Reason: reason})
	}
	typesCond, typesArgs := ofTypes("g.title_id", a.Types)
	load := func(ref SuggestionRef) (Suggestion, bool, error) {
		sg, err := scanSuggestion(tx.QueryRowContext(ctx, `SELECT `+suggestionColumns+` FROM `+suggestionFrom+`
			WHERE g.id = ? AND g.account_id = ? AND g.state = 'open' AND g.version = ?`+typesCond,
			append([]any{ref.ID, accountID, ref.Version}, typesArgs...)...))
		if errors.Is(err, ErrNotFound) {
			skip(ref.ID, SkipChanged)
			return sg, false, nil
		}
		return sg, err == nil, err
	}
	decide := func(id int64, state string) error {
		_, err := tx.ExecContext(ctx, `UPDATE media_suggestions SET state = ?, decided_at = ?, updated_at = ? WHERE id = ?`,
			state, formatTime(now), formatTime(now), id)
		return err
	}
	for _, ref := range decline {
		sg, ok, err := load(ref)
		if err != nil {
			return res, err
		}
		if !ok {
			continue
		}
		if err := decide(sg.ID, SuggestionDeclined); err != nil {
			return res, err
		}
		res.Declined++
		touched[sg.TitleID] = true
	}
	var accepted []Suggestion
	for _, ref := range accept {
		sg, ok, err := load(ref)
		if err != nil {
			return res, err
		}
		if ok {
			accepted = append(accepted, sg)
		}
	}
	// The library's first.
	slices.SortStableFunc(accepted, func(a, b Suggestion) int {
		if a.Kind == b.Kind {
			return 0
		}
		if a.Kind == SuggestLibrary {
			return -1
		}
		return 1
	})
	for _, sg := range accepted {
		switch sg.Kind {
		case SuggestLibrary:
			added, err := applyLibrarySuggestion(ctx, tx, accountID, sg, now)
			if err != nil {
				return res, err
			}
			if added {
				res.Added++
			} else {
				res.Changed++
			}
		case SuggestRating:
			var status string
			err := tx.QueryRowContext(ctx, `SELECT status FROM library_entries WHERE account_id = ? AND title_id = ?`, accountID, sg.TitleID).Scan(&status)
			if errors.Is(err, sql.ErrNoRows) || (err == nil && !RatingAllowed(status)) {
				skip(sg.ID, SkipNotAllowed)
				continue
			}
			if err != nil {
				return res, err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE library_entries SET rating = ?, updated_at = ? WHERE account_id = ? AND title_id = ?`,
				sg.Rating, formatTime(now), accountID, sg.TitleID); err != nil {
				return res, err
			}
			res.Rated++
		}
		if err := decide(sg.ID, SuggestionAccepted); err != nil {
			return res, err
		}
		touched[sg.TitleID] = true
	}
	if a.DeclineRest {
		keep := make(map[int64]bool, len(accept))
		for _, ref := range accept {
			keep[ref.ID] = true
		}
		n, titles, err := declineRest(ctx, tx, accountID, a.Types, a.AsOf, keep, now)
		if err != nil {
			return res, err
		}
		res.Declined += n
		for _, id := range titles {
			touched[id] = true
		}
	}
	if err := finishSyncReady(ctx, tx, accountID, a.DeclineRest, a.AsOf, now); err != nil {
		return res, err
	}
	for id := range touched {
		res.Titles = append(res.Titles, id)
	}
	slices.Sort(res.Titles)
	return res, tx.Commit()
}

// applyLibrarySuggestion ticks the episodes and gives the entry the status (a
// title not in the library is added with it), never moving a finished title
// back to Watching. It answers whether the title was added.
func applyLibrarySuggestion(ctx context.Context, tx *sql.Tx, accountID int64, sg Suggestion, now time.Time) (bool, error) {
	for _, id := range sg.Episodes {
		// Only episodes of this series.
		if _, err := tx.ExecContext(ctx, `INSERT INTO episode_watches (account_id, episode_id, watched_at)
			SELECT ?, id, ? FROM episodes WHERE id = ? AND title_id = ?
			ON CONFLICT (account_id, episode_id) DO NOTHING`, accountID, formatTime(now), id, sg.TitleID); err != nil {
			return false, fmt.Errorf("tick episodes: %w", err)
		}
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO library_entries (account_id, title_id, status, added_at, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (account_id, title_id) DO NOTHING`, accountID, sg.TitleID, sg.Status, formatTime(now), formatTime(now))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if n == 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE library_entries SET status = ?, updated_at = ?
			WHERE account_id = ? AND title_id = ? AND status <> ? AND NOT (status = 'completed' AND ? = 'watching')`,
			sg.Status, formatTime(now), accountID, sg.TitleID, sg.Status, sg.Status); err != nil {
			return false, err
		}
	}
	return n == 1, forgetRemoval(ctx, tx, accountID, sg.TitleID)
}

// LibraryRemovedAt is when the user last removed the title from their library;
// zero when never (or it was added again since).
func (s *Store) LibraryRemovedAt(ctx context.Context, accountID, titleID int64) (time.Time, error) {
	var at string
	err := s.db.QueryRowContext(ctx, `SELECT removed_at FROM library_removals WHERE account_id = ? AND title_id = ?`, accountID, titleID).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return parseTime(at)
}

// Notification is something other than a suggestion that waits for the
// user in the bell.
type Notification struct {
	ID        int64
	Kind      string
	RefID     int64
	CreatedAt time.Time
	// For a media server's problem: the server's name (server_down) and the
	// Plex account's (plex_signin); "" when none or gone.
	Server, Account string
}

// Bell is what waits for the user: the titles with open suggestions (the
// newest first, up to the limit asked) and the notifications not done.
type Bell struct {
	SuggestionTitles int     // titles with at least one open suggestion
	Titles           []Title // the newest of them
	Notifications    []Notification
}

// BellOf reads what waits for the user, with up to limit titles of the
// types (the user's library types; nil: every type).
func (s *Store) BellOf(ctx context.Context, accountID int64, types []string, limit int) (Bell, error) {
	var b Bell
	// The count and the newest titles in one statement: one snapshot.
	// An account read for the first time holds them: they come all together.
	cond, targs := ofTypes("title_id", types)
	args := append(append([]any{accountID, accountID}, targs...), limit)
	rows, err := s.db.QueryContext(ctx, `SELECT title_id, COUNT(*) OVER () FROM media_suggestions WHERE account_id = ? AND state = 'open'
		AND NOT `+firstReadingSQL+cond+`
		GROUP BY title_id ORDER BY MAX(updated_at) DESC, title_id DESC LIMIT ?`, args...)
	if err != nil {
		return b, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id, &b.SuggestionTitles); err != nil {
			rows.Close()
			return b, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return b, err
	}
	for _, id := range ids {
		t, err := s.TitleByID(ctx, id)
		if err != nil {
			return b, err
		}
		b.Titles = append(b.Titles, t)
	}
	nrows, err := s.db.QueryContext(ctx, `SELECT n.id, n.kind, COALESCE(n.ref_id, 0), n.created_at,
			COALESCE(CASE n.kind
				WHEN '`+NotificationServerDown+`' THEN (SELECT sv.name FROM media_servers sv WHERE sv.id = n.ref_id
					AND EXISTS (SELECT 1 FROM media_server_access x JOIN media_server_accounts ma ON ma.id = x.media_server_account_id
						WHERE x.server_id = sv.id AND ma.account_id = n.account_id))
				END, ''),
			COALESCE(CASE WHEN n.kind = '`+NotificationPlexSignIn+`'
				THEN (SELECT name FROM media_server_accounts WHERE id = n.ref_id AND account_id = n.account_id) END, '')
		FROM notifications n
		WHERE n.account_id = ? AND n.done_at IS NULL
			-- "Ready" only while something of the library types waits; the
			-- notice stays for when a type is turned on again.
			AND (n.kind <> '`+NotificationSyncReady+`' OR EXISTS (SELECT 1 FROM media_suggestions
				WHERE account_id = n.account_id AND state = 'open'`+cond+`))
		ORDER BY n.created_at DESC, n.id DESC`, append([]any{accountID}, targs...)...)
	if err != nil {
		return b, err
	}
	defer nrows.Close()
	for nrows.Next() {
		var n Notification
		var at string
		if err := nrows.Scan(&n.ID, &n.Kind, &n.RefID, &at, &n.Server, &n.Account); err != nil {
			return b, err
		}
		if n.CreatedAt, err = parseTime(at); err != nil {
			return b, err
		}
		b.Notifications = append(b.Notifications, n)
	}
	return b, nrows.Err()
}
