package copies

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/glw907/dubplate/internal/atomicfile"
	"github.com/glw907/dubplate/internal/store"
)

const (
	// sweepInterval is how long the encoder waits between sweeps.
	sweepInterval = 5 * time.Minute
	// failedMarker is the file a failed encode leaves in its track's
	// directory, holding ffmpeg's error, for the doctor row to count.
	failedMarker = "failed"
)

// An Encoder makes the copies every committed track lacks, one ffmpeg
// run at a time.
type Encoder struct {
	dir         string
	program     string
	h           *store.Handle
	libraryRoot string
	logger      *slog.Logger
	// failed holds the audio keys, in hex, whose encode failed since
	// start. The sweep passes over each until the next start.
	failed map[string]bool
	// done holds the audio keys, in hex, seen complete since start, so
	// a later sweep stats only the tracks admitted since.
	done map[string]bool
	// missing holds, by audio key in hex, the path a track's file was not
	// at when its encode last failed. A second miss at that path fails
	// the track.
	missing map[string]string
	// maxCopyBytes is the size at which a copy fails its encode.
	maxCopyBytes int64
	// readSpace reads the space of the file system holding a directory.
	readSpace func(dir string) (space, error)
	// readPath reads where the library lists a track now, "" for a track
	// it no longer lists.
	readPath func(ctx context.Context, t track) (string, error)
	// held is whether the last reading stopped a sweep, so a volume that
	// stays full is logged once and not at every sweep.
	held bool
}

// EncoderConfig is what [NewEncoder] needs: the leaf the copies go in,
// the store whose tracks it reads, the library root their paths are
// under, and the logger a failure is reported to.
type EncoderConfig struct {
	Leaf        *Leaf
	Store       *store.Handle
	LibraryRoot string
	Logger      *slog.Logger
}

// NewEncoder returns the Encoder for cfg, running the ffmpeg found on
// PATH. With none found it logs the absence, and [Encoder.Run] makes no
// copy: every stream then serves the original, and the doctor's ffmpeg
// row fails.
func NewEncoder(cfg EncoderConfig) *Encoder {
	program, err := lookFFmpeg()
	if err != nil {
		cfg.Logger.Error("copies: no ffmpeg, so no lossy copy is made; every stream serves the original", "error", err)
	}
	return &Encoder{dir: cfg.Leaf.dir, program: program, h: cfg.Store, libraryRoot: cfg.LibraryRoot,
		logger: cfg.Logger, failed: map[string]bool{}, done: map[string]bool{}, missing: map[string]string{},
		maxCopyBytes: maxCopyBytes, readSpace: readSpace,
		readPath: func(ctx context.Context, t track) (string, error) {
			return readPath(ctx, cfg.Store, cfg.LibraryRoot, t.key)
		}}
}

// Run sweeps at once and then every five minutes until ctx ends. A
// sweep reads the committed tracks and then holds no transaction, so
// admission never waits on it. Before the first sweep it removes what a
// killed encode left, which may itself hold the volume under the free
// space floor.
func (e *Encoder) Run(ctx context.Context) {
	if e.program == "" {
		return
	}
	if err := removeTemps(e.dir); err != nil {
		e.logger.Error("copies: remove a killed encode's files", "error", err)
	}
	ticker := time.NewTicker(sweepInterval)
	defer ticker.Stop()
	for {
		tracks, err := readTracks(ctx, e.h, e.libraryRoot)
		if err != nil && ctx.Err() == nil {
			e.logger.Error("copies: read the tracks", "error", err)
		}
		e.sweepTracks(ctx, tracks)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// A track is one audio key and the absolute path a file that holds its
// audio had when the library was read. [Encoder.readPath] gives the path
// it has now.
type track struct {
	key  []byte
	path string
}

// readTracks returns every track's audio key and file path, one track a
// key, in the order admission wrote them.
func readTracks(ctx context.Context, h *store.Handle, libraryRoot string) ([]track, error) {
	// SQLite takes a bare column beside min() from the row min() chose.
	rows, err := h.Query(ctx, `SELECT t.audio_key, c.root_path, t.rel_path, min(t.rowid)
		FROM tracks t JOIN collections c ON c.id = t.collection_id
		GROUP BY t.audio_key ORDER BY min(t.rowid)`)
	if err != nil {
		return nil, fmt.Errorf("read tracks: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var tracks []track
	for rows.Next() {
		var key, root, rel []byte
		var first int64
		if err := rows.Scan(&key, &root, &rel, &first); err != nil {
			return nil, fmt.Errorf("read a track: %w", err)
		}
		tracks = append(tracks, track{key: key, path: filepath.Join(libraryRoot, string(root), string(rel))})
	}
	return tracks, rows.Err()
}

// readPath returns the path [readTracks] gives for key's track, or "" when
// the library no longer lists it. SQLite never reorders a CROSS JOIN, and
// collections must come first: the only index on an audio key leads with
// the collection.
func readPath(ctx context.Context, h *store.Handle, libraryRoot string, key []byte) (string, error) {
	var root, rel []byte
	err := h.QueryRow(ctx, `SELECT c.root_path, t.rel_path
		FROM collections c CROSS JOIN tracks t ON t.collection_id = c.id
		WHERE t.audio_key = ? ORDER BY t.rowid LIMIT 1`, key).Scan(&root, &rel)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read a track's path: %w", err)
	}
	return filepath.Join(libraryRoot, string(root), string(rel)), nil
}

// sweepTracks encodes each of tracks that lacks a copy and has not
// failed since start, one at a time, until ctx ends, the file system has
// no room for another, or a track's path can't be read. A sweep may run
// for hours, so each path is read again just before its encode, and a
// track the library no longer lists is passed over. A failure is logged,
// marked on disk, and passed over until the next start, unless
// [Encoder.moved] puts it down to a move.
func (e *Encoder) sweepTracks(ctx context.Context, tracks []track) {
	for _, t := range tracks {
		if ctx.Err() != nil {
			return
		}
		name, dir := hex.EncodeToString(t.key), keyDir(e.dir, t.key)
		if e.failed[name] || e.done[name] {
			continue
		}
		if complete(dir) {
			e.done[name] = true
			continue
		}
		if !e.hasRoom() {
			return
		}
		path, err := e.readPath(ctx, t)
		if err != nil {
			e.logUnread(ctx, name, err)
			return
		}
		if path == "" {
			continue
		}
		err = e.encode(ctx, path, t.key)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			moved, readErr := e.moved(ctx, t, path)
			if readErr != nil {
				e.logUnread(ctx, name, readErr)
				return
			}
			if moved {
				continue
			}
			e.failed[name] = true
			// The audio key names the track; its path holds member-chosen
			// names, so it stays in the 0700 marker and out of the log.
			e.logger.Error("copies: encode a track", "audio_key", name)
			if err := atomicfile.WriteFile(filepath.Join(dir, failedMarker), []byte(err.Error()+"\n"), 0o600); err != nil {
				e.logger.Error("copies: mark a failed track", "audio_key", name, "error", err)
			}
			continue
		}
		e.done[name] = true
		if err := os.Remove(filepath.Join(dir, failedMarker)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			e.logger.Error("copies: clear a failed mark", "audio_key", name, "error", err)
		}
	}
}

// moved reports whether t's failed encode from path may be the work of a
// move, so that the next sweep tries t again. The library lists t
// elsewhere after a move, but a repair renames files before it commits
// their rows, so a file missing for the first time counts as moved too.
func (e *Encoder) moved(ctx context.Context, t track, path string) (bool, error) {
	now, err := e.readPath(ctx, t)
	if err != nil {
		return false, err
	}
	name := hex.EncodeToString(t.key)
	last := e.missing[name]
	delete(e.missing, name)
	if now != path {
		return true, nil
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) || last == path {
		return false, nil
	}
	e.missing[name] = path
	return true, nil
}

// logUnread logs that the path of the track name could not be read,
// unless that is because ctx ended.
func (e *Encoder) logUnread(ctx context.Context, name string, err error) {
	if ctx.Err() == nil {
		e.logger.Error("copies: read a track's path", "audio_key", name, "error", err)
	}
}

// hasRoom reports whether the leaf's file system is at or above the free
// space floor. A reading that fails counts as no room.
func (e *Encoder) hasRoom() bool {
	s, err := e.readSpace(e.dir)
	if err == nil && !s.underFloor() {
		e.held = false
		return true
	}
	if e.held {
		return false
	}
	e.held = true
	if err != nil {
		e.logger.Error("copies: no copy is made until free space can be read", "error", err)
	} else {
		e.logger.Warn("copies: no copy is made until the volume has more free space",
			"free_bytes", s.free, "size_bytes", s.size, "min_free_percent", minFreePercent)
	}
	return false
}

// complete reports whether dir holds every rung's copy.
func complete(dir string) bool {
	for _, r := range rungs {
		if _, err := os.Stat(filepath.Join(dir, r.file())); err != nil {
			return false
		}
	}
	return true
}

// lookFFmpeg finds the ffmpeg serve runs, by PATH.
func lookFFmpeg() (string, error) {
	return exec.LookPath("ffmpeg")
}
