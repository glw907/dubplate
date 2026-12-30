package gate

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"strings"

	"github.com/glw907/dubplate/internal/reject"
)

// ZIPError is the verdict that a staged ZIP is refused: the reason, and
// the member's name as the archive spelled it when the reason is about one
// member. Any other error from this file but a cancelled context wraps
// [ErrCouldNotRun]: a fault of the server's that keeps the archive.
type ZIPError struct {
	Reason reject.Reason
	Path   string
	cause  error
}

func (e *ZIPError) Error() string {
	s := "zip refused: " + string(e.Reason.Code)
	if e.Path != "" {
		s += fmt.Sprintf(" at %q", e.Path)
	}
	if e.cause != nil {
		s += ": " + e.cause.Error()
	}
	return s
}

func (e *ZIPError) Unwrap() error { return e.cause }

// ZIPMember is one member the walk keeps for extraction.
type ZIPMember struct {
	Path string // the name as the archive spelled it
	Size int64  // the declared uncompressed size
	file *zip.File
}

// ZIPArchive is a staged ZIP whose central directory passed the walk.
// Members and Total are what [ZIPArchive.Extract] will write; Extras are
// the names of files a separate-tracks ZIP carried that are not music,
// dropped with a warning. It holds the archive open until Close.
type ZIPArchive struct {
	Members []ZIPMember
	Extras  []string
	Total   int64

	src    *recordedReaderAt
	closer io.Closer
}

// WalkZIP judges the staged archive name under root without writing a byte.
// It counts the central directory's headers against p.MaxFiles, and its
// bytes against [maxDirectoryBytes], before archive/zip reads it. It
// refuses a member the library could not store (a symlink or other special
// file, a name fsys.ValidPath refuses, a directory with content, a duplicate
// name, a name under a file's name) with unsafe_path, a name deeper than
// p.MaxPathDepth with path_too_deep, and a music file in a format the
// allowlist does not admit with bad_extension. It sums the
// members' declared sizes against p.MaxAlbumBytes (too_large), and requires
// a member in a format the allowlist admits (no_audio). A separate-tracks
// archive keeps those members only.
//
// The refusals are *[ZIPError]; an archive archive/zip cannot open, one
// whose directory runs past the cap, or one whose names total more than
// [maxPathBytes], is unpack_failed. A read error on the staged archive
// wraps [ErrCouldNotRun].
func WalkZIP(root *os.Root, name string, p Policy, unit Unit) (*ZIPArchive, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, couldNotRun("open staged archive", err)
	}
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, couldNotRun("stat staged archive", err)
	}
	w, err := walkZIP(f, fi.Size(), p, unit)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	w.closer = f
	return w, nil
}

func walkZIP(ra io.ReaderAt, size int64, p Policy, unit Unit) (*ZIPArchive, error) {
	src := &recordedReaderAt{r: ra}
	if err := countDirectory(src, size, p.MaxFiles); err != nil {
		return nil, err
	}

	// The names are checked below, so the GODEBUG that makes NewReader refuse
	// some of them adds nothing.
	zr, err := zip.NewReader(src, size)
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, archiveFault(src, err)
	}

	// The count above guards the allocation; this guards the member loop
	// against any reading of the directory the count did not foresee.
	if len(zr.File) > p.MaxFiles {
		return nil, &ZIPError{Reason: reject.Of(reject.TooManyFiles)}
	}
	pathBytes := 0
	for _, f := range zr.File {
		pathBytes += len(f.Name)
	}
	if pathBytes > maxPathBytes {
		return nil, &ZIPError{Reason: reject.Of(reject.UnpackFailed)}
	}

	// Every file's name, gathered first, so a name under a file's is refused
	// whichever the directory lists first.
	files := newFileSet(len(zr.File))
	for _, f := range zr.File {
		if !strings.HasSuffix(f.Name, "/") {
			files.add(f.Name)
		}
	}

	w := &ZIPArchive{src: src}
	seen := make(map[string]bool, len(zr.File))
	var total uint64
	var overflow, anyAllowed bool
	for _, f := range zr.File {
		name, isDir := strings.CutSuffix(f.Name, "/")
		if reason, bad := p.pathFault(name, "", ContainerZip, files); bad {
			return nil, &ZIPError{Reason: reason, Path: f.Name}
		}
		if !storable(f, name, isDir, files) || seen[f.Name] {
			return nil, &ZIPError{Reason: reject.Of(reject.UnsafePath), Path: f.Name}
		}
		if isDir {
			continue
		}
		seen[f.Name] = true

		ext := extension(name)
		_, allowed := p.admitted(ext)
		if !allowed && isAudioExt(ext) {
			return nil, &ZIPError{Reason: reject.BadExtensionFor(p.Allowlist), Path: f.Name}
		}
		if unit == UnitTrack && !allowed {
			w.Extras = append(w.Extras, f.Name)
			continue
		}
		anyAllowed = anyAllowed || allowed
		if f.UncompressedSize64 > math.MaxInt64-total {
			overflow = true
		} else {
			total += f.UncompressedSize64
		}
		w.Members = append(w.Members, ZIPMember{Path: f.Name, Size: int64(f.UncompressedSize64), file: f})
	}
	if overflow || int64(total) > p.MaxAlbumBytes {
		return nil, &ZIPError{Reason: reject.Of(reject.TooLarge)}
	}
	if !anyAllowed {
		return nil, &ZIPError{Reason: reject.Of(reject.NoAudio)}
	}
	w.Total = int64(total)
	return w, nil
}

// countDirectory refuses an archive whose central directory, by its end
// records or by its headers, holds more than maxFiles entries, or whose
// headers run past [maxDirectoryBytes], before archive/zip allocates one
// entry per header and each header's name, extra field, and comment.
func countDirectory(src *recordedReaderAt, size int64, maxFiles int) error {
	starts, records, err := directoryStarts(src, size)
	if err != nil {
		return archiveFault(src, err)
	}
	if records > uint64(maxFiles) {
		return &ZIPError{Reason: reject.Of(reject.TooManyFiles)}
	}
	for _, start := range starts {
		code := scanHeaders(src, size, start, maxFiles)
		if src.err != nil {
			return archiveFault(src, nil)
		}
		if code != "" {
			return &ZIPError{Reason: reject.Of(code)}
		}
	}
	return nil
}

// Extract writes the members into dir under root, member i as names[i]: a
// name the server minted, never one a member chose, since a ".." in it would
// climb out of dir. It removes dir first, so a re-run starts clean, and on
// any failure removes it again.
//
// Each member and dir are synced before Extract returns: the archive is the
// only other copy, and it goes once the verdict commits.
//
// An error from archive/zip or its decompressor (a CRC mismatch, data past
// or short of the declared size, an unsupported method) is a *[ZIPError]
// with unpack_failed. A read error on the staged archive and a write or
// sync error wrap [ErrCouldNotRun]; a cancelled ctx is returned as itself.
func (w *ZIPArchive) Extract(ctx context.Context, root *os.Root, dir string, names []string) (err error) {
	if len(names) != len(w.Members) {
		return fmt.Errorf("%w: %d names for %d members", ErrCouldNotRun, len(names), len(w.Members))
	}
	defer func() {
		if err != nil {
			_ = root.RemoveAll(dir)
		}
	}()
	if err := root.RemoveAll(dir); err != nil {
		return couldNotRun("clear extraction directory", err)
	}
	if err := root.MkdirAll(dir, 0o755); err != nil {
		return couldNotRun("create extraction directory", err)
	}
	for i, m := range w.Members {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := w.extractMember(root, path.Join(dir, names[i]), m.file); err != nil {
			return err
		}
	}
	for _, d := range []string{dir, path.Dir(dir)} {
		if err := syncDir(root, d); err != nil {
			return err
		}
	}
	return nil
}

func (w *ZIPArchive) extractMember(root *os.Root, name string, f *zip.File) error {
	dst, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return couldNotRun("create extracted member", err)
	}
	err = w.copyMember(dst, f)
	if err == nil {
		if serr := dst.Sync(); serr != nil {
			err = couldNotRun("sync extracted member", serr)
		}
	}
	if cerr := dst.Close(); err == nil && cerr != nil {
		err = couldNotRun("close extracted member", cerr)
	}
	return err
}

// copyMember streams one member to dst. The reader stops at the declared
// size, so what reaches dst is bounded by what the walk summed.
func (w *ZIPArchive) copyMember(dst io.Writer, f *zip.File) error {
	rc, err := f.Open()
	if err != nil {
		return archiveFault(w.src, err)
	}
	defer func() { _ = rc.Close() }()
	sink := &recordedWriter{w: dst}
	if _, err := io.Copy(sink, rc); err != nil {
		if sink.err != nil {
			return couldNotRun("write extracted member", sink.err)
		}
		return archiveFault(w.src, err)
	}
	return nil
}

// Close releases the staged archive.
func (w *ZIPArchive) Close() error {
	if w.closer == nil {
		return nil
	}
	return w.closer.Close()
}

func syncDir(root *os.Root, name string) error {
	d, err := root.Open(name)
	if err != nil {
		return couldNotRun("open directory to sync", err)
	}
	err = d.Sync()
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return couldNotRun("sync directory", err)
	}
	return nil
}

// archiveFault classifies err from archive/zip by whose fault it was: a
// read error recorded on the staged archive is the server's, and
// anything else the archive's own.
func archiveFault(src *recordedReaderAt, err error) error {
	if src.err != nil {
		return couldNotRun("read staged archive", src.err)
	}
	return &ZIPError{Reason: reject.Of(reject.UnpackFailed), cause: err}
}

// storable reports whether the library could store member f, whose name
// with any trailing slash cut is name: a regular file, or an empty
// directory that no file in files shares the name of.
func storable(f *zip.File, name string, isDir bool, files fileSet) bool {
	if f.Mode().Type()&^fs.ModeDir != 0 {
		return false
	}
	return !isDir || f.UncompressedSize64 == 0 && !files.has(name)
}

// recordedReaderAt keeps the first read error of the staged archive other
// than io.EOF, so a caller can tell a fault of the disk from a fault of the
// bytes whatever archive/zip returns. It is not safe for concurrent use.
type recordedReaderAt struct {
	r   io.ReaderAt
	err error
}

func (r *recordedReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		// archive/zip reads at offsets the archive chose, which can be
		// negative; the disk never saw a fault.
		return 0, zip.ErrFormat
	}
	n, err := r.r.ReadAt(p, off)
	if err != nil && err != io.EOF && r.err == nil {
		r.err = err
	}
	return n, err
}

// recordedWriter keeps the first write error, which io.Copy returns
// indistinguishable from a read error.
type recordedWriter struct {
	w   io.Writer
	err error
}

func (w *recordedWriter) Write(p []byte) (int, error) {
	n, err := w.w.Write(p)
	if err != nil && w.err == nil {
		w.err = err
	}
	return n, err
}
