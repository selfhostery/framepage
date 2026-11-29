// Package auth holds password hashing and session tokens.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Argon2id parameters (OWASP minimum: 19 MiB, 2 passes, 1 lane). Stored with
// every hash, so they can be raised later without breaking old passwords.
type params struct {
	memory  uint32 // KiB
	time    uint32
	threads uint8
	keyLen  uint32
	saltLen int
}

var defaultParams = params{memory: 19 * 1024, time: 2, threads: 1, keyLen: 32, saltLen: 16}

var errBadHash = errors.New("auth: malformed password hash")

// derivations bounds how many argon2id derivations run at once. Each takes
// 19 MiB and a CPU core, so a flood of sign-in requests waits in line
// instead of exhausting the server's memory. One slot per core, at least 2.
var derivations = make(chan struct{}, max(2, runtime.NumCPU()))

// derive runs f in a derivation slot. If ctx ends while waiting (the client
// went away), f is skipped and ctx's error returned.
func derive(ctx context.Context, f func()) error {
	select {
	case derivations <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-derivations }()
	f()
	return nil
}

// HashPassword returns a self-describing argon2id hash (PHC string format).
// It waits for a free derivation slot; a cancelled ctx stops the wait.
func HashPassword(ctx context.Context, password string) (string, error) {
	var h string
	var err error
	if werr := derive(ctx, func() { h, err = hashPassword(password) }); werr != nil {
		return "", werr
	}
	return h, err
}

func hashPassword(password string) (string, error) {
	p := defaultParams
	salt := make([]byte, p.saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, p.time, p.memory, p.threads, p.keyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.memory, p.time, p.threads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// VerifyPassword reports whether password matches the stored hash.
// It waits for a free derivation slot; a cancelled ctx stops the wait.
func VerifyPassword(ctx context.Context, password, encoded string) (bool, error) {
	var ok bool
	var err error
	if werr := derive(ctx, func() { ok, err = verifyPassword(password, encoded) }); werr != nil {
		return false, werr
	}
	return ok, err
}

func verifyPassword(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	// "", "argon2id", "v=19", "m=..,t=..,p=..", salt, key
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errBadHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errBadHash
	}
	var p params
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.memory, &p.time, &p.threads); err != nil {
		return false, errBadHash
	}
	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false, errBadHash
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil {
		return false, errBadHash
	}
	got := argon2.IDKey([]byte(password), salt, p.time, p.memory, p.threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// dummyHash is checked when an e-mail does not exist, so a failed login
// takes about as long whether or not the account exists.
var dummyHash = func() string {
	h, err := hashPassword("framepage-dummy-password")
	if err != nil {
		panic(err)
	}
	return h
}()

// BurnTime spends the same effort as one password check, in the same
// derivation slots. It returns ctx's error if the wait was cancelled.
func BurnTime(ctx context.Context, password string) error {
	_, err := VerifyPassword(ctx, password, dummyHash)
	if ctx.Err() != nil {
		return err
	}
	return nil
}
