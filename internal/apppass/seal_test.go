package apppass

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/store"
)

// testNow is the clock every test store reads.
var testNow = time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)

// keyDir makes the auth leaf of a fresh state directory, as serve's
// auth.Open does before the key loads, and returns the state directory.
func keyDir(t *testing.T) string {
	t.Helper()
	stateDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(stateDir, "auth"), 0o700); err != nil {
		t.Fatal(err)
	}
	return stateDir
}

// mustKey loads, and so mints, the key of a fresh state directory.
func mustKey(t *testing.T) *Key {
	t.Helper()
	k, err := LoadKey(keyDir(t))
	if err != nil {
		t.Fatalf("LoadKey: %v", err)
	}
	return k
}

// A testStore is a migrated store holding one live member, with an
// app password store over it under key.
type testStore struct {
	h      *store.Handle
	member identity.UserID
	s      *Store
	log    *bytes.Buffer
}

// newTestStore opens a fresh store, adds the member amy, and returns
// an app password store over it sealing under key with a cap of 10.
func newTestStore(t *testing.T, key *Key) *testStore {
	t.Helper()
	h, err := store.OpenServe(t.Context(), t.TempDir(), store.ServeOptions{
		BusyTimeout:   5 * time.Second,
		MigrationWait: 30 * time.Second,
		Keep:          1,
		Logger:        slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("OpenServe: %v", err)
	}
	t.Cleanup(func() { _ = h.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	roster := member.NewRoster(h, nil, time.Now, slog.New(slog.DiscardHandler))
	m, err := roster.AddMember(ctx, member.Member{Address: "amy@example.com", DisplayName: "Amy", Username: "amy", Admin: true},
		identity.LocalActor("operator"))
	if err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	ts := &testStore{h: h, member: m.ID, log: &bytes.Buffer{}}
	ts.s = New(Config{
		Store:  h,
		Key:    key,
		Cap:    func(context.Context) (int, error) { return 10, nil },
		Now:    func() time.Time { return testNow },
		Logger: slog.New(slog.NewTextHandler(ts.log, nil)),
	})
	return ts
}

// actor is the member's network actor.
func (ts *testStore) actor() identity.Actor {
	return identity.NetworkActor(identity.Identity{Address: "amy@example.com", UserID: ts.member, Username: "amy",
		Channel: identity.ChannelCookie}, testNow, "192.0.2.1")
}

// open opens sealed as the secret of the row cred, owned by user, under
// k: a 12-byte nonce, then the ciphertext and tag, with the label, the
// row's id, and the member's id as the additional data. It spells the
// layout out rather than calling the package's own helpers, so a change
// to the layout fails this test.
func open(k *Key, cred id.ID, user identity.UserID, sealed []byte) (string, error) {
	if len(sealed) < 12 {
		return "", errors.New("shorter than a nonce")
	}
	ad := append(append([]byte("dubplate app password v1"), cred[:]...), user[:]...)
	plain, err := k.aead.Open(nil, sealed[:12], sealed[12:], ad)
	return string(plain), err
}

// storedSecret reads the secret column of the row named cred.
func (ts *testStore) storedSecret(t *testing.T, cred id.ID) []byte {
	t.Helper()
	var secret []byte
	if err := ts.h.QueryRow(t.Context(), `SELECT secret FROM app_passwords WHERE id = ?`, cred).Scan(&secret); err != nil {
		t.Fatalf("read the secret of %s: %v", cred, err)
	}
	return secret
}

// TestSeal proves the seal: the bytes a create stores open under the
// key to the password it answered and fail under another key; two seals
// of one password differ; a key file of the wrong size or mode refuses
// the load; and a row sealed under another key lists as unreadable.
// Fixture state: a fresh state directory per key, and a store holding
// one live member.
//
// Mutations: a fixed nonce (the two seals match); a plaintext secret
// column (the stored bytes do not open).
func TestSeal(t *testing.T) {
	t.Run("the stored bytes open with the key to the plaintext", func(t *testing.T) {
		key := mustKey(t)
		ts := newTestStore(t, key)
		made, err := ts.s.Create(t.Context(), ts.actor(), "Amperfy on my phone")
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		secret := ts.storedSecret(t, made.ID)
		got, err := open(key, made.ID, ts.member, secret)
		if err != nil {
			t.Fatalf("open the stored secret: %v", err)
		}
		if got != made.Password {
			t.Errorf("the stored secret opens to %q, want the password the create answered, %q", got, made.Password)
		}
		if bytes.Contains(secret, []byte(made.Password)) {
			t.Error("the stored secret carries the plaintext")
		}
		var lookup []byte
		if err := ts.h.QueryRow(t.Context(), `SELECT lookup FROM app_passwords WHERE id = ?`, made.ID).Scan(&lookup); err != nil {
			t.Fatal(err)
		}
		if want := sha256.Sum256([]byte(made.Password)); !bytes.Equal(lookup, want[:]) {
			t.Errorf("lookup = %x, want the SHA-256 of the password, %x", lookup, want)
		}
	})

	t.Run("the stored bytes fail to open under another key", func(t *testing.T) {
		key := mustKey(t)
		ts := newTestStore(t, key)
		made, err := ts.s.Create(t.Context(), ts.actor(), "Amperfy on my phone")
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		if got, err := open(mustKey(t), made.ID, ts.member, ts.storedSecret(t, made.ID)); err == nil {
			t.Errorf("another key opened the stored secret to %q", got)
		}
		if got, err := open(key, id.New(), ts.member, ts.storedSecret(t, made.ID)); err == nil {
			t.Errorf("the key opened the secret as another row's, to %q", got)
		}
		if got, err := open(key, made.ID, identity.UserID(id.New()), ts.storedSecret(t, made.ID)); err == nil {
			t.Errorf("the key opened the secret as another member's, to %q", got)
		}
	})

	t.Run("two seals of one password differ", func(t *testing.T) {
		key := mustKey(t)
		cred := id.New()
		const password = "fakefakefakefakefakefake"
		user := identity.UserID(id.New())
		first, second := key.seal(cred, user, password), key.seal(cred, user, password)
		if bytes.Equal(first, second) {
			t.Errorf("two seals of one password are the same bytes, %x", first)
		}
		if bytes.Equal(first[:nonceSize], second[:nonceSize]) {
			t.Errorf("two seals share the nonce %x", first[:nonceSize])
		}
	})

	t.Run("first start mints a 32-byte key of mode 0600 and the next load reads it", func(t *testing.T) {
		stateDir := keyDir(t)
		first, err := LoadKey(stateDir)
		if err != nil {
			t.Fatalf("LoadKey minting: %v", err)
		}
		info, err := os.Lstat(filepath.Join(stateDir, "auth", "app-passwords.key"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode() != 0o600 || info.Size() != 32 {
			t.Errorf("minted key: mode %v size %d, want -rw------- 32", info.Mode(), info.Size())
		}
		second, err := LoadKey(stateDir)
		if err != nil {
			t.Fatalf("LoadKey reading: %v", err)
		}
		if first.id != second.id {
			t.Errorf("the second load read key %x, want the minted %x", second.id, first.id)
		}
	})

	refusals := []struct {
		name  string
		bytes int
		mode  fs.FileMode
		want  string
	}{
		{"a key of 31 bytes refuses start", 31, 0o600, "31 bytes, want 32"},
		{"a key of 33 bytes refuses start", 33, 0o600, "33 bytes, want 32"},
		{"a key of mode 0644 refuses start", 32, 0o644, "mode 644, want 600"},
		{"a key of mode 0400 refuses start", 32, 0o400, "mode 400, want 600"},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			stateDir := keyDir(t)
			path := filepath.Join(stateDir, "auth", "app-passwords.key")
			if err := os.WriteFile(path, bytes.Repeat([]byte{7}, tt.bytes), tt.mode); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, tt.mode); err != nil {
				t.Fatal(err)
			}
			_, err := LoadKey(stateDir)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("LoadKey = %v, want a refusal naming %q", err, tt.want)
			}
		})
	}

	t.Run("a key path that is a link refuses start", func(t *testing.T) {
		stateDir := keyDir(t)
		target := filepath.Join(t.TempDir(), "elsewhere")
		if err := os.WriteFile(target, bytes.Repeat([]byte{7}, 32), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(stateDir, "auth", "app-passwords.key")); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadKey(stateDir); err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Errorf("LoadKey = %v, want a refusal naming a file that is not regular", err)
		}
	})

	t.Run("a named pipe at the key path refuses start without hanging", func(t *testing.T) {
		stateDir := keyDir(t)
		if err := syscall.Mkfifo(filepath.Join(stateDir, "auth", "app-passwords.key"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadKey(stateDir); err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Errorf("LoadKey = %v, want a refusal naming a file that is not regular", err)
		}
	})

	t.Run("a row under another key reads unreadable", func(t *testing.T) {
		key := mustKey(t)
		ts := newTestStore(t, key)
		made, err := ts.s.Create(t.Context(), ts.actor(), "Amperfy on my phone")
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		listed, err := ts.s.List(t.Context(), ts.actor())
		if err != nil {
			t.Fatal(err)
		}
		if len(listed) != 1 || listed[0].ID != made.ID || !listed[0].Readable {
			t.Fatalf("under its own key List = %+v, want the one row, readable", listed)
		}
		restored := New(Config{Store: ts.h, Key: mustKey(t), Cap: func(context.Context) (int, error) { return 10, nil },
			Now: func() time.Time { return testNow }, Logger: slog.New(slog.DiscardHandler)})
		listed, err = restored.List(t.Context(), ts.actor())
		if err != nil {
			t.Fatal(err)
		}
		if len(listed) != 1 || listed[0].ID != made.ID || listed[0].Readable {
			t.Errorf("under another key List = %+v, want the one row, unreadable", listed)
		}
	})
}
