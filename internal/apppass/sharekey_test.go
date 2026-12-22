package apppass

import (
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/glw907/dubplate/internal/id"
)

// TestShareToken pins record 0093's derivation to a literal vector,
// computed once outside this package by Python's hmac module: a key file
// of bytes 0x00 to 0x1f and a share id of bytes 0x00 to 0x0f give the
// token below. A changed label, subkey, or cut fails it. Fixture state: a
// key file written before LoadKey runs, so nothing is minted.
func TestShareToken(t *testing.T) {
	stateDir := keyDir(t)
	raw := make([]byte, keySize)
	for i := range raw {
		raw[i] = byte(i)
	}
	if err := os.WriteFile(filepath.Join(stateDir, keyFile), raw, keyMode); err != nil {
		t.Fatal(err)
	}
	k, err := LoadKey(stateDir)
	if err != nil {
		t.Fatalf("LoadKey: %v", err)
	}
	var share id.ID
	for i := range share {
		share[i] = byte(i)
	}
	got := k.ShareToken(share)
	if h := hex.EncodeToString(got[:]); h != "317609c0672c7f8b886f9a4f1a5bdd30" {
		t.Errorf("ShareToken = %s, want 317609c0672c7f8b886f9a4f1a5bdd30", h)
	}
	if s := base64.RawURLEncoding.EncodeToString(got[:]); s != "MXYJwGcsf4uIb5pPGlvdMA" {
		t.Errorf("link fragment token = %s, want MXYJwGcsf4uIb5pPGlvdMA", s)
	}

	var other id.ID
	other[15] = 1
	if k.ShareToken(other) == got {
		t.Error("two share ids derive one token")
	}
	if mustKey(t).ShareToken(share) == got {
		t.Error("a second key derives the same token for the id")
	}
}
