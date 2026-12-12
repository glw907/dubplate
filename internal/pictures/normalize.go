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
	maxBytes   = 10_000_000
	maxSide    = 10_000
	maxPixels  = 40_000_000
	storedSide = 1500
	quality    = 90
)

var (
	errTooManyBytes  = errors.New("image is over 10 MB")
	errFormat        = errors.New("not a JPEG, PNG, or WebP image")
	errTooManyPixels = errors.New("image is over 10,000 px a side or 40 megapixels")
	errTooComplex    = errors.New("image would take too much memory to decode")
	errDamaged       = errors.New("image is damaged")
)

// A codec reads one accepted format, and estimates from its header the
// bytes its decode will allocate.
type codec struct {
	config func(io.Reader) (image.Config, error)
	decode func(io.Reader) (image.Image, error)
	cost   func([]byte, image.Config) (int64, error)
}

// codecs holds the accepted formats by the media type
// [http.DetectContentType] names from their magic bytes.
var codecs = map[string]codec{
	"image/jpeg": {jpeg.DecodeConfig, jpeg.Decode, jpegCost},
	"image/png":  {png.DecodeConfig, png.Decode, pngCost},
	"image/webp": {webp.DecodeConfig, webp.Decode, webpCost},
}

// normalized is a stored picture's bytes, a JPEG this package encoded,
// their SHA-256, and the picture's size in pixels.
type normalized struct {
	jpeg          []byte
	hash          [sha256.Size]byte
	width, height int
}

// decodeSlot is the process's one decode: each may allocate up to
// maxDecodeBytes, and its scaling up to about 200 MB more, so only one
// is in memory at a time.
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
// magic bytes, and the size and the decode's estimated memory from the
// format's header, all before any decode. The decode waits for the process's one slot under ctx.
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
	cost, err := c.cost(data, cfg)
	if err != nil {
		return normalized{}, fmt.Errorf("%w: %v", errDamaged, err)
	}
	if cost > maxDecodeBytes {
		return normalized{}, errTooComplex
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
	src = preShrink(src, w, h)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: quality}); err != nil {
		return normalized{}, fmt.Errorf("encode picture: %w", err)
	}
	return normalized{jpeg: buf.Bytes(), hash: sha256.Sum256(buf.Bytes()), width: w, height: h}, nil
}

// preShrink returns src brought down to twice the w x h it will be
// scaled to, with a cheap filter, when it is larger than that. The
// Catmull-Rom scaler then works from at most 3,000 px a side: it holds
// 32 bytes for each destination column of each source row, about 300 MB
// for a 6,000 px tall source and under 150 MB after the shrink.
func preShrink(src image.Image, w, h int) image.Image {
	b := src.Bounds()
	if b.Dx() <= 2*w && b.Dy() <= 2*h {
		return src
	}
	mid := image.NewRGBA(image.Rect(0, 0, 2*w, 2*h))
	draw.ApproxBiLinear.Scale(mid, mid.Bounds(), src, b, draw.Src, nil)
	return mid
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
