package catalog

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"framepage/internal/store"
)

// Import from Plex (docs/media-servers.md, "Import from Plex"): every movie
// and series of the libraries a Plex account reads, compared with the
// user's library — what Plex says (watched, started, the episodes, the
// rating) against what the user has — and the import of the titles the user
// picks, in one transaction. Nothing is stored about the comparison: it is
// worked out from the database each time, so a title imported is "Same"
// at once.

// The states of a row of the import page.
const (
	ImportNew       = "new"       // in Plex, not in the user's library
	ImportDifferent = "different" // in the library, Plex knows more: a status, episodes or a rating
	ImportSame      = "same"      // Plex and the library agree
	ImportUnmatched = "unmatched" // Framepage can't tell which title it is
)

// ImportStates are the states in the page's order.
var ImportStates = []string{ImportNew, ImportDifferent, ImportSame, ImportUnmatched}

// ErrImportNotReady: the account's libraries aren't chosen yet, or its first
// read (or the read of a library turned on) still runs.
var ErrImportNotReady = errors.New("catalog: the Plex account is still being read")

// statusOrder orders the statuses that never move back (Paused and Dropped
// are the user's own and have no place in it).
var statusOrder = map[string]int{store.StatusPlanning: 0, store.StatusWatching: 1, store.StatusCompleted: 2}

// ImportPlex is what Plex says about a title, as the page shows it.
type ImportPlex struct {
	Status string
	// WatchedAt: the newest play, start or mark; nil when none.
	WatchedAt *time.Time
	// Progress: how far a movie in progress was played, in percent.
	Progress *int
	// A series: its regular episodes watched in Plex, and the ones aired.
	EpisodesWatched, EpisodesAired int
	// Rating in half points (1 to 20); nil when none.
	Rating *int
	// Plays in the user's watch history.
	Plays int
}

// ImportRow is a title of the libraries, compared with the user's library:
// one row per title, however many libraries and servers have it (what Plex
// says of it comes from all of them), or an item that isn't matched.
type ImportRow struct {
	// Item is the title's first item (an item that isn't matched: itself).
	Item  store.PlexImportItem
	State string
	// Library is the library of an item that isn't matched, to find it in Plex.
	Library store.PlexImportLibrary
	// The rest is for a matched title only.
	Title *store.Title
	// Name is the title's name and year in the catalog: the row is shown,
	// found and sorted by it.
	Name store.PlexImportName
	// PlexNames are the names Plex gives the title, in each library it is in.
	PlexNames []string
	// Categories are the title's categories in the catalog.
	Categories []string
	Plex       ImportPlex
	// Mine is the user's entry; nil when the title isn't in the library.
	Mine *store.LibraryEntry
	// DefaultStatus is the status the import gives by default: Plex's,
	// never backwards, the user's when Plex knows no more.
	DefaultStatus string
	// Conflict: the user's Paused or Dropped meets another status of
	// Plex's; both are shown and the user decides.
	Conflict bool
	// HeldBack: Plex's status is behind the user's, which stays.
	HeldBack bool
	// Tick are the episodes watched in Plex the user hasn't ticked (a series).
	Tick []int64
}

// selectable tells whether the import can take the row.
func (r ImportRow) selectable() bool {
	return r.State == ImportNew || r.State == ImportDifferent
}

// ImportType is a tab of the page: a type of titles of the user's library
// types that the account reads a library of, with how many of its titles
// can be imported (new or different).
type ImportType struct {
	Type  string
	Ready int
}

// ImportFilter picks the rows of a page.
type ImportFilter struct {
	// Type is the tab, movie or series; "" for the first with something to
	// import. The items not matched (State ImportUnmatched) are of every type.
	Type  string
	State string
	// Categories: only the titles of any of these categories; none: all.
	Categories []string
	// Query: the titles whose name (in Lang, the original one or any Plex gives) has it; the items not matched by Plex's name.
	Query string
	// Lang is the language of the names the matched titles are found and sorted by.
	Lang string
	// Ignored: the items that aren't matched and that the user ignored are
	// listed too.
	Ignored       bool
	Offset, Limit int
}

// ImportPage is one page of the rows of a type and a state.
type ImportPage struct {
	Types []ImportType
	// Unmatched counts the items not matched, the ignored ones left out.
	Unmatched int
	// Type is the type of the rows: "" for the items not matched, and when
	// the account reads no library of the user's types.
	Type string
	// Counts: the type's titles by state, of the categories asked;
	// CategoryCounts: by category, of the state asked (a title of two
	// categories counts in both).
	Counts, CategoryCounts map[string]int
	Rows                   []ImportRow
	// Matching counts the rows the filter matches; Ignored the ignored items
	// that aren't matched.
	Matching, Ignored int
	// NoKey counts the titles of the libraries Framepage can't get without
	// a TMDB key (matched but not in the catalog, or not matched yet); 0
	// when the server has a key.
	NoKey int
	// Waiting counts, when the server has a key, the matched titles the
	// catalog lacks yet: a read the user asks for gets them.
	Waiting int
}

// importRows compares every movie and series of the account's libraries of
// the types with the user's library: one row per title (with its first item;
// what Plex says of it comes from every library and server the account
// reads) and one per item that isn't matched. missing counts the matched titles the
// catalog lacks (each once), pending the items not matched yet: neither has
// a row yet.
func (s *Service) importRows(ctx context.Context, accountID, mediaServerAccountID int64, types []string) (libs []store.PlexImportLibrary, rows []ImportRow, missing, pending int, err error) {
	d, err := s.Store.PlexImportOf(ctx, accountID, mediaServerAccountID)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	for _, l := range d.Libraries {
		if typeAllowed(types, store.LibraryTitleType(l.Type)) {
			libs = append(libs, l)
		}
	}
	var series []int64
	for _, it := range d.Items {
		if it.TitleID != 0 && it.Type == "show" && !slices.Contains(series, it.TitleID) {
			series = append(series, it.TitleID)
		}
	}
	refs, err := s.Store.EpisodeRefsOf(ctx, series)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	ticked, err := s.Store.WatchedOf(ctx, accountID, series)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	infos, err := s.Store.SeriesInfosOf(ctx, series)
	if err != nil {
		return nil, nil, 0, 0, err
	}
	now := s.Now()
	lacked := map[store.TitleKey]bool{}
	seen := map[int64]int{} // title → its row
	for _, it := range d.Items {
		if !typeAllowed(types, it.TitleType()) {
			continue
		}
		r := ImportRow{Item: it}
		switch {
		case it.Match == "none":
			r.State = ImportUnmatched
			if i := slices.IndexFunc(d.Libraries, func(l store.PlexImportLibrary) bool {
				return l.ServerID == it.ServerID && l.Key == it.LibraryKey
			}); i >= 0 {
				r.Library = d.Libraries[i]
			}
			rows = append(rows, r)
			continue
		case it.Match == "":
			pending++ // not matched yet: the next read matches it
			continue
		case !it.Matched():
			continue
		case it.TitleID == 0:
			if k := (store.TitleKey{Type: it.TitleType(), TMDBID: it.TMDBID}); !s.tmdbLacks(k) {
				lacked[k] = true
			} // the catalog lacks it yet: the next read brings it
			continue
		case seen[it.TitleID] > 0:
			// In another library too: one row, found by every name Plex gives it.
			rows[seen[it.TitleID]-1].PlexNames = append(rows[seen[it.TitleID]-1].PlexNames, it.Title)
			continue
		}
		seen[it.TitleID] = len(rows) + 1
		r.Name = d.Names[it.TitleID]
		r.PlexNames = []string{it.Title}
		r.Categories = d.Categories[it.TitleID]
		f := d.Facts[store.TitleKey{Type: it.TitleType(), TMDBID: it.TMDBID}]
		if f == nil {
			f = &store.PlexImportFacts{}
		}
		if e, ok := d.Entries[it.TitleID]; ok {
			r.Mine = &e
		}
		if it.Type == "show" {
			r.Plex, r.Tick = plexSeries(f, refs[it.TitleID], ticked[it.TitleID], slices.Contains(endedStatuses, infos[it.TitleID].Status), now)
		} else {
			r.Plex = plexMovie(f)
		}
		if !f.WatchedAt.IsZero() {
			at := f.WatchedAt
			r.Plex.WatchedAt = &at
		}
		if f.Rating != nil {
			v := halves(*f.Rating)
			r.Plex.Rating = &v
		}
		r.Plex.Plays = f.Plays
		compare(&r)
		rows = append(rows, r)
	}
	return libs, rows, len(lacked), pending, nil
}

// tmdbLacks tells whether TMDB said it doesn't have the title when the
// import from Plex asked (since the server started).
func (s *Service) tmdbLacks(k store.TitleKey) bool {
	_, ok := s.lacking.Load(k)
	return ok
}

func typeAllowed(types []string, typ string) bool { return types == nil || slices.Contains(types, typ) }

// plexMovie is Plex's status of a movie: watched → Watched, started →
// Watching, otherwise Plan to watch.
func plexMovie(f *store.PlexImportFacts) ImportPlex {
	var p ImportPlex
	switch {
	case f.Watched:
		p.Status = store.StatusCompleted
	case f.Started:
		p.Status = store.StatusWatching
		if f.Duration > 0 {
			v := int(f.ViewOffset * 100 / f.Duration)
			p.Progress = &v
		}
	default:
		p.Status = store.StatusPlanning
	}
	return p
}

// plexSeries is Plex's status of a series by the rules series have
// (tv-series.md): episodes watched or started → Watching, with the watched
// ones to tick; an ended series with every aired regular episode watched →
// Watched; nothing → Plan to watch. tick are the episodes watched in Plex
// that the user hasn't ticked; an episode the catalog doesn't know as aired
// can't be ticked (as by hand).
func plexSeries(f *store.PlexImportFacts, eps []store.EpisodeRef, ticked map[int64]time.Time, ended bool, now time.Time) (ImportPlex, []int64) {
	var p ImportPlex
	byTMDB := map[int64]int64{}
	byNumber := map[EpisodeNumber]int64{}
	airedIDs := map[int64]bool{}
	for _, e := range eps {
		airedIDs[e.ID] = aired(e, now)
		if e.TMDBID != 0 {
			byTMDB[e.TMDBID] = e.ID
		}
		byNumber[EpisodeNumber{e.SeasonNumber, e.Number}] = e.ID
	}
	watched := map[int64]bool{}
	started := false
	for _, pe := range f.Episodes {
		id := byNumber[EpisodeNumber{pe.Season, pe.Number}]
		if x, ok := byTMDB[pe.TMDBID]; ok && pe.TMDBID != 0 {
			id = x
		}
		switch {
		case pe.Watched && id != 0 && airedIDs[id]:
			watched[id] = true
		case pe.Watched || pe.Started:
			started = true
		}
	}
	all, some := true, false
	var tick []int64
	for _, e := range eps { // in season and number order
		if watched[e.ID] {
			if _, done := ticked[e.ID]; !done {
				tick = append(tick, e.ID)
			}
		}
		if e.SeasonNumber == 0 || !aired(e, now) {
			continue
		}
		p.EpisodesAired++
		some = true
		if watched[e.ID] {
			p.EpisodesWatched++
		} else {
			all = false
		}
	}
	switch {
	case len(watched) == 0 && !started:
		p.Status = store.StatusPlanning
	case ended && all && some:
		p.Status = store.StatusCompleted
	default:
		p.Status = store.StatusWatching
	}
	return p, tick
}

// compare fills the row's default status, its conflict and its state
// (docs/media-servers.md, "Import from Plex").
func compare(r *ImportRow) {
	p := r.Plex.Status
	if r.Mine == nil {
		r.DefaultStatus = p
		r.State = ImportNew
		return
	}
	mine := r.Mine.Status
	mo, ordered := statusOrder[mine]
	switch {
	case mine == p || p == store.StatusPlanning:
		r.DefaultStatus = mine
	case ordered && statusOrder[p] < mo:
		r.DefaultStatus = mine // never backwards
	default:
		r.DefaultStatus = p // forward, or the user's Paused or Dropped: Plex's, both shown
	}
	r.Conflict = (mine == store.StatusPaused || mine == store.StatusDropped) && p != mine && p != store.StatusPlanning
	r.HeldBack = ordered && p != store.StatusPlanning && statusOrder[p] < mo
	ticks := len(r.Tick) > 0 && ticksAllowed(r.DefaultStatus)
	switch {
	case r.DefaultStatus != mine, ticks:
		r.State = ImportDifferent
	case r.Plex.Rating != nil && r.DefaultStatus != store.StatusPlanning && (r.Mine.Rating == nil || *r.Mine.Rating != *r.Plex.Rating):
		r.State = ImportDifferent
	default:
		r.State = ImportSame
	}
}

// ticksAllowed tells whether the import ticks a series' episodes with this
// status: ticking moves Plan to watch, Paused and Dropped to Watching, so a
// series kept there is left unticked.
func ticksAllowed(status string) bool {
	return status == store.StatusWatching || status == store.StatusCompleted
}

// PlexImport reads one page of the account's import page, of the user's
// library types, from the database only.
func (s *Service) PlexImport(ctx context.Context, accountID, mediaServerAccountID int64, types []string, f ImportFilter) (ImportPage, error) {
	var page ImportPage
	if err := s.importReady(ctx, accountID, mediaServerAccountID); err != nil {
		return page, err
	}
	libs, rows, missing, pending, err := s.importRows(ctx, accountID, mediaServerAccountID, types)
	if err != nil {
		return page, err
	}
	if missing+pending > 0 {
		ok, err := s.HasKey(ctx)
		switch {
		case err != nil:
			return page, err
		case ok:
			page.Waiting = missing
		default:
			page.NoKey = missing + pending
		}
	}
	// The tabs: the types (in their order) the account reads a library of.
	for _, typ := range []string{store.TitleTypeMovie, store.TitleTypeSeries} {
		if slices.ContainsFunc(libs, func(l store.PlexImportLibrary) bool { return store.LibraryTitleType(l.Type) == typ }) {
			page.Types = append(page.Types, ImportType{Type: typ})
		}
	}
	for _, r := range rows {
		switch {
		case r.State == ImportUnmatched && !r.Item.Ignored:
			page.Unmatched++
		case r.selectable():
			for i := range page.Types {
				if page.Types[i].Type == r.Item.TitleType() {
					page.Types[i].Ready++
				}
			}
		}
	}
	if f.State != ImportUnmatched {
		switch {
		case f.Type == "" && len(page.Types) > 0:
			// The first type with something to import, else the first.
			f.Type = page.Types[0].Type
			for _, t := range page.Types {
				if t.Ready > 0 {
					f.Type = t.Type
					break
				}
			}
		case f.Type != "" && !slices.ContainsFunc(page.Types, func(t ImportType) bool { return t.Type == f.Type }):
			return page, ErrImportType
		}
		page.Type = f.Type
		page.Counts, page.CategoryCounts = map[string]int{}, map[string]int{}
		for _, st := range ImportStates[:3] {
			page.Counts[st] = 0
		}
		for _, c := range store.CategoriesOf(f.Type) {
			page.CategoryCounts[c] = 0
		}
		for _, r := range rows {
			if r.State == ImportUnmatched || r.Item.TitleType() != f.Type {
				continue
			}
			if inCategories(r, f.Categories) {
				page.Counts[r.State]++
			}
			if r.State == f.State {
				for _, c := range r.Categories {
					page.CategoryCounts[c]++
				}
			}
		}
	}
	q := strings.ToLower(strings.TrimSpace(f.Query))
	var match []ImportRow
	for _, r := range rows {
		if r.State != f.State {
			continue
		}
		if r.State != ImportUnmatched && (r.Item.TitleType() != f.Type || !inCategories(r, f.Categories)) {
			continue
		}
		if r.State == ImportUnmatched && r.Item.Ignored {
			page.Ignored++
			if !f.Ignored {
				continue
			}
		}
		if q != "" && !r.found(q, f.Lang) {
			continue
		}
		match = append(match, r)
	}
	if f.State != ImportUnmatched {
		// The titles in the order of their names in the catalog (Plex's order is by its names).
		slices.SortStableFunc(match, func(a, b ImportRow) int {
			return cmp.Compare(strings.ToLower(a.Name.In(f.Lang)), strings.ToLower(b.Name.In(f.Lang)))
		})
	}
	page.Matching = len(match)
	start := min(max(f.Offset, 0), len(match))
	end := min(start+f.Limit, len(match))
	page.Rows = match[start:end]
	var ids []int64
	for _, r := range page.Rows {
		if r.Item.TitleID != 0 {
			ids = append(ids, r.Item.TitleID)
		}
	}
	titles, err := s.Store.TitlesByIDs(ctx, ids)
	if err != nil {
		return page, err
	}
	if err := s.Store.ApplyPosterChoices(ctx, accountID, titles); err != nil {
		return page, err
	}
	byID := make(map[int64]store.Title, len(titles))
	for _, t := range titles {
		byID[t.ID] = t
	}
	for i := range page.Rows {
		if t, ok := byID[page.Rows[i].Item.TitleID]; ok {
			page.Rows[i].Title = &t
		}
	}
	// The page is open: its "ready to import" in the bell is done.
	if err := s.Store.FinishImportReady(ctx, accountID, mediaServerAccountID, s.Now()); err != nil {
		return page, err
	}
	return page, nil
}

// found tells whether the row has q (lower case) in its name: a matched
// title's in lang, its original one or any Plex gives it; an item that
// isn't matched, Plex's.
func (r ImportRow) found(q, lang string) bool {
	names := []string{r.Item.Title}
	if r.State != ImportUnmatched {
		names = append([]string{r.Name.In(lang), r.Name.Original}, r.PlexNames...)
	}
	return slices.ContainsFunc(names, func(n string) bool { return strings.Contains(strings.ToLower(n), q) })
}

// inCategories tells whether the row's title is of any of the categories
// (of every one when none is given).
func inCategories(r ImportRow, categories []string) bool {
	return len(categories) == 0 || slices.ContainsFunc(r.Categories, func(c string) bool { return slices.Contains(categories, c) })
}

// importReady answers ErrImportNotReady while the account is not ready to
// import, ErrNotFound when it isn't the user's.
func (s *Service) importReady(ctx context.Context, accountID, mediaServerAccountID int64) error {
	accounts, err := s.Store.MediaServerAccounts(ctx, accountID)
	if err != nil {
		return err
	}
	for _, a := range accounts {
		if a.ID == mediaServerAccountID {
			if !a.LibrariesChosen || a.FirstRead {
				return ErrImportNotReady
			}
			return nil
		}
	}
	return ErrNotFound
}

// ImportReady counts the titles of the account's libraries that wait on the
// import page, new or different, of the user's library types.
func (s *Service) ImportReady(ctx context.Context, accountID, mediaServerAccountID int64) (int, error) {
	u, err := s.Store.AccountByID(ctx, accountID)
	if err != nil {
		return 0, err
	}
	_, rows, _, _, err := s.importRows(ctx, accountID, mediaServerAccountID, u.LibraryTypes)
	if err != nil {
		return 0, err
	}
	return countReady(rows), nil
}

// countReady counts the titles (not the rows: a title may be in two
// libraries) that can be imported.
func countReady(rows []ImportRow) int {
	seen := map[int64]bool{}
	for _, r := range rows {
		if r.selectable() {
			seen[r.Item.TitleID] = true
		}
	}
	return len(seen)
}

// ImportPick is a title the user picked on the import page: its public id,
// the status chosen ("" for the default one) and whether its rating from
// Plex comes along.
type ImportPick struct {
	PublicID string
	Status   string
	Rating   bool
}

// ImportRequest is the import of the titles picked. Statuses and Ratings
// are the page's two switches: without statuses a new title comes as Plan
// to watch and the user's keep theirs; without ratings none comes.
type ImportRequest struct {
	Statuses, Ratings bool
	Titles            []ImportPick
}

// ImportResult is what the import did.
type ImportResult struct {
	Titles, Added, Updated, Rated, Plays, Movies, Series int
	// Different: the titles imported that still differ from Plex (a status
	// kept, the statuses or ratings switched off).
	Different int
}

// Errors of the import.
var (
	// ErrImportTitle: a title picked is not one the account's page can
	// import (not in its libraries, of a type turned off, or picked twice).
	ErrImportTitle = errors.New("catalog: the title can't be imported from this account")
	// ErrImportStatus: a status the title's type doesn't have.
	ErrImportStatus = errors.New("catalog: not a status of the title")
	// ErrImportChanged: the library changed meanwhile; nothing was imported.
	ErrImportChanged = errors.New("catalog: the library changed meanwhile")
	// ErrImportType: a type of titles the page has no tab of (turned off in
	// the user's library types, or the account reads no library of it).
	ErrImportType = errors.New("catalog: not a type of the import page")
)

// ApplyImport imports the titles picked from the account's libraries in
// one transaction, worked out again from the database (the page may be
// old): a new title is added, a status changed, episodes ticked, a rating
// set, as the row and the switches say. A title that has nothing to change
// now is left as it is. Its watch history is there already.
func (s *Service) ApplyImport(ctx context.Context, accountID, mediaServerAccountID int64, types []string, req ImportRequest) (ImportResult, error) {
	var res ImportResult
	if err := s.importReady(ctx, accountID, mediaServerAccountID); err != nil {
		return res, err
	}
	_, rows, _, _, err := s.importRows(ctx, accountID, mediaServerAccountID, types)
	if err != nil {
		return res, err
	}
	byPublic := map[string]ImportRow{}
	ids := map[int64]bool{}
	for _, r := range rows {
		if r.Item.TitleID != 0 {
			ids[r.Item.TitleID] = true
		}
	}
	var list []int64
	for id := range ids {
		list = append(list, id)
	}
	titles, err := s.Store.TitlesByIDs(ctx, list)
	if err != nil {
		return res, err
	}
	public := map[int64]string{}
	for _, t := range titles {
		public[t.ID] = t.PublicID
	}
	for _, r := range rows {
		if r.Item.TitleID != 0 {
			if _, ok := byPublic[public[r.Item.TitleID]]; !ok {
				byPublic[public[r.Item.TitleID]] = r
			}
		}
	}
	picked := map[string]bool{}
	var changes []store.PlexImportChange
	var counted []ImportRow
	had := map[int64]bool{}
	for _, p := range req.Titles {
		r, ok := byPublic[p.PublicID]
		if !ok || picked[p.PublicID] {
			return res, ErrImportTitle
		}
		picked[p.PublicID] = true
		if p.Status != "" && !slices.Contains(StatusesFor(r.Item.TitleType()), p.Status) {
			return res, ErrImportStatus
		}
		c, ok := importChange(r, p, req)
		if !ok {
			continue
		}
		had[r.Item.TitleID] = r.Mine != nil
		changes = append(changes, c)
		counted = append(counted, r)
	}
	if len(changes) == 0 {
		return res, nil
	}
	done, err := s.Store.ApplyPlexImport(ctx, accountID, changes, had, s.Now())
	if errors.Is(err, store.ErrImportChanged) {
		return res, ErrImportChanged
	}
	if err != nil {
		return res, err
	}
	res = ImportResult{Titles: len(changes), Added: done.Added, Updated: done.Updated, Rated: done.Rated}
	for _, r := range counted {
		res.Plays += r.Plex.Plays
		if r.Item.TitleType() == store.TitleTypeSeries {
			res.Series++
		} else {
			res.Movies++
		}
		// The suggestions of what was imported follow the library now.
		s.resuggest(ctx, accountID, r.Item.TitleID)
	}
	_, after, _, _, err := s.importRows(ctx, accountID, mediaServerAccountID, types)
	if err != nil {
		return res, err
	}
	imported := map[int64]bool{}
	for _, r := range counted {
		imported[r.Item.TitleID] = true
	}
	for _, r := range after {
		if r.State == ImportDifferent && imported[r.Item.TitleID] {
			res.Different++
			imported[r.Item.TitleID] = false
		}
	}
	return res, nil
}

// importChange is what importing the row does, with the user's pick and the
// page's switches; false when it changes nothing.
func importChange(r ImportRow, p ImportPick, req ImportRequest) (store.PlexImportChange, bool) {
	c := store.PlexImportChange{TitleID: r.Item.TitleID}
	if !r.selectable() {
		return c, false
	}
	status := r.DefaultStatus
	if p.Status != "" {
		status = p.Status
	}
	switch {
	case !req.Statuses && r.Mine == nil:
		status = store.StatusPlanning
	case !req.Statuses:
		status = r.Mine.Status
	}
	changed := r.Mine == nil || status != r.Mine.Status
	if changed {
		c.Status = status
	}
	if req.Statuses && ticksAllowed(status) {
		c.Episodes = r.Tick
	}
	if req.Ratings && p.Rating && r.Plex.Rating != nil && store.RatingAllowed(status) &&
		(r.Mine == nil || r.Mine.Rating == nil || *r.Mine.Rating != *r.Plex.Rating) {
		v := *r.Plex.Rating
		c.Rating = &v
	}
	return c, changed || len(c.Episodes) > 0 || c.Rating != nil
}

// ImportFirst imports every matched movie and series of the account's
// libraries that the catalog lacks, so the import page shows them with their
// posters and episodes, telling progress how many are done of how many: at
// the end of an account's first read (and of the read of a library turned
// on), and at a read the user asks for, for what couldn't be imported before (no TMDB
// key then, TMDB in trouble). It answers how many it imported and whether
// none failed for a reason that may pass (a missing TMDB key doesn't hold it
// up; TMDB lacking a title doesn't either).
func (s *Service) ImportFirst(ctx context.Context, log *slog.Logger, accountID, mediaServerAccountID int64, progress func(done, total int)) (int, bool) {
	keys, err := s.Store.PlexImportMissingTitles(ctx, mediaServerAccountID)
	if err != nil {
		if ctx.Err() == nil {
			log.Error("import: the titles to get", "media_server_account_id", mediaServerAccountID, "err", err)
		}
		return 0, false
	}
	imported := 0
	complete := true
	for i, k := range keys {
		if ctx.Err() != nil {
			return imported, false
		}
		if progress != nil {
			progress(i, len(keys))
		}
		var err error
		if k.Type == store.TitleTypeSeries {
			_, err = s.fetchAndSaveSeries(ctx, k.TMDBID)
		} else {
			_, err = s.fetchAndSave(ctx, k.TMDBID)
		}
		if errors.Is(err, ErrNoKey) {
			break // without a key nothing can be imported; the page tells how many wait for it
		}
		if refreshErrorCode(err) == store.RefreshNotFound {
			s.lacking.Store(k, true)
		}
		if err != nil {
			complete = complete && titleOnly(err)
			if ctx.Err() == nil {
				log.Warn("import: a title can't be imported; tried again next time", "type", k.Type, "tmdb_id", k.TMDBID, "err", err)
			}
			if !titleOnly(err) {
				break // TMDB in trouble: the next sync goes on
			}
			continue
		}
		imported++
	}
	if progress != nil {
		progress(len(keys), len(keys))
	}
	return imported, complete && ctx.Err() == nil
}
