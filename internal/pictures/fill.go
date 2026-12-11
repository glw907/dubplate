package pictures

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/engine/tagio"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/intake"
	"github.com/glw907/dubplate/internal/store"
)

// fillInterval is how often the fill looks for accepted albums with no
// cover row.
const fillInterval = 5 * time.Second

// coverNames are the extra files' names, before the extension, that the
// files source takes as a cover, in Navidrome's order of preference.
var coverNames = []string{"cover", "folder", "front"}

// frontCover is the PICTURE block type of a front cover, the APIC
// enumeration's index 3.
const frontCover = 3

// maxTagBytes bounds the Vorbis comment block the fill reads past on
// its way to a picture: the files already passed intake's caps, and
// this one only keeps a damaged file from costing more.
const maxTagBytes = 16 << 20

// The cover states the fill writes.
const (
	stateFound = "found"
	stateNone  = "none"
)

// sourceFiles names the uploaded files as a cover's source.
const sourceFiles = "files"

// writeWait bounds each cover write's wait for the store's write
// connection.
const writeWait = 10 * time.Second

// RunFill gives each accepted album a cover row and each accepted
// upload's artists their rows and links, at once and then every five
// seconds until ctx ends. staging is intake's staging directory, where
// an accepted album's files stay, and mb is the process's one
// MusicBrainz client, whose background lane the links lookups take. A
// failed round is logged and tried again at the next tick.
//
// Covers and artists fill in separate loops, so a links lookup waiting
// on MusicBrainz never holds up a cover.
func (s *Store) RunFill(ctx context.Context, staging string, mb *musicbrainz.Client, log *slog.Logger) {
	var wg sync.WaitGroup
	wg.Go(func() {
		every(ctx, func() {
			if err := s.fillOnce(ctx, staging, log); err != nil && ctx.Err() == nil {
				log.Error("cover fill failed", "error", err)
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

// fillOnce writes a cover row for each accepted album that has none,
// in the order the albums were accepted, so the first upload of a
// release is the one its row names. It returns an error only when the
// albums can't be read or ctx ends.
func (s *Store) fillOnce(ctx context.Context, staging string, log *slog.Logger) error {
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
		n, err := coverFromFiles(ctx, a, log)
		if err == nil {
			err = s.writeCover(ctx, a, n)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			// One album's failure leaves its row unwritten for the next
			// round and holds up none of the albums after it.
			log.Error("cover fill skipped an album", "submission", a.Submission.String(), "error", err)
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

// coverFromFiles finds a's cover among its own files: the first extra
// named cover, then folder, then front, then the first audio file's
// first front-cover picture. At most four candidates are decoded, and
// one that is no usable image is skipped.
// It returns nil when no candidate is usable, and an error only for a
// failure that ends this round, such as ctx ending or a read that fails.
func coverFromFiles(ctx context.Context, a intake.AcceptedAlbum, log *slog.Logger) (*normalized, error) {
	for _, want := range coverNames {
		for _, extra := range a.Extras {
			base := path.Base(extra.Name)
			if !strings.EqualFold(strings.TrimSuffix(base, path.Ext(base)), want) {
				continue
			}
			data, err := readCapped(extra.Path)
			if err != nil {
				return nil, err
			}
			if n, err := tryNormalize(ctx, data, a.Submission, extra.Name, log); n != nil || err != nil {
				return n, err
			}
			// Only the first file of each name is tried, so an album
			// of many cover files holds the decode slot a bounded time.
			break
		}
	}
	if a.Audio == "" {
		return nil, nil
	}
	c, err := tagio.ParseBounded(a.Audio, tagio.Bounds{TagBytes: maxTagBytes, PictureBytes: maxBytes})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		log.Info("cover fill passed over an audio file", "submission", a.Submission.String(), "error", err)
		return nil, nil
	}
	for _, p := range c.Pictures {
		if p.Type == frontCover {
			return tryNormalize(ctx, p.Data, a.Submission, "embedded front cover", log)
		}
	}
	return nil, nil
}

// tryNormalize normalizes one candidate. A refusal of the image is
// logged and answers nil; only ctx's error is returned.
func tryNormalize(ctx context.Context, data []byte, sub id.ID, what string, log *slog.Logger) (*normalized, error) {
	if data == nil {
		return nil, nil
	}
	n, err := normalize(ctx, data)
	switch {
	case err == nil:
		return &n, nil
	case ctx.Err() != nil:
		return nil, err
	}
	log.Info("cover fill passed over a file", "submission", sub.String(), "file", what, "error", err)
	return nil, nil
}

// readCapped reads at most one byte past maxBytes of the file at path,
// enough for normalize to refuse an oversized one. A file that is gone
// reads as nil.
func readCapped(path string) ([]byte, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open staged file: %w", err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read staged file: %w", err)
	}
	return data, nil
}

// writeCover writes a's cover row: found with n's picture, stored
// first so no row names a missing file, or none when n is nil. A row
// another writer already holds for a's key is left alone.
func (s *Store) writeCover(ctx context.Context, a intake.AcceptedAlbum, n *normalized) error {
	if n != nil {
		if err := s.writeFile(*n); err != nil {
			return err
		}
	}
	var release, unlisted any
	if a.ReleaseID != "" {
		release = a.ReleaseID
	} else {
		unlisted = a.Submission
	}
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return s.h.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
		state, source, picture := stateNone, any(nil), any(nil)
		if n != nil {
			pid, err := s.insertPicture(ctx, tx, *n)
			if err != nil {
				return err
			}
			state, source, picture = stateFound, sourceFiles, pid
		}
		if _, err := tx.Exec(ctx, `INSERT INTO covers (id, mb_release_id, unlisted_submission_id, submission_id, user_id,
			picture_id, state, source, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
			id.New(), release, unlisted, a.Submission, a.Uploader, picture, state, source, s.now().UnixMicro()); err != nil {
			return fmt.Errorf("insert cover of %s: %w", a.Submission, err)
		}
		return nil
	})
}
