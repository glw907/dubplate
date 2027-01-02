package pictures

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/intake"
	"github.com/glw907/dubplate/internal/store"
)

// statePending is an artist row no walk has looked at yet.
const statePending = "pending"

// fillArtists gives each accepted submission's artists their rows, in
// the order the submissions reached accepted, so each row names the
// first upload to carry its artist (record 0066). It then moves the
// artists of each submission whose album was given another release, and
// looks up the links of each artist that has none yet, oldest row first.
//
// A submission whose rows fail to write holds every submission after
// it, since a later one written in its place could take its first
// carrier's right; the rows already written still get their links, and
// the round returns the write's error. A MusicBrainz outage holds the
// links queue where it stands and returns the error wrapping
// [musicbrainz.ErrUnavailable]; the rows are written either way.
func (s *Store) fillArtists(ctx context.Context, mb *musicbrainz.Client, log *slog.Logger) error {
	carried, err := s.carriedSubmissions(ctx)
	if err != nil {
		return err
	}
	subs, err := intake.AcceptedSubmissions(ctx, s.h, func(sub id.ID) bool { return !carried[sub] })
	if err != nil {
		return err
	}
	var held error
	for _, sub := range subs {
		if err := s.writeArtists(ctx, sub); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			held = fmt.Errorf("write the artists of %s: %w", sub.Submission, err)
			break
		}
	}
	if held == nil {
		if held = s.followReleases(ctx); ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return errors.Join(held, s.fillLinks(ctx, mb, log))
}

// carriedSubmissions is every submission that carries an artist row.
func (s *Store) carriedSubmissions(ctx context.Context) (map[id.ID]bool, error) {
	subs, err := store.QueryAll(ctx, s.h, func(rows *sql.Rows) (id.ID, error) {
		var sub id.ID
		return sub, rows.Scan(&sub)
	}, `SELECT DISTINCT submission_id FROM artist_carriers`)
	if err != nil {
		return nil, fmt.Errorf("read carried submissions: %w", err)
	}
	carried := make(map[id.ID]bool, len(subs))
	for _, sub := range subs {
		carried[sub] = true
	}
	return carried, nil
}

// writeArtists writes sub's artist rows and its carrier rows in one
// write. A matched submission's credited artists share one row each by
// MusicBrainz id, so a row another submission wrote first keeps its
// first carrier. An unlisted submission's entered names are keyed by
// the submission, so no other member's upload can share its rows.
//
// The same write drops each of dropped. A caller reads those before the
// write, since only the fill loop writes a carrier.
func (s *Store) writeArtists(ctx context.Context, sub intake.AcceptedSubmission, dropped ...carriedArtist) error {
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return s.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		now := s.now().UnixMicro()
		for _, a := range photographed(sub.Credited) {
			if err := carry(ctx, tx, sub, a.ID, a.Name, now); err != nil {
				return err
			}
		}
		for _, name := range sub.Entered {
			if err := carry(ctx, tx, sub, "", name, now); err != nil {
				return err
			}
		}
		for _, c := range dropped {
			if err := drop(ctx, tx, sub.Submission, c, now); err != nil {
				return err
			}
		}
		return nil
	})
}

// photographed is the credited artists that get a row. Various Artists,
// which a compilation credits, has no photo to find, so it gets none.
func photographed(credited []intake.CreditedArtist) []intake.CreditedArtist {
	return slices.DeleteFunc(slices.Clone(credited), func(a intake.CreditedArtist) bool {
		return a.ID == musicbrainz.VariousArtistsID || a.ID == "" || a.Name == ""
	})
}

// followReleases makes the artists of each submission whose album was
// given another release the ones that release credits. A submission whose
// artists already match isn't written, and a release that credits no
// artist with a row changes nothing. The first write that fails ends the
// walk, for the reason fillArtists gives.
func (s *Store) followReleases(ctx context.Context) error {
	changed, err := intake.ChangedReleases(ctx, s.h)
	if err != nil {
		return err
	}
	for _, sub := range changed {
		credited := photographed(sub.Credited)
		if len(credited) == 0 {
			continue
		}
		carried, err := s.carriedArtists(ctx, sub.Submission)
		if err != nil {
			return err
		}
		missing := slices.ContainsFunc(credited, func(a intake.CreditedArtist) bool {
			return !slices.ContainsFunc(carried, func(c carriedArtist) bool { return c.mbid == a.ID })
		})
		dropped := slices.DeleteFunc(carried, func(c carriedArtist) bool {
			return slices.ContainsFunc(credited, func(a intake.CreditedArtist) bool { return a.ID == c.mbid })
		})
		if !missing && len(dropped) == 0 {
			continue
		}
		for i, c := range dropped {
			if !c.first {
				continue
			}
			if dropped[i].next, err = s.nextCarrier(ctx, c.row, sub.Submission); err != nil {
				return err
			}
		}
		if err := s.writeArtists(ctx, sub, dropped...); err != nil {
			return fmt.Errorf("move the artists of %s: %w", sub.Submission, err)
		}
	}
	return nil
}

// A carriedArtist is one artist row a submission carries.
type carriedArtist struct {
	row id.ID
	// mbid is empty for an artist the member typed in.
	mbid string
	// first is whether the row names this submission as its first carrier.
	first bool
	// next takes the row when the submission drops the artist, and is nil
	// for a row that stays where it is.
	next *intake.AcceptedSubmission
}

// carriedArtists is each artist row sub carries.
func (s *Store) carriedArtists(ctx context.Context, sub id.ID) ([]carriedArtist, error) {
	carried, err := store.QueryAll(ctx, s.h, func(rows *sql.Rows) (carriedArtist, error) {
		var c carriedArtist
		return c, rows.Scan(&c.row, &c.mbid, &c.first)
	}, `SELECT r.id, coalesce(r.mb_artist_id, ''), r.submission_id = c.submission_id
		FROM artist_carriers c JOIN artist_photos r ON r.id = c.artist_photo_id WHERE c.submission_id = ?`, sub)
	if err != nil {
		return nil, fmt.Errorf("read the artists of %s: %w", sub, err)
	}
	return carried, nil
}

// nextCarrier is the earliest accepted submission but from that carries
// the artist row names, or nil when none does.
func (s *Store) nextCarrier(ctx context.Context, row, from id.ID) (*intake.AcceptedSubmission, error) {
	left, err := store.QueryAll(ctx, s.h, func(rows *sql.Rows) (id.ID, error) {
		var sub id.ID
		return sub, rows.Scan(&sub)
	}, `SELECT submission_id FROM artist_carriers WHERE artist_photo_id = ? AND submission_id <> ?`, row, from)
	if err != nil {
		return nil, fmt.Errorf("read the carriers of artist %s: %w", row, err)
	}
	if len(left) == 0 {
		return nil, nil
	}
	subs, err := intake.AcceptedSubmissions(ctx, s.h, func(sub id.ID) bool { return slices.Contains(left, sub) })
	if err != nil || len(subs) == 0 {
		return nil, err
	}
	return &subs[0], nil
}

// drop deletes sub's carrier of the artist c and passes the artist's row
// to c.next. The row and its photo stay with or without a carrier left.
func drop(ctx context.Context, tx *store.Tx, sub id.ID, c carriedArtist, now int64) error {
	if _, err := tx.Exec(ctx, `DELETE FROM artist_carriers WHERE submission_id = ? AND artist_photo_id = ?`, sub, c.row); err != nil {
		return fmt.Errorf("delete carrier of %s: %w", sub, err)
	}
	if c.next == nil {
		return nil
	}
	return handOn(ctx, tx, c.row, *c.next, now)
}

// handOn makes sub the first carrier of the artist row. Its member may
// then change the photo, and its cover stands in for one (record 0066).
func handOn(ctx context.Context, tx *store.Tx, row id.ID, sub intake.AcceptedSubmission, now int64) error {
	if _, err := tx.Exec(ctx, `UPDATE artist_photos SET submission_id = ?, user_id = ?, updated_at = ? WHERE id = ?`,
		sub.Submission, bringer(sub.Uploader), now, row); err != nil {
		return fmt.Errorf("hand on artist %s: %w", row, err)
	}
	return nil
}

// bringer is the user_id a picture row stores for an upload by u. A
// folder-admit run's upload reads as the zero id, and its row stores
// NULL: no member brought it in, so only an admin changes it (record
// 0074).
func bringer(u identity.UserID) any {
	if u.IsZero() {
		return nil
	}
	return u
}

// carry writes the row of the artist mbid names, or of the name sub
// entered when mbid is empty, unless a row already holds that key, and
// records that sub carries it. A row whose first carrier has dropped it
// passes to sub. drop found no accepted upload to take such a row, so a
// carrier still on it is a rejected upload's.
func carry(ctx context.Context, tx *store.Tx, sub intake.AcceptedSubmission, mbid, name string, now int64) error {
	var key any
	if mbid != "" {
		key = mbid
	}
	if _, err := tx.Exec(ctx, `INSERT INTO artist_photos (id, mb_artist_id, name, submission_id, user_id, state, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		id.New(), key, name, sub.Submission, bringer(sub.Uploader), statePending, now); err != nil {
		return fmt.Errorf("insert an artist of %s: %w", sub.Submission, err)
	}
	var row id.ID
	var err error
	if mbid != "" {
		err = tx.QueryRow(ctx, `SELECT id FROM artist_photos WHERE mb_artist_id = ?`, mbid).Scan(&row)
	} else {
		err = tx.QueryRow(ctx, `SELECT id FROM artist_photos WHERE mb_artist_id IS NULL AND submission_id = ? AND name = ?`,
			sub.Submission, name).Scan(&row)
	}
	if err != nil {
		return fmt.Errorf("read an artist row of %s: %w", sub.Submission, err)
	}
	var held bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM artist_photos r JOIN artist_carriers c
		ON c.artist_photo_id = r.id AND c.submission_id = r.submission_id WHERE r.id = ?)`, row).Scan(&held); err != nil {
		return fmt.Errorf("read the first carrier of artist %s: %w", row, err)
	}
	if !held {
		if err := handOn(ctx, tx, row, sub, now); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO artist_carriers (id, submission_id, artist_photo_id) VALUES (?, ?, ?)
		ON CONFLICT DO NOTHING`, id.New(), sub.Submission, row); err != nil {
		return fmt.Errorf("insert carrier of %s: %w", sub.Submission, err)
	}
	return nil
}

// maxLookupsARound bounds one round's links lookups, so a long queue
// holds the next round's rows for a minute at most, at the background
// lane's share of one request a second.
const maxLookupsARound = 12

// fillLinks looks up the links of up to maxLookupsARound artist rows
// that have none, in the order the rows were written. A lookup
// MusicBrainz answers stores what it found, and a 404 stores an empty
// list, so the queue moves on. Any other failure of one lookup, such as
// a 403 or a body that is no artist, leaves that row queued behind a
// backoff, linksBackoff, and goes on to the next row; no row is given
// up. An outage, or ctx ending, returns at once and leaves the row at
// the head of the queue.
//
// The order is the rowid's. A snapshot's VACUUM INTO may renumber
// rowids, which reorders only the lookups still waiting in a store
// restored from it.
func (s *Store) fillLinks(ctx context.Context, mb *musicbrainz.Client, log *slog.Logger) error {
	type queued struct {
		row   id.ID
		mbid  string
		tries int
	}
	queue, err := store.QueryAll(ctx, s.h, func(rows *sql.Rows) (queued, error) {
		var q queued
		return q, rows.Scan(&q.row, &q.mbid, &q.tries)
	}, `SELECT id, mb_artist_id, links_tries FROM artist_photos WHERE mb_artist_id IS NOT NULL AND links_at IS NULL
		AND (links_retry_at IS NULL OR links_retry_at <= ?) ORDER BY rowid LIMIT ?`,
		s.now().UnixMicro(), maxLookupsARound)
	if err != nil {
		return fmt.Errorf("read the links queue: %w", err)
	}
	for _, q := range queue {
		links, err := mb.ArtistLinks(ctx, q.mbid)
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case errors.Is(err, musicbrainz.ErrUnavailable):
			return fmt.Errorf("look up links of artist %s: %w", q.mbid, err)
		case errors.Is(err, musicbrainz.ErrNotFound):
			log.Info("artist fill stored no links", "artist", q.mbid, "error", err)
			links = nil
		case err != nil:
			log.Warn("artist links lookup failed, kept queued", "artist", q.mbid, "error", err)
			if err := s.deferLinks(ctx, q.row, q.tries); err != nil {
				return err
			}
			continue
		}
		if err := s.writeLinks(ctx, q.row, links); err != nil {
			return err
		}
	}
	return nil
}

// linksBackoff is how long a row waits after its tries-th failed
// lookup short of an outage, counting from zero: fillInterval, doubling
// each time, up to an hour.
func linksBackoff(tries int) time.Duration {
	if tries >= 10 {
		return time.Hour
	}
	return min(fillInterval<<tries, time.Hour)
}

// deferLinks records a failed lookup of the artist row, which had
// failed tries times before, and sets when it may be tried again.
func (s *Store) deferLinks(ctx context.Context, row id.ID, tries int) error {
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return s.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		now := s.now()
		if _, err := tx.Exec(ctx, `UPDATE artist_photos SET links_tries = ?, links_retry_at = ?, updated_at = ?
			WHERE id = ? AND links_at IS NULL`, tries+1, now.Add(linksBackoff(tries)).UnixMicro(), now.UnixMicro(), row); err != nil {
			return fmt.Errorf("defer artist links: %w", err)
		}
		return nil
	})
}

// writeLinks stores links on the artist row, once.
func (s *Store) writeLinks(ctx context.Context, row id.ID, links []musicbrainz.ArtistLink) error {
	if links == nil {
		links = []musicbrainz.ArtistLink{}
	}
	encoded, err := json.Marshal(links)
	if err != nil {
		return fmt.Errorf("encode artist links: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return s.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		now := s.now().UnixMicro()
		if _, err := tx.Exec(ctx, `UPDATE artist_photos SET links = ?, links_at = ?, updated_at = ?
			WHERE id = ? AND links_at IS NULL`, string(encoded), now, now, row); err != nil {
			return fmt.Errorf("store artist links: %w", err)
		}
		return nil
	})
}
