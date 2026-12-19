// Package volume meters the audio the server sends: one served row for
// each answer, kept 8 days, and a notice to the admins when a member's
// distinct tracks in 24 hours pass the notice line (record 0087).
package volume

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// window is how far back the meter's totals reach.
const window = 24 * time.Hour

// retention is how long a served row is kept: the 24-hour window, and
// the week the admin's stream total covers, with a day to spare.
const retention = 8 * 24 * time.Hour

// countWait bounds the write that records an answer.
const countWait = 10 * time.Second

// noticeWait bounds the notice's admin read and every send, apart from
// the write before it, so a write that waited long leaves the mail its
// whole time.
const noticeWait = 10 * time.Second

// Config is what [New] builds a [Meter] from. Every field must be set.
type Config struct {
	Store *store.Handle
	// Floor reads [NoticeFloorSetting] in force.
	Floor func(context.Context) (int, error)
	// Admins lists the live admins' addresses.
	Admins func(context.Context) ([]string, error)
	// Send mails one message.
	Send   func(ctx context.Context, to, subject, body string) error
	Now    func() time.Time
	Logger *slog.Logger
}

// A Meter writes a served row for each answer it counts. It is safe for
// concurrent use.
type Meter struct {
	cfg Config
}

// New returns the meter over cfg's store.
func New(cfg Config) *Meter {
	return &Meter{cfg: cfg}
}

// A Source is what an answer serves and the credential it counts
// against. AppPassword must be set. Track names the song a stream or a
// song's download sends, Album the album a zip sends; at most one is
// set.
type Source struct {
	AppPassword id.ID
	Track       id.ID
	Album       id.ID
}

// Count returns w counting the body bytes written through it, for the
// answer to r that serves s. The caller writes the answer through the
// returned writer and calls [Counted.Done] once it ends, however it
// ends. An answer that reads a file to serve a range reads it through
// [Counted.Reader]; any other answer sends its body from the first byte.
func (m *Meter) Count(w http.ResponseWriter, r *http.Request, s Source) *Counted {
	return &Counted{ResponseWriter: w, m: m, r: r, s: s}
}

// Counted is a response writer that counts the body bytes written
// through it.
type Counted struct {
	http.ResponseWriter
	m     *Meter
	r     *http.Request
	s     Source
	bytes int64
	// ranged is set once the answer reads through [Counted.Reader], and
	// first once that read takes the file's first byte. A multipart
	// answer reads in a goroutine of its own, which may still be reading
	// when a client that hung up ends the answer, so first is atomic.
	ranged bool
	first  atomic.Bool
}

// Reader returns f, read through c so that c knows whether the answer
// read the file's first byte, however the request spelled its ranges.
func (c *Counted) Reader(f io.ReadSeeker) io.ReadSeeker {
	c.ranged = true
	return &firstByte{ReadSeeker: f, c: c}
}

// firstByte is a file that marks its answer when a read starts at
// offset 0.
type firstByte struct {
	io.ReadSeeker
	c   *Counted
	pos int64
}

func (f *firstByte) Seek(offset int64, whence int) (int64, error) {
	pos, err := f.ReadSeeker.Seek(offset, whence)
	if err == nil {
		f.pos = pos
	}
	return pos, err
}

func (f *firstByte) Read(b []byte) (int, error) {
	n, err := f.ReadSeeker.Read(b)
	if n > 0 && f.pos == 0 {
		f.c.first.Store(true)
	}
	f.pos += int64(n)
	return n, err
}

// Write counts the bytes the client took.
func (c *Counted) Write(b []byte) (int, error) {
	n, err := c.ResponseWriter.Write(b)
	c.bytes += int64(n)
	return n, err
}

// Unwrap returns the writer c wraps, so an [http.ResponseController]
// reaches the connection beneath it.
func (c *Counted) Unwrap() http.ResponseWriter { return c.ResponseWriter }

// Done writes the answer's served row, once it has sent any bytes: an
// answer that sent none, a HEAD or a 304 among them, adds nothing to a
// sum and writes nothing. The row names the track or album only when the
// answer sent the file's first byte: a range that starts later adds
// bytes and no track. What the answer buffered is flushed first, so the
// client is not kept waiting on the store. The request's context may
// already be cancelled by a client that hung up, so the write runs on a
// context of its own. A failure is logged; the answer has already gone.
func (c *Counted) Done() {
	if c.bytes == 0 {
		return
	}
	// A writer that cannot flush, or a connection already gone, leaves
	// nothing to wait for.
	_ = http.NewResponseController(c.ResponseWriter).Flush()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.r.Context()), countWait)
	defer cancel()
	s := c.s
	if c.ranged && !c.first.Load() {
		s.Track, s.Album = id.ID{}, id.ID{}
	}
	if err := c.m.served(ctx, s, c.bytes); err != nil {
		c.m.cfg.Logger.Error("volume: count an answer", "app_password", s.AppPassword.String(), "error", err)
	}
}

// errUnknownAppPassword is an answer counted against an app password the
// store does not hold.
var errUnknownAppPassword = errors.New("no such app password")

// served writes one served row for an answer that sent n bytes of s,
// counted against the member who holds s's app password, prunes the
// rows past retention, and tells the admins when the answer carried the
// member past the notice line. Only an answer that sent a track or an
// album can move the count, so only such an answer reads it. A floor
// that cannot be read skips the notice check, never the row.
func (m *Meter) served(ctx context.Context, s Source, n int64) error {
	moves := !s.Track.IsZero() || !s.Album.IsZero()
	var floor int
	if moves {
		var err error
		if floor, err = m.cfg.Floor(ctx); err != nil {
			m.cfg.Logger.Error("volume: read the notice floor, checking no notice", "error", err)
			moves = false
		}
	}
	now := m.cfg.Now()
	var crossed *crossing
	err := m.cfg.Store.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		var user id.ID
		err := tx.QueryRow(ctx, `INSERT INTO served (id, user_id, credential_id, track_id, album_id, bytes, served_at)
			SELECT ?, user_id, id, ?, ?, ?, ? FROM app_passwords WHERE id = ? RETURNING user_id`,
			id.New(), nullable(s.Track), nullable(s.Album), n, now.UnixMicro(), s.AppPassword).Scan(&user)
		if errors.Is(err, sql.ErrNoRows) {
			return errUnknownAppPassword
		}
		if err != nil {
			return fmt.Errorf("write the served row: %w", err)
		}
		// served_by_time makes this a range delete that is empty on
		// almost every answer.
		if _, err := tx.Exec(ctx, `DELETE FROM served WHERE served_at < ?`, now.Add(-retention).UnixMicro()); err != nil {
			return fmt.Errorf("prune the served rows: %w", err)
		}
		if !moves {
			return nil
		}
		crossed, err = cross(ctx, tx, user, floor, now)
		return err
	})
	if err != nil {
		return err
	}
	if crossed != nil {
		m.notify(ctx, *crossed)
	}
	return nil
}

// nullable is v as a column value: NULL for the zero id.
func nullable(v id.ID) any {
	if v.IsZero() {
		return nil
	}
	return v
}
