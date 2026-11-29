package auth

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/argon2"
)

func TestPasswordRoundTrip(t *testing.T) {
	h, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected hash format: %s", h)
	}
	ok, err := VerifyPassword("correct horse battery staple", h)
	if err != nil || !ok {
		t.Fatalf("right password rejected: ok=%v err=%v", ok, err)
	}
	ok, err = VerifyPassword("Correct horse battery staple", h)
	if err != nil || ok {
		t.Fatalf("wrong password accepted: ok=%v err=%v", ok, err)
	}
}

func TestSamePasswordDifferentSalt(t *testing.T) {
	a, _ := HashPassword("secret-password")
	b, _ := HashPassword("secret-password")
	if a == b {
		t.Fatal("two hashes of the same password must differ (random salt)")
	}
}

func TestVerifyMalformed(t *testing.T) {
	for _, h := range []string{"", "plain", "$argon2i$v=19$m=1,t=1,p=1$c2FsdA$a2V5", "$argon2id$v=19$m=x$c2FsdA$a2V5"} {
		if ok, err := VerifyPassword("x", h); ok || err == nil {
			t.Fatalf("%q: want error, got ok=%v err=%v", h, ok, err)
		}
	}
}

func TestSessionToken(t *testing.T) {
	tok, hash, err := NewSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(tok) < 40 || hash != HashToken(tok) || hash == tok {
		t.Fatalf("bad token/hash: %q %q", tok, hash)
	}
	tok2, _, _ := NewSessionToken()
	if tok == tok2 {
		t.Fatal("tokens must be random")
	}
}

// The parameters live in the hash, so a hash made with other parameters
// (older, or raised later) still verifies.
func TestVerifyUsesParametersFromHash(t *testing.T) {
	salt := []byte("0123456789abcdef")
	key := argon2.IDKey([]byte("Another-pass-1"), salt, 1, 8*1024, 1, 32)
	b64 := base64.RawStdEncoding
	h := fmt.Sprintf("$argon2id$v=19$m=8192,t=1,p=1$%s$%s", b64.EncodeToString(salt), b64.EncodeToString(key))
	if ok, err := VerifyPassword("Another-pass-1", h); err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if ok, _ := VerifyPassword("Another-pass-2", h); ok {
		t.Fatal("wrong password accepted")
	}
}

func TestBurnTimeDoesRealWork(t *testing.T) {
	start := time.Now()
	BurnTime("whatever")
	if d := time.Since(start); d < time.Millisecond {
		t.Fatalf("BurnTime took %v: it must cost about as much as a real check", d)
	}
}

func TestHashTokenIsStableSHA256Hex(t *testing.T) {
	// SHA-256 of "abc".
	const want = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got := HashToken("abc"); got != want {
		t.Fatalf("HashToken = %s, want %s", got, want)
	}
}
