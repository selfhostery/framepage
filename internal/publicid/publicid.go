// Package publicid makes the ids that people and clients see, such as
// /movies/k7m2x9q4ta. An id encodes where a title comes from (the source, the
// kind of title and the source's own id), so:
//
//   - the same movie gets the same id on every server;
//   - an id can be given out for a movie that isn't in the catalog yet (a
//     search result), and the server turns it back into the source's id to
//     import the movie when it is opened or added;
//   - addresses and API answers never show the source's ids.
//
// It is an encoding, not a secret: the key is in this file, so anyone can
// decode an id. Permissions are decided by the server, never by an id being
// hard to guess.
//
// The encoding is a small Feistel cipher over 50 bits with a fixed key, so
// neighbouring source ids give unrelated-looking ids, and two titles never
// share one (it is a one-to-one mapping). Changing the key or the layout
// changes every id: don't.
package publicid

import (
	"crypto/sha256"
	"encoding/binary"
	"strings"
)

// Len is the length of an id: 10 characters of 5 bits.
const Len = 10

// alphabet is Crockford's base32 in lower case: no i, l, o or u, so an id is
// easy to read and type.
const alphabet = "0123456789abcdefghjkmnpqrstvwxyz"

// The 50 bits before encryption: kindBits for the kind, the rest for the
// source's own id (up to 2^46-1, far beyond TMDB's and IMDb's numbers).
const (
	totalBits = 5 * Len
	kindBits  = 4
	numBits   = totalBits - kindBits
	halfBits  = totalBits / 2
	halfMask  = 1<<halfBits - 1
	rounds    = 6
	// MaxSourceID is the largest source id an id can hold.
	MaxSourceID = 1<<numBits - 1
)

// Kind is where a thing comes from: a source and what it is (a movie, a person, a collection).
type Kind struct {
	Source string // "tmdb", "openlibrary", "anilist"
	Type   string // "movie", "person", "collection", "series"; "work", "author"; "manga", "staff"
}

// kinds numbers the known kinds. 0 is never used, so a random string is
// unlikely to decode to a known kind. Add new kinds at the end; never reuse
// or renumber one.
var kinds = []Kind{
	1: {"tmdb", "movie"},
	2: {"tmdb", "person"},
	3: {"tmdb", "collection"},
	4: {"tmdb", "series"},
	5: {"openlibrary", "work"},
	6: {"openlibrary", "author"},
	7: {"anilist", "manga"},
	8: {"anilist", "staff"},
}

// TMDBMovie is the kind of a movie from TMDB.
var TMDBMovie = kinds[1]

// TMDBPerson is the kind of a person (cast or crew) from TMDB.
var TMDBPerson = kinds[2]

// TMDBCollection is the kind of a franchise (TMDB calls it a collection).
var TMDBCollection = kinds[3]

// TMDBSeries is the kind of a TV series from TMDB (its ids are their own
// range, apart from movies').
var TMDBSeries = kinds[4]

// OpenLibraryWork is the kind of a book: a work on Open Library (its number,
// OL81633W → 81633).
var OpenLibraryWork = kinds[5]

// OpenLibraryAuthor is the kind of an author on Open Library (OL19981A →
// 19981). A person who is on TMDB as well keeps one page, reached by either id.
var OpenLibraryAuthor = kinds[6]

// AniListManga is the kind of a manga: its id on AniList.
var AniListManga = kinds[7]

// AniListStaff is the kind of a person on AniList (a manga's author or
// artist). AniList gives no other ids of them, so they are never tied to a
// person from TMDB or Open Library.
var AniListStaff = kinds[8]

// For returns the id of the title of kind k with the source's own id. ok is
// false for an unknown kind or an id out of range.
func For(k Kind, sourceID int) (string, bool) {
	code := kindCode(k)
	if code == 0 || sourceID <= 0 || sourceID > MaxSourceID {
		return "", false
	}
	return encode(encrypt(uint64(code)<<numBits | uint64(sourceID))), true
}

// MustFor is For for kinds and ids known to be valid (a title from the
// source); it panics otherwise.
func MustFor(k Kind, sourceID int) string {
	id, ok := For(k, sourceID)
	if !ok {
		panic("publicid: no id for " + k.Source + " " + k.Type)
	}
	return id
}

// Parse returns the kind and the source's own id an id encodes. ok is false
// when s is not an id (wrong length or letters, or a kind that doesn't exist).
func Parse(s string) (k Kind, sourceID int, ok bool) {
	v, ok := decode(s)
	if !ok {
		return Kind{}, 0, false
	}
	v = decrypt(v)
	code := int(v >> numBits)
	num := int(v & MaxSourceID)
	if code <= 0 || code >= len(kinds) || kinds[code] == (Kind{}) || num == 0 {
		return Kind{}, 0, false
	}
	return kinds[code], num, true
}

// Valid reports whether s is an id (so bad addresses are refused before they
// reach the database).
func Valid(s string) bool {
	_, _, ok := Parse(s)
	return ok
}

func kindCode(k Kind) int {
	for i, kk := range kinds {
		if i > 0 && kk == k {
			return i
		}
	}
	return 0
}

// round is the Feistel round function: 25 bits from SHA-256 of the fixed key,
// the round number and the half.
func round(i int, half uint64) uint64 {
	var buf [len("framepage:publicid:v1") + 1 + 8]byte
	n := copy(buf[:], "framepage:publicid:v1")
	buf[n] = byte(i)
	binary.BigEndian.PutUint64(buf[n+1:], half)
	sum := sha256.Sum256(buf[:])
	return binary.BigEndian.Uint64(sum[:8]) & halfMask
}

func encrypt(v uint64) uint64 {
	l, r := v>>halfBits, v&halfMask
	for i := 0; i < rounds; i++ {
		l, r = r, l^round(i, r)
	}
	return l<<halfBits | r
}

func decrypt(v uint64) uint64 {
	l, r := v>>halfBits, v&halfMask
	for i := rounds - 1; i >= 0; i-- {
		l, r = r^round(i, l), l
	}
	return l<<halfBits | r
}

func encode(v uint64) string {
	var b strings.Builder
	b.Grow(Len)
	for i := Len - 1; i >= 0; i-- {
		b.WriteByte(alphabet[(v>>(5*uint(i)))&31])
	}
	return b.String()
}

func decode(s string) (uint64, bool) {
	if len(s) != Len {
		return 0, false
	}
	var v uint64
	for i := 0; i < len(s); i++ {
		c := strings.IndexByte(alphabet, s[i])
		if c < 0 {
			return 0, false
		}
		v = v<<5 | uint64(c)
	}
	return v, true
}
