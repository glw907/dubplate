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

// maxPhotoWalksARound bounds one round's photo walks, so a long queue
// lets the round end and its errors surface.
const maxPhotoWalksARound = 12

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
// nothing writes a none row. It returns an error only when the albums or
// the plan can't be read, or ctx ends.
func (s *Store) fillCovers(ctx context.Context, staging string, w walker) error {
	releases, unlisted, err := s.coverKeys(ctx)
	if err != nil {
		return err
	}
	albums, err := intake.AcceptedAlbums(ctx, s.h, staging, func(sub id.ID, release string) bool {
		if release != "" {
			return !releases[release]
		}
		return !unlisted[sub]
	})
	if err != nil {
		return err
	}
	for _, a := range albums {
		if a.ReleaseID != "" && releases[a.ReleaseID] {
			continue
		}
		steps, err := w.steps(ctx, kindCover)
		if err != nil {
			return err
		}
		t := target{kind: kindCover, releaseID: a.ReleaseID, barcode: a.Barcode, discogsIDs: a.DiscogsIDs,
			extras: a.Extras, audio: a.Audio}
		res, err := walk(ctx, t, steps, w.log.With("submission", a.Submission.String()))
		if err == nil {
			err = s.writeCover(ctx, a, res.kept)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			// One album's failure leaves its row unwritten for the next
			// round and holds up none of the albums after it.
			w.log.Error("cover fill skipped an album", "submission", a.Submission.String(), "error", err)
			continue
		}
		if a.ReleaseID != "" {
			releases[a.ReleaseID] = true
		}
	}
	return nil
}

// coverKeys reads the key of every cover row: the release ids, and the
// submissions of unlisted albums.
func (s *Store) coverKeys(ctx context.Context) (map[string]bool, map[id.ID]bool, error) {
	type key struct {
		release  sql.NullString
		unlisted *id.ID
	}
	keys, err := store.QueryAll(ctx, s.h, func(rows *sql.Rows) (key, error) {
		var k key
		return k, rows.Scan(&k.release, &k.unlisted)
	}, `SELECT mb_release_id, unlisted_submission_id FROM covers`)
	if err != nil {
		return nil, nil, fmt.Errorf("read cover keys: %w", err)
	}
	releases, unlisted := map[string]bool{}, map[id.ID]bool{}
	for _, k := range keys {
		if k.release.Valid {
			releases[k.release.String] = true
		}
		if k.unlisted != nil {
			unlisted[*k.unlisted] = true
		}
	}
	return releases, unlisted, nil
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
			id.New(), release, unlisted, a.Submission, a.Uploader, p.picture, p.state, p.source, p.credit, p.license,
			p.sourceURL, s.now().UnixMicro()); err != nil {
			return fmt.Errorf("insert cover of %s: %w", a.Submission, err)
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

// fillPhotos walks a photo for up to maxPhotoWalksARound artist rows no
// walk has looked at, oldest row first: a matched artist once its links
// are stored, an unlisted one at once. A walk that keeps nothing leaves
// the row at none. It returns an error when the queue or the plan can't
// be read, a row can't be written, or ctx ends.
func (s *Store) fillPhotos(ctx context.Context, w walker) error {
	type queued struct {
		row   id.ID
		name  string
		links sql.NullString
	}
	queue, err := store.QueryAll(ctx, s.h, func(rows *sql.Rows) (queued, error) {
		var q queued
		return q, rows.Scan(&q.row, &q.name, &q.links)
	}, `SELECT id, name, links FROM artist_photos WHERE state = ? AND (links_at IS NOT NULL OR mb_artist_id IS NULL)
		ORDER BY rowid LIMIT ?`, statePending, maxPhotoWalksARound)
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
		if err := s.writePhoto(ctx, q.row, res.kept); err != nil {
			return err
		}
	}
	return nil
}

// writePhoto sets the pending artist row's picture to k's, or to none
// when k is nil. A row a walk already set is left alone.
func (s *Store) writePhoto(ctx context.Context, row id.ID, k *kept) error {
	return s.writePicture(ctx, k, func(ctx context.Context, tx *store.Tx, p pictureColumns) error {
		if _, err := tx.Exec(ctx, `UPDATE artist_photos SET picture_id = ?, state = ?, source = ?, credit = ?, license = ?,
			source_url = ?, updated_at = ? WHERE id = ? AND state = ?`,
			p.picture, p.state, p.source, p.credit, p.license, p.sourceURL, s.now().UnixMicro(), row, statePending); err != nil {
			return fmt.Errorf("set the photo of artist row %s: %w", row, err)
		}
		return nil
	})
}
