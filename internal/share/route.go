package share

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/copies"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/volume"
)

// RouteName is the subtree the share route mounts at under the owned
// prefix: <prefix>/share/<token>.
const RouteName = "share"

// listenerCookie names the random cookie a listener is counted by.
const listenerCookie = "dubplate_listener"

// listenerLength is a listener cookie's length: 16 random bytes in
// unpadded base64url.
const listenerLength = 22

// tokenLength is a link token's length: 16 bytes in unpadded base64url.
const tokenLength = 22

// coverSide is the longer side, in pixels, of the cover a share answers.
const coverSide = 600

// stallLimit is how long an audio answer may go without the listener
// taking a write before the connection is cut. The serve shell's write
// timeout bounds a whole ordinary answer, which a long track over a
// slow link outlasts.
const stallLimit = 30 * time.Second

// RouteConfig is what [NewRoute] builds the share route from. Every
// field must be set.
type RouteConfig struct {
	Store *store.Handle
	// Prefix is the owned prefix the route mounts under, such as
	// /dubplate.
	Prefix string
	// StateDir holds the copies leaf.
	StateDir string
	// Picture returns the stored picture whose hash is hash with its
	// longer side at most side pixels, and nil when no stored file has
	// that hash. It answers an error wrapping [ErrCoverBusy] when too
	// many covers are being sized.
	Picture func(ctx context.Context, hash []byte, side int) ([]byte, error)
	Meter   *volume.Meter
	// Admins lists the live admins' addresses, for the pause notice.
	Admins func(context.Context) ([]string, error)
	// Send mails one message.
	Send func(ctx context.Context, to, subject, body string) error
	// ClientIP reads a request's client address, which the route limits
	// requests by.
	ClientIP func(*http.Request) string
	Now      func() time.Time
	Logger   *slog.Logger
}

// A route answers the share subtree.
type route struct {
	cfg    RouteConfig
	limits *addressLimits
}

// NewRoute returns the share subtree's handler, the one route that
// serves audio or art with no sign-in (record 0088). Under
// <prefix>/share/<token> it answers the share's metadata as JSON; under
// <token>/art its cover; and under <token>/audio/<track id> the track's
// Opus 128 copy, or its MP3 128 copy with f=mp3, never the original.
// Every answer checks that the share stands, unexpired and undeleted,
// and asks not to be indexed or to send a referrer. Each client address
// is limited to a bucket of requests, and one past it answers 429.
func NewRoute(cfg RouteConfig) http.Handler {
	return &route{cfg: cfg, limits: newAddressLimits()}
}

// A standing is a share that a request's token names and that stands:
// it is not deleted, has not expired, and its owner is a live member.
type standing struct {
	id id.ID
	// token is the link's secret, which the store does not hold.
	token        string
	track, album id.ID
	owner        string
	ownerName    string
	ownerAddress string
	description  string
	expires      time.Time
	paused       bool
}

// errGone is a token that names no standing share.
var errGone = errors.New("no standing share has that token")

// ErrCoverBusy is a cover that was not sized because too many others
// wait. The listener may ask again.
var ErrCoverBusy = errors.New("too many share covers are being sized")

// errPaused is a share paused before a listener's first byte.
var errPaused = errors.New("the share is paused")

func (rt *route) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Robots-Tag", "noindex")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	if !rt.limits.allow(rt.cfg.Now(), rt.cfg.ClientIP(r)) {
		h.Set("Retry-After", "1")
		answerState(w, http.StatusTooManyRequests, "busy")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		h.Set("Allow", "GET, HEAD")
		answerState(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	rest, ok := strings.CutPrefix(r.URL.Path, rt.cfg.Prefix+"/"+RouteName+"/")
	if !ok {
		answerState(w, http.StatusNotFound, "expired")
		return
	}
	parts := strings.Split(rest, "/")
	sh, err := rt.resolve(r.Context(), parts[0])
	if errors.Is(err, errGone) {
		answerState(w, http.StatusNotFound, "expired")
		return
	}
	if err != nil {
		rt.failed(w, "read a share", err)
		return
	}
	listener := rt.listener(w, r)
	switch {
	case len(parts) == 1:
		rt.metadata(w, r, sh)
	case len(parts) == 2 && parts[1] == "art":
		rt.art(w, r, sh)
	case len(parts) == 3 && parts[1] == "audio":
		rt.audio(w, r, sh, parts[2], listener)
	default:
		answerState(w, http.StatusNotFound, "not_found")
	}
}

// resolve returns the standing share token names, or errGone. The token
// finds its row by its SHA-256 alone: the store keeps no token to
// compare (record 0093), and a match on a 256-bit hash of a 128-bit
// secret is the token itself. Only the text a link carries is a token:
// the decoder skips line breaks, so the length is checked on the text. It
// reads no key, so a share made under a replaced key still serves until
// it expires.
func (rt *route) resolve(ctx context.Context, token string) (standing, error) {
	secret, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(token) != tokenLength {
		return standing{}, errGone
	}
	lookup := sha256.Sum256(secret)
	sh := standing{token: token}
	var track, album sql.Null[id.ID]
	var expires int64
	var pausedAt sql.NullInt64
	err = rt.cfg.Store.QueryRow(ctx, `SELECT s.id, s.track_id, s.album_id, s.description, s.expires_at, s.paused_at,
			u.username, u.display_name, u.address
		FROM shares s JOIN users u ON u.id = s.user_id
		WHERE s.lookup = ? AND s.deleted_at IS NULL AND u.tombstoned_at IS NULL`, lookup[:]).
		Scan(&sh.id, &track, &album, &sh.description, &expires, &pausedAt, &sh.owner, &sh.ownerName, &sh.ownerAddress)
	if errors.Is(err, sql.ErrNoRows) {
		return standing{}, errGone
	}
	if err != nil {
		return standing{}, err
	}
	sh.expires = store.TimeFromMicros(expires)
	if !rt.cfg.Now().Before(sh.expires) {
		return standing{}, errGone
	}
	sh.track, sh.album, sh.paused = track.V, album.V, pausedAt.Valid
	return sh, nil
}

// listener returns the request's listener cookie. A request that carries
// none that is well formed is given a new one on its answer, and listener
// returns "": the new value counts only once a request brings it back.
func (rt *route) listener(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie(listenerCookie); err == nil && wellFormed(c.Value) {
		return c.Value
	}
	raw := make([]byte, 16)
	_, _ = rand.Read(raw) // crypto/rand.Read never returns an error
	http.SetCookie(w, &http.Cookie{
		Name:     listenerCookie,
		Value:    base64.RawURLEncoding.EncodeToString(raw),
		Path:     rt.cfg.Prefix + "/" + RouteName + "/",
		MaxAge:   int(maxLife / time.Second),
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	return ""
}

// wellFormed reports whether v could be a listener cookie the route
// set: listenerLength characters of the base64url alphabet. The decoder
// is not strict, so a value whose last character carries stray low bits
// is still one listener's value: the listener is keyed by the text.
func wellFormed(v string) bool {
	_, err := base64.RawURLEncoding.DecodeString(v)
	return len(v) == listenerLength && err == nil
}

// A shareMeta is the share page's data: what is shared, by whom, and
// whether each track's copies are ready.
type shareMeta struct {
	Kind        string       `json:"kind"`
	Title       string       `json:"title"`
	Artist      string       `json:"artist"`
	SharedBy    string       `json:"sharedBy"`
	Description string       `json:"description,omitempty"`
	Expires     string       `json:"expires"`
	Paused      bool         `json:"paused"`
	Tracks      []shareTrack `json:"tracks"`
}

type shareTrack struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Disc     int    `json:"disc"`
	Track    int    `json:"track"`
	Duration int    `json:"duration"`
	Ready    bool   `json:"ready"`
}

// metadata answers sh's page data, its songs as its owner sees them now.
// A song or album since hidden from the owner answers as a share that
// does not stand.
func (rt *route) metadata(w http.ResponseWriter, r *http.Request, sh standing) {
	ctx, h, viewer := r.Context(), rt.cfg.Store, catalog.Viewer(sh.owner)
	m := shareMeta{SharedBy: sh.ownerName, Description: sh.description, Expires: sh.expires.UTC().Format(time.RFC3339),
		Paused: sh.paused}
	var songs []catalog.SongView
	var err error
	if !sh.track.IsZero() {
		var s catalog.SongView
		if s, err = catalog.ReadSong(ctx, h, viewer, sh.track); err == nil {
			m.Kind, m.Title, m.Artist, songs = "song", s.Title, s.ArtistName, []catalog.SongView{s}
		}
	} else {
		var a catalog.AlbumView
		if a, songs, err = catalog.AlbumSongs(ctx, h, viewer, sh.album); err == nil {
			m.Kind, m.Title, m.Artist = "album", a.Title, a.ArtistName
		}
	}
	if errors.Is(err, catalog.ErrNotFound) {
		answerState(w, http.StatusNotFound, "expired")
		return
	}
	if err != nil {
		rt.failed(w, "read a share's songs", err)
		return
	}
	m.Tracks = []shareTrack{}
	for _, s := range songs {
		m.Tracks = append(m.Tracks, shareTrack{ID: s.ID.String(), Title: s.Title, Artist: s.ArtistName, Disc: s.Disc,
			Track: s.Track, Duration: s.Duration, Ready: rt.ready(ctx, s.ID)})
	}
	w.Header().Set("Cache-Control", "no-store")
	answerJSON(w, http.StatusOK, m)
}

// shareCopies are the two copies a share serves: Opus 128, and MP3 128
// for a browser that cannot play Opus.
var (
	opusCopy, _ = copies.Pick("opus", 128)
	mp3Copy, _  = copies.Pick("mp3", 128)
)

// ready reports whether both of track's share copies are in the leaf.
func (rt *route) ready(ctx context.Context, track id.ID) bool {
	for _, c := range []copies.Copy{opusCopy, mp3Copy} {
		file, _, err := rt.openCopy(ctx, track, c)
		if err != nil {
			return false
		}
		_ = file.Close()
	}
	return true
}

// openCopy opens track's copy c from the copies leaf. A copy the
// encoder has not made yet is an error wrapping [fs.ErrNotExist].
func (rt *route) openCopy(ctx context.Context, track id.ID, c copies.Copy) (*os.File, fs.FileInfo, error) {
	root, name, err := copies.Locate(ctx, rt.cfg.Store, rt.cfg.StateDir, track, c)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = root.Close() }()
	return openRegular(root, name)
}

// art answers the cover sh's song or album is drawn with, revalidated
// on each use so that every answer checks the share still stands.
func (rt *route) art(w http.ResponseWriter, r *http.Request, sh standing) {
	ctx := r.Context()
	item := sh.album
	if !sh.track.IsZero() {
		item = sh.track
	}
	a, err := catalog.ArtOf(ctx, rt.cfg.Store, catalog.Viewer(sh.owner), item)
	if errors.Is(err, catalog.ErrNotFound) {
		answerState(w, http.StatusNotFound, "expired")
		return
	}
	if err != nil {
		rt.failed(w, "read a share's cover", err)
		return
	}
	if a.Cover == nil {
		answerState(w, http.StatusNotFound, "not_found")
		return
	}
	tag := `"` + hex.EncodeToString(a.Cover) + `"`
	h := w.Header()
	h.Set("Cache-Control", "private, no-cache")
	h.Set("ETag", tag)
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	data, err := rt.cfg.Picture(ctx, a.Cover, coverSide)
	if errors.Is(err, ErrCoverBusy) {
		rt.cfg.Logger.Warn("share: size a share's cover", "error", err)
		h.Set("Retry-After", "1")
		answerState(w, http.StatusTooManyRequests, "busy")
		return
	}
	if err != nil {
		rt.failed(w, "size a share's cover", err)
		return
	}
	if data == nil {
		answerState(w, http.StatusNotFound, "not_found")
		return
	}
	h.Set("Content-Type", "image/jpeg")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
}

// audio answers the copy of the track raw names that the request's f
// asks for, when sh shares that track: Opus with no f or f=opus, MP3
// with f=mp3. Any other f, a track the share does not hold, and a copy
// the encoder has not made yet answer 404: a share never serves the
// original. A listener's first GET that sends audio counts them, and the count that
// reaches the share's pause line pauses it.
func (rt *route) audio(w http.ResponseWriter, r *http.Request, sh standing, raw, listener string) {
	ctx := r.Context()
	track, err := id.Parse(raw)
	if err != nil {
		answerState(w, http.StatusNotFound, "not_found")
		return
	}
	song, err := catalog.ReadSong(ctx, rt.cfg.Store, catalog.Viewer(sh.owner), track)
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		answerState(w, http.StatusNotFound, "not_found")
		return
	case err != nil:
		rt.failed(w, "read a shared song", err)
		return
	case sh.track != track && (sh.album.IsZero() || song.Album != sh.album):
		answerState(w, http.StatusNotFound, "not_found")
		return
	}
	var want copies.Copy
	var typ string
	switch r.URL.Query().Get("f") {
	case "", "opus":
		want, typ = opusCopy, "audio/ogg"
	case "mp3":
		want, typ = mp3Copy, "audio/mpeg"
	default:
		answerState(w, http.StatusNotFound, "not_found")
		return
	}
	if sh.paused {
		answerState(w, http.StatusForbidden, "paused")
		return
	}
	file, info, err := rt.openCopy(ctx, track, want)
	if err != nil {
		rt.missingCopy(w, err)
		return
	}
	defer func() { _ = file.Close() }()
	h := w.Header()
	h.Set("Content-Type", typ)
	h.Set("Cache-Control", "private, no-cache")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	// A GET counts its listener once its status says audio follows, so
	// a HEAD, a 304, or a 416 counts nobody.
	gate := w
	if r.Method == http.MethodGet {
		gate = &audioGate{ResponseWriter: w, rt: rt, count: func() error {
			return rt.listen(ctx, sh, listenerKey(sh.token, rt.cfg.ClientIP(r), listener))
		}}
	}
	counted := rt.cfg.Meter.CountShare(gate, r, sh.id, track)
	defer counted.Done()
	paced := pacedWriter{ResponseWriter: counted, rc: http.NewResponseController(counted), now: rt.cfg.Now}
	http.ServeContent(paced, r, want.File(), info.ModTime(), counted.Reader(file))
}

// An audioGate holds an audio answer's status until its listener is
// counted. A 200 or 206 counts them first; a refused count answers the
// pause, or the failure, in place of the audio, and the body that
// follows is dropped.
type audioGate struct {
	http.ResponseWriter
	rt      *route
	count   func() error
	decided bool
	refused bool
}

func (g *audioGate) WriteHeader(code int) {
	if g.decided {
		g.ResponseWriter.WriteHeader(code)
		return
	}
	g.decided = true
	if code == http.StatusOK || code == http.StatusPartialContent {
		if err := g.count(); err != nil {
			g.refused = true
			h := g.Header()
			for _, k := range []string{"Content-Length", "Content-Range", "Accept-Ranges", "Last-Modified", "Content-Security-Policy"} {
				h.Del(k)
			}
			if errors.Is(err, errPaused) {
				answerState(g.ResponseWriter, http.StatusForbidden, "paused")
			} else {
				g.rt.failed(g.ResponseWriter, "count a share's listener", err)
			}
			return
		}
	}
	g.ResponseWriter.WriteHeader(code)
}

// errRefusedAnswer ends the copy of an answer the gate refused.
var errRefusedAnswer = errors.New("the answer was refused")

func (g *audioGate) Write(b []byte) (int, error) {
	if !g.decided {
		g.WriteHeader(http.StatusOK)
	}
	if g.refused {
		return 0, errRefusedAnswer
	}
	return g.ResponseWriter.Write(b)
}

// Unwrap returns the writer g wraps, so an [http.ResponseController]
// reaches the connection beneath it.
func (g *audioGate) Unwrap() http.ResponseWriter { return g.ResponseWriter }

// missingCopy answers a copy that cannot be opened: one not made yet is
// expected, and any other failure is logged.
func (rt *route) missingCopy(w http.ResponseWriter, err error) {
	if !errors.Is(err, fs.ErrNotExist) {
		rt.cfg.Logger.Warn("share: open a lossy copy", "error", err)
	}
	answerState(w, http.StatusNotFound, "not_ready")
}

// openRegular opens name under root when it is a regular file. Its
// O_NONBLOCK keeps a FIFO at name from holding the open, which would
// otherwise wait for a writer.
func openRegular(root *os.Root, name string) (*os.File, fs.FileInfo, error) {
	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("%s is not a regular file: %w", name, fs.ErrNotExist)
	}
	if err != nil {
		_ = file.Close()
		return nil, nil, err
	}
	return file, info, nil
}

// A pacedWriter moves the connection's write deadline stallLimit ahead
// of each write.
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

// failed answers a server failure and logs it under what.
func (rt *route) failed(w http.ResponseWriter, what string, err error) {
	rt.cfg.Logger.Error("share: "+what, "error", err)
	answerState(w, http.StatusInternalServerError, "error")
}

// answerState answers status with a JSON body naming state, which the
// share page reads: expired, paused, not_ready, not_found, busy, or
// error.
func answerState(w http.ResponseWriter, status int, state string) {
	w.Header().Set("Cache-Control", "no-store")
	answerJSON(w, status, struct {
		State string `json:"state"`
	}{state})
}

func answerJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// listenerKey is what a listener is counted by: the SHA-256 of the
// share's token, their cookie, and the key their client address is
// limited under. The token, which the store does not hold, keeps the
// address from being guessed back out of a stored key. A cookie
// copied to other networks then counts once on each, so a value a
// script fixes cannot stand for a crowd; a phone that changes networks
// counts twice, which pauses a share sooner, never later. With no cookie
// the address key counts alone, so every cookieless listener behind one
// address is one listener.
func listenerKey(token, address, cookie string) []byte {
	key := sha256.Sum256([]byte(token + "\n" + addressKey(address) + "\n" + cookie))
	return key[:]
}

// listen counts the listener whose key is key as one of sh's listeners,
// once. The count that reaches the share's pause line pauses it and
// sends the pause notice. It returns errPaused when the share paused
// before the listener's first byte. A listener already counted costs a
// read and no write.
func (rt *route) listen(ctx context.Context, sh standing, key []byte) error {
	var known bool
	err := rt.cfg.Store.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM share_listeners WHERE share_id = ? AND listener = ?)`,
		sh.id, key).Scan(&known)
	if err != nil || known {
		return err
	}
	now := rt.cfg.Now()
	var paused *pause
	err = rt.write(ctx, func(ctx context.Context, tx *store.Tx) error {
		var pauseAt int64
		var pausedAt sql.NullInt64
		if err := tx.QueryRow(ctx, `SELECT pause_at, paused_at FROM shares WHERE id = ?`, sh.id).
			Scan(&pauseAt, &pausedAt); err != nil {
			return err
		}
		if pausedAt.Valid {
			return errPaused
		}
		res, err := tx.Exec(ctx, `INSERT INTO share_listeners (id, share_id, listener, first_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (share_id, listener) DO NOTHING`, id.New(), sh.id, key, now.UnixMicro())
		if err != nil {
			return err
		}
		if first, err := store.Affected(res); err != nil || !first {
			return err
		}
		var n int64
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM share_listeners WHERE share_id = ?`, sh.id).Scan(&n); err != nil {
			return err
		}
		if n < pauseAt {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE shares SET paused_at = ? WHERE id = ?`, now.UnixMicro(), sh.id); err != nil {
			return err
		}
		paused = &pause{member: sh.ownerName, address: sh.ownerAddress, listeners: int(n)}
		return tx.QueryRow(ctx, `SELECT coalesce((SELECT title FROM tracks WHERE id = ?), (SELECT title FROM albums WHERE id = ?), '')`,
			sh.track, sh.album).Scan(&paused.title)
	})
	if err != nil {
		return err
	}
	if paused != nil {
		rt.notify(ctx, *paused)
	}
	return nil
}

// write runs fn in one write transaction, bounded by writeWait.
func (rt *route) write(ctx context.Context, fn func(ctx context.Context, tx *store.Tx) error) error {
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return rt.cfg.Store.Update(ctx, fn)
}
