package auth

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/argon2"
)

func TestPasswordRoundTrip(t *testing.T) {
	h, err := HashPassword(context.Background(), "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected hash format: %s", h)
	}
	ok, err := VerifyPassword(context.Background(), "correct horse battery staple", h)
	if err != nil || !ok {
		t.Fatalf("right password rejected: ok=%v err=%v", ok, err)
	}
	ok, err = VerifyPassword(context.Background(), "Correct horse battery staple", h)
	if err != nil || ok {
		t.Fatalf("wrong password accepted: ok=%v err=%v", ok, err)
	}
}

func TestSamePasswordDifferentSalt(t *testing.T) {
	a, _ := HashPassword(context.Background(), "secret-password")
	b, _ := HashPassword(context.Background(), "secret-password")
	if a == b {
		t.Fatal("two hashes of the same password must differ (random salt)")
	}
}

func TestVerifyMalformed(t *testing.T) {
	for _, h := range []string{"", "plain", "$argon2i$v=19$m=1,t=1,p=1$c2FsdA$a2V5", "$argon2id$v=19$m=x$c2FsdA$a2V5"} {
		if ok, err := VerifyPassword(context.Background(), "x", h); ok || err == nil {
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
	if ok, err := VerifyPassword(context.Background(), "Another-pass-1", h); err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if ok, _ := VerifyPassword(context.Background(), "Another-pass-2", h); ok {
		t.Fatal("wrong password accepted")
	}
}

func TestBurnTimeDoesRealWork(t *testing.T) {
	start := time.Now()
	if err := BurnTime(context.Background(), "whatever"); err != nil {
		t.Fatal(err)
	}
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

// When every derivation slot is taken, callers wait; a cancelled wait
// returns the context's error without deriving anything.
func TestDerivationsAreLimited(t *testing.T) {
	for range cap(derivations) {
		derivations <- struct{}{}
	}
	defer func() {
		for range cap(derivations) {
			<-derivations
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := HashPassword(ctx, "Some-password-1"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("HashPassword err = %v, want DeadlineExceeded", err)
	}
	if _, err := VerifyPassword(ctx, "x", dummyHash); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("VerifyPassword err = %v, want DeadlineExceeded", err)
	}
	if err := BurnTime(ctx, "x"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("BurnTime err = %v, want DeadlineExceeded", err)
	}
}

func TestDerivationSlotIsReleased(t *testing.T) {
	for range cap(derivations) + 2 {
		if _, err := HashPassword(context.Background(), "Some-password-1"); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(derivations); n != 0 {
		t.Fatalf("%d slots still taken", n)
	}
}

func TestMinimumTwoDerivationSlots(t *testing.T) {
	if cap(derivations) < 2 {
		t.Fatalf("cap = %d, want at least 2", cap(derivations))
	}
}

func TestNewAccessToken(t *testing.T) {
	tok, hash, err := NewAccessToken()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(tok, "fpat_") || len(tok) != 5+43 {
		t.Fatalf("token shape: %q", tok)
	}
	if hash != HashToken(tok) {
		t.Fatal("hash must be HashToken(token)")
	}
	other, _, _ := NewAccessToken()
	if other == tok {
		t.Fatal("tokens must differ")
	}
}
