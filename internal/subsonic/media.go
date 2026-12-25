package subsonic

import (
	"archive/zip"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/copies"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/opensubsonic"
	"github.com/glw907/dubplate/internal/volume"
)

// mediaEndpoints serves audio. dubplate holds no radio station or
// podcast, so those lists are empty.
var mediaEndpoints = map[string]handler{
	"stream":   rateBound(stream),
	"download": rateBound(download),

	"getInternetRadioStations": empty("internetRadioStations"),
	"getPodcasts":              empty("podcasts"),
	"getNewestPodcasts":        empty("newestPodcasts"),
}

// stallLimit is how long a media answer may go without the client taking
// a write before the connection is cut. The serve shell's write timeout
// bounds a whole ordinary answer, which a long track over a slow link
// outlasts.
const stallLimit = 30 * time.Second

// sandboxed is the Content-Security-Policy on every file a media answer
// sends, as on a served picture: a browser that opens one runs nothing
// in it.
const sandboxed = "default-src 'none'; sandbox"

// stream answers a song's original or the lossy copy its format and
// maxBitRate ask for, whole or by range. A copy the encoder has not made
// yet answers the original, so a stream never waits on an encode.
func stream(c *call) {
	const refused = "dubplate streams one song at a time."
	v, ok := c.mediaID(refused)
	if !ok {
		return
	}
	f, err := catalog.ReadSongFile(c.r.Context(), c.s.cfg.Store, c.viewer(), v)
	if errors.Is(err, catalog.ErrNotFound) {
		c.refuseKind(v, refused)
		return
	}
	if err != nil {
		c.readFailed(err)
		return
	}
	if want, ok := copies.Pick(c.query.Get("format"), maxBitRate(c.query.Get("maxBitRate"))); ok && c.serveCopy(v, want) {
		return
	}
	c.serveFile(f, false, volume.Source{Track: v})
}

// maxBitRate is the cap in kbps that a maxBitRate parameter of s names,
// and 0, no cap, when s is absent or not a whole number.
func maxBitRate(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}

// serveCopy answers track's copy want and reports true, or reports false
// and answers nothing when the copy is not there to serve. A copy the
// encoder has not made yet is expected; any other failure is logged,
// and the caller serves the original.
func (c *call) serveCopy(track id.ID, want copies.Copy) bool {
	root, name, err := copies.Locate(c.r.Context(), c.s.cfg.Store, c.s.cfg.StateDir, track, want)
	if err == nil {
		defer func() { _ = root.Close() }()
		var file *os.File
		var info fs.FileInfo
		if file, info, err = openRegular(root, name); err == nil {
			defer func() { _ = file.Close() }()
			c.serveOpened(file, info, path.Base(name), false, volume.Source{Track: track})
			return true
		}
	}
	if !errors.Is(err, fs.ErrNotExist) {
		c.s.cfg.Logger.Warn("subsonic: open a lossy copy, serving the original", "id", c.query.Get("id"), "copy", want.File(), "error", err)
	}
	return false
}

// download answers a song's original as a file, or an album as a zip in
// the library's layout.
func download(c *call) {
	const refused = "dubplate downloads one song or one album at a time."
	v, ok := c.mediaID(refused)
	if !ok {
		return
	}
	ctx, h, viewer := c.r.Context(), c.s.cfg.Store, c.viewer()
	f, err := catalog.ReadSongFile(ctx, h, viewer, v)
	if err == nil {
		c.serveFile(f, true, volume.Source{Track: v})
		return
	}
	if !errors.Is(err, catalog.ErrNotFound) {
		c.readFailed(err)
		return
	}
	album, err := catalog.ReadAlbumFiles(ctx, h, viewer, v)
	if errors.Is(err, catalog.ErrNotFound) {
		c.refuseKind(v, refused)
		return
	}
	if err != nil {
		c.readFailed(err)
		return
	}
	c.serveZip(album, volume.Source{Album: v})
}

// mediaID reads c's id parameter as [call.id] does, except that a music
// folder's wire id the member can see is refused as error 50 with
// message: it is a kind of id the method does not serve (ledger L-17).
// A folder hidden from the member stays error 70.
func (c *call) mediaID(message string) (id.ID, bool) {
	if wire, err := strconv.ParseInt(c.query.Get("id"), 10, 64); err == nil {
		folders, err := catalog.MusicFolders(c.r.Context(), c.s.cfg.Store, c.viewer())
		if err != nil {
			c.readFailed(err)
			return id.ID{}, false
		}
		if slices.ContainsFunc(folders, func(f catalog.Folder) bool { return f.WireID == wire }) {
			c.fail(codeNotAuthorized, message)
			return id.ID{}, false
		}
	}
	return c.id()
}

// refuseKind answers an id that names no song the method serves: error
// 50 with message when it names an album or an artist the member can
// see, and error 70 when it names nothing the member can see, so a
// hidden row stays unknown.
func (c *call) refuseKind(v id.ID, message string) {
	ctx, h, viewer := c.r.Context(), c.s.cfg.Store, c.viewer()
	_, err := catalog.ReadAlbumFiles(ctx, h, viewer, v)
	if errors.Is(err, catalog.ErrNotFound) {
		_, _, err = catalog.ArtistAlbums(ctx, h, viewer, v)
	}
	if err != nil {
		c.readFailed(err)
		return
	}
	c.fail(codeNotAuthorized, message)
}

// openRoot opens the collection root rel names under the library root.
// Every file a media answer reads is opened through the returned root,
// which refuses a path that leaves it by "..", by an absolute name, or
// by a symlink that points outside it, so a row cannot reach outside
// its collection. A symlink that stays inside the root is followed.
func (c *call) openRoot(rel string) (*os.Root, error) {
	library, err := os.OpenRoot(c.s.cfg.LibraryRoot)
	if err != nil {
		return nil, err
	}
	defer func() { _ = library.Close() }()
	return library.OpenRoot(rel)
}

// unreadableFile is error 0's message for a file the server cannot send.
const unreadableFile = "The server could not read the file."

// unreadable answers a file the store names that the server cannot open
// under its collection's root, as error 0, and logs why.
func (c *call) unreadable(err error) {
	c.s.cfg.Logger.Error("subsonic: open a library file", "method", c.method, "id", c.query.Get("id"), "error", err)
	c.fail(opensubsonic.CodeGeneric, unreadableFile)
}

// serveFile answers f's original, as [call.serveOpened] does. attach
// names the file for saving, and sent is what the answer counts as.
func (c *call) serveFile(f catalog.SongFile, attach bool, sent volume.Source) {
	root, err := c.openRoot(f.Root)
	if err != nil {
		c.unreadable(err)
		return
	}
	defer func() { _ = root.Close() }()
	file, info, err := openRegular(root, f.RelPath)
	if err != nil {
		c.unreadable(err)
		return
	}
	defer func() { _ = file.Close() }()
	c.serveOpened(file, info, path.Base(f.RelPath), attach, sent)
}

// serveOpened answers file, whose base name is name, through
// [http.ServeContent], which answers a range and a conditional request,
// typed by name's extension. attach names the file for saving, and the
// answer counts as sent.
func (c *call) serveOpened(file *os.File, info fs.FileInfo, name string, attach bool, sent volume.Source) {
	h := c.w.Header()
	h.Set("Content-Type", contentType(strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))))
	if attach {
		h.Set("Content-Disposition", attachment(name))
	}
	h.Set("Content-Security-Policy", sandboxed)
	w, done := c.counted(sent)
	defer done()
	var content io.ReadSeeker = file
	if counted, ok := w.(*volume.Counted); ok {
		// The meter learns from the reads whether the file's first byte
		// was sent, whatever ranges the request named.
		content = counted.Reader(file)
	}
	http.ServeContent(c.paced(w), c.r, name, info.ModTime(), content)
}

// counted returns c's response writer counting the answer's bytes as
// sent, against the member's app password, and the func that records
// them once the answer ends, however it ends. With no meter, it returns
// c's writer as it is.
func (c *call) counted(sent volume.Source) (http.ResponseWriter, func()) {
	if c.s.cfg.Meter == nil {
		return c.w, func() {}
	}
	sent.AppPassword = c.member.AppPassword
	w := c.s.cfg.Meter.Count(c.w, c.r, sent)
	return w, w.Done
}

// openRegular opens name under root when it is a regular file, and
// closes it again when not. Its O_NONBLOCK keeps a FIFO at name from
// holding the open, which would otherwise wait for a writer.
func openRegular(root *os.Root, name string) (*os.File, fs.FileInfo, error) {
	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errors.New(name + " is not a regular file")
	}
	if err != nil {
		_ = file.Close()
		return nil, nil, err
	}
	return file, info, nil
}

// attachment is a Content-Disposition naming name for saving.
func attachment(name string) string {
	if v := mime.FormatMediaType("attachment", map[string]string{"filename": name}); v != "" {
		return v
	}
	return "attachment"
}

// A zipEntry is one file an album's zip carries, checked before the
// first byte is sent.
type zipEntry struct {
	name string
	info fs.FileInfo
}

// serveZip answers album as a zip of its files, each stored as it is and
// named by its path under its collection's root. A directory the album
// has to itself gives every regular file in it, extras included; a
// shared one gives the album's tracks alone. A symlink is never followed
// into a zip. Every file is opened and checked before the answer starts,
// so a file that cannot be read is an error envelope, never a short zip,
// and then closed again: an album of hundreds of files holds one
// descriptor at a time while it is sent, however slowly the client reads.
func (c *call) serveZip(album catalog.AlbumFiles, sent volume.Source) {
	root, err := c.openRoot(album.Root)
	if err != nil {
		c.unreadable(err)
		return
	}
	defer func() { _ = root.Close() }()

	names := album.Tracks
	if album.Whole {
		names, err = regularFiles(root, album.Dir)
		if err != nil {
			c.unreadable(err)
			return
		}
		// The walk passes over what it cannot list as a regular file,
		// so a track the store records must be among what it found.
		for _, track := range album.Tracks {
			if !slices.Contains(names, track) {
				c.unreadable(errors.New(track + " is not a regular file in " + album.Dir))
				return
			}
		}
	}
	entries := make([]zipEntry, 0, len(names))
	for _, name := range names {
		file, info, err := openRegular(root, name)
		if err != nil {
			c.unreadable(err)
			return
		}
		_ = file.Close()
		entries = append(entries, zipEntry{name: name, info: info})
	}

	h := c.w.Header()
	h.Set("Content-Type", "application/zip")
	h.Set("Content-Disposition", attachment(path.Base(album.Dir)+".zip"))
	h.Set("Content-Security-Policy", sandboxed)
	if c.r.Method == http.MethodHead {
		return
	}
	// The count is recorded as the answer ends, an aborted one included,
	// since a deferred call runs while the abort's panic unwinds.
	w, done := c.counted(sent)
	defer done()
	if err := writeZip(c.paced(w), root, entries); err != nil {
		// The answer has started, so no envelope can follow it. Aborting
		// cuts the connection, and the client sees a failed download in
		// place of a zip with no central directory.
		c.s.cfg.Logger.Warn("subsonic: send an album's zip", "id", c.query.Get("id"), "error", err)
		panic(http.ErrAbortHandler)
	}
}

// regularFiles lists the regular files under dir in root, by path, in
// lexical order. A symlink is neither listed nor followed.
func regularFiles(root *os.Root, dir string) ([]string, error) {
	var names []string
	err := fs.WalkDir(root.FS(), dir, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			names = append(names, name)
		}
		return nil
	})
	return names, err
}

// writeZip writes entries, each opened from root in turn, to w as a zip.
// Each entry is stored as a plain file, mode 0644, whatever bits it
// carries on disk, since an extra is a member's file of any kind.
func writeZip(w io.Writer, root *os.Root, entries []zipEntry) error {
	zw := zip.NewWriter(w)
	for _, e := range entries {
		fh, err := zip.FileInfoHeader(e.info)
		if err != nil {
			return err
		}
		fh.Name, fh.Method = e.name, zip.Store
		fh.SetMode(0o644)
		dst, err := zw.CreateHeader(fh)
		if err != nil {
			return err
		}
		if err := copyFrom(dst, root, e.name); err != nil {
			return err
		}
	}
	return zw.Close()
}

// copyFrom copies the regular file name under root to w.
func copyFrom(w io.Writer, root *os.Root, name string) error {
	file, _, err := openRegular(root, name)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	_, err = io.Copy(w, file)
	return err
}

// paced returns w, c's response writer or one wrapping it, with each
// write moving the connection's write deadline [stallLimit] past the
// write's start.
func (c *call) paced(w http.ResponseWriter) http.ResponseWriter {
	return pacedWriter{ResponseWriter: w, rc: http.NewResponseController(w), now: c.s.cfg.Now}
}

type pacedWriter struct {
	http.ResponseWriter
	rc  *http.ResponseController
	now func() time.Time
}

func (p pacedWriter) Write(b []byte) (int, error) {
	// A writer with no deadline to move, as a test's recorder is,
	// answers http.ErrNotSupported and is written as it is.
	_ = p.rc.SetWriteDeadline(p.now().Add(stallLimit))
	return p.ResponseWriter.Write(b)
}
