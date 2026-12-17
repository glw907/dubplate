package intake

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/engine/tagio"
	"github.com/glw907/dubplate/internal/id"
)

// A Cover is what the library holds of an album's cover when admission
// reads it (record 0080).
type Cover struct {
	// Walked reports that the album's first cover walk has ended, with a
	// picture kept or none.
	Walked bool
	// Path is the kept picture's file and Hash the SHA-256 of its bytes,
	// both empty when the library keeps none.
	Path string
	Hash []byte
}

// coverName is the file an admitted album's cover is written as, beside
// its tracks.
const coverName = "cover.jpg"

// coverWait is how long after accepted the admitter passes over an album
// whose first cover walk has not ended (record 0080).
const coverWait = 2 * time.Minute

// coverRecheck is how soon the admitter looks again while it passes
// over an album, since a walk that ends pokes no one.
const coverRecheck = 2 * time.Second

// maxCoverBytes bounds the kept picture admission reads. The pictures
// store encodes each to at most 1500 px a side, far below it.
const maxCoverBytes = 10_000_000

// frontCover is the picture type of a front cover, ID3v2's APIC index
// that FLAC's PICTURE block takes.
const frontCover = 3

// waiting is an accepted submission as the admitter's queue reads it.
type waiting struct {
	sub        id.ID
	release    string
	oneTrack   bool
	acceptedAt int64
}

// ready reports whether the admitter takes q now: a separate-tracks
// upload, which no cover walk reads, at once, and an album once its
// first cover walk has ended or coverWait has passed since it reached
// accepted, so the one admitter never waits on a walk.
func (in *Intake) ready(ctx context.Context, q waiting) (bool, error) {
	if in.cfg.Cover == nil || q.oneTrack {
		return true, nil
	}
	if in.cfg.Now().Sub(time.UnixMicro(q.acceptedAt)) >= coverWait {
		return true, nil
	}
	c, err := in.cfg.Cover(ctx, q.sub, q.release)
	if err != nil {
		return false, fmt.Errorf("read the cover of %s: %w", q.sub, err)
	}
	return c.Walked, nil
}

// readCover reads the picture the library keeps for b's album, nil when
// it keeps none or reads no covers. The bytes must hash to the hash the
// reader named, so admission embeds only the picture the library holds.
func (in *Intake) readCover(ctx context.Context, b *built) ([]byte, error) {
	if in.cfg.Cover == nil || b.album.OneTrack {
		return nil, nil
	}
	c, err := in.cfg.Cover(ctx, b.sub, b.album.ReleaseID)
	if err != nil {
		return nil, fmt.Errorf("read the cover: %w", err)
	}
	if c.Path == "" {
		return nil, nil
	}
	f, err := os.Open(c.Path)
	if err != nil {
		return nil, fmt.Errorf("open the kept cover: %w", err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxCoverBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read the kept cover: %w", err)
	}
	if len(data) > maxCoverBytes {
		return nil, fmt.Errorf("the kept cover %s is over %d bytes", c.Path, maxCoverBytes)
	}
	if sum := sha256.Sum256(data); !bytes.Equal(sum[:], c.Hash) {
		return nil, fmt.Errorf("the kept cover %s hashes to %x, not its record's %x", c.Path, sum, c.Hash)
	}
	return data, nil
}

// buildCover writes picture as dir's cover.jpg and records it on b, with
// its hash on the album. It runs before the extras, so a member's file
// of that name takes a numbered one.
func (in *Intake) buildCover(dir string, b *built, picture []byte) error {
	name := path.Join(dir, coverName)
	f, err := in.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return fmt.Errorf("create the cover: %w", err)
	}
	_, err = f.Write(picture)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return fmt.Errorf("write the cover: %w", err)
	}
	sum := sha256.Sum256(picture)
	b.cover = &builtFile{name: coverName, hash: sum[:], size: int64(len(picture))}
	b.album.CoverHash = b.cover.hash
	return nil
}

// pictures is the picture set build writes into each track: the kept
// cover as the one front cover, or none, so a picture the library did
// not keep never reaches the library.
func pictures(cover []byte) []tagio.Picture {
	if cover == nil {
		return []tagio.Picture{}
	}
	return []tagio.Picture{{Type: frontCover, Data: cover}}
}

// recoverCover works out the cover an interrupted build wrote under dir,
// which is on disk at onDisk, from its first track's front cover: the
// plan records no row for cover.jpg, so its bytes must equal the picture
// in the files, which the plan's hashes hold. An album whose first track
// carries none has no cover.
func recoverCover(onDisk string, p *planned) error {
	if len(p.tracks) == 0 {
		return nil
	}
	c, err := tagio.ParseBounded(filepath.Join(onDisk, filepath.FromSlash(p.tracks[0].name)),
		tagio.Bounds{TagBytes: maxCoverBytes, PictureBytes: maxCoverBytes})
	if err != nil {
		return fmt.Errorf("read the cover in %s: %w", p.tracks[0].name, err)
	}
	for _, pic := range c.Pictures {
		if pic.Type == frontCover {
			sum := sha256.Sum256(pic.Data)
			p.cover = &builtFile{name: coverName, hash: sum[:], size: int64(len(pic.Data))}
			p.album.CoverHash = p.cover.hash
			return nil
		}
	}
	return nil
}

// reservedName reports whether an extra at name would take the cover's
// place, matching as a file system that folds case does.
func reservedName(name string) bool {
	return strings.EqualFold(name, coverName)
}
