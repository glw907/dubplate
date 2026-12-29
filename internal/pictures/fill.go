package pictures

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/intake"
	"github.com/glw907/dubplate/internal/store"
)

// fillInterval is how often the fill looks for accepted albums with no
// cover row.
const fillInterval = 5 * time.Second

// The picture states the fill writes.
const (
	stateFound = "found"
	stateNone  = "none"
)

// writeWait bounds each picture write's wait for the store's write
// connection.
const writeWait = 10 * time.Second

// maxPhotoWalksARound bounds one round's photo walks, and
// maxCoverWalksAgainARound the cover rows one round walks again, so a
// long queue or a new plan's backfill lets the round end and its errors
// surface.
const (
	maxPhotoWalksARound      = 12
	maxCoverWalksAgainARound = 12
)

// RunFill gives each accepted album a cover row and each accepted
// upload's artists their rows, links, and photos, at once and then every
// five seconds until ctx ends. staging is intake's staging directory,
// where an accepted album's files stay, and mb is the process's one
// MusicBrainz client, whose background lane the links lookups take. Each
// cover and photo comes from a walk of the sources an admin turned on,
// in the admin's order (record 0069). A failed round is logged and tried
// again at the next tick.
//
// Covers, artists, and photos fill in separate loops, so a links lookup
// waiting on MusicBrainz never holds up a cover, and a photo waits only
// for its own artist's links.
func (s *Store) RunFill(ctx context.Context, staging string, mb *musicbrainz.Client, log *slog.Logger) {
	var wg sync.WaitGroup
	wg.Go(func() {
		every(ctx, func() {
			if err := s.fillOnce(ctx, staging, log); err != nil && ctx.Err() == nil {
				log.Error("cover fill failed", "error", err)
			}
		})
	})
	photos := s.newWalker(log)
	wg.Go(func() {
		every(ctx, func() {
			if err := s.fillPhotos(ctx, photos); err != nil && ctx.Err() == nil {
				log.Error("photo fill failed", "error", err)
			}
		})
	})
	wg.Go(func() {
		every(ctx, func() {
			if err := s.fillArtists(ctx, mb, log); err != nil && ctx.Err() == nil {
				log.Error("artist fill held", "error", err)
			}
		})
	})
	wg.Wait()
}

// every runs round at once and then at each fillInterval tick, until
// ctx ends.
func every(ctx context.Context, round func()) {
	ticker := time.NewTicker(fillInterval)
	defer ticker.Stop()
	for {
		round()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// fillOnce runs one round of the cover fill.
func (s *Store) fillOnce(ctx context.Context, staging string, log *slog.Logger) error {
	return s.fillCovers(ctx, staging, s.newWalker(log))
}

// fillCovers walks a cover for each accepted album that has no cover row
// and writes the row, in the order the albums were accepted, so the
// first upload of a release is the one its row names. A walk that keeps
// nothing writes a none row. After those it walks again up to
// maxCoverWalksAgainARound none rows whose try has come due or whose
// plan differs from the one in force, through the first accepted upload
// of each key. It returns an error only when
// the albums, the rows, or the plan can't be read, or ctx ends.
func (s *Store) fillCovers(ctx context.Context, staging string, w walker) error {
	plan, err := w.plan.digest(ctx)
	if err != nil {
		return err
	}
	rows, err := s.coverRows(ctx, plan)
	if err != nil {
		return err
	}
	owed := func(sub id.ID, release string) bool {
		r, ok := rows.of(release, sub)
		return !ok || r.again
	}
	albums, err := intake.AcceptedAlbums(ctx, s.h, staging, owed)
	if err != nil {
		return err
	}
	changed, err := intake.ReleaseRepairAlbums(ctx, s.h, staging, owed)
	if err != nil {
		return err
	}
	albums = append(albums, changed...)
	for _, a := range coverQueue(albums, rows) {
		row, _ := rows.of(a.ReleaseID, a.Submission)
		steps, err := w.steps(ctx, kindCover)
		if err != nil {
			return err
		}
		t := target{kind: kindCover, releaseID: a.ReleaseID, barcode: a.Barcode, discogsIDs: a.DiscogsIDs,
			extras: a.Extras, audio: a.Audio}
		res, err := walk(ctx, t, steps, w.log.With("submission", a.Submission.String()))
		if err == nil {
			rec := s.record(res, row.prior, plan)
			if row.again {
				key, v := coverKey(a)
				err = s.updatePicture(ctx, `UPDATE covers`+pictureUpdate+key+` = ? AND state = ?`, v, stateNone, res.kept, rec)
			} else if err = s.writeCover(ctx, a, res.kept); err == nil {
				err = s.recordCover(ctx, a, res.kept, rec)
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			// One album's failure leaves its row unwritten for the next
			// round and holds up none of the albums after it.
			w.log.Error("cover fill skipped an album", "submission", a.Submission.String(), "error", err)
		}
	}
	return nil
}

// coverQueue orders one round's cover walks: each album whose key has
// no row, then up to maxCoverWalksAgainARound albums whose row is walked
// again, each in accepted order and each key once, so the first
// accepted upload of a release is the one walked.
func coverQueue(albums []intake.AcceptedAlbum, rows coverRows) []intake.AcceptedAlbum {
	var fresh, again []intake.AcceptedAlbum
	seen := map[string]bool{}
	for _, a := range albums {
		if a.ReleaseID != "" {
			if seen[a.ReleaseID] {
				continue
			}
			seen[a.ReleaseID] = true
		}
		if _, ok := rows.of(a.ReleaseID, a.Submission); !ok {
			fresh = append(fresh, a)
		} else if len(again) < maxCoverWalksAgainARound {
			again = append(again, a)
		}
	}
	return append(fresh, again...)
}

// A coverWalk is what the fill needs of a cover row: whether to walk it
// again, as a none row whose try has come due or whose last walk ran
// under another plan, and the failed walks it carries into that walk.
type coverWalk struct {
	again bool
	prior int
}

// coverRows holds the cover rows by key: by release id, and by the
// submission of an unlisted album.
type coverRows struct {
	releases map[string]coverWalk
	unlisted map[id.ID]coverWalk
}

// of returns the row of an album's key, its release id or, when that is
// empty, its submission, and reports whether the row exists.
func (c coverRows) of(release string, sub id.ID) (coverWalk, bool) {
	if release != "" {
		r, ok := c.releases[release]
		return r, ok
	}
	r, ok := c.unlisted[sub]
	return r, ok
}

// coverRows reads every cover row's key and whether a walk under plan
// takes it again.
func (s *Store) coverRows(ctx context.Context, plan string) (coverRows, error) {
	type row struct {
		release  sql.NullString
		unlisted *id.ID
		state    string
		tries    int
		next     sql.NullInt64
		walked   *string
	}
	rows, err := store.QueryAll(ctx, s.h, func(rows *sql.Rows) (row, error) {
		var r row
		return r, rows.Scan(&r.release, &r.unlisted, &r.state, &r.tries, &r.next, &r.walked)
	}, `SELECT mb_release_id, unlisted_submission_id, state, tries, next_try_at, walked_plan FROM covers`)
	if err != nil {
		return coverRows{}, fmt.Errorf("read the cover rows: %w", err)
	}
	now := s.now().UnixMicro()
	c := coverRows{releases: map[string]coverWalk{}, unlisted: map[id.ID]coverWalk{}}
	for _, r := range rows {
		cr := coverWalk{
			again: r.state == stateNone && ((r.next.Valid && r.next.Int64 <= now) || r.walked == nil || *r.walked != plan),
			prior: priorTries(r.tries, r.walked, plan),
		}
		if r.release.Valid {
			c.releases[r.release.String] = cr
		}
		if r.unlisted != nil {
			c.unlisted[*r.unlisted] = cr
		}
	}
	return c, nil
}

// writeCover writes a's cover row: found with k's picture and its
// source's credit, license, and page, or none when k is nil. A row
// another writer already holds for a's key is left alone.
func (s *Store) writeCover(ctx context.Context, a intake.AcceptedAlbum, k *kept) error {
	var release, unlisted any
	if a.ReleaseID != "" {
		release = a.ReleaseID
	} else {
		unlisted = a.Submission
	}
	return s.writePicture(ctx, k, func(ctx context.Context, tx *store.Tx, p pictureColumns) error {
		if _, err := tx.Exec(ctx, `INSERT INTO covers (id, mb_release_id, unlisted_submission_id, submission_id, user_id,
			picture_id, state, source, credit, license, source_url, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT DO NOTHING`,
			id.New(), release, unlisted, a.Submission, bringer(a.Uploader), p.picture, p.state, p.source, p.credit, p.license,
			p.sourceURL, s.now().UnixMicro()); err != nil {
			return fmt.Errorf("insert cover of %s: %w", a.Submission, err)
		}
		return nil
	})
}

// recordCover writes rec's retry columns on the cover row of a's key
// that writeCover just wrote from k, while it still holds the state k
// gave it. It is a write of its own, after the row's, and a row it
// never reaches keeps no plan, so the next round walks it again.
func (s *Store) recordCover(ctx context.Context, a intake.AcceptedAlbum, k *kept, rec walkRecord) error {
	key, v := coverKey(a)
	state := stateNone
	if k != nil {
		state = stateFound
	}
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return s.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE covers SET tries = ?, next_try_at = ?, walked_plan = ? WHERE `+key+` = ? AND state = ?`,
			rec.tries, rec.next, rec.plan, v, state); err != nil {
			return fmt.Errorf("record the walk of the cover of %s: %w", a.Submission, err)
		}
		return nil
	})
}

// coverKey returns the column that keys a's cover row and its value:
// the release id of a matched album, the submission of an unlisted one.
func coverKey(a intake.AcceptedAlbum) (string, any) {
	if a.ReleaseID != "" {
		return "mb_release_id", a.ReleaseID
	}
	return "unlisted_submission_id", a.Submission
}

// pictureUpdate is the body of the statement that sets a walked row's
// picture and walk record, between its table and its key column.
const pictureUpdate = ` SET picture_id = ?, state = ?, source = ?, credit = ?, license = ?, source_url = ?,
	tries = ?, next_try_at = ?, walked_plan = ?, updated_at = ? WHERE `

// updatePicture runs update, a pictureUpdate statement keyed by v and
// guarded on was, the state the walk read, to set the row's picture to
// k's, or to none when k is nil, with rec's walk record. A row another
// writer set in the meantime, as a member's upload does, is left alone.
func (s *Store) updatePicture(ctx context.Context, update string, v any, was string, k *kept, rec walkRecord) error {
	return s.writePicture(ctx, k, func(ctx context.Context, tx *store.Tx, p pictureColumns) error {
		if _, err := tx.Exec(ctx, update, p.picture, p.state, p.source, p.credit, p.license, p.sourceURL,
			rec.tries, rec.next, rec.plan, s.now().UnixMicro(), v, was); err != nil {
			return fmt.Errorf("set a walked picture: %w", err)
		}
		return nil
	})
}

// pictureColumns are the picture columns covers and artist_photos
// share, as one walk's outcome sets them.
type pictureColumns struct {
	picture, source, credit, license, sourceURL any
	state                                       string
}

// writePicture stores k's file, when k is not nil, first so no row
// names a missing file, then runs write with the columns that name it,
// in one store write.
func (s *Store) writePicture(ctx context.Context, k *kept, write func(context.Context, *store.Tx, pictureColumns) error) error {
	if k != nil {
		if err := s.writeFile(k.pic); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return s.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		p, err := s.pictureColumns(ctx, tx, k)
		if err != nil {
			return err
		}
		return write(ctx, tx, p)
	})
}

// pictureColumns inserts k's picture row, when k is not nil, and returns
// the columns that name it: found with k's source and its credit,
// license, and page, each NULL when empty; or none.
func (s *Store) pictureColumns(ctx context.Context, tx *store.Tx, k *kept) (pictureColumns, error) {
	if k == nil {
		return pictureColumns{state: stateNone}, nil
	}
	pid, err := s.insertPicture(ctx, tx, k.pic)
	if err != nil {
		return pictureColumns{}, err
	}
	return pictureColumns{
		picture: pid, state: stateFound, source: k.source,
		credit: nullIfEmpty(k.cand.credit), license: nullIfEmpty(k.cand.license), sourceURL: nullIfEmpty(k.cand.sourceURL),
	}, nil
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// fillPhotos walks a photo for up to maxPhotoWalksARound artist rows,
// oldest row first: each no walk has looked at, a matched artist once
// its links are stored and an unlisted one at once, and each none row
// whose try has come due or whose plan differs from the one in force. A
// walk that keeps nothing leaves the row at none. It returns an error
// when the queue or the plan can't be read, a row can't be written, or
// ctx ends.
func (s *Store) fillPhotos(ctx context.Context, w walker) error {
	plan, err := w.plan.digest(ctx)
	if err != nil {
		return err
	}
	type queued struct {
		row    id.ID
		name   string
		links  sql.NullString
		state  string
		tries  int
		walked *string
	}
	queue, err := store.QueryAll(ctx, s.h, func(rows *sql.Rows) (queued, error) {
		var q queued
		return q, rows.Scan(&q.row, &q.name, &q.links, &q.state, &q.tries, &q.walked)
	}, `SELECT id, name, links, state, tries, walked_plan FROM artist_photos
		WHERE (state = ? AND (links_at IS NOT NULL OR mb_artist_id IS NULL))
			OR (state = ? AND (next_try_at <= ? OR walked_plan IS NOT ?))
		ORDER BY rowid LIMIT ?`, statePending, stateNone, s.now().UnixMicro(), plan, maxPhotoWalksARound)
	if err != nil {
		return fmt.Errorf("read the photo queue: %w", err)
	}
	for _, q := range queue {
		t := target{kind: kindPhoto, name: q.name}
		// A row whose links don't decode walks with none, so it ends at
		// none rather than holding the queue behind it.
		if q.links.Valid && json.Unmarshal([]byte(q.links.String), &t.links) != nil {
			w.log.Warn("photo fill read no links from an artist row", "artist_row", q.row.String())
			t.links = nil
		}
		steps, err := w.steps(ctx, kindPhoto)
		if err != nil {
			return err
		}
		res, err := walk(ctx, t, steps, w.log.With("artist_row", q.row.String()))
		if err != nil {
			return err
		}
		rec := s.record(res, priorTries(q.tries, q.walked, plan), plan)
		if err := s.updatePicture(ctx, `UPDATE artist_photos`+pictureUpdate+`id = ? AND state = ?`, q.row, q.state, res.kept, rec); err != nil {
			return err
		}
	}
	return nil
}
