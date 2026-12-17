package plexfake

import (
	"crypto/sha256"
	"encoding/hex"
)

// The tokens and ids the fake knows are derived at run time from plain
// phrases, so the source holds nothing that looks like a token. UI tests ask
// for them through GET /fake/plex/tokens.
var (
	// OwnerToken is the plex.tv token of the owner of the home server (and
	// that server's access token for them).
	OwnerToken = fakeToken("owner")
	// FriendToken is the plex.tv token of a friend: the home server is
	// shared with them, and they own the other server.
	FriendToken = fakeToken("friend")
	// KidToken is the plex.tv token of a managed user of the owner's Plex
	// Home without a PIN (the switch to the profile gives it), and
	// KidHomeToken their access token for the home server (Family Movies).
	KidToken     = fakeToken("kid")
	KidHomeToken = fakeToken("kid on home server")
	// TeenToken is the plex.tv token of a managed user of the owner's Plex
	// Home whose profile has a PIN (TeenPIN), and TeenHomeToken their access
	// token for the home server (Movies and TV Shows).
	TeenToken     = fakeToken("teen")
	TeenHomeToken = fakeToken("teen on home server")
	TeenPIN       = fakePIN("teen")
	// FriendHomeToken is the friend's access token for the home server.
	FriendHomeToken = fakeToken("friend on home server")
	// OwnerOtherToken is the owner's access token for the friend's server.
	OwnerOtherToken = fakeToken("owner on other server")

	// HomeMachineID and OtherMachineID are the servers' machine ids.
	HomeMachineID  = fakeID("home server")
	OtherMachineID = fakeID("other server")
)

// fakePIN is a Plex Home PIN: four digits.
func fakePIN(phrase string) string {
	d := sha256.Sum256([]byte("framepage fake plex home pin: " + phrase))
	b := make([]byte, 4)
	for i := range b {
		b[i] = '0' + d[i]%10
	}
	return string(b)
}

// Plex tokens are 20 characters.
func fakeToken(phrase string) string {
	d := sha256.Sum256([]byte("framepage fake plex token: " + phrase))
	return hex.EncodeToString(d[:10])
}

func fakeID(phrase string) string {
	d := sha256.Sum256([]byte("framepage fake plex id: " + phrase))
	return hex.EncodeToString(d[:20])
}

// The plex.tv accounts.
const (
	OwnerID  = 31337001
	FriendID = 31337002
	KidID    = 31337003
	TeenID   = 31337004
)

// The servers, as the paths they are served under (/plex/home, /plex/other).
const (
	Home  = "home"
	Other = "other"
)

// The libraries of the home server. The friend can open Movies and TV Shows,
// not Family Movies.
const (
	LibMovies = "1"
	LibFamily = "2"
	LibTV     = "3"
	// Music and Photos are the owner's only, and Framepage never reads them.
	LibMusic  = "4"
	LibPhotos = "5"
)

// Keys of some items of the home server, for tests.
const (
	KeyArrival      = "1"
	KeyDune         = "2"
	KeyHomeVideo    = "3" // no ids: Plex couldn't match it
	KeyInception    = "4"
	KeyInterstellar = "5"
	KeySolaris      = "6" // no year in its folder; Plex picked the 1972 one
	KeyTotalRecall  = "7" // 1990
	KeyTotalRecall2 = "8" // 2012
	KeyPaddington   = "9"
	KeySpirited     = "10"
	KeyBreakingBad  = "11"
	KeyBB101        = "12"
	KeySeverance    = "17"
	KeySev101       = "18"
	// KeyParasite is the only movie of the friend's server.
	KeyParasite = "1"
)

type item struct {
	key, lib, typ, title string
	year                 int
	guid                 string
	guids                []string
	show                 string // an episode's show key
	season, number       int
	duration             int64 // ms
	added                int64
}

type library struct {
	key, uuid, typ, title string
	// size: how many tracks or photos a music or photo library has (it
	// holds no items: Framepage never reads them, it only counts them).
	size int
}

// addedAt of every item: a fixed time, so answers don't change between runs.
const added = 1796746360

func movie(key, lib, title string, year int, plexID string, imdb, tmdb, tvdb string) item {
	it := item{key: key, lib: lib, typ: "movie", title: title, year: year, duration: 120000, added: added}
	if plexID == "" {
		it.guid = "local://" + key
		return it
	}
	it.guid = "plex://movie/" + plexID
	for _, g := range []string{"imdb://" + imdb, "tmdb://" + tmdb, "tvdb://" + tvdb} {
		if g[len(g)-1] != '/' {
			it.guids = append(it.guids, g)
		}
	}
	return it
}

func show(key, title string, year int, plexID, imdb, tmdb, tvdb string) item {
	return item{key: key, lib: LibTV, typ: "show", title: title, year: year, added: added,
		guid: "plex://show/" + plexID, guids: []string{"imdb://" + imdb, "tmdb://" + tmdb, "tvdb://" + tvdb}}
}

func episode(key, showKey, title string, season, number int, plexID, tmdb, tvdb string) item {
	return item{key: key, lib: LibTV, typ: "episode", title: title, show: showKey, season: season, number: number,
		duration: 120000, added: added, guid: "plex://episode/" + plexID,
		guids: []string{"tmdb://" + tmdb, "tvdb://" + tvdb}}
}

// homeLibrary mirrors the test Plex (docs/development.md): its movies with
// the ids Plex's agent gave them, the two Total Recalls, Solaris without a
// year in the folder (matched to 1972), a home video Plex couldn't match, a
// second movie library not shared with the friend, and two series with
// seasons. Severance's episodes have the fake TMDB's episode ids, so they
// can be found in its catalog.
func homeLibrary() ([]library, []item) {
	libs := []library{
		{LibMovies, "f1c1a0de-0001-4000-8000-000000000001", "movie", "Movies", 0},
		{LibFamily, "f1c1a0de-0002-4000-8000-000000000002", "movie", "Family Movies", 0},
		{LibTV, "f1c1a0de-0003-4000-8000-000000000003", "show", "TV Shows", 0},
		{LibMusic, "f1c1a0de-0004-4000-8000-000000000004", "artist", "Music", 1240},
		{LibPhotos, "f1c1a0de-0005-4000-8000-000000000005", "photo", "Photos", 3812},
	}
	items := []item{
		movie(KeyArrival, LibMovies, "Arrival", 2016, "5d776b83fb0d55001f56a04b", "tt2543164", "329865", "219"),
		movie(KeyDune, LibMovies, "Dune", 2021, "5d776cac47dd6e001f6ee059", "tt1160419", "438631", "6187"),
		movie(KeyHomeVideo, LibMovies, "Framepage Home Video", 2019, "", "", "", ""),
		movie(KeyInception, LibMovies, "Inception", 2010, "5d7768ba96b655001fdc0408", "tt1375666", "27205", "97"),
		movie(KeyInterstellar, LibMovies, "Interstellar", 2014, "5d776830880197001ec967c8", "tt0816692", "157336", "128"),
		movie(KeySolaris, LibMovies, "Solaris", 1972, "5d7768254de0ee001fcc7f1a", "tt0069293", "593", "1373"),
		movie(KeyTotalRecall, LibMovies, "Total Recall", 1990, "5d77682b8a7b5f001f7a3a2e", "tt0100802", "861", "1011"),
		movie(KeyTotalRecall2, LibMovies, "Total Recall", 2012, "5d77698f8a7b5f001f7c1f8d", "tt1386703", "64635", "2290"),
		movie(KeyPaddington, LibFamily, "Paddington", 2014, "5d7769a4ad5437001f74e4e6", "tt1109624", "116149", "1823"),
		movie(KeySpirited, LibFamily, "Spirited Away", 2001, "5d77682685cbd4001f86a51f", "tt0245429", "129", "39"),
		show(KeyBreakingBad, "Breaking Bad", 2008, "5d9c083402391c001f583d09", "tt0903747", "1396", "81189"),
		episode(KeyBB101, KeyBreakingBad, "Pilot", 1, 1, "5d9c0fc37b5c2e001e6a7045", "62085", "349232"),
		episode("13", KeyBreakingBad, "Cat's in the Bag...", 1, 2, "5d9c0fc37b5c2e001e6a7046", "62086", "349235"),
		episode("14", KeyBreakingBad, "...And the Bag's in the River", 1, 3, "5d9c0fc37b5c2e001e6a7047", "62087", "349236"),
		episode("15", KeyBreakingBad, "Seven Thirty-Seven", 2, 1, "5d9c0fc37b5c2e001e6a7050", "62092", "438906"),
		episode("16", KeyBreakingBad, "Grilled", 2, 2, "5d9c0fc37b5c2e001e6a7051", "62093", "438907"),
		show(KeySeverance, "Severance", 2022, "5f5c1d1e6c4a0f002d8c9b11", "tt11280740", "95396", "371980"),
		episode(KeySev101, KeySeverance, "Good News About Hell", 1, 1, "6015a6c1a2e6a1002c4c4a01", "4101", "8257452"),
		episode("19", KeySeverance, "Half Loop", 1, 2, "6015a6c1a2e6a1002c4c4a02", "4102", "8257453"),
	}
	return libs, items
}

// otherLibrary is the friend's own server: one library, one movie.
func otherLibrary() ([]library, []item) {
	libs := []library{{"1", "f1c1a0de-0101-4000-8000-000000000101", "movie", "Movies", 0}}
	items := []item{movie(KeyParasite, "1", "Parasite", 2019, "5d776ae2594b2b001e6dbc45", "tt6751668", "496243", "4390")}
	return libs, items
}
