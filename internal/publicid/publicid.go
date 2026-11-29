// Package publicid makes the ids that people see in addresses, such as
// /movies/k7m2x9q4ta. An id is derived from where a title comes from (the
// source and its own id), so the same movie gets the same id on every server,
// and it doesn't show the source. It is not a secret: the source ids are few
// and the formula is public, so an id can be matched to its source by trying;
// permissions are decided by the server, never by an id being hard to guess.
//
// An id is computed once, when a title enters the catalog, and stored; it is
// never computed again, so it stays even if the title's data later comes from
// another source.
package publicid

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"
)

// Len is the length of an id: 10 characters of 5 bits, the first 50 bits of a
// SHA-256. In a catalog of tens of thousands of titles, two of them sharing an
// id has odds of about one in a hundred thousand; the store then asks for the
// next attempt (see For).
const Len = 10

// alphabet is Crockford's base32 in lower case: no i, l, o or u, so an id is
// easy to read and type.
const alphabet = "0123456789abcdefghjkmnpqrstvwxyz"

// For returns the id of a title from source (e.g. "tmdb") with type typ (e.g.
// "movie") and the source's own id. attempt is 0 normally; only when that id is
// already taken by another title does the store try 1, 2, … (and that title's
// id then differs from other servers').
func For(source, typ string, sourceID int, attempt int) string {
	in := fmt.Sprintf("framepage:v1:%s:%s:%d", source, typ, sourceID)
	if attempt > 0 {
		in += fmt.Sprintf("#%d", attempt)
	}
	sum := sha256.Sum256([]byte(in))
	bits := binary.BigEndian.Uint64(sum[:8]) >> (64 - 5*Len)
	var b strings.Builder
	b.Grow(Len)
	for i := Len - 1; i >= 0; i-- {
		b.WriteByte(alphabet[(bits>>(5*uint(i)))&31])
	}
	return b.String()
}

// Valid reports whether s looks like an id (so bad addresses are refused
// before they reach the database).
func Valid(s string) bool {
	if len(s) != Len {
		return false
	}
	for i := 0; i < len(s); i++ {
		if strings.IndexByte(alphabet, s[i]) < 0 {
			return false
		}
	}
	return true
}
