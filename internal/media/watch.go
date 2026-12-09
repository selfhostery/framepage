package media

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"framepage/internal/mediaserver"
	"framepage/internal/mediaserver/plex"
	"framepage/internal/store"
)

// The poll (docs/media-servers.md, "Background jobs"): every five minutes,
// and with every sync ("Sync now" and the hourly one), each account's state
// on each server it can read is asked again from its cursors — what it
// started, finished or marked watched, and what it rated — and the server
// owner also reads the server's history of every account. That keeps the
// information up to date: Plex's rating and progress (media_item_states) and
// the watch history (watch_events). The hourly check reads again the items
// whose stored state still has a rating or a progress, since a removed
// rating or an unmarked play leaves no time the poll could ask by. Nothing
// here changes a user's list. Tokens are opened only to ask.

// DefaultPollEvery is how often the loop polls each account.
const DefaultPollEvery = 5 * time.Minute

// pollTimeout bounds one account's poll of one server.
const pollTimeout = 2 * time.Minute

func (s *Service) pollEvery() time.Duration {
	if s.PollEvery > 0 {
		return s.PollEvery
	}
	return DefaultPollEvery
}

// PollDue polls the usable accounts whose servers were not polled for about
// a poll interval (half of it, so a tick a little early still polls). Tests
// call it directly.
func (s *Service) PollDue(ctx context.Context, log *slog.Logger) {
	accounts, err := s.Store.MediaAccountsToSync(ctx, 0, s.now().Add(time.Hour))
	if err != nil {
		if ctx.Err() == nil {
			log.Error("media poll: the accounts", "err", err)
		}
		return
	}
	before := s.now().Add(-s.pollEvery() / 2)
	for _, a := range accounts {
		if ctx.Err() != nil {
			return
		}
		s.pollAccount(ctx, log, a, before, false)
	}
}

// pollAccount polls the account's servers not polled since polledBefore;
// check also reads again what still has a rating or a progress.
func (s *Service) pollAccount(ctx context.Context, log *slog.Logger, a store.MediaSyncAccount, polledBefore time.Time, check bool) {
	switch ok, err := s.Store.MediaAccountSyncable(ctx, a.ID, a.TokenSealed); {
	case err != nil:
		log.Error("media poll", "err", err)
		return
	case !ok:
		return // blocked or disconnected since the round began
	}
	targets, err := s.Store.MediaPollTargets(ctx, a.ID, polledBefore)
	if err != nil {
		if ctx.Err() == nil {
			log.Error("media poll: the servers", "account_id", a.ID, "err", err)
		}
		return
	}
	if len(targets) == 0 {
		return
	}
	info, err := s.info(ctx)
	if err != nil {
		log.Error("media poll", "err", err)
		return
	}
	for _, t := range targets {
		if ctx.Err() != nil {
			return
		}
		code, err := s.pollServer(ctx, info, t, check)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			log.Error("media poll: storing what was read", "server_id", t.ServerID, "account_id", a.ID, "err", err)
			continue
		}
		if code == "token_refused" {
			// The account may not read the server any more: as for a scan.
			log.Info("media poll: a server refused the token", "server_id", t.ServerID, "account_id", a.ID)
			if err := s.Store.SetMediaAccessError(ctx, t.ServerID, a.ID, t.TokenSealed, code, s.now()); err != nil && ctx.Err() == nil {
				log.Error("media poll: marking a server", "server_id", t.ServerID, "err", err)
			}
			continue
		}
		if code != "" {
			// Not marked: a server that is down for a moment would lose its
			// labels until the hourly read; the next poll tries again.
			log.Info("media poll: a server can't be read", "server_id", t.ServerID, "account_id", a.ID, "problem", code)
		}
	}
}

// pollServer reads one account's state on one server (and, for the owner,
// the server's history) since the cursors and stores it; the cursors move on
// only when everything was read. A problem of the server comes back as its
// code; err is for the database.
func (s *Service) pollServer(ctx context.Context, info plex.ClientInfo, t store.MediaPollTarget, check bool) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, pollTimeout)
	defer cancel()
	token, err := s.Secrets.Open(t.TokenSealed)
	if err != nil {
		return "", err
	}
	cl, err := plex.New(t.Connection, token, plex.Options{Info: info, MachineID: t.MachineID, AppURL: s.PlexAppURL})
	if err != nil {
		return "address_not_allowed", nil
	}
	start := s.now()
	var cur store.MediaPollCursors
	// The history first: a play it brings is then known when the state
	// counts it.
	if t.Owner {
		at, err := s.pollHistory(ctx, cl, t)
		if err != nil {
			if errors.Is(err, errStore) {
				return "", errors.Unwrap(err)
			}
			// The owner's history refused (or none): the states still count.
			if !errors.Is(err, mediaserver.ErrForbidden) && !errors.Is(err, mediaserver.ErrNoHistory) {
				return serverProblem(err), nil
			}
		}
		cur.History = at
	}
	reads := []struct {
		change mediaserver.Change
		typ    mediaserver.ItemType
		since  time.Time
		cursor *time.Time
	}{
		{mediaserver.ChangeViewed, mediaserver.TypeMovie, t.StateCursor, &cur.State},
		{mediaserver.ChangeViewed, mediaserver.TypeEpisode, t.StateCursor, &cur.State},
		{mediaserver.ChangeRated, mediaserver.TypeMovie, t.RatingCursor, &cur.Rating},
		{mediaserver.ChangeRated, mediaserver.TypeShow, t.RatingCursor, &cur.Rating},
	}
	for _, r := range reads {
		for offset := 0; ; {
			items, total, err := cl.ChangedSince(ctx, r.change, r.typ, r.since, mediaserver.Page{Start: offset, Size: scanPageSize})
			if err != nil {
				return serverProblem(err), nil
			}
			for _, it := range items {
				at := it.State.LastViewedAt
				if r.change == mediaserver.ChangeRated {
					at = it.State.LastRatedAt
				}
				if at.After(*r.cursor) {
					*r.cursor = at
				}
			}
			if err := s.saveStates(ctx, t, items); err != nil {
				return "", err
			}
			offset += len(items)
			if offset >= total || len(items) == 0 {
				break
			}
		}
	}
	if check {
		if code, err := s.checkGone(ctx, cl, t); code != "" || err != nil {
			return code, err
		}
	}
	return "", s.Store.MediaPolled(ctx, t.ServerID, t.AccountID, t.TokenSealed, cur, start)
}

// errStore marks a database error in pollHistory.
var errStore = errors.New("media poll: database")

type storeError struct{ err error }

func (e storeError) Error() string        { return e.err.Error() }
func (e storeError) Unwrap() error        { return e.err }
func (e storeError) Is(target error) bool { return target == errStore }

// pollHistory reads the server's history since the cursor (every account:
// the token is the owner's) in pages and stores the plays of linked users;
// it answers the newest time it read.
func (s *Service) pollHistory(ctx context.Context, cl *plex.Client, t store.MediaPollTarget) (time.Time, error) {
	var newest time.Time
	for offset := 0; ; {
		plays, total, err := cl.PlaysSince(ctx, t.HistoryCursor, "", mediaserver.Page{Start: offset, Size: scanPageSize})
		if err != nil {
			return time.Time{}, err
		}
		seen := make([]store.MediaPlaySeen, 0, len(plays))
		for _, p := range plays {
			if p.Type != mediaserver.TypeMovie && p.Type != mediaserver.TypeEpisode {
				continue
			}
			seen = append(seen, store.MediaPlaySeen{ID: p.ID, ItemKey: p.ItemKey, ViewedAt: p.ViewedAt, AccountID: p.AccountID})
			if p.ViewedAt.After(newest) {
				newest = p.ViewedAt
			}
		}
		if err := s.Store.SaveMediaPlays(ctx, t, seen); err != nil {
			return time.Time{}, storeError{err}
		}
		offset += len(plays)
		if offset >= total || len(plays) == 0 {
			return newest, nil
		}
	}
}

// saveStates stores the states of a page of items. Items the library scan
// hasn't seen yet (added since) are stored first, so their plays are not
// lost; an episode whose show isn't stored waits for the scan.
func (s *Service) saveStates(ctx context.Context, t store.MediaPollTarget, items []mediaserver.Item) error {
	if len(items) == 0 {
		return nil
	}
	states := make([]store.MediaStateSeen, 0, len(items))
	byKey := map[string]mediaserver.Item{}
	for _, it := range items {
		byKey[it.Key] = it
		states = append(states, stateOf(it))
	}
	unknown, err := s.Store.SaveMediaStates(ctx, t, states, s.now())
	if err != nil || len(unknown) == 0 {
		return err
	}
	byLibrary := map[string][]store.MediaItemSeen{}
	var again []store.MediaStateSeen
	for _, k := range unknown {
		it := byKey[k]
		if it.LibraryKey == "" {
			continue
		}
		byLibrary[it.LibraryKey] = append(byLibrary[it.LibraryKey], store.MediaItemSeen{
			Key: it.Key, Type: string(it.Type), GUID: it.GUID, TMDB: it.IDs.TMDB, IMDb: it.IDs.IMDb, TVDB: it.IDs.TVDB,
			Title: it.Title, Year: it.Year, File: it.File, ShowKey: it.ShowKey, Season: it.Season, Number: it.Number,
			AddedAt: it.AddedAt,
		})
		again = append(again, stateOf(it))
	}
	for lib, seen := range byLibrary {
		if err := s.Store.SaveMediaItems(ctx, t.ServerID, lib, seen, s.now()); err != nil {
			return err
		}
	}
	_, err = s.Store.SaveMediaStates(ctx, t, again, s.now())
	return err
}

func stateOf(it mediaserver.Item) store.MediaStateSeen {
	return store.MediaStateSeen{
		Key: it.Key, ViewCount: it.State.ViewCount, LastViewedAt: it.State.LastViewedAt, ViewOffset: it.State.ViewOffset,
		Duration: it.Duration, Rating: it.State.Rating, RatedAt: it.State.LastRatedAt,
	}
}

// checkGone reads again the items whose stored state still has a rating or
// a progress: a rating or a progress that is gone on the server is cleared
// (an item the server no longer lists for the account too).
func (s *Service) checkGone(ctx context.Context, cl *plex.Client, t store.MediaPollTarget) (string, error) {
	keys, err := s.Store.MediaStateKeysToCheck(ctx, t.ServerID, t.AccountID)
	if err != nil || len(keys) == 0 {
		return "", err
	}
	items, err := cl.ItemsByKey(ctx, keys)
	if err != nil {
		return serverProblem(err), nil
	}
	if err := s.saveStates(ctx, t, items); err != nil {
		return "", err
	}
	found := map[string]bool{}
	for _, it := range items {
		found[it.Key] = true
	}
	var gone []string
	for _, k := range keys {
		if !found[k] {
			gone = append(gone, k)
		}
	}
	return "", s.Store.ClearMediaStates(ctx, t, gone, s.now())
}
