package apppass

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/glw907/dubplate/internal/atomicfile"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
)

// keyFile is the key's path under the state directory: the auth leaf,
// which every backup leaves out.
const keyFile = "auth/app-passwords.key"

const (
	keySize = 32
	keyMode = 0o600
)

// nonceSize is the standard GCM nonce, drawn at random for every seal.
// NIST SP 800-38D allows a key 2^32 random nonces; a key seals once per
// app password a member makes, which stays far below that at any human
// pace.
const nonceSize = 12

// label separates this key's ciphertexts from any other use of AES-GCM:
// it opens the additional data of every seal.
const label = "dubplate app password v1"

// shareLabel names the subkey a share's token is derived under (record
// 0093), so no token is ever an output of the key's other use.
const shareLabel = "dubplate share link v1"

// A Key seals and opens app passwords, and derives each share's token.
// Its id is the first 8 bytes of the SHA-256 of the key's bytes, which
// each row records, so a row sealed under another key reads as
// unreadable rather than as a failed open.
type Key struct {
	aead  cipher.AEAD
	id    [8]byte
	share [sha256.Size]byte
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
	sub := hmac.New(sha256.New, raw)
	sub.Write([]byte(shareLabel))
	return &Key{aead: aead, id: [8]byte(sum[:8]), share: [sha256.Size]byte(sub.Sum(nil))}, nil
}

// ShareToken returns the token of the share whose id is share: the first
// 16 bytes of HMAC-SHA256 over the id under the key's share subkey. The
// store keeps only the token's SHA-256, so the store alone yields no
// link, and a replaced key derives other tokens (record 0093).
func (k *Key) ShareToken(share id.ID) [16]byte {
	mac := hmac.New(sha256.New, k.share[:])
	mac.Write(share[:])
	return [16]byte(mac.Sum(nil))
}

// readKey reads the key file at path, refusing a link without following
// it, and checks the type, mode, and size of the file it opened rather
// than of the path. A missing file wraps [fs.ErrNotExist].
func readKey(path string) ([]byte, error) {
	// O_NONBLOCK keeps a named pipe at path from hanging the open; it
	// changes nothing for the regular file the checks below require.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, syscall.ELOOP) {
		return nil, errors.New("not a regular file")
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	switch {
	case err != nil:
		return nil, err
	case !info.Mode().IsRegular():
		return nil, errors.New("not a regular file")
	case info.Mode().Perm() != keyMode:
		return nil, fmt.Errorf("mode %o, want %o", info.Mode().Perm(), keyMode)
	}
	raw, err := io.ReadAll(io.LimitReader(f, keySize+1))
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

// writeSynced creates path, which must not exist, with mode 0600 whatever
// the umask, then writes data and syncs it.
func writeSynced(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, keyMode)
	if err != nil {
		return err
	}
	err = f.Chmod(keyMode)
	if err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

// additional is a seal's additional data: the label, the row's id, and
// its member's id, so a sealed secret copied onto another row or moved
// to another member does not open there.
func additional(cred id.ID, user identity.UserID) []byte {
	return append(append([]byte(label), cred[:]...), user[:]...)
}

// seal returns password sealed for the row cred of the member user: a
// fresh random nonce, then the ciphertext and its tag.
func (k *Key) seal(cred id.ID, user identity.UserID, password string) []byte {
	nonce := make([]byte, nonceSize, nonceSize+len(password)+k.aead.Overhead())
	_, _ = rand.Read(nonce)
	return k.aead.Seal(nonce, nonce, []byte(password), additional(cred, user))
}
