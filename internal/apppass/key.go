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
		return nil, fmt.Errorf("app password key %s: %w", path, err)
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
	return &Key{aead: aead, id: [8]byte(sum[:8])}, nil
}

// readKey reads the key file at path after checking its type and mode.
// A missing file wraps [fs.ErrNotExist].
func readKey(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	switch {
	case err != nil:
		return nil, err
	case !info.Mode().IsRegular():
		return nil, errors.New("not a regular file")
	case info.Mode().Perm() != keyMode:
		return nil, fmt.Errorf("mode %o, want %o", info.Mode().Perm(), keyMode)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) != keySize {
		return nil, fmt.Errorf("%d bytes, want %d", len(raw), keySize)
	}
	return raw, nil
}

// mintKey writes 32 random bytes to path and returns the key the file
// then holds. It links a synced temporary file into place, which fails
// when path already exists, so a second process that mints at the same
// moment reads the first one's key instead of replacing it under rows
// sealed with it.
func mintKey(path string) ([]byte, error) {
	raw := make([]byte, keySize)
	_, _ = rand.Read(raw)
	tmp := path + ".mint-" + rand.Text()
	defer func() { _ = os.Remove(tmp) }()
	if err := writeSynced(tmp, raw); err != nil {
		return nil, err
	}
	err := os.Link(tmp, path)
	if errors.Is(err, fs.ErrExist) {
		return readKey(path)
	}
	if err != nil {
		return nil, err
	}
	return raw, atomicfile.SyncDir(filepath.Dir(path))
}

// writeSynced creates path, which must not exist, with mode 0600, then
// writes data and syncs it.
func writeSynced(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, keyMode)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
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
