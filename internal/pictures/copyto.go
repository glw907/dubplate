package pictures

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
	"regexp"
	"strings"

	"github.com/glw907/dubplate/internal/atomicfile"
)

// The names a pictures folder holds, as [Store] and [CopyTo] write them.
// The bytes behind a name are not part of its form.
var (
	copyFolderPattern = regexp.MustCompile(`^[0-9a-f]{2}$`)
	// copyFilePattern's group holds the temporary suffix
	// [atomicfile.WriteStream] gives an unfinished file.
	copyFilePattern = regexp.MustCompile(`^[0-9a-f]{64}\.jpg(\.tmp-[0-9]+)?$`)
)

// CopyTo copies every stored picture under stateDir into to's pictures
// folder, which it creates, and returns how many it copied and how many
// were already there. Files are 0600 and the folders it creates 0700.
//
// A name is its bytes' hash, so a target file of the source's size is
// kept unread and one of another size is rewritten. A source whose bytes
// no longer hash to its name is an error, and the target's file stands.
// CopyTo passes over any source entry outside the stored form. It expects
// a target that [UnfinishedCopies] accepts, and replaces each file
// atomically, so an interrupted run leaves whole pictures and at most one
// unfinished file. Every picture in the target is durable once CopyTo
// returns nil, those an interrupted run copied included; the pictures
// folder's entry in to is durable once the caller syncs to.
func CopyTo(ctx context.Context, stateDir, to string) (copied, kept int, err error) {
	from, target := Dir(stateDir), Dir(to)
	folders, err := os.ReadDir(from)
	if err != nil {
		return 0, 0, fmt.Errorf("read the stored pictures: %w", err)
	}
	if err := makeDir(target); err != nil {
		return 0, 0, err
	}
	for _, folder := range folders {
		if !folder.IsDir() || !copyFolderPattern.MatchString(folder.Name()) {
			continue
		}
		files, err := os.ReadDir(filepath.Join(from, folder.Name()))
		if err != nil {
			return copied, kept, fmt.Errorf("read the stored pictures: %w", err)
		}
		had := copied + kept
		for _, file := range files {
			if stored, unfinished := copyFile(folder.Name(), file); !stored || unfinished {
				continue
			}
			if err := ctx.Err(); err != nil {
				return copied, kept, err
			}
			wrote, err := copyPicture(filepath.Join(from, folder.Name(), file.Name()),
				filepath.Join(target, folder.Name(), file.Name()))
			if err != nil {
				return copied, kept, err
			}
			if wrote {
				copied++
			} else {
				kept++
			}
		}
		if copied+kept == had {
			continue
		}
		if err := atomicfile.SyncDir(filepath.Join(target, folder.Name())); err != nil {
			return copied, kept, err
		}
	}
	return copied, kept, atomicfile.SyncDir(target)
}

// UnfinishedCopies returns the paths of the files an interrupted
// [CopyTo] left under to's pictures folder, and none when to has no such
// folder. It refuses, naming the first one, any entry there that CopyTo
// does not write, a symbolic link included.
func UnfinishedCopies(to string) ([]string, error) {
	target := Dir(to)
	info, err := os.Lstat(target)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%q is not a folder of pictures", target)
	}
	folders, err := os.ReadDir(target)
	if err != nil {
		return nil, err
	}
	var left []string
	for _, folder := range folders {
		path := filepath.Join(target, folder.Name())
		if !folder.IsDir() || !copyFolderPattern.MatchString(folder.Name()) {
			return nil, fmt.Errorf("%q is not a stored picture", path)
		}
		files, err := os.ReadDir(path)
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			filePath := filepath.Join(path, file.Name())
			stored, unfinished := copyFile(folder.Name(), file)
			if !stored {
				return nil, fmt.Errorf("%q is not a stored picture", filePath)
			}
			if unfinished {
				left = append(left, filePath)
			}
		}
	}
	return left, nil
}

// copyFile reports whether file has the form of a picture stored in
// folder, and whether it is one a write left unfinished.
func copyFile(folder string, file fs.DirEntry) (stored, unfinished bool) {
	match := copyFilePattern.FindStringSubmatch(file.Name())
	if match == nil || !file.Type().IsRegular() || file.Name()[:2] != folder {
		return false, false
	}
	return true, match[1] != ""
}

// copyPicture copies the file at from to path and reports whether it
// wrote: a file at path of the same size is left alone. It refuses bytes
// that do not hash to the name, so a damaged source never replaces a
// good copy.
func copyPicture(from, path string) (wrote bool, err error) {
	source, err := os.Open(from)
	if err != nil {
		return false, fmt.Errorf("copy a picture: %w", err)
	}
	defer func() { _ = source.Close() }()
	want, err := source.Stat()
	if err != nil {
		return false, fmt.Errorf("copy a picture: %w", err)
	}
	if have, err := os.Lstat(path); err == nil && have.Mode().IsRegular() && have.Size() == want.Size() {
		return false, nil
	}
	if err := makeDir(filepath.Dir(path)); err != nil {
		return false, err
	}
	err = atomicfile.WriteStream(path, 0o600, func(w io.Writer) error {
		sum := sha256.New()
		if _, err := io.Copy(io.MultiWriter(w, sum), source); err != nil {
			return err
		}
		if hex.EncodeToString(sum.Sum(nil)) != strings.TrimSuffix(filepath.Base(from), ".jpg") {
			return fmt.Errorf("%s is damaged: its bytes do not match its name", from)
		}
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("copy a picture: %w", err)
	}
	return true, nil
}

// makeDir creates dir at 0700, or leaves an existing dir as it is.
func makeDir(dir string) error {
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("create a pictures folder: %w", err)
	}
	return nil
}
