package subsonic

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/opensubsonic"
)

// ErrPicturesBusy is a picture that was not sized because too many
// others wait.
var ErrPicturesBusy = errors.New("too many pictures are being sized")

// Pictures reads the library's stored pictures, each named by its
// SHA-256. *pictures.Store does the reading; the music API
// reaches it through this seam because the pictures package imports
// intake, which the API must not reach.
type Pictures interface {
	// Sized returns the picture whose hash is hash with its longer side
	// at most side pixels, the stored bytes for a side of 0, and nil
	// when no stored file has that hash. It answers an error wrapping
	// [ErrPicturesBusy] when too many calls already wait for the one
	// sizing slot, or when this one has waited too long.
	Sized(ctx context.Context, hash []byte, side int) ([]byte, error)
	// ArtistPhoto returns the hash of the photo kept for the artist with
	// MusicBrainz id mbid, or nil when none is kept.
	ArtistPhoto(ctx context.Context, mbid string) ([]byte, error)
}

// artEndpoints serves cover art.
var artEndpoints = map[string]handler{
	"getCoverArt": getCoverArt,
}

// artCache lets a client keep a picture for a year. A cover can change
// under the same id, so the answer is never marked immutable: the ETag,
// which names the picture and the size, lets a client revalidate.
const artCache = "private, max-age=31536000"

// placeholderCache makes a client revalidate the placeholder on each
// use, so a cover or photo the library gains later shows at once.
const placeholderCache = "private, no-cache"

// getCoverArt answers the picture an album, song, or artist id is drawn
// with, its longer side at most size pixels when size is given: an
// album's cover, a song's album cover, or an artist's photo. An id with
// no picture answers the placeholder, whatever the size, since a client
// may read an artwork body under 2,000 bytes as an error.
func getCoverArt(c *call) {
	v, ok := c.id()
	if !ok {
		return
	}
	side, ok := c.count("size", 0)
	if !ok {
		return
	}
	ctx := c.r.Context()
	art, err := catalog.ArtOf(ctx, c.s.cfg.Store, c.viewer(), v)
	if err != nil {
		c.readFailed(err)
		return
	}
	hash := art.Cover
	if art.ArtistMBID != "" {
		if hash, err = c.s.cfg.Pictures.ArtistPhoto(ctx, art.ArtistMBID); err != nil {
			c.readFailed(err)
			return
		}
	}
	if hash == nil {
		c.servePlaceholder()
		return
	}
	name := hex.EncodeToString(hash)
	tag := `"` + name + "-" + strconv.Itoa(side) + `"`
	// A revalidation is answered before the picture is read, so it never
	// costs a decode.
	if c.r.Header.Get("If-None-Match") == tag {
		c.setPictureHeaders(tag, artCache)
		c.w.WriteHeader(http.StatusNotModified)
		return
	}
	data, err := c.s.cfg.Pictures.Sized(ctx, hash, side)
	if ctx.Err() != nil {
		return // the client has gone; nothing reads an answer
	}
	if err != nil {
		level := slog.LevelError
		if errors.Is(err, ErrPicturesBusy) {
			level = slog.LevelWarn
		}
		c.s.cfg.Logger.Log(ctx, level, "subsonic: size a picture", "id", v.String(), "error", err)
		c.fail(opensubsonic.CodeGeneric, "The server could not read the picture.")
		return
	}
	if data == nil {
		c.s.cfg.Logger.Warn("subsonic: a picture's file is gone", "id", v.String(), "hash", name)
		c.servePlaceholder()
		return
	}
	c.setPictureHeaders(tag, artCache)
	http.ServeContent(c.w, c.r, "", time.Time{}, bytes.NewReader(data))
}

// placeholderTag is the placeholder's ETag: one picture for every id.
const placeholderTag = `"placeholder"`

func (c *call) servePlaceholder() {
	c.setPictureHeaders(placeholderTag, placeholderCache)
	http.ServeContent(c.w, c.r, "", time.Time{}, bytes.NewReader(placeholder()))
}

// setPictureHeaders sets the headers a picture answer carries, with tag,
// already quoted, as its ETag and cache as its Cache-Control. The policy
// sandboxes a picture a browser opens directly, as the web app's picture
// route does; that route's same-origin resource policy is left off,
// since the API serves other origins (Access-Control-Allow-Origin: *).
func (c *call) setPictureHeaders(tag, cache string) {
	h := c.w.Header()
	h.Set("Content-Type", "image/jpeg")
	h.Set("Cache-Control", cache)
	h.Set("ETag", tag)
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
}

// The placeholder's inks are the visual identity's light theme:
// base-200 behind a neutral record with a primary label.
var (
	placeholderGround = color.RGBA{0xea, 0xdc, 0xbc, 0xff}
	placeholderRecord = color.RGBA{0x1f, 0x1b, 0x16, 0xff}
	placeholderGroove = color.RGBA{0x34, 0x2e, 0x28, 0xff}
	placeholderLabel  = color.RGBA{0xc1, 0x35, 0x2b, 0xff}
)

// placeholderSide is the placeholder's side in pixels. Its grooves keep
// the JPEG well over 2,000 bytes.
const placeholderSide = 600

// placeholder is the JPEG an id with no picture answers: a record on
// the page's ground, drawn once.
var placeholder = sync.OnceValue(func() []byte {
	img := image.NewRGBA(image.Rect(0, 0, placeholderSide, placeholderSide))
	mid := float64(placeholderSide) / 2
	for y := range placeholderSide {
		for x := range placeholderSide {
			r := math.Hypot(float64(x)+0.5-mid, float64(y)+0.5-mid)
			ink := placeholderGround
			switch {
			case r < 8: // the spindle hole shows the ground
			case r < 90:
				ink = placeholderLabel
			case r < 270:
				ink = placeholderRecord
				if int(r)%6 < 2 {
					ink = placeholderGroove
				}
			}
			img.SetRGBA(x, y, ink)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		panic("subsonic: encode the placeholder: " + err.Error())
	}
	return buf.Bytes()
})
