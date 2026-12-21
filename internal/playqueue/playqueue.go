package playqueue

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// writeWait bounds each write, the wait for the store's one writer
// included.
const writeWait = 10 * time.Second

// maxClient bounds the name of the app that saved a queue, in runes: a
// longer one is cut.
const maxClient = 64

// Config is what [New] builds a [Service] from. Both fields must be set.
type Config struct {
	Store *store.Handle
	Now   func() time.Time
}

// A Service keeps each member's one saved play queue. Every method reads
// or writes the queue of the member it is given and no other's. The
// caller checks the member can see each track before a save, and
// filters the tracks a read returns through the catalog's reads. It is
// safe for concurrent use.
type Service struct {
	cfg Config
}

// New returns the service over cfg's store.
func New(cfg Config) *Service {
	return &Service{cfg: cfg}
}

// A Queue is a member's saved play queue.
type Queue struct {
	// Tracks are the queue's songs in order; one song may appear more
	// than once.
	Tracks []id.ID
	// Current is the index in Tracks of the song playing, or -1 when
	// there is none: nothing is saved, or the song it named is gone.
	Current int
	// Position is how far into the current song playback is, in
	// milliseconds.
	Position int64
	// Changed is when the queue was saved, the zero time when nothing
	// is saved, and ChangedBy the name of the app that saved it.
	Changed   time.Time
	ChangedBy string
}

// Save replaces member's saved queue with tracks, playing the one at
// index current, position milliseconds in, saved by the app client
// names. current must index tracks, and position be zero or more.
func (s *Service) Save(ctx context.Context, member identity.UserID, tracks []id.ID, current int, position int64, client string) error {
	now := s.cfg.Now().UnixMicro()
	err := s.write(ctx, func(ctx context.Context, tx *store.Tx) error {
		if err := deleteQueue(ctx, tx, member); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO play_queues (user_id, current, position_ms, changed_at, changed_by)
			VALUES (?, ?, ?, ?, ?)`, member, current, position, now, cleanClient(client)); err != nil {
			return err
		}
		for i, t := range tracks {
			if _, err := tx.Exec(ctx, `INSERT INTO play_queue_entries (id, user_id, position, track_id) VALUES (?, ?, ?, ?)`,
				id.New(), member, i, t); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("save a queue of %d tracks: %w", len(tracks), err)
	}
	return nil
}

// Clear removes member's saved queue, if there is one.
func (s *Service) Clear(ctx context.Context, member identity.UserID) error {
	if err := s.write(ctx, func(ctx context.Context, tx *store.Tx) error { return deleteQueue(ctx, tx, member) }); err != nil {
		return fmt.Errorf("clear the queue: %w", err)
	}
	return nil
}

// deleteQueue deletes member's queue row; its entries go with it, by the
// entries' ON DELETE CASCADE.
func deleteQueue(ctx context.Context, tx *store.Tx, member identity.UserID) error {
	_, err := tx.Exec(ctx, `DELETE FROM play_queues WHERE user_id = ?`, member)
	return err
}

// Get returns member's saved queue, or a Queue with no tracks, a
// Current of -1, and the zero Changed when nothing is saved. A track
// the catalog has since deleted is gone from Tracks.
func (s *Service) Get(ctx context.Context, member identity.UserID) (Queue, error) {
	// One statement reads the queue and its entries, so a save that
	// lands between two reads cannot mix two queues.
	type row struct {
		current   sql.NullInt64
		position  int64
		changed   int64
		changedBy string
		entry     sql.NullInt64
		track     sql.Null[id.ID]
	}
	rows, err := store.QueryAll(ctx, s.cfg.Store, func(rows *sql.Rows) (row, error) {
		var r row
		return r, rows.Scan(&r.current, &r.position, &r.changed, &r.changedBy, &r.entry, &r.track)
	}, `SELECT q.current, q.position_ms, q.changed_at, q.changed_by, e.position, e.track_id
		FROM play_queues q LEFT JOIN play_queue_entries e ON e.user_id = q.user_id
		WHERE q.user_id = ? ORDER BY e.position`, member)
	if err != nil {
		return Queue{}, fmt.Errorf("read the queue: %w", err)
	}
	q := Queue{Current: -1}
	if len(rows) == 0 {
		return q, nil
	}
	first := rows[0]
	q.Position, q.Changed, q.ChangedBy = first.position, store.TimeFromMicros(first.changed), first.changedBy
	for _, r := range rows {
		if !r.track.Valid {
			continue
		}
		if r.current.Valid && r.entry.Int64 == r.current.Int64 {
			q.Current = len(q.Tracks)
		}
		q.Tracks = append(q.Tracks, r.track.V)
	}
	return q, nil
}

// write runs fn in one write transaction, bounded by writeWait.
func (s *Service) write(ctx context.Context, fn func(ctx context.Context, tx *store.Tx) error) error {
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return s.cfg.Store.Update(ctx, fn)
}

// cleanClient is an app's name as a queue keeps it: valid UTF-8,
// trimmed, with no control or bidirectional formatting character, cut
// to maxClient runes. A page may one day show it.
func cleanClient(s string) string {
	kept := []rune(strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))))
	return string(kept[:min(len(kept), maxClient)])
}
