package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// A check that used the token of an earlier sign-in and ends after a new
// sign-in neither marks the new token invalid nor replaces what it read.
func TestLateCheckWithAnOldTokenChangesNothing(t *testing.T) {
	s := openTemp(t, filepath.Join(t.TempDir(), "test.db"))
	ctx := context.Background()
	u, err := s.CreateFirstAdmin(ctx, "admin@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	link := MediaLink{AccountID: u.ID, Kind: "plex", ExternalID: "1", Name: "example", TokenSealed: "sealed-old", At: now}
	id, err := s.SaveMediaLink(ctx, link)
	if err != nil {
		t.Fatal(err)
	}
	link.TokenSealed = "sealed-new"
	if again, err := s.SaveMediaLink(ctx, link); err != nil || again != id {
		t.Fatalf("renewed link: %d %v", again, err)
	}
	server := MediaServerSeen{Kind: "plex", MachineID: "m1", Name: "Example", TokenSealed: "sealed-server", Error: "unreachable"}
	if err := s.SaveMediaServers(ctx, id, "sealed-old", []MediaServerSeen{server}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMediaServerAccountError(ctx, id, "sealed-old", "token_invalid"); err != nil {
		t.Fatal(err)
	}
	accounts, err := s.MediaServerAccounts(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(accounts) != 1 || accounts[0].Error != "" || accounts[0].CheckedAt != nil || len(accounts[0].Servers) != 0 {
		t.Fatalf("the late check changed the account: %+v", accounts)
	}

	if err := s.SaveMediaServers(ctx, id, "sealed-new", []MediaServerSeen{server}, now); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMediaServerAccountError(ctx, id, "sealed-new", "token_invalid"); err != nil {
		t.Fatal(err)
	}
	accounts, err = s.MediaServerAccounts(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if accounts[0].Error != "token_invalid" || accounts[0].CheckedAt == nil || len(accounts[0].Servers) != 1 {
		t.Fatalf("the current check was not stored: %+v", accounts[0])
	}
}
