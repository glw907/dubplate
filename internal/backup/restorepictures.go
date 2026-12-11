package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// copyPictures copies the remote's pictures/ into the pictures leaf,
// creating the leaf at mode 0700 when the state directory has none. A
// remote that holds no pictures/, written before backups carried them,
// is said and passed over.
//
// The copy never replaces a local file: each is named by the hash of
// its bytes, so the copy already in the leaf is the one to trust, and
// the remote's bytes are outside input. It takes only the names the
// store writes (see [pictureArgs]), and after the copy it removes each
// file whose bytes do not hash to its name, so no byte the server's
// encoder did not write is ever served (record 0063).
func (r restorer) copyPictures(ctx context.Context, t transport, remote remotePath) error {
	src := remote.join("pictures")
	entries, err := t.list(ctx, src, false)
	if err != nil {
		return fmt.Errorf("restore the pictures: %w", codeErr(err))
	}
	if len(entries) == 0 {
		return r.say("the remote holds no pictures/: no picture is restored, and the fill finds each album's cover again")
	}
	if err := makeLeaf(r.pictures); err != nil {
		return err
	}
	// rclone's copy writes through a symlinked directory, which could
	// lead it out of the leaf.
	if err := refuseSymlinks(r.pictures, "restore the pictures"); err != nil {
		return err
	}
	if err := t.runPictures(ctx, "copy", src, r.pictures, "--ignore-existing"); err != nil {
		return fmt.Errorf("restore the pictures into %s: %w", r.pictures, codeErr(err))
	}
	return r.dropUnverified()
}

// dropUnverified removes each entry in the pictures leaf that the
// store could not have written: anything but a directory or a regular
// file, a name outside <2 hex>/<64 hex>.jpg, or bytes whose SHA-256 is
// not the name. It narrows what stays to the store's modes, 0700 for a
// directory and 0600 for a file, since rclone creates both under the
// umask. A resume runs it again, so a stop between the copy and this
// check leaves nothing unchecked.
func (r restorer) dropUnverified() error {
	var bad []string
	err := filepath.WalkDir(r.pictures, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.Chmod(p, 0o700)
		}
		if !d.Type().IsRegular() {
			bad = append(bad, p)
			return nil
		}
		rel, err := filepath.Rel(r.pictures, p)
		if err != nil {
			return err
		}
		want, ok := storedHash(rel)
		if ok {
			got, err := fileHash(p)
			if err != nil {
				return err
			}
			ok = got == want
		}
		if !ok {
			bad = append(bad, p)
			return nil
		}
		return os.Chmod(p, 0o600)
	})
	if err != nil {
		return fmt.Errorf("restore the pictures: check the copied files: %w", err)
	}
	for _, p := range bad {
		if err := os.Remove(p); err != nil {
			return fmt.Errorf("restore the pictures: remove an unverified file: %w", err)
		}
		if err := r.say("removed %s: the store could not have written it, since it is not a file under a picture's name or its bytes do not hash to that name", quotePath(p)); err != nil {
			return err
		}
	}
	return nil
}

// fileHash returns the SHA-256 of the file at p, in lowercase hex.
func fileHash(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// makeLeaf creates the pictures leaf at mode 0700 when it is absent,
// and refuses one that is a symlink or not a directory.
func makeLeaf(leaf string) error {
	err := os.Mkdir(leaf, 0o700)
	if err == nil {
		return nil
	}
	if !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("restore the pictures: create the leaf: %w", err)
	}
	info, err := os.Lstat(leaf)
	switch {
	case err != nil:
		return fmt.Errorf("restore the pictures: %w", err)
	case info.Mode()&fs.ModeSymlink != 0:
		return fmt.Errorf("restore the pictures: the pictures leaf %s is a symlink: replace it with a directory at mode 0700", quotePath(leaf))
	case !info.IsDir():
		return fmt.Errorf("restore the pictures: the pictures leaf %s is not a directory", quotePath(leaf))
	}
	return nil
}
