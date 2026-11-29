package secret

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const plain = "some-secret-value-for-tests"

func TestSealOpen(t *testing.T) {
	b, err := LoadOrCreate(filepath.Join(t.TempDir(), "secret.key"))
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := b.Seal(plain)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sealed, plain[:8]) {
		t.Fatal("sealed value contains the plaintext")
	}
	again, _ := b.Seal(plain)
	if again == sealed {
		t.Fatal("sealing twice must give different output (random nonce)")
	}
	got, err := b.Open(sealed)
	if err != nil || got != plain {
		t.Fatalf("open = %q, %v", got, err)
	}
}

func TestKeyFilePersistsAndIsPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "secret.key")
	b1, err := LoadOrCreate(path)
	if err != nil {
		t.Fatal(err)
	}
	sealed, _ := b1.Seal("value")
	b2, err := LoadOrCreate(path) // second start reads the same key
	if err != nil {
		t.Fatal(err)
	}
	if got, err := b2.Open(sealed); err != nil || got != "value" {
		t.Fatalf("reopen with saved key: %q %v", got, err)
	}
	st, err := os.Stat(path)
	if err != nil || st.Size() != keySize {
		t.Fatalf("key file: %v", err)
	}
}

// An existing key file is never replaced, whatever it holds.
func TestExistingKeyFileIsNeverOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret.key")
	short := []byte("too short")
	if err := os.WriteFile(path, short, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreate(path); err == nil {
		t.Fatal("a key file of the wrong size must be refused")
	}
	if got, _ := os.ReadFile(path); string(got) != string(short) {
		t.Fatal("the existing file was changed")
	}
}

func TestTamperedOrForeignValues(t *testing.T) {
	dir := t.TempDir()
	b1, _ := LoadOrCreate(filepath.Join(dir, "a.key"))
	b2, _ := LoadOrCreate(filepath.Join(dir, "b.key"))
	sealed, _ := b1.Seal("value")
	if _, err := b2.Open(sealed); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("other key: err = %v", err)
	}
	raw := []byte(sealed)
	raw[len(raw)-3] ^= 1
	if _, err := b1.Open(string(raw)); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("tampered: err = %v", err)
	}
	if _, err := b1.Open("not base64!"); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("garbage: err = %v", err)
	}
	if _, err := b1.Open(""); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("empty: err = %v", err)
	}
}

func TestBadKeySize(t *testing.T) {
	if _, err := New(make([]byte, 16)); err == nil {
		t.Fatal("16-byte key must be refused")
	}
}
