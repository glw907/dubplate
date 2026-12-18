package apppass

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/glw907/dubplate/internal/atomicfile"
	"github.com/glw907/dubplate/internal/id"
)

// keyFile is the key's path under the state directory: the auth leaf,
// which every backup leaves out.
const keyFile = "auth/app-passwords.key"

// keySize is AES-256's key size, and keyMode the only mode the key file
// may hold.
const (
	keySize = 32
	keyMode = 0o600
)

// nonceSize is the standard GCM nonce, drawn at random for every seal.
// Record 0083 bounds a key's seals far below the 2^32 random nonces NIST
// SP 800-38D allows a key: a member holds 10 app passwords at a time.
const nonceSize = 12

// label separates this key's ciphertexts from any other use of AES-GCM:
// it opens the additional data of every seal, before the row's id.
const label = "dubplate app password v1"

// A Key seals and opens app passwords. Its id is the first 8 bytes of
// the SHA-256 of the key's bytes, which each row records, so a row
// sealed under another key reads as unreadable rather than as a failed
// open.
type Key struct {
	aead cipher.AEAD
	id   [8]byte
}

// LoadKey reads the key from the auth leaf of the state directory
// stateDir, minting it on the first start. The leaf must already
// exist. A key file that is not a regular file, holds other than 32
// bytes, or has a mode other than 0600 is refused: serve does not start
// on a key it did not mint, rather than seal under one another process
// can read.
func LoadKey(stateDir string) (*Key, error) {
	path := filepath.Join(stateDir, keyFile)
	raw, err := readKey(path)
	if errors.Is(err, fs.ErrNotExist) {
		raw, err = mintKey(path)
	}
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, fmt.Errorf("app password key %s: %w", path, err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("app password key %s: %w", path, err)
	}
	sum := sha256.Sum256(raw)
	k := &Key{aead: aead}
	copy(k.id[:], sum[:])
	return k, nil
}

// readKey reads the key file at path after checking its type, mode, and
// size. A missing file wraps [fs.ErrNotExist].
func readKey(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("app password key: %w", err)
	}
	switch {
	case !info.Mode().IsRegular():
		return nil, fmt.Errorf("app password key %s: not a regular file", path)
	case info.Mode().Perm() != keyMode:
		return nil, fmt.Errorf("app password key %s: mode %o, want %o", path, info.Mode().Perm(), keyMode)
	case info.Size() != keySize:
		return nil, fmt.Errorf("app password key %s: %d bytes, want %d", path, info.Size(), keySize)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("app password key: %w", err)
	}
	if len(raw) != keySize {
		return nil, fmt.Errorf("app password key %s: %d bytes, want %d", path, len(raw), keySize)
	}
	return raw, nil
}

// mintKey writes 32 random bytes to path and returns the key the file
// then holds. It links a synced temporary file into place, which fails
// when path already exists, so a second process that mints at the same
// moment reads the first one's key instead of replacing it under rows
// sealed with it.
func mintKey(path string) ([]byte, error) {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".app-passwords.key.*")
	if err != nil {
		return nil, fmt.Errorf("mint the app password key: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	raw := make([]byte, keySize)
	_, _ = rand.Read(raw)
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return nil, fmt.Errorf("mint the app password key: %w", err)
	}
	if err := tmp.Chmod(keyMode); err != nil {
		_ = tmp.Close()
		return nil, fmt.Errorf("mint the app password key: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return nil, fmt.Errorf("mint the app password key: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return nil, fmt.Errorf("mint the app password key: %w", err)
	}
	err = os.Link(tmp.Name(), path)
	if errors.Is(err, fs.ErrExist) {
		return readKey(path)
	}
	if err != nil {
		return nil, fmt.Errorf("mint the app password key: %w", err)
	}
	if err := atomicfile.SyncDir(dir); err != nil {
		return nil, fmt.Errorf("mint the app password key: %w", err)
	}
	return raw, nil
}

// additional is a seal's additional data: the label, then the row's
// id, so a sealed secret copied onto another row does not open there.
func additional(cred id.ID) []byte {
	return append([]byte(label), cred[:]...)
}

// seal returns password sealed for the row cred: a fresh random nonce,
// then the ciphertext and its tag.
func (k *Key) seal(cred id.ID, password string) []byte {
	nonce := make([]byte, nonceSize, nonceSize+len(password)+k.aead.Overhead())
	_, _ = rand.Read(nonce)
	return k.aead.Seal(nonce, nonce, []byte(password), additional(cred))
}

// open returns the password sealed for the row cred, failing on bytes
// another key sealed, or sealed for another row.
func (k *Key) open(cred id.ID, sealed []byte) (string, error) {
	if len(sealed) < nonceSize {
		return "", errors.New("the sealed secret is shorter than a nonce")
	}
	plain, err := k.aead.Open(nil, sealed[:nonceSize], sealed[nonceSize:], additional(cred))
	if err != nil {
		return "", fmt.Errorf("open the sealed secret: %w", err)
	}
	return string(plain), nil
}
