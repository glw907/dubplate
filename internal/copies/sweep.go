package copies

import (
	"context"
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
	program, err := exec.LookPath("ffmpeg")
	if err != nil {
		cfg.Logger.Error("copies: no ffmpeg, so no lossy copy is made; every stream serves the original", "error", err)
	}
	return &Encoder{dir: cfg.Leaf.dir, program: program, h: cfg.Store, libraryRoot: cfg.LibraryRoot,
		logger: cfg.Logger, failed: map[string]bool{}}
}

// Run sweeps at once and then every five minutes until ctx ends. A
// sweep reads the committed tracks and then holds no transaction, so
// admission never waits on it.
func (e *Encoder) Run(ctx context.Context) {
	if e.program == "" {
		return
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

// A track is one audio key and the absolute path of a file that holds
// its audio.
type track struct {
	key  []byte
	path string
}

// readTracks returns every track's audio key and file path, one track a
// key, in the order admission wrote them.
func readTracks(ctx context.Context, h *store.Handle, libraryRoot string) ([]track, error) {
	rows, err := h.Query(ctx, `SELECT t.audio_key, c.root_path, t.rel_path
		FROM tracks t JOIN collections c ON c.id = t.collection_id ORDER BY t.rowid`)
	if err != nil {
		return nil, fmt.Errorf("read tracks: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var tracks []track
	seen := map[string]bool{}
	for rows.Next() {
		var key, root, rel []byte
		if err := rows.Scan(&key, &root, &rel); err != nil {
			return nil, fmt.Errorf("read a track: %w", err)
		}
		if seen[string(key)] {
			continue
		}
		seen[string(key)] = true
		tracks = append(tracks, track{key: key, path: filepath.Join(libraryRoot, string(root), string(rel))})
	}
	return tracks, rows.Err()
}

// sweepTracks encodes each of tracks that lacks a copy and has not
// failed since start, one at a time, until ctx ends. A failure is
// logged, marked on disk, and passed over until the next start.
func (e *Encoder) sweepTracks(ctx context.Context, tracks []track) {
	for _, t := range tracks {
		if ctx.Err() != nil {
			return
		}
		name := hex.EncodeToString(t.key)
		if e.failed[name] || complete(keyDir(e.dir, t.key)) {
			continue
		}
		dir := keyDir(e.dir, t.key)
		err := e.encode(ctx, t.path, t.key)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			e.failed[name] = true
			e.logger.Error("copies: encode a track", "audio_key", name, "path", t.path, "error", err)
			if err := atomicfile.WriteFile(filepath.Join(dir, failedMarker), []byte(err.Error()+"\n"), 0o600); err != nil {
				e.logger.Error("copies: mark a failed track", "audio_key", name, "error", err)
			}
			continue
		}
		if err := os.Remove(filepath.Join(dir, failedMarker)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			e.logger.Error("copies: clear a failed mark", "audio_key", name, "error", err)
		}
	}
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
