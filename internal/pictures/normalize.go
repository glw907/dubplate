package pictures

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

// The limits an image must pass before it is decoded, and the shape of
// what is stored.
const (
	maxBytes   = 10 << 20
	maxSide    = 10_000
	maxPixels  = 40_000_000
	storedSide = 1500
	quality    = 90
)

var (
	errTooManyBytes  = errors.New("image is over 10 MB")
	errFormat        = errors.New("not a JPEG, PNG, or WebP image")
	errTooManyPixels = errors.New("image is over 10,000 px a side or 40 megapixels")
	errDamaged       = errors.New("image is damaged")
)

// A codec reads one accepted format.
type codec struct {
	config func(io.Reader) (image.Config, error)
	decode func(io.Reader) (image.Image, error)
}

// codecs holds the accepted formats by the media type
// [http.DetectContentType] names from their magic bytes.
var codecs = map[string]codec{
	"image/jpeg": {jpeg.DecodeConfig, jpeg.Decode},
	"image/png":  {png.DecodeConfig, png.Decode},
	"image/webp": {webp.DecodeConfig, webp.Decode},
}

// normalized is a stored picture's bytes, a JPEG this package encoded,
// their SHA-256, and the picture's size in pixels.
type normalized struct {
	jpeg          []byte
	hash          [sha256.Size]byte
	width, height int
}

// decodeSlot is the process's one decode: a decoded image can hold
// 40 megapixels at four bytes each, so only one is in memory at a time.
var decodeSlot = make(chan struct{}, 1)

// acquireDecode waits for the decode slot under ctx and returns the
// function that frees it, or ctx's error.
func acquireDecode(ctx context.Context) (func(), error) {
	select {
	case decodeSlot <- struct{}{}:
		return func() { <-decodeSlot }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// normalize checks data against the image limits and returns it
// re-encoded: a JPEG at quality 90, its longer side at most 1,500 px,
// with any transparency flattened onto white. The type comes from the
// magic bytes and the size from the format's header, both before any
// decode. The decode waits for the process's one slot under ctx.
func normalize(ctx context.Context, data []byte) (normalized, error) {
	if len(data) > maxBytes {
		return normalized{}, errTooManyBytes
	}
	c, ok := codecs[http.DetectContentType(data)]
	if !ok {
		return normalized{}, errFormat
	}
	cfg, err := c.config(bytes.NewReader(data))
	if err != nil {
		return normalized{}, fmt.Errorf("%w: %v", errDamaged, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxSide || cfg.Height > maxSide ||
		cfg.Width*cfg.Height > maxPixels {
		return normalized{}, errTooManyPixels
	}

	release, err := acquireDecode(ctx)
	if err != nil {
		return normalized{}, err
	}
	defer release()
	src, err := c.decode(bytes.NewReader(data))
	if err != nil {
		return normalized{}, fmt.Errorf("%w: %v", errDamaged, err)
	}
	w, h := scaledSize(cfg.Width, cfg.Height)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: quality}); err != nil {
		return normalized{}, fmt.Errorf("encode picture: %w", err)
	}
	return normalized{jpeg: buf.Bytes(), hash: sha256.Sum256(buf.Bytes()), width: w, height: h}, nil
}

// scaledSize is w x h with its longer side brought down to storedSide,
// the shorter rounded to the nearest pixel. A smaller image keeps its
// size.
func scaledSize(w, h int) (int, int) {
	long, short := w, h
	if h > w {
		long, short = h, w
	}
	if long <= storedSide {
		return w, h
	}
	short = max(1, (short*storedSide+long/2)/long)
	if w >= h {
		return storedSide, short
	}
	return short, storedSide
}
