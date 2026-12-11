package pictures

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/intake"
	"github.com/glw907/dubplate/internal/store"
)

// statePending is an artist row no walk has looked at yet.
const statePending = "pending"

// fillArtists gives each accepted submission's artists their rows, in
// the order the submissions reached accepted, so each row names the
// first upload to carry its artist (record 0066). It then looks up the
// links of each artist that has none yet, oldest row first.
//
// A submission whose rows fail to write holds every submission after
// it, since a later one written in its place could take its first
// carrier's right; the rows already written still get their links, and
// the round returns the write's error. A MusicBrainz outage holds the links queue where it
// stands and returns the error wrapping [musicbrainz.ErrUnavailable];
// the rows are written either way.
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
func (s *Store) writeArtists(ctx context.Context, sub intake.AcceptedSubmission) error {
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return s.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		now := s.now().UnixMicro()
		if sub.ReleaseID != "" {
			for _, a := range sub.Credited {
				// Various Artists, which a compilation credits, has no photo
				// to find, so it gets no row.
				if a.ID == musicbrainz.VariousArtistsID || a.ID == "" || a.Name == "" {
					continue
				}
				if err := carry(ctx, tx, sub, a.ID, a.Name, now); err != nil {
					return err
				}
			}
			return nil
		}
		for _, name := range sub.Entered {
			if err := carry(ctx, tx, sub, "", name, now); err != nil {
				return err
			}
		}
		return nil
	})
}

// carry writes the row of the artist mbid names, or of the name sub
// entered when mbid is empty, unless a row already holds that key, and
// records that sub carries it.
func carry(ctx context.Context, tx *store.Tx, sub intake.AcceptedSubmission, mbid, name string, now int64) error {
	var key any
	if mbid != "" {
		key = mbid
	}
	if _, err := tx.Exec(ctx, `INSERT INTO artist_photos (id, mb_artist_id, name, submission_id, user_id, state, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		id.New(), key, name, sub.Submission, sub.Uploader, statePending, now); err != nil {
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
	if _, err := tx.Exec(ctx, `INSERT INTO artist_carriers (id, submission_id, artist_photo_id) VALUES (?, ?, ?)
		ON CONFLICT DO NOTHING`, id.New(), sub.Submission, row); err != nil {
		return fmt.Errorf("insert carrier of %s: %w", sub.Submission, err)
	}
	return nil
}

// outageHolds is how many rounds in a row one artist's lookup may hold
// the links queue with an outage before it steps aside.
const outageHolds = 3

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
// the head of the queue, for outageHolds rounds at most.
//
// The order is the rowid's. A restore's VACUUM INTO may renumber
// rowids, which reorders only the lookups still waiting.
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
			// An outage holds the queue, but a row that has held it
			// through outageHolds rounds may be one artist MusicBrainz
			// always fails, so it then waits out a backoff and steps aside.
			wait := time.Duration(0)
			if q.tries+1 >= outageHolds {
				wait = linksBackoff(q.tries)
			}
			if derr := s.deferLinks(ctx, q.row, q.tries, wait); derr != nil {
				return derr
			}
			return fmt.Errorf("look up links of artist %s: %w", q.mbid, err)
		case errors.Is(err, musicbrainz.ErrNotFound):
			log.Info("artist fill stored no links", "artist", q.mbid, "error", err)
			links = nil
		case err != nil:
			log.Warn("artist links lookup failed, kept queued", "artist", q.mbid, "error", err)
			if err := s.deferLinks(ctx, q.row, q.tries, linksBackoff(q.tries)); err != nil {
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
// failed tries times before, and sets it to be tried again after wait.
func (s *Store) deferLinks(ctx context.Context, row id.ID, tries int, wait time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return s.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		now := s.now()
		if _, err := tx.Exec(ctx, `UPDATE artist_photos SET links_tries = ?, links_retry_at = ?, updated_at = ?
			WHERE id = ? AND links_at IS NULL`, tries+1, now.Add(wait).UnixMicro(), now.UnixMicro(), row); err != nil {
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
