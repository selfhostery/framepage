// Package secret encrypts small secrets (the TMDB key) before they go into
// the database, with AES-256-GCM and a key kept in a file next to it.
//
// What this protects against: a copy of the database alone (backup, export)
// does not reveal the secrets. Whoever has both the database and the key
// file can read them — keep data/secret.key out of shared backups.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const keySize = 32 // AES-256

// ErrCorrupt means a sealed value can't be opened (wrong key or damaged data).
var ErrCorrupt = errors.New("secret: cannot decrypt value")

// Box seals and opens values with one key.
type Box struct {
	aead cipher.AEAD
}

// New makes a Box from a 32-byte key.
func New(key []byte) (*Box, error) {
	if len(key) != keySize {
		return nil, fmt.Errorf("secret: key must be %d bytes, got %d", keySize, len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// LoadOrCreate reads the key file, creating it with a random key on first
// start. The file must never change afterwards: values sealed with the old
// key could not be opened.
func LoadOrCreate(path string) (*Box, error) {
	key, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		key = make([]byte, keySize)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return nil, err
		}
		// O_EXCL: never overwrite an existing key, even in a race.
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return nil, fmt.Errorf("secret: create key file: %w", err)
		}
		_, werr := f.Write(key)
		cerr := f.Close()
		if werr != nil || cerr != nil {
			// Don't leave an empty or partial key file behind: every later start
			// would read it and refuse to run. This file was created just now
			// (O_EXCL), so removing it never touches an existing key.
			_ = os.Remove(path)
			return nil, fmt.Errorf("secret: write key file: %w", errors.Join(werr, cerr))
		}
	} else if err != nil {
		return nil, fmt.Errorf("secret: read key file: %w", err)
	}
	return New(key)
}

// Seal encrypts plaintext; the result is safe to store as text.
func (b *Box) Seal(plaintext string) (string, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	out := b.aead.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(out), nil
}

// Open decrypts a value made by Seal.
func (b *Box) Open(sealed string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil || len(raw) < b.aead.NonceSize() {
		return "", ErrCorrupt
	}
	n := b.aead.NonceSize()
	plain, err := b.aead.Open(nil, raw[:n], raw[n:], nil)
	if err != nil {
		return "", ErrCorrupt
	}
	return string(plain), nil
}
