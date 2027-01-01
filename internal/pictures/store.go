package pictures

import (
	"context"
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

// leafPerm is the widest mode the pictures leaf may have. Pictures are
// served to members only, so the files stay private to the service, and
// deploy.sh creates the leaf at this mode.
const leafPerm = 0o700

// A Store holds the library's pictures: each a JPEG file under the
// pictures leaf, named by its SHA-256, beside its row in the store.
type Store struct {
	h   *store.Handle
	dir string
	now func() time.Time
}

// Open returns the Store over h and stateDir's pictures leaf, creating
// the leaf when stateDir lets it, as auth.Open creates its own. Deployed,
// the service's sandbox makes stateDir read-only and grants only the
// leaves deploy.sh created, so a leaf deployment never made is refused
// rather than created. A leaf wider than leafPerm is refused too, since
// os.Mkdir leaves an existing directory's mode alone.
func Open(stateDir string, h *store.Handle, now func() time.Time) (*Store, error) {
	dir := filepath.Join(stateDir, leafName)
	if err := os.Mkdir(dir, leafPerm); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, fmt.Errorf("pictures leaf %s does not exist and can't be created (%v); deployment creates it", dir, err)
	}
	info, err := os.Stat(dir)
	switch {
	case err != nil:
		return nil, fmt.Errorf("pictures leaf: %w", err)
	case !info.IsDir():
		return nil, fmt.Errorf("pictures leaf %s is not a directory", dir)
	case info.Mode().Perm()&^leafPerm != 0:
		return nil, fmt.Errorf("pictures leaf %s has mode %o, want at most %o", dir, info.Mode().Perm(), leafPerm)
	}
	return &Store{h: h, dir: dir, now: now}, nil
}

// path is where the picture whose hash is name, in lowercase hex, is
// stored.
func (s *Store) path(name string) string {
	return picturePath(s.dir, name)
}

// picturePath returns the path in the pictures folder dir of the picture
// whose hash in hex is name.
func picturePath(dir, name string) string {
	return filepath.Join(dir, name[:2], name+".jpg")
}

// writeFile stores n's bytes under their hash. Each name is written
// once, so a second store of the same bytes leaves the first file in
// place.
func (s *Store) writeFile(n normalized) error {
	name := hex.EncodeToString(n.hash[:])
	path := s.path(name)
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create picture directory: %w", err)
	}
	if err := atomicfile.WriteFile(path, n.jpeg, 0o600); err != nil {
		return fmt.Errorf("write picture %s: %w", name, err)
	}
	return nil
}

// insertPicture writes n's row, or finds the one its hash already has,
// and returns its id.
func (s *Store) insertPicture(ctx context.Context, tx *store.Tx, n normalized) (id.ID, error) {
	if _, err := tx.Exec(ctx, `INSERT INTO pictures (id, hash, width, height, bytes, created_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (hash) DO NOTHING`, id.New(), n.hash[:], n.width, n.height, len(n.jpeg), s.now().UnixMicro()); err != nil {
		return id.ID{}, fmt.Errorf("insert picture: %w", err)
	}
	var pid id.ID
	if err := tx.QueryRow(ctx, `SELECT id FROM pictures WHERE hash = ?`, n.hash[:]).Scan(&pid); err != nil {
		return id.ID{}, fmt.Errorf("read picture row: %w", err)
	}
	return pid, nil
}
