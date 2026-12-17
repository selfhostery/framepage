// Package mediaserver is what Framepage needs from a media server (Plex now,
// Jellyfin later): its libraries, the items in them with their external ids,
// what an account did with them, the plays in its history and a link that
// opens an item in the server's own app. Each kind of server has its own
// client behind the Source interface (internal/mediaserver/plex for Plex).
// docs/media-servers.md is the plan.
package mediaserver

import (
	"context"
	"errors"
	"time"
)

// Kind is the kind of a media server, as stored with servers and accounts.
type Kind string

// The kinds of media servers.
const (
	KindPlex Kind = "plex"
)

// ItemType is what an item is.
type ItemType string

// The item types Framepage reads. A library holds movies or series (`show`, as Plex calls them); episodes
// belong to a series.
const (
	TypeMovie   ItemType = "movie"
	TypeShow    ItemType = "show"
	TypeEpisode ItemType = "episode"
)

// Errors callers can check with errors.Is. A client never puts a token or a
// full address in an error.
var (
	// ErrUnauthorized: the server refused the token (401). The account needs
	// to sign in again.
	ErrUnauthorized = errors.New("mediaserver: token refused")
	// ErrForbidden: the token is valid, but this account may not ask that
	// (403), like a friend asking for the owner's watch history.
	ErrForbidden = errors.New("mediaserver: not allowed for this account")
	// ErrNotFound: the item or library is not on the server (any more).
	ErrNotFound = errors.New("mediaserver: not found")
	// ErrUnavailable: the server did not answer, or answered with an error or
	// something that could not be read.
	ErrUnavailable = errors.New("mediaserver: server unavailable")
	// ErrAddressNotAllowed: the address is plain http outside the user's own
	// networks (see AllowedAddr).
	ErrAddressNotAllowed = errors.New("mediaserver: plain http only to addresses of your own networks")
	// ErrWrongServer: another server, or another device, answers at the
	// address; no token was sent to it.
	ErrWrongServer = errors.New("mediaserver: another server answers at this address")
	// ErrNoHistory: this kind of server keeps no history of plays.
	ErrNoHistory = errors.New("mediaserver: no watch history on this server")
)

// IDs are an item's ids in outside catalogs. Zero values mean unknown.
type IDs struct {
	TMDB int    // for an episode, TMDB's id of the episode
	IMDb string // "tt0816692"
	TVDB int
}

// Empty is true when no id is known.
func (i IDs) Empty() bool { return i.TMDB == 0 && i.IMDb == "" && i.TVDB == 0 }

// Library is one library of a server.
type Library struct {
	Key   string // the server's id of the library
	UUID  string // stable even if the key changes
	Title string // "Movies"
	// Type is TypeMovie or TypeShow for what Framepage reads; other kinds
	// (Plex's "artist", "photo") are listed too, only to be shown.
	Type      ItemType
	ScannedAt time.Time
	// Changed grows whenever a scan changed something; 0 when the kind has no
	// such counter.
	Changed int64
}

// State is what the account that asks did with an item, as the server says.
// Zero values mean unset.
type State struct {
	ViewCount    int
	LastViewedAt time.Time
	// ViewOffset is where a play in progress stopped; 0 when none.
	ViewOffset time.Duration
	// Rating is the account's rating, 0 to 10 (halves kept); nil when none.
	Rating      *float64
	LastRatedAt time.Time
	// For a series: its episodes and how many of them are watched.
	Leaves, ViewedLeaves int
}

// Item is a movie, a series or an episode on a server.
type Item struct {
	Key        string // the server's id of the item (Plex ratingKey); changes when it is removed and added again
	LibraryKey string
	Type       ItemType
	Title      string
	Year       int    // 0 when unknown
	GUID       string // the server's own id of what the item is ("plex://movie/…", "local://3")
	IDs        IDs
	Duration   time.Duration // 0 when unknown
	// File is a movie's (first) file on the server, "" when not listed.
	File string
	// For an episode: its series' key, season and number.
	ShowKey        string
	Season, Number int
	AddedAt        time.Time
	UpdatedAt      time.Time // when the metadata changed (not when someone watched)
	State          State
}

// Play is one row of a server's watch history.
type Play struct {
	ID         string // the server's id of the row; grows with every row
	ItemKey    string // "" when the item was deleted since
	LibraryKey string
	Type       ItemType
	Title      string // an episode's own title
	ShowTitle  string // for an episode
	Season     int
	Number     int
	ViewedAt   time.Time
	AccountID  string // the server's id of the account that played it
}

// Page asks for part of a long list. Size 0 means the client's default.
type Page struct {
	Start, Size int
}

// Change is what ChangedSince looks at.
type Change string

// The kinds of changes.
const (
	// ChangeViewed: started, finished or marked watched since then.
	ChangeViewed Change = "viewed"
	// ChangeRated: rated since then.
	ChangeRated Change = "rated"
)

// Source is one account's view of one server: every call answers with what
// that account can open, and states are that account's own.
type Source interface {
	// Libraries lists the libraries the account can open.
	Libraries(ctx context.Context) ([]Library, error)
	// LibraryItems lists one page of the movies, shows or episodes of a
	// library (typ TypeEpisode for a series library's episodes), and the total.
	LibraryItems(ctx context.Context, libraryKey string, typ ItemType, page Page) ([]Item, int, error)
	// ItemsByKey reads the given items again; the ones that are gone are
	// left out.
	ItemsByKey(ctx context.Context, keys []string) ([]Item, error)
	// ChangedSince lists one page of the items of a type (in every library)
	// whose state changed at or after since, and the total.
	ChangedSince(ctx context.Context, change Change, typ ItemType, since time.Time, page Page) ([]Item, int, error)
	// PlaysSince lists one page of the history at or after since, oldest
	// first, and the total; accountID "" for every account the token may see.
	// ErrNoHistory when the kind has none, ErrForbidden when the account may
	// not read it.
	PlaysSince(ctx context.Context, since time.Time, accountID string, page Page) ([]Play, int, error)
	// ItemURL is the address that opens the item in the server's web app.
	ItemURL(itemKey string) string
}
