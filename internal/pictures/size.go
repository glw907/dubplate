package pictures

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"os"
	"time"

	"golang.org/x/image/draw"

	"github.com/glw907/dubplate/internal/ops"
)

// sizeSlot is the one decode [Store.Sized] runs at a time. It is apart
// from decodeSlot, so music apps loading covers never hold up a picture
// a member uploads or a walk fetches. A stored picture is at most
// storedSide a side, so a sizing decode holds under 16 MB.
var sizeSlot = make(chan struct{}, 1)

// maxSizeWaiters bounds the calls that wait for sizeSlot at once. A
// waiter holds no picture, so 64 costs little memory and leaves room for
// several members' music apps to each open a page of covers.
const maxSizeWaiters = 64

// shareSizeSlot is the one decode [Store.SizedForShare] runs at a time.
// It is apart from sizeSlot, so requests from a share link's holder, who
// has not signed in, never hold up a member's covers.
var shareSizeSlot = make(chan struct{}, 1)

// maxShareSizeWaiters bounds the calls that wait for shareSizeSlot at
// once. A share page asks for one cover, and 16 of the slowest sizings
// end inside sizeWait.
const maxShareSizeWaiters = 16

// sizeWait bounds how long a call waits for its slot. A sizing takes 0.1
// to 0.4 s on a 2021 desktop CPU, more for a larger side, so a full
// member queue of the slowest outlasts it. It ends inside the server's
// 30 s write timeout, past which an answer is lost.
const sizeWait = 20 * time.Second

// sizeWaiters holds a place for each call waiting for sizeSlot.
var sizeWaiters = make(chan struct{}, maxSizeWaiters)

// shareSizeWaiters holds a place for each call waiting for shareSizeSlot.
var shareSizeWaiters = make(chan struct{}, maxShareSizeWaiters)

// Sized returns the stored picture whose SHA-256 is hash as a JPEG
// whose longer side is at most side pixels. A side of 0, or one at or
// past the stored picture's, returns the stored bytes, and a hash no
// stored file has returns nil. The smaller copy is made on each call
// and never stored. A call with a side waits for the one sizing slot
// before it reads the file. It answers busy, which [SizingBusy] reports,
// at once when maxSizeWaiters calls already wait, and after sizeWait when
// the slot never came free.
func (s *Store) Sized(ctx context.Context, hash []byte, side int) ([]byte, error) {
	return s.sized(ctx, hash, side, sizeSlot, sizeWaiters)
}

// SizedForShare is [Store.Sized] for a share link's holder: it waits for
// a slot of its own, behind at most maxShareSizeWaiters calls, so neither
// method's callers can make the other's wait.
func (s *Store) SizedForShare(ctx context.Context, hash []byte, side int) ([]byte, error) {
	return s.sized(ctx, hash, side, shareSizeSlot, shareSizeWaiters)
}

// SizingBusy reports whether err is a sizing refused because its queue
// was full or its slot never came free.
func SizingBusy(err error) bool {
	return errors.Is(err, ops.CodeUnavailable)
}

func (s *Store) sized(ctx context.Context, hash []byte, side int, slot, waiters chan struct{}) ([]byte, error) {
	if len(hash) != sha256.Size {
		return nil, nil
	}
	if side > 0 {
		release, err := acquireSizing(ctx, slot, waiters)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	f, err := os.Open(s.path(hex.EncodeToString(hash)))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open picture %x: %w", hash, err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read picture %x: %w", hash, err)
	}
	if len(data) > maxBytes {
		return nil, fmt.Errorf("picture %x: %w", hash, errTooManyBytes)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("picture %x: %w: %v", hash, errDamaged, err)
	}
	w, h := fitSide(cfg.Width, cfg.Height, side)
	if w == cfg.Width && h == cfg.Height {
		return data, nil
	}
	// normalize wrote every stored picture at most storedSide a side. A
	// larger file under the state directory is refused before any
	// decode, which bounds what the sizing slot holds.
	if cfg.Width > storedSide || cfg.Height > storedSide {
		return nil, fmt.Errorf("picture %x: %w", hash, errTooManyPixels)
	}
	if cost, err := jpegCost(data, cfg); err != nil || cost > maxDecodeBytes {
		return nil, fmt.Errorf("picture %x: %w", hash, errTooComplex)
	}
	src, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode picture %x: %w", hash, err)
	}
	src = preShrink(src, w, h)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: quality}); err != nil {
		return nil, fmt.Errorf("encode picture %x at %d px: %w", hash, side, err)
	}
	return buf.Bytes(), nil
}

// acquireSizing takes slot, waiting at most sizeWait, and returns the
// function that frees it. It answers busy, with no wait, when waiters
// has no place left.
func acquireSizing(ctx context.Context, slot, waiters chan struct{}) (func(), error) {
	select {
	case waiters <- struct{}{}:
		defer func() { <-waiters }()
	default:
		return nil, busy("too many covers to size at once; try again")
	}
	waitCtx, cancel := context.WithTimeout(ctx, sizeWait)
	defer cancel()
	select {
	case slot <- struct{}{}:
		return func() { <-slot }, nil
	case <-waitCtx.Done():
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, busy("the sizing slot stayed busy; try again")
	}
}

// fitSide is w x h brought down, keeping its shape, until its longer
// side is at most side. A picture already within side, or a side of 0,
// keeps its size.
func fitSide(w, h, side int) (int, int) {
	long, short := w, h
	if h > w {
		long, short = h, w
	}
	if side <= 0 || long <= side {
		return w, h
	}
	short = max(1, (short*side+long/2)/long)
	if w >= h {
		return side, short
	}
	return short, side
}

// ArtistPhoto returns the SHA-256 of the photo the library keeps for the
// artist with MusicBrainz id mbid, or nil when it keeps none.
func (s *Store) ArtistPhoto(ctx context.Context, mbid string) ([]byte, error) {
	var hash []byte
	err := s.h.QueryRow(ctx, `SELECT p.hash FROM artist_photos r JOIN pictures p ON p.id = r.picture_id
		WHERE r.mb_artist_id = ?`, mbid).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the photo of artist %s: %w", mbid, err)
	}
	return hash, nil
}
