// Package media links users' media server accounts to Framepage (Plex now):
// the sign-in with a plex.tv PIN, and reading the servers an account can
// open, the address that answers and the libraries it can open there
// (docs/media-servers.md). Tokens are sealed (internal/secret) before they
// are stored and never leave this package in the clear: not in answers,
// errors or logs.
package media

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"framepage/internal/mediaserver"
	"framepage/internal/mediaserver/plex"
	"framepage/internal/plextv"
	"framepage/internal/store"
	"framepage/internal/version"
)

// Errors callers can check with errors.Is.
var (
	// ErrPINNotFound: no such sign-in for this user (unknown, someone
	// else's, or finished).
	ErrPINNotFound = errors.New("media: no such sign-in")
	// ErrPINExpired: the sign-in took too long; start again.
	ErrPINExpired = errors.New("media: the sign-in expired")
	// ErrAccountTaken: another Framepage user linked this Plex account.
	ErrAccountTaken = errors.New("media: the Plex account belongs to another user")
	// ErrTokenInvalid: plex.tv refused the account's token; sign in again.
	ErrTokenInvalid = errors.New("media: plex.tv refused the sign-in")
	// ErrUnavailable: plex.tv did not answer.
	ErrUnavailable = errors.New("media: plex.tv unavailable")
	// ErrNotFound: the user has no such link.
	ErrNotFound = errors.New("media: no such link")
)

// Store is what the service needs from the database (*store.Store).
type Store interface {
	PlexClientID(ctx context.Context) (string, error)
	SaveMediaLink(ctx context.Context, l store.MediaLink) (int64, error)
	MediaAccountToken(ctx context.Context, userID, accountID int64) (string, error)
	SetMediaAccountError(ctx context.Context, accountID int64, tokenSealed, code string) error
	SaveMediaServers(ctx context.Context, accountID int64, tokenSealed string, servers []store.MediaServerSeen, now time.Time) error
	DeleteMediaAccount(ctx context.Context, userID, accountID int64) error
	MediaAccounts(ctx context.Context, userID int64) ([]store.MediaAccount, error)
	MediaAccountSyncable(ctx context.Context, accountID int64, tokenSealed string) (bool, error)
	MediaUnmatchedCount(ctx context.Context, userID int64) (int, error)
	UnmatchedMediaItems(ctx context.Context, userID int64) ([]store.UnmatchedMediaItem, int, error)

	// The sync (sync.go).
	MediaAccountsToSync(ctx context.Context, userID int64, syncedBefore time.Time) ([]store.MediaSyncAccount, error)
	FinishFirstRead(ctx context.Context, accountID int64, acceptance *string, now time.Time) (bool, error)
	MediaSyncedAccount(ctx context.Context, accountID int64, tokenSealed string, at time.Time) error
	MediaScanTargets(ctx context.Context, accountID int64) ([]store.MediaScanTarget, error)
	SetMediaAccessError(ctx context.Context, serverID, accountID int64, tokenSealed, code string, at time.Time) error
	SaveMediaItems(ctx context.Context, serverID int64, libraryKey string, items []store.MediaItemSeen, seenAt time.Time) error
	FinishMediaLibraryScan(ctx context.Context, serverID int64, libraryKey string, scanStart, at time.Time) (int64, error)
	MediaItemsToMatch(ctx context.Context, limit int) ([]store.MediaItemToMatch, error)
	SaveMediaMatches(ctx context.Context, matches []store.MediaMatch, at time.Time) error

	// The poll (watch.go).
	MediaPollTargets(ctx context.Context, accountID int64, polledBefore time.Time) ([]store.MediaPollTarget, error)
	MediaPolled(ctx context.Context, serverID, accountID int64, tokenSealed string, c store.MediaPollCursors, at time.Time) error
	SaveMediaStates(ctx context.Context, t store.MediaPollTarget, states []store.MediaStateSeen, now time.Time) ([]string, error)
	SaveMediaPlays(ctx context.Context, t store.MediaPollTarget, plays []store.MediaPlaySeen) ([]string, error)
	MediaStateKeysToCheck(ctx context.Context, serverID, accountID int64) ([]string, error)
	ClearMediaStates(ctx context.Context, t store.MediaPollTarget, keys []string, now time.Time) error

	// The administrator's offers (admin.go).
	MediaAccountExternal(ctx context.Context, accountID int64) (string, string, error)
	SaveMediaServerAccounts(ctx context.Context, ownerAccountID int64, tokenSealed, kind, machineID string, members []store.MediaServerMember, homeKnown bool, now time.Time) error
	AdminMediaServers(ctx context.Context, userID int64) ([]store.AdminMediaServer, error)
	AdminOwnsMediaServer(ctx context.Context, userID, serverID int64) (bool, error)
	AdminUnmatchedMediaItems(ctx context.Context, userID int64) ([]store.UnmatchedMediaItem, int, error)
	OfferMediaLink(ctx context.Context, adminID, serverID int64, externalID string, userID int64, now time.Time) (int64, error)
	WithdrawMediaOffer(ctx context.Context, adminID, serverID int64, externalID string) error
	AnswerMediaOffer(ctx context.Context, userID, accountID int64, accept bool, now time.Time) (bool, error)
	MediaOffers(ctx context.Context, userID int64) (map[int64]store.MediaOffer, error)
	MediaAdminTargets(ctx context.Context, userID int64, polledBefore time.Time) ([]store.MediaAdminTarget, error)
	MediaAdminPolled(ctx context.Context, t store.MediaAdminTarget, cursor, at time.Time) error
	MediaFullChecked(ctx context.Context, t store.MediaPollTarget, at time.Time) error
	MediaAdminFullChecked(ctx context.Context, t store.MediaAdminTarget, at time.Time) error
	MediaWatchedKeys(ctx context.Context, serverID, accountID int64) ([]string, error)
	SyncMediaProblems(ctx context.Context, now time.Time) ([]int64, error)
	SaveMediaAdminPlays(ctx context.Context, t store.MediaAdminTarget, plays []store.MediaPlaySeen, now time.Time) ([]string, error)
	MediaAdminSynced(ctx context.Context, accountID int64, decidedAt string, at time.Time) error
	MediaAdminSameAcceptance(ctx context.Context, accountID int64, decidedAt string) (bool, error)
}

// Sealer encrypts tokens before they are stored (*secret.Box).
type Sealer interface {
	Seal(plaintext string) (string, error)
	Open(sealed string) (string, error)
}

// Timeouts of one server's check: its identity at one address, then its
// libraries.
const (
	identityTimeout  = 5 * time.Second
	librariesTimeout = 15 * time.Second
	// pinLife is how long a sign-in waits when plex.tv doesn't say.
	pinLife = 15 * time.Minute
)

// Service links accounts. One per Framepage server: it keeps the sign-ins in
// progress in memory (a PIN lives a few minutes).
type Service struct {
	Store   Store
	Secrets Sealer
	// PlexTVURL is plex.tv (plextv.DefaultURL when empty) and PlexAppURL
	// Plex's web app (plextv.DefaultAppURL); tests point them at the fake.
	PlexTVURL, PlexAppURL string
	Now                   func() time.Time
	// Matcher asks TMDB for the sync's matching; nil leaves new items
	// without a TMDB id unmatched until there is one.
	Matcher Matcher
	// Suggester makes the suggestions from what the poll found new; nil
	// makes none.
	Suggester Suggester
	// PollEvery is how often each account's watch state is polled
	// (DefaultPollEvery when 0).
	PollEvery time.Duration
	// FullCheckTimeout bounds a poll that does the daily check
	// (DefaultFullCheckTimeout when 0).
	FullCheckTimeout time.Duration

	mu   sync.Mutex
	pins map[string]*pending

	// The sync (sync.go): wake nudges the loop, asked are the users who
	// pressed "Sync now", running the one being synced for that.
	syncOnce sync.Once
	wake     chan struct{}
	asked    map[int64]bool
	running  map[int64]bool
	// firstRead is how far the accounts read for the first time now got.
	firstRead map[int64]FirstReadProgress
}

type pending struct {
	userID  int64
	pin     plextv.PIN
	expires time.Time
	busy    bool // a check is asking plex.tv right now
}

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

// info describes this Framepage server to Plex.
func (s *Service) info(ctx context.Context) (plex.ClientInfo, error) {
	id, err := s.Store.PlexClientID(ctx)
	if err != nil {
		return plex.ClientInfo{}, err
	}
	return plex.ClientInfo{ID: id, Product: "Framepage", Device: "Framepage", Version: version.Version}, nil
}

func (s *Service) plexTV(ctx context.Context) (*plextv.Client, plex.ClientInfo, error) {
	info, err := s.info(ctx)
	if err != nil {
		return nil, info, err
	}
	return plextv.New(s.PlexTVURL, s.PlexAppURL, info), info, nil
}

// PIN is a sign-in in progress, as the user sees it.
type PIN struct {
	ID        string // Framepage's id of the sign-in, not plex.tv's
	AuthURL   string // the plex.tv page where the user allows Framepage
	ExpiresAt time.Time
}

// StartPIN starts a sign-in to Plex for the user.
func (s *Service) StartPIN(ctx context.Context, userID int64) (PIN, error) {
	tv, _, err := s.plexTV(ctx)
	if err != nil {
		return PIN{}, err
	}
	p, err := tv.CreatePIN(ctx)
	if err != nil {
		return PIN{}, plexTVError(err)
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return PIN{}, err
	}
	id := hex.EncodeToString(b)
	now := s.now()
	exp := p.ExpiresAt
	if exp.IsZero() || exp.Before(now) {
		exp = now.Add(pinLife)
	}
	s.mu.Lock()
	if s.pins == nil {
		s.pins = map[string]*pending{}
	}
	for k, v := range s.pins {
		if !now.Before(v.expires) && !v.busy {
			delete(s.pins, k)
		}
	}
	s.pins[id] = &pending{userID: userID, pin: p, expires: exp}
	s.mu.Unlock()
	return PIN{ID: id, AuthURL: tv.AuthURL(p, ""), ExpiresAt: exp}, nil
}

// CheckPIN asks plex.tv once whether the user allowed the sign-in. Not yet:
// 0. Allowed: the account is linked to the user, its servers and libraries
// are read, and its id comes back. A server that can't be read is stored
// with its problem; plex.tv not answering while the servers are read leaves
// the link in place and answers ErrUnavailable.
func (s *Service) CheckPIN(ctx context.Context, userID int64, id string) (int64, error) {
	s.mu.Lock()
	p := s.pins[id]
	switch {
	case p == nil || p.userID != userID:
		s.mu.Unlock()
		return 0, ErrPINNotFound
	case p.busy:
		// Another check of the same sign-in is asking right now.
		s.mu.Unlock()
		return 0, nil
	case !s.now().Before(p.expires):
		delete(s.pins, id)
		s.mu.Unlock()
		return 0, ErrPINExpired
	}
	p.busy = true
	s.mu.Unlock()
	done := false
	defer func() {
		s.mu.Lock()
		if done {
			delete(s.pins, id)
		} else {
			p.busy = false
		}
		s.mu.Unlock()
	}()

	tv, info, err := s.plexTV(ctx)
	if err != nil {
		return 0, err
	}
	token, err := tv.CheckPIN(ctx, p.pin)
	switch {
	case errors.Is(err, plextv.ErrPINExpired):
		done = true
		return 0, ErrPINExpired
	case err != nil:
		return 0, plexTVError(err)
	case token == "":
		return 0, nil
	}
	u, err := tv.User(ctx, token)
	if err != nil {
		return 0, plexTVError(err)
	}
	sealed, err := s.Secrets.Seal(token)
	if err != nil {
		return 0, err
	}
	name := u.Username
	if name == "" {
		name = u.Title
	}
	accountID, err := s.Store.SaveMediaLink(ctx, store.MediaLink{
		UserID: userID, Kind: string(mediaserver.KindPlex), ExternalID: strconv.Itoa(u.ID), Name: name, TokenSealed: sealed, At: s.now(),
	})
	if errors.Is(err, store.ErrMediaAccountTaken) {
		done = true
		return 0, ErrAccountTaken
	}
	if err != nil {
		return 0, err
	}
	done = true
	err = s.readServers(ctx, tv, info, accountID, token, sealed)
	// The first sync reads the libraries right away.
	s.SyncNow(userID)
	return accountID, err
}

// Refresh reads the servers and libraries of the user's own link again.
func (s *Service) Refresh(ctx context.Context, userID, accountID int64) error {
	sealed, err := s.Store.MediaAccountToken(ctx, userID, accountID)
	if errors.Is(err, store.ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	token, err := s.Secrets.Open(sealed)
	if err != nil {
		return err
	}
	tv, info, err := s.plexTV(ctx)
	if err != nil {
		return err
	}
	return s.readServers(ctx, tv, info, accountID, token, sealed)
}

// Disconnect removes the user's own link with its tokens. Nothing is asked
// of plex.tv.
//
// The accepted administrator's links on servers the account owned pause:
// they stay with their users, who are told in the bell and see it in their
// settings, and resume by themselves when the same Plex account is
// connected again (what was played meanwhile then comes as suggestions).
func (s *Service) Disconnect(ctx context.Context, userID, accountID int64) error {
	err := s.Store.DeleteMediaAccount(ctx, userID, accountID)
	if errors.Is(err, store.ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	s.syncProblems(ctx)
	return nil
}

// syncProblems brings the bell's notifications of media server problems in
// line with the problems now (store.SyncMediaProblems). A failure is only
// logged: the next round of the loop does it again. The users whose paused
// links resumed are synced at once, so what was played meanwhile comes
// without waiting for the next poll.
func (s *Service) syncProblems(ctx context.Context) {
	resumed, err := s.Store.SyncMediaProblems(ctx, s.now())
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("media: the problems in the bell", "err", err)
		}
		return
	}
	for _, userID := range resumed {
		s.SyncNow(userID)
	}
}

// Accounts lists the user's links with their servers and libraries, from
// the database only.
func (s *Service) Accounts(ctx context.Context, userID int64) ([]store.MediaAccount, error) {
	return s.Store.MediaAccounts(ctx, userID)
}

// UnmatchedCount is how many movies and shows of the user's libraries are
// not matched, from the database only.
func (s *Service) UnmatchedCount(ctx context.Context, userID int64) (int, error) {
	return s.Store.MediaUnmatchedCount(ctx, userID)
}

// Unmatched lists the movies and shows of the user's libraries that are
// not matched, and how many still wait to be matched, from the database only.
func (s *Service) Unmatched(ctx context.Context, userID int64) ([]store.UnmatchedMediaItem, int, error) {
	return s.Store.UnmatchedMediaItems(ctx, userID)
}

// readServers asks plex.tv for the account's servers, checks each one at its
// addresses and stores what the account sees. sealed is the stored form of
// token: what is found is kept only while the account still has it.
func (s *Service) readServers(ctx context.Context, tv *plextv.Client, info plex.ClientInfo, accountID int64, token, sealed string) error {
	servers, err := tv.Resources(ctx, token)
	if errors.Is(err, plextv.ErrUnauthorized) {
		if err := s.Store.SetMediaAccountError(ctx, accountID, sealed, "token_invalid"); err != nil {
			return err
		}
		s.syncProblems(ctx)
		return ErrTokenInvalid
	}
	if err != nil {
		return plexTVError(err)
	}
	seen := make([]store.MediaServerSeen, len(servers))
	errs := make([]error, len(servers))
	var wg sync.WaitGroup
	for i, sv := range servers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			seen[i], errs[i] = s.inspect(ctx, info, sv)
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return err
	}
	if err := s.Store.SaveMediaServers(ctx, accountID, sealed, seen, s.now()); err != nil {
		return err
	}
	// A sign-in again ends its problem; an owner back resumes the links on
	// their servers.
	s.syncProblems(ctx)
	// The Plex accounts on the owned servers are the administrator's page's
	// only: a failure there doesn't fail reading the servers (the sync goes
	// on with the libraries, Check again answers).
	if err := s.readMembers(ctx, tv, accountID, token, sealed, servers, seen); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		slog.Warn("media: the Plex accounts on the servers not stored", "account_id", accountID, "err", err)
	}
	return nil
}

// inspect finds the address of a server that answers as that server (its
// identity, asked without the token, matches), and reads the libraries the
// account can open there. A server that can't be read comes back with its
// problem; the error is only for what is wrong on our side.
func (s *Service) inspect(ctx context.Context, info plex.ClientInfo, sv plextv.Server) (store.MediaServerSeen, error) {
	out := store.MediaServerSeen{Kind: string(mediaserver.KindPlex), MachineID: sv.MachineID, Name: sv.Name, Owned: sv.Owned}
	if sv.AccessToken != "" {
		sealed, err := s.Secrets.Seal(sv.AccessToken)
		if err != nil {
			return out, err
		}
		out.TokenSealed = sealed
	}
	cands := plex.Candidates(sv.Connections)
	if len(cands) == 0 {
		out.Error = "unreachable"
		if len(sv.Connections) > 0 {
			// Every address was plain http outside the user's own networks.
			out.Error = "address_not_allowed"
		}
		return out, nil
	}
	problem := ""
	worse := func(p string) {
		// The most telling problem wins.
		rank := map[string]int{"": 0, "unreachable": 1, "address_not_allowed": 2, "wrong_server": 3, "token_refused": 4}
		if rank[p] > rank[problem] {
			problem = p
		}
	}
	for _, c := range cands {
		cl, err := plex.New(c.URI, sv.AccessToken, plex.Options{Info: info, MachineID: sv.MachineID, AppURL: s.PlexAppURL})
		if err != nil {
			worse("address_not_allowed")
			continue
		}
		ictx, cancel := context.WithTimeout(ctx, identityTimeout)
		id, err := cl.Identity(ictx)
		cancel()
		switch {
		case errors.Is(err, mediaserver.ErrWrongServer):
			// Checked on the new connection itself, before the token went there.
			worse("wrong_server")
			continue
		case errors.Is(err, mediaserver.ErrAddressNotAllowed):
			worse("address_not_allowed")
			continue
		case err != nil:
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			worse("unreachable")
			continue
		case id.MachineID != sv.MachineID:
			// Another server answers at this address: the token must not go there.
			worse("wrong_server")
			continue
		}
		lctx, cancel := context.WithTimeout(ctx, librariesTimeout)
		libs, err := cl.Libraries(lctx)
		cancel()
		if errors.Is(err, mediaserver.ErrUnauthorized) || errors.Is(err, mediaserver.ErrForbidden) {
			// Another address may be a proxy that lets it through.
			worse("token_refused")
			continue
		}
		if errors.Is(err, mediaserver.ErrWrongServer) {
			worse("wrong_server")
			continue
		}
		if err != nil {
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			worse("unreachable")
			continue
		}
		out.Connection, out.ConnectionType = c.URI, connectionType(c)
		for _, l := range libs {
			if l.Type != mediaserver.TypeMovie && l.Type != mediaserver.TypeShow {
				continue
			}
			out.Libraries = append(out.Libraries, store.MediaLibrary{
				Key: l.Key, UUID: l.UUID, Title: l.Title, Type: string(l.Type), ScannedAt: l.ScannedAt,
			})
		}
		return out, nil
	}
	if problem == "" {
		problem = "unreachable"
	}
	out.Error = problem
	return out, nil
}

func connectionType(c plex.Connection) string {
	switch {
	case c.Relay:
		return "relay"
	case c.Local:
		return "local"
	}
	return "remote"
}

// plexTVError keeps a cancelled request as it is and makes everything else
// ErrUnavailable (or ErrTokenInvalid for a refused token).
func plexTVError(err error) error {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case errors.Is(err, plextv.ErrUnauthorized):
		return ErrTokenInvalid
	}
	return ErrUnavailable
}
