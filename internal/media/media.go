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
	// ErrAccountTaken: another Framepage user connected this Plex account or
	// Plex Home profile.
	ErrAccountTaken = errors.New("media: the Plex account belongs to another account")
	// ErrTokenInvalid: plex.tv refused the account's token; sign in again.
	ErrTokenInvalid = errors.New("media: plex.tv refused the sign-in")
	// ErrUnavailable: plex.tv did not answer.
	ErrUnavailable = errors.New("media: plex.tv unavailable")
	// ErrNotFound: the user has no such link.
	ErrNotFound = errors.New("media: no such link")
	// ErrBusy: another request of the same sign-in is asking plex.tv now.
	ErrBusy = errors.New("media: the sign-in is busy")
	// ErrProfileNotFound: the sign-in has no such Plex Home profile.
	ErrProfileNotFound = errors.New("media: no such Plex Home profile")
	// ErrProfilePINRequired: the profile has a PIN and none was given.
	ErrProfilePINRequired = errors.New("media: the profile's PIN is required")
	// ErrProfilePIN: plex.tv refused the profile's PIN.
	ErrProfilePIN = errors.New("media: wrong PIN of the profile")
	// ErrLibraryNotAllowed: a library the account doesn't see, or one
	// Framepage can't read (music, photos).
	ErrLibraryNotAllowed = errors.New("media: the library can't be read")
	// ErrLibraryTypeOff: a library of a type of titles the user turned off
	// (movies, series), not read already.
	ErrLibraryTypeOff = errors.New("media: the library's type of titles is turned off")
	// ErrItemNotFound: no such item that isn't matched in the user's libraries.
	ErrItemNotFound = errors.New("media: no such item")
)

// Store is what the service needs from the database (*store.Store).
type Store interface {
	PlexClientID(ctx context.Context) (string, error)
	SaveMediaLink(ctx context.Context, l store.MediaLink) (int64, error)
	MediaServerAccountToken(ctx context.Context, accountID, mediaServerAccountID int64) (string, error)
	SetMediaServerAccountError(ctx context.Context, mediaServerAccountID int64, tokenSealed, code string) error
	SaveMediaServers(ctx context.Context, mediaServerAccountID int64, tokenSealed string, servers []store.MediaServerSeen, now time.Time) error
	DeleteMediaServerAccount(ctx context.Context, accountID, mediaServerAccountID int64) error
	MediaServerAccounts(ctx context.Context, accountID int64) ([]store.MediaServerAccount, error)
	MediaServerAccountSyncable(ctx context.Context, mediaServerAccountID int64, tokenSealed string) (bool, error)
	MediaUnmatchedCount(ctx context.Context, accountID int64) (int, error)
	SetMediaLibraryChoices(ctx context.Context, accountID, mediaServerAccountID int64, libs []store.MediaLibraryRef, types []string, now time.Time) (bool, error)
	SetMediaItemIgnored(ctx context.Context, accountID, itemID int64, ignored bool, now time.Time) error

	// The sync (sync.go).
	MediaServerAccountsToSync(ctx context.Context, accountID int64, syncedBefore time.Time) ([]store.MediaSyncAccount, error)
	FinishFirstRead(ctx context.Context, mediaServerAccountID int64, ready bool, now time.Time) (bool, error)
	NotifyImportReady(ctx context.Context, mediaServerAccountID int64, now time.Time) error
	MediaSyncedAccount(ctx context.Context, mediaServerAccountID int64, tokenSealed string, at time.Time) error
	MediaScanTargets(ctx context.Context, mediaServerAccountID int64) ([]store.MediaScanTarget, error)
	SetMediaAccessError(ctx context.Context, serverID, mediaServerAccountID int64, tokenSealed, code string, at time.Time) error
	SaveMediaServerItems(ctx context.Context, serverID int64, libraryKey string, items []store.MediaServerItemSeen, seenAt time.Time) error
	FinishMediaLibraryScan(ctx context.Context, serverID int64, libraryKey string, scanStart, at time.Time) (int64, error)
	MediaServerItemsToMatch(ctx context.Context, limit int) ([]store.MediaServerItemToMatch, error)
	SaveMediaMatches(ctx context.Context, matches []store.MediaMatch, at time.Time) error

	// The poll (watch.go).
	MediaPollTargets(ctx context.Context, mediaServerAccountID int64, polledBefore time.Time) ([]store.MediaPollTarget, error)
	MediaPolled(ctx context.Context, serverID, mediaServerAccountID int64, tokenSealed string, c store.MediaPollCursors, at time.Time) error
	SaveMediaStates(ctx context.Context, t store.MediaPollTarget, states []store.MediaStateSeen, now time.Time) ([]string, error)
	SaveMediaPlays(ctx context.Context, t store.MediaPollTarget, plays []store.MediaPlaySeen) ([]string, error)
	MediaStateKeysToCheck(ctx context.Context, serverID, mediaServerAccountID int64) ([]string, error)
	ClearMediaStates(ctx context.Context, t store.MediaPollTarget, keys []string, now time.Time) error

	// The daily check and the bell's problems (watch.go).
	MediaFullChecked(ctx context.Context, t store.MediaPollTarget, at time.Time) error
	MediaWatchedKeys(ctx context.Context, serverID, mediaServerAccountID int64) ([]string, error)
	SyncMediaProblems(ctx context.Context, now time.Time) error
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
	// pinLife is how long a sign-in waits when plex.tv doesn't say, and the
	// longest it waits whatever plex.tv says.
	pinLife = 15 * time.Minute
	// choiceLife is how long the token of the account that entered the
	// code waits in memory for the user to pick a Plex Home profile.
	choiceLife = 10 * time.Minute
)

// Service links accounts. One per Framepage server: it keeps the sign-ins in
// progress in memory (a PIN lives a few minutes).
type Service struct {
	Store   Store
	Secrets Sealer
	// PlexTVURL is plex.tv (plextv.DefaultURL when empty) and PlexAppURL
	// Plex's web app (plex.DefaultAppURL, for links to items); tests point
	// them at the fake.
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

// A sign-in in progress (docs/media-servers.md, "Connecting Plex"). It is
// kept only in this server's memory, never in the database: once the code
// is entered on plex.tv/link, the token of the account that entered it
// (signedIn) is held here while the user picks their Plex Home profile, at
// most choiceLife, and is forgotten when the profile is connected, the
// sign-in expires or the user starts another one. A restart forgets it too:
// the user then starts again.
type pending struct {
	accountID int64
	pin       plextv.PIN
	expires   time.Time
	busy      bool // a request is asking plex.tv right now
	// dropped: the sign-in was forgotten while a request was asking
	// plex.tv; that request forgets its token when it ends.
	dropped bool

	// signedIn is the token of the account that entered the code, ""
	// until it was entered. Never stored, logged or answered.
	signedIn string
	// profiles are the account's Plex Home profiles when it has others
	// than itself (the user picks one); nil until they were read.
	profiles []Profile
}

// Profile is a Plex Home profile the user can pick, as they see it.
type Profile struct {
	ID    int    // plex.tv's id of the profile
	Name  string // the name shown in Plex
	Admin bool   // the Home's owner
	// Managed: a managed user (no plex.tv account of their own).
	Managed bool
	// Protected: picking it needs the profile's PIN.
	Protected bool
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
	return plextv.New(s.PlexTVURL, info), info, nil
}

// PIN is a sign-in in progress, as the user sees it.
type PIN struct {
	ID        string // Framepage's id of the sign-in, not plex.tv's
	Code      string // the short code to enter on LinkURL
	LinkURL   string // plex.tv/link
	ExpiresAt time.Time
	// ExpiresIn is how long the code still lives by the server's clock, at
	// most pinLife: the web app counts down from it, not by its own clock.
	ExpiresIn time.Duration
}

// SignIn is how far a sign-in got: State is SignInWaiting (the code was not
// entered yet), SignInChooseProfile (Profiles lists the Plex Home profiles
// to pick from) or SignInLinked (AccountID is the connected account).
type SignIn struct {
	State                string
	Profiles             []Profile
	MediaServerAccountID int64
}

// States of a sign-in.
const (
	SignInWaiting       = "waiting"
	SignInChooseProfile = "choose_profile"
	SignInLinked        = "linked"
)

// sweep forgets the sign-ins that expired (with any token they held).
// Called with s.mu held.
func (s *Service) sweep(now time.Time) {
	for k, v := range s.pins {
		if !now.Before(v.expires) {
			s.forget(k, v)
		}
	}
}

// forget drops a sign-in with the token it holds; one a request is using
// right now keeps its token until that request ends (release), but can't
// be used again. Called with s.mu held.
func (s *Service) forget(id string, p *pending) {
	if s.pins[id] == p {
		delete(s.pins, id)
	}
	if p.busy {
		p.dropped = true
		return
	}
	p.signedIn = ""
}

// StartPIN starts a sign-in to Plex for the user: a short code that whoever
// is signed in to the right Plex account enters on plex.tv/link. The user's
// earlier sign-ins in progress are forgotten.
func (s *Service) StartPIN(ctx context.Context, accountID int64) (PIN, error) {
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
	// plex.tv's time, else pinLife; never longer than pinLife, whatever
	// plex.tv's clock says.
	exp := p.ExpiresAt
	if exp.IsZero() || exp.Before(now) || exp.After(now.Add(pinLife)) {
		exp = now.Add(pinLife)
	}
	s.mu.Lock()
	if s.pins == nil {
		s.pins = map[string]*pending{}
	}
	s.sweep(now)
	for k, v := range s.pins {
		if v.accountID == accountID {
			s.forget(k, v)
		}
	}
	s.pins[id] = &pending{accountID: accountID, pin: p, expires: exp}
	s.mu.Unlock()
	return PIN{ID: id, Code: p.Code, LinkURL: plextv.LinkURL, ExpiresAt: exp, ExpiresIn: exp.Sub(now)}, nil
}

// take marks the user's sign-in busy (one request at a time), or answers
// why it can't: ErrPINNotFound, ErrPINExpired, or nil with nil when another
// request is asking right now. The caller calls release.
func (s *Service) take(accountID int64, id string) (*pending, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.pins[id]
	switch {
	case p == nil || p.accountID != accountID:
		return nil, ErrPINNotFound
	case p.busy:
		return nil, nil
	case !s.now().Before(p.expires):
		p.signedIn = ""
		delete(s.pins, id)
		return nil, ErrPINExpired
	}
	p.busy = true
	return p, nil
}

// release ends a request of a sign-in; done forgets it with its token.
func (s *Service) release(id string, p *pending, done bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p.busy = false
	if done || p.dropped {
		s.forget(id, p)
	}
}

// stale answers whether the sign-in was forgotten while a request used it.
func (s *Service) stale(p *pending) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return p.dropped
}

// CheckPIN asks plex.tv once whether the code was entered. Not yet:
// SignInWaiting. Entered by an account with a Plex Home that has other
// profiles: SignInChooseProfile with the profiles (asked again, it answers
// them from memory). Otherwise the account is connected to the user and
// SignInLinked comes back at once; its servers and libraries are read by
// its first sync, in the background.
func (s *Service) CheckPIN(ctx context.Context, accountID int64, id string) (SignIn, error) {
	p, err := s.take(accountID, id)
	if p == nil {
		return SignIn{State: SignInWaiting}, err
	}
	done := false
	defer func() { s.release(id, p, done) }()
	if p.profiles != nil {
		return SignIn{State: SignInChooseProfile, Profiles: p.profiles}, nil
	}

	tv, _, err := s.plexTV(ctx)
	if err != nil {
		return SignIn{}, err
	}
	if p.signedIn == "" {
		token, err := tv.CheckPIN(ctx, p.pin)
		switch {
		case errors.Is(err, plextv.ErrPINExpired):
			done = true
			return SignIn{}, ErrPINExpired
		case err != nil:
			return SignIn{}, plexTVError(err)
		case token == "":
			return SignIn{State: SignInWaiting}, nil
		}
		p.signedIn = token
		// The token waits in memory for the choice of a profile no longer
		// than choiceLife, also when nobody asks again.
		s.mu.Lock()
		p.expires = s.now().Add(choiceLife)
		s.mu.Unlock()
		time.AfterFunc(choiceLife, func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.forget(id, p)
		})
	}
	home, err := tv.HomeUsers(ctx, p.signedIn)
	switch {
	case errors.Is(err, plextv.ErrForbidden), errors.Is(err, plextv.ErrNotFound):
		// No Plex Home: the account itself is connected.
		home = nil
	case err != nil:
		return SignIn{}, plexTVError(err)
	}
	if len(home) > 1 {
		profiles := make([]Profile, 0, len(home))
		for _, h := range home {
			profiles = append(profiles, Profile{ID: h.ID, Name: h.Title, Admin: h.Admin, Managed: h.Restricted, Protected: h.Protected})
		}
		p.profiles = profiles
		if s.stale(p) {
			// Another sign-in replaced it meanwhile.
			return SignIn{}, ErrPINNotFound
		}
		return SignIn{State: SignInChooseProfile, Profiles: profiles}, nil
	}
	if s.stale(p) {
		// Replaced or expired meanwhile: nothing is connected.
		return SignIn{}, ErrPINNotFound
	}
	mediaServerAccountID, err := s.link(ctx, tv, accountID, p.signedIn, "")
	if mediaServerAccountID != 0 || errors.Is(err, ErrAccountTaken) {
		done = true
	}
	if err != nil {
		return SignIn{}, err
	}
	return SignIn{State: SignInLinked, MediaServerAccountID: mediaServerAccountID}, nil
}

// ChooseProfile connects the Plex Home profile the user picked (pin is its
// PIN, "" for a profile without one). The token of the account that entered
// the code is used only to switch to the profile, and is forgotten once the
// profile is connected; the profile's own token is what is stored.
// ErrProfileNotFound: no such profile in the library; ErrProfilePINRequired
// and ErrProfilePIN: the PIN is missing or wrong (the user may try again).
// Like CheckPIN, it answers once the profile is connected; its servers are
// read in the background.
func (s *Service) ChooseProfile(ctx context.Context, accountID int64, id string, profileID int, pin string) (int64, error) {
	p, err := s.take(accountID, id)
	if p == nil {
		if err == nil {
			err = ErrBusy
		}
		return 0, err
	}
	done := false
	defer func() { s.release(id, p, done) }()
	if p.profiles == nil {
		// The code wasn't entered yet, or the account has no other profiles.
		return 0, ErrProfileNotFound
	}
	var prof *Profile
	for i := range p.profiles {
		if p.profiles[i].ID == profileID {
			prof = &p.profiles[i]
		}
	}
	switch {
	case prof == nil:
		return 0, ErrProfileNotFound
	case prof.Protected && pin == "":
		return 0, ErrProfilePINRequired
	}
	if !prof.Protected {
		pin = ""
	}
	tv, _, err := s.plexTV(ctx)
	if err != nil {
		return 0, err
	}
	token, err := tv.SwitchHomeUser(ctx, p.signedIn, profileID, pin)
	switch {
	case (errors.Is(err, plextv.ErrUnauthorized) || errors.Is(err, plextv.ErrForbidden)) && prof.Protected:
		return 0, ErrProfilePIN
	case err != nil:
		return 0, plexTVError(err)
	}
	if s.stale(p) {
		// Replaced or expired meanwhile: nothing is connected.
		return 0, ErrPINNotFound
	}
	mediaServerAccountID, err := s.link(ctx, tv, accountID, token, prof.Name)
	if mediaServerAccountID != 0 || errors.Is(err, ErrAccountTaken) {
		// The profile is connected (or is someone else's): the account's
		// token is forgotten either way.
		done = true
	}
	return mediaServerAccountID, err
}

// link connects the Plex account (or Home profile) whose token this is to
// the user and starts its first sync, which reads its servers and libraries
// in the background: checking a server's addresses one after another can
// take minutes (each address that doesn't answer costs identityTimeout),
// far longer than a request may wait. profile is the name of the Plex Home
// profile picked ("" without a choice: the account's plex.tv user name is
// shown).
func (s *Service) link(ctx context.Context, tv *plextv.Client, accountID int64, token, profile string) (int64, error) {
	u, err := tv.User(ctx, token)
	if err != nil {
		return 0, plexTVError(err)
	}
	sealed, err := s.Secrets.Seal(token)
	if err != nil {
		return 0, err
	}
	name := profile
	if name == "" {
		name = u.Username
	}
	if name == "" {
		name = u.Title
	}
	mediaServerAccountID, err := s.Store.SaveMediaLink(ctx, store.MediaLink{
		AccountID: accountID, Kind: string(mediaserver.KindPlex), ExternalID: strconv.Itoa(u.ID), Name: name, TokenSealed: sealed, At: s.now(),
	})
	if errors.Is(err, store.ErrMediaServerAccountTaken) {
		return 0, ErrAccountTaken
	}
	if err != nil {
		return 0, err
	}
	// A sign-in again ends the problem of a refused one in the bell.
	s.syncProblems(ctx)
	s.syncAgain(accountID)
	return mediaServerAccountID, nil
}

// CheckAgain ("Check again") asks the background sync to read the servers
// and libraries of the user's accounts again, as "Sync now" does (a sync of
// the user that runs right now reads them already, so pressing again doesn't
// queue another); like connecting, it doesn't wait for it (checking the
// addresses can take long). ErrNotFound: the user has no such account.
func (s *Service) CheckAgain(ctx context.Context, accountID, mediaServerAccountID int64) error {
	_, err := s.Store.MediaServerAccountToken(ctx, accountID, mediaServerAccountID)
	if errors.Is(err, store.ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	s.SyncNow(accountID)
	return nil
}

// Refresh reads the servers and libraries of the user's account now, in
// the caller's request (the API tests use it to read them at once).
func (s *Service) Refresh(ctx context.Context, accountID, mediaServerAccountID int64) error {
	sealed, err := s.Store.MediaServerAccountToken(ctx, accountID, mediaServerAccountID)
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
	return s.readServers(ctx, tv, info, mediaServerAccountID, token, sealed)
}

// Disconnect removes the user's account with its tokens. Nothing is asked
// of plex.tv.
func (s *Service) Disconnect(ctx context.Context, accountID, mediaServerAccountID int64) error {
	err := s.Store.DeleteMediaServerAccount(ctx, accountID, mediaServerAccountID)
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
// logged: the next round of the loop does it again.
func (s *Service) syncProblems(ctx context.Context) {
	if err := s.Store.SyncMediaProblems(ctx, s.now()); err != nil && ctx.Err() == nil {
		slog.Error("media: the problems in the bell", "err", err)
	}
}

// Accounts lists the user's links with their servers and libraries, from
// the database only.
func (s *Service) Accounts(ctx context.Context, accountID int64) ([]store.MediaServerAccount, error) {
	return s.Store.MediaServerAccounts(ctx, accountID)
}

// ChooseLibraries makes libs the libraries of the user's account that
// Framepage reads (docs/media-servers.md, "Import from Plex"). The others
// are off at once. The first choice starts the account's first read, and a
// library turned on later is read the same way: in the background, the
// sync woken now (also while one of the user's runs). A library of a type
// of titles not in types (the user's library types) can't be turned on.
func (s *Service) ChooseLibraries(ctx context.Context, accountID, mediaServerAccountID int64, libs []store.MediaLibraryRef, types []string) error {
	read, err := s.Store.SetMediaLibraryChoices(ctx, accountID, mediaServerAccountID, libs, types, s.now())
	switch {
	case errors.Is(err, store.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, store.ErrLibraryNotAllowed):
		return ErrLibraryNotAllowed
	case errors.Is(err, store.ErrLibraryTypeOff):
		return ErrLibraryTypeOff
	case err != nil:
		return err
	}
	if read {
		s.syncAgain(accountID)
	}
	return nil
}

// SetIgnored ignores, or shows again, an item of the user's libraries that
// isn't matched.
func (s *Service) SetIgnored(ctx context.Context, accountID, itemID int64, ignored bool) error {
	err := s.Store.SetMediaItemIgnored(ctx, accountID, itemID, ignored, s.now())
	if errors.Is(err, store.ErrNotFound) {
		return ErrItemNotFound
	}
	return err
}

// UnmatchedCount is how many movies and series of the user's libraries are
// not matched, from the database only.
func (s *Service) UnmatchedCount(ctx context.Context, accountID int64) (int, error) {
	return s.Store.MediaUnmatchedCount(ctx, accountID)
}

// readServers asks plex.tv for the account's servers, checks each one at its
// addresses and stores what the account sees. sealed is the stored form of
// token: what is found is kept only while the account still has it.
func (s *Service) readServers(ctx context.Context, tv *plextv.Client, info plex.ClientInfo, mediaServerAccountID int64, token, sealed string) error {
	servers, err := tv.Resources(ctx, token)
	if errors.Is(err, plextv.ErrUnauthorized) {
		if err := s.Store.SetMediaServerAccountError(ctx, mediaServerAccountID, sealed, "token_invalid"); err != nil {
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
	if err := s.Store.SaveMediaServers(ctx, mediaServerAccountID, sealed, seen, s.now()); err != nil {
		return err
	}
	// A sign-in again ends its problem.
	s.syncProblems(ctx)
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
	// Every address is asked for its identity at once: one after another,
	// each address that doesn't answer would cost identityTimeout, and a
	// real Plex lists many. The answers are then taken in the order of
	// preference (plex.Candidates), so the best address that answers wins
	// as before, and the token goes only to an address whose identity
	// matched, one at a time.
	probes := make([]chan probe, len(cands))
	pctx, stop := context.WithCancel(ctx)
	defer stop()
	for i, c := range cands {
		probes[i] = make(chan probe, 1)
		go func() {
			cl, err := plex.New(c.URI, sv.AccessToken, plex.Options{Info: info, MachineID: sv.MachineID, AppURL: s.PlexAppURL})
			if err != nil {
				probes[i] <- probe{}
				return
			}
			ictx, cancel := context.WithTimeout(pctx, identityTimeout)
			id, err := cl.Identity(ictx)
			cancel()
			probes[i] <- probe{cl: cl, id: id, err: err}
		}()
	}
	for i, c := range cands {
		pr := <-probes[i]
		cl, id, err := pr.cl, pr.id, pr.err
		if cl == nil {
			worse("address_not_allowed")
			continue
		}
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
		// Every library, music and photos too: the user sees them all when
		// choosing what to read, with their sizes (a size that can't be
		// asked now is 0).
		sctx, cancel := context.WithTimeout(ctx, librariesTimeout)
		for _, l := range libs {
			size, episodes, err := cl.LibrarySize(sctx, l)
			if err != nil && ctx.Err() != nil {
				cancel()
				return out, ctx.Err()
			}
			out.Libraries = append(out.Libraries, store.MediaLibrary{
				Key: l.Key, UUID: l.UUID, Title: l.Title, Type: string(l.Type), ScannedAt: l.ScannedAt,
				Size: size, Episodes: episodes,
			})
		}
		cancel()
		return out, nil
	}
	if problem == "" {
		problem = "unreachable"
	}
	out.Error = problem
	return out, nil
}

// probe is the identity one address of a server answered.
type probe struct {
	cl  *plex.Client // nil: the address is not allowed
	id  plex.Identity
	err error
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
