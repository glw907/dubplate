package pictures

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"github.com/glw907/dubplate/internal/atomicfile"
	"github.com/glw907/dubplate/internal/store"
)

// errStoredDamaged is a stored picture whose bytes can't be read from the disk
// or no longer hash to its name.
var errStoredDamaged = errors.New("the stored picture is damaged")

// errStoredMissing is a stored picture gone since its folder was read.
var errStoredMissing = errors.New("the stored picture is missing")

// The names a pictures folder holds, as [Store] and [CopyTo] write them.
// The bytes behind a name are not part of its form.
var (
	copyFolderPattern = regexp.MustCompile(`^[0-9a-f]{2}$`)
	// copyFilePattern's group holds the temporary suffix
	// [atomicfile.WriteStream] gives an unfinished file.
	copyFilePattern = regexp.MustCompile(`^[0-9a-f]{64}\.jpg(\.tmp-[0-9]+)?$`)
)

// Listed returns the hash, in lowercase hex, of every picture h's rows
// name.
func Listed(ctx context.Context, h *store.Handle) ([]string, error) {
	listed, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (string, error) {
		var hash []byte
		err := rows.Scan(&hash)
		return hex.EncodeToString(hash), err
	}, "SELECT hash FROM pictures ORDER BY hash")
	if err != nil {
		return nil, fmt.Errorf("list the stored pictures: %w", err)
	}
	return listed, nil
}

// A CopyReport is what one [CopyTo] did.
type CopyReport struct {
	// Copied and Kept count the pictures written and those already there.
	Copied, Kept int

	// Damaged holds the path of each stored picture found damaged, and of
	// each folder of them the disk can't read. Missing holds the path each
	// listed picture with no stored file should have, those a damaged
	// folder no longer shows included. None was copied, and any file the
	// target already held for one stands.
	Damaged, Missing []string
}

// CopyTo copies every stored picture under stateDir into to's pictures
// folder, which it creates, and checks them against listed, the hashes
// [Listed] returns. Files are 0600 and the folders it creates 0700.
//
// A name is its bytes' hash, so a target file of the source's size is
// kept with neither file read, and one of another size is rewritten.
// Damage that leaves a picture's size alone is therefore found only on
// its first copy. A damaged or missing picture is reported and is not an
// error. CopyTo passes over any source entry outside the stored form,
// and a listed picture stored only as one, such as a symbolic link, is
// missing.
//
// It expects a target that [UnfinishedCopies] accepts, and replaces each
// file atomically, so an interrupted run leaves whole pictures and at
// most one unfinished file. Every picture in the target is durable once
// CopyTo returns a nil error, those an interrupted run copied included;
// the pictures folder's entry in to is durable once the caller syncs to.
func CopyTo(ctx context.Context, stateDir, to string, listed []string) (CopyReport, error) {
	from := Dir(stateDir)
	return copyAll(ctx, os.DirFS(from), from, Dir(to), listed)
}

// copyAll is [CopyTo] over src, the files of the folder from. Errors from
// src name paths inside it, so copyAll's add from.
func copyAll(ctx context.Context, src fs.FS, from, target string, listed []string) (CopyReport, error) {
	c := copier{src: src, from: from, target: target, stored: map[string]bool{}}
	folders, damaged, err := listFolder(src, from, ".")
	if err != nil {
		return c.report, err
	}
	if damaged {
		c.report.Damaged = append(c.report.Damaged, from)
	}
	if err := makeDir(target); err != nil {
		return c.report, err
	}
	for _, folder := range folders {
		if !folder.IsDir() || !copyFolderPattern.MatchString(folder.Name()) {
			continue
		}
		if err := c.copyFolder(ctx, folder.Name()); err != nil {
			return c.report, err
		}
	}
	for _, name := range listed {
		if !c.stored[name] {
			c.report.Missing = append(c.report.Missing, picturePath(from, name))
		}
	}
	return c.report, atomicfile.SyncDir(target)
}

// A copier holds one [copyAll]'s folders and what it has found so far.
type copier struct {
	src          fs.FS
	from, target string
	report       CopyReport

	// stored holds the hash of each picture found in src, damaged ones
	// included.
	stored map[string]bool
}

// copyFolder copies the pictures in src's folder name, and syncs the
// target's folder when it found any.
func (c *copier) copyFolder(ctx context.Context, name string) error {
	from, target := filepath.Join(c.from, name), filepath.Join(c.target, name)
	files, damaged, err := listFolder(c.src, from, name)
	if err != nil {
		return err
	}
	if damaged {
		c.report.Damaged = append(c.report.Damaged, from)
	}
	had := len(c.stored)
	for _, file := range files {
		if picture, unfinished := copyFile(name, file); !picture || unfinished {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		source := filepath.Join(from, file.Name())
		wrote, err := copyPicture(c.src, name+"/"+file.Name(), filepath.Join(target, file.Name()))
		if errors.Is(err, errStoredMissing) {
			continue
		}
		c.stored[strings.TrimSuffix(file.Name(), ".jpg")] = true
		switch {
		case errors.Is(err, errStoredDamaged):
			c.report.Damaged = append(c.report.Damaged, source)
		case err != nil:
			return fmt.Errorf("copy the picture %s: %w", source, err)
		case wrote:
			c.report.Copied++
		default:
			c.report.Kept++
		}
	}
	if len(c.stored) == had {
		return nil
	}
	return atomicfile.SyncDir(target)
}

// listFolder lists the folder src names name, whose full path is path, and
// reports whether the disk can't read it. A folder that is gone is empty.
func listFolder(src fs.FS, path, name string) (entries []fs.DirEntry, damaged bool, err error) {
	entries, err = fs.ReadDir(src, name)
	switch {
	case err == nil || errors.Is(err, fs.ErrNotExist):
		return entries, false, nil
	case isDiskFault(err):
		return entries, true, nil
	}
	return nil, false, fmt.Errorf("read the stored pictures in %s: %w", path, err)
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

// copyPicture copies the file src names name to path and reports whether it
// wrote: a file at path of the same size is left alone. A damaged source
// is errStoredDamaged, and one that is gone errStoredMissing. Neither
// touches the file at path.
func copyPicture(src fs.FS, name, path string) (wrote bool, err error) {
	// CopyTo syncs this folder even when the source turns out damaged.
	if err := makeDir(filepath.Dir(path)); err != nil {
		return false, err
	}
	source, err := src.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, errStoredMissing
	}
	if isDiskFault(err) {
		return false, errStoredDamaged
	}
	if err != nil {
		return false, err
	}
	defer func() { _ = source.Close() }()
	want, err := source.Stat()
	if isDiskFault(err) {
		return false, errStoredDamaged
	}
	if err != nil {
		return false, err
	}
	if have, err := os.Lstat(path); err == nil && have.Mode().IsRegular() && have.Size() == want.Size() {
		return false, nil
	}
	err = atomicfile.WriteStream(path, 0o600, func(w io.Writer) error {
		sum := sha256.New()
		if _, err := io.Copy(io.MultiWriter(w, sum), source); err != nil {
			if isDiskFault(err) {
				return errStoredDamaged
			}
			return err
		}
		if hex.EncodeToString(sum.Sum(nil)) != strings.TrimSuffix(filepath.Base(name), ".jpg") {
			return errStoredDamaged
		}
		return nil
	})
	return err == nil, err
}

// isDiskFault reports whether err, from a call on a stored picture or its
// folder, means the disk or the filesystem can't give back what it held.
// Filesystems report that with many error numbers, so every one counts
// but those that say the file is gone, or that this process lacks the
// permission or the resources to read it. A write is never one, because a
// copy writes only to its target.
func isDiskFault(err error) bool {
	var at *fs.PathError
	if errors.As(err, &at) && at.Op == "write" {
		return false
	}
	var number syscall.Errno
	if !errors.As(err, &number) {
		return false
	}
	switch number {
	case syscall.ENOENT, syscall.EACCES, syscall.EPERM, syscall.EINTR,
		syscall.EMFILE, syscall.ENFILE, syscall.ENOMEM:
		return false
	}
	return true
}

// makeDir creates dir at 0700, or leaves an existing dir as it is.
func makeDir(dir string) error {
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("create a pictures folder: %w", err)
	}
	return nil
}
