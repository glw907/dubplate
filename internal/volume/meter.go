// Package volume meters the audio the server sends: one served row for
// each answer, kept 8 days, and a notice to the admins when a member's
// distinct tracks in 24 hours pass the notice line (record 0087).
package volume

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// window is how far back the meter's totals reach.
const window = 24 * time.Hour

// retention is how long a served row is kept: the 24-hour window, and
// the week the admin's stream total covers, with a day to spare.
const retention = 8 * 24 * time.Hour

// pruneInterval is how often the rows past retention are removed: at
// most once an hour, on the write of an answer.
const pruneInterval = time.Hour

// countWait bounds the write that records an answer and the notice
// that may follow it.
const countWait = 10 * time.Second

// Config is what [New] builds a [Meter] from. Every field must be set.
type Config struct {
	Store *store.Handle
	// Floor reads [NoticeFloorSetting] in force.
	Floor func(context.Context) (int, error)
	// Send mails one message.
	Send   func(ctx context.Context, to, subject, body string) error
	Now    func() time.Time
	Logger *slog.Logger
}

// A Meter writes a served row for each answer it counts. It is safe for
// concurrent use.
type Meter struct {
	cfg Config

	mu         sync.Mutex
	prunedLast time.Time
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
// ends.
func (m *Meter) Count(w http.ResponseWriter, r *http.Request, s Source) *Counted {
	return &Counted{ResponseWriter: w, m: m, r: r, s: s}
}

// Counted is a response writer that counts the body bytes written
// through it.
type Counted struct {
	http.ResponseWriter
	m      *Meter
	r      *http.Request
	s      Source
	status int
	bytes  int64
}

// WriteHeader records code and passes it on.
func (c *Counted) WriteHeader(code int) {
	if c.status == 0 {
		c.status = code
	}
	c.ResponseWriter.WriteHeader(code)
}

// Write counts the bytes the client took.
func (c *Counted) Write(b []byte) (int, error) {
	if c.status == 0 {
		c.status = http.StatusOK
	}
	n, err := c.ResponseWriter.Write(b)
	c.bytes += int64(n)
	return n, err
}

// Unwrap returns the writer c wraps, so an [http.ResponseController]
// reaches the connection beneath it.
func (c *Counted) Unwrap() http.ResponseWriter { return c.ResponseWriter }

// Done writes the answer's served row. The row names the track or
// album only when the answer sent bytes from the file's first byte: a
// range that starts later adds bytes and no track. The request's
// context may already be cancelled by a client that hung up, so the
// write runs on a context of its own. A failure is logged; the answer
// has already gone.
func (c *Counted) Done() {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.r.Context()), countWait)
	defer cancel()
	s := c.s
	if c.bytes == 0 || !fromStart(c.status, c.r.Header.Get("Range")) {
		s.Track, s.Album = id.ID{}, id.ID{}
	}
	if err := c.m.served(ctx, s, c.bytes); err != nil {
		c.m.cfg.Logger.Error("volume: count an answer", "app_password", s.AppPassword.String(), "error", err)
	}
}

// fromStart reports whether an answer of status, to a request with the
// Range header ranges, began at the file's first byte. A 206 serves the
// ranges in the order the request lists them, so its first byte is the
// first range's start.
func fromStart(status int, ranges string) bool {
	switch status {
	case http.StatusOK:
		return true
	case http.StatusPartialContent:
		first, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(ranges), "bytes="), ",")
		start, _, ok := strings.Cut(strings.TrimSpace(first), "-")
		return ok && strings.TrimLeft(start, "0") == "" && start != ""
	}
	return false
}

// errUnknownAppPassword is an answer counted against an app password the
// store does not hold.
var errUnknownAppPassword = errors.New("no such app password")

// served writes one served row for an answer that sent n bytes of s,
// counted against the member who holds s's app password, prunes the
// rows past retention when it is time, and tells the admins when the
// answer carried the member past the notice line.
func (m *Meter) served(ctx context.Context, s Source, n int64) error {
	floor, err := m.cfg.Floor(ctx)
	if err != nil {
		return fmt.Errorf("read the notice floor: %w", err)
	}
	now := m.cfg.Now()
	prune := m.pruneDue(now)
	var crossed *crossing
	err = m.cfg.Store.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		res, err := tx.Exec(ctx, `INSERT INTO served (id, user_id, credential_id, track_id, album_id, bytes, served_at)
			SELECT ?, user_id, id, ?, ?, ?, ? FROM app_passwords WHERE id = ?`,
			id.New(), nullable(s.Track), nullable(s.Album), n, now.UnixMicro(), s.AppPassword)
		if err != nil {
			return fmt.Errorf("write the served row: %w", err)
		}
		if ok, err := store.Affected(res); err != nil {
			return err
		} else if !ok {
			return errUnknownAppPassword
		}
		if prune {
			if _, err := tx.Exec(ctx, `DELETE FROM served WHERE served_at < ?`, now.Add(-retention).UnixMicro()); err != nil {
				return fmt.Errorf("prune the served rows: %w", err)
			}
		}
		crossed, err = cross(ctx, tx, s.AppPassword, floor, now)
		return err
	})
	if err != nil {
		return err
	}
	if prune {
		m.pruned(now)
	}
	if crossed != nil {
		m.notify(ctx, *crossed)
	}
	return nil
}

// pruneDue reports whether the rows past retention are due a removal
// at now.
func (m *Meter) pruneDue(now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.prunedLast.IsZero() || now.Sub(m.prunedLast) >= pruneInterval
}

// pruned records a removal committed at now.
func (m *Meter) pruned(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.prunedLast = now
}

// nullable is v as a column value: NULL for the zero id.
func nullable(v id.ID) any {
	if v == (id.ID{}) {
		return nil
	}
	return v
}
