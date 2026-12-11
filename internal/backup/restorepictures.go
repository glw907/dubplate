package backup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// copyPictures copies the remote's pictures/ into the pictures leaf,
// creating the leaf at mode 0700 when the state directory has none. A
// remote that holds no pictures/, written before backups carried them,
// is said and passed over.
//
// The copy never replaces a local file: each is named by the hash of
// its bytes, so the copy already in the leaf is the one to trust, and
// the remote's bytes are outside input. It takes only the names the
// store writes (see [pictureArgs]).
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
	args := append([]string{"copy", src, r.pictures, "--ignore-existing"}, pictureArgs...)
	if err := t.run(ctx, nil, args...); err != nil {
		return fmt.Errorf("restore the pictures into %s: %w", r.pictures, codeErr(err))
	}
	return nil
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
