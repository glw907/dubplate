package pictures

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/glw907/dubplate/internal/atomicfile"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// leafName is the directory under the state directory that holds the
// stored pictures.
const leafName = "pictures"

// A Store holds the library's pictures: each a JPEG file under the
// pictures leaf, named by its SHA-256, beside its row in the store.
type Store struct {
	h   *store.Handle
	dir string
	now func() time.Time
}

// Open returns the Store over h and stateDir's pictures leaf. The leaf
// must already be a directory: deployment creates it, and Open refuses
// rather than creating one the service's sandbox would not let it
// write.
func Open(stateDir string, h *store.Handle, now func() time.Time) (*Store, error) {
	dir := filepath.Join(stateDir, leafName)
	info, err := os.Stat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("pictures leaf %s does not exist; deployment creates it", dir)
	case err != nil:
		return nil, fmt.Errorf("pictures leaf: %w", err)
	case !info.IsDir():
		return nil, fmt.Errorf("pictures leaf %s is not a directory", dir)
	}
	return &Store{h: h, dir: dir, now: now}, nil
}

// path is where the picture whose hash is name, in lowercase hex, is
// stored.
func (s *Store) path(name string) string {
	return filepath.Join(s.dir, name[:2], name+".jpg")
}

// writeFile stores n's bytes under their hash and returns the hash.
// Each name is written once, so a second store of the same bytes
// leaves the first file in place.
func (s *Store) writeFile(n normalized) ([sha256.Size]byte, error) {
	sum := sha256.Sum256(n.jpeg)
	name := hex.EncodeToString(sum[:])
	path := s.path(name)
	if _, err := os.Stat(path); err == nil {
		return sum, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return sum, fmt.Errorf("create picture directory: %w", err)
	}
	if err := atomicfile.WriteFile(path, n.jpeg, 0o600); err != nil {
		return sum, fmt.Errorf("write picture %s: %w", name, err)
	}
	return sum, nil
}

// insertPicture writes the row for a stored file of n's size, or finds
// the one its hash already has, and returns its id.
func (s *Store) insertPicture(ctx context.Context, tx *store.Tx, sum [sha256.Size]byte, n normalized) (id.ID, error) {
	if _, err := tx.Exec(ctx, `INSERT INTO pictures (id, hash, width, height, bytes, created_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (hash) DO NOTHING`, id.New(), sum[:], n.width, n.height, len(n.jpeg), s.now().UnixMicro()); err != nil {
		return id.ID{}, fmt.Errorf("insert picture: %w", err)
	}
	var pid id.ID
	if err := tx.QueryRow(ctx, `SELECT id FROM pictures WHERE hash = ?`, sum[:]).Scan(&pid); err != nil {
		return id.ID{}, fmt.Errorf("read picture row: %w", err)
	}
	return pid, nil
}
