package pictures

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

// gradient is a w x h opaque image whose pixels vary in both axes, so a
// scaler that drops or shifts rows changes its output.
func gradient(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 255 / w), G: uint8(y * 255 / h), B: uint8((x + y) % 256), A: 255})
		}
	}
	return img
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func encodeJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// pngDeclaring returns a small valid PNG whose header declares w x h,
// with the header's CRC recomputed, so only the declared size is
// wrong: the file holds one pixel's data.
func pngDeclaring(t *testing.T, w, h uint32) []byte {
	t.Helper()
	b := encodePNG(t, gradient(1, 1))
	// The signature is 8 bytes; IHDR's length and type take 8 more, then
	// width and height, then 5 bytes of fields, then the CRC over type
	// and data.
	binary.BigEndian.PutUint32(b[16:20], w)
	binary.BigEndian.PutUint32(b[20:24], h)
	binary.BigEndian.PutUint32(b[29:33], crc32.ChecksumIEEE(b[12:29]))
	return b
}

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// junkBeforeFrame inserts one 0x00 byte before data's SOF2 marker. Go's
// decoder skips such a byte between markers and still decodes the file
// progressively.
func junkBeforeFrame(t *testing.T, data []byte) []byte {
	t.Helper()
	i := bytes.Index(data, []byte{0xff, 0xc2})
	if i < 0 {
		t.Fatal("the fixture has no SOF2 marker")
	}
	return slices.Concat(data[:i], []byte{0x00}, data[i:])
}

// chunkBeforeIHDR inserts an ancillary chunk, with its CRC, between
// data's PNG signature and its IHDR chunk, which Go's decoder ignores.
func chunkBeforeIHDR(t *testing.T, data []byte) []byte {
	t.Helper()
	chunk := []byte{0, 0, 0, 4, 'p', 'r', 'V', 't', 1, 2, 3, 4, 0, 0, 0, 0}
	binary.BigEndian.PutUint32(chunk[12:], crc32.ChecksumIEEE(chunk[4:12]))
	return slices.Concat(data[:8], chunk, data[8:])
}

// scanMarkersInComment puts 101 start-of-scan marker pairs in a comment
// segment just after data's SOI. They are payload bytes the decoder
// never reads as markers, so the file is no more costly than before.
func scanMarkersInComment(t *testing.T, data []byte) []byte {
	t.Helper()
	body := bytes.Repeat([]byte{0xff, 0xda}, 101)
	segment := []byte{0xff, 0xfe, byte((len(body) + 2) >> 8), byte(len(body) + 2)}
	return slices.Concat(data[:2], segment, body, data[2:])
}

// scanMarkersAfterScan appends 101 start-of-scan marker pairs to data,
// past its first scan, so the bytes of the file hold more than the rule
// admits while the image itself decodes.
func scanMarkersAfterScan(t *testing.T, data []byte) []byte {
	t.Helper()
	return slices.Concat(data, bytes.Repeat([]byte{0xff, 0xda}, 101))
}

// junkBetweenSegments inserts padding bytes, none of them 0xFF, before
// data's first DQT segment. Go's decoder skips them, as libjpeg does.
func junkBetweenSegments(t *testing.T, data []byte) []byte {
	t.Helper()
	i := bytes.Index(data, []byte{0xff, 0xdb})
	if i < 0 {
		t.Fatal("the fixture has no DQT marker")
	}
	return slices.Concat(data[:i], []byte{0x00, 0x20, 0x00}, data[i:])
}

// TestJPEGCostFailsClosed pins the rate a three-component JPEG is
// charged: always its RGBA copy, JFIF header or not, since segments
// after the first scan (an Adobe transform, a second APP0 that clears
// the decoder's JFIF flag) can make the decoder build one the header
// never showed.
func TestJPEGCostFailsClosed(t *testing.T) {
	cfg := image.Config{ColorModel: color.YCbCrModel, Width: 1000, Height: 1000}
	baseline := encodeJPEG(t, gradient(8, 8)) // Go's encoder writes no JFIF header
	jfif := slices.Concat(baseline[:2],
		[]byte{0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 1, 1, 0, 0, 1, 0, 1, 0, 0}, baseline[2:])
	tests := []struct {
		name string
		data []byte
		want int64
	}{
		{name: "baseline with no JFIF header", data: baseline, want: 7_000_000},
		{name: "baseline with a JFIF header", data: jfif, want: 7_000_000},
		{name: "baseline with padding between segments", data: junkBetweenSegments(t, baseline), want: 7_000_000},
		{name: "baseline with scan markers in a comment", data: scanMarkersInComment(t, baseline), want: 7_000_000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := jpegCost(tt.data, cfg)
			if err != nil || got != tt.want {
				t.Errorf("jpegCost() = %d, %v; want %d", got, err, tt.want)
			}
		})
	}
}

func TestNormalizeRefuses(t *testing.T) {
	var gifBuf bytes.Buffer
	if err := gif.Encode(&gifBuf, gradient(600, 600), nil); err != nil {
		t.Fatal(err)
	}
	oversize := make([]byte, 11_000_000)
	copy(oversize, encodeJPEG(t, gradient(600, 600)))
	// One byte past 10 MB, so a limit of 10 MiB would let it through.
	justOver := make([]byte, 10_000_001)
	copy(justOver, encodeJPEG(t, gradient(600, 600)))
	whole := encodePNG(t, gradient(800, 800))

	tests := []struct {
		name string
		data []byte
		want error
	}{
		{name: "11 MB", data: oversize, want: errTooManyBytes},
		{name: "one byte past 10 MB", data: justOver, want: errTooManyBytes},
		{name: "an HTML file", data: []byte("<!DOCTYPE html><html><body>not a picture</body></html>"), want: errFormat},
		{name: "a GIF", data: gifBuf.Bytes(), want: errFormat},
		{name: "a 10,001 px side", data: encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 10001, 1))), want: errTooManyPixels},
		{name: "41 megapixels declared in a small file", data: pngDeclaring(t, 6403, 6403), want: errTooManyPixels},
		{name: "a truncated PNG", data: whole[:len(whole)/2], want: errDamaged},
		// Both are 36 megapixels, under every pixel limit, in files of
		// about 200 KB, and each would cost more than the decode budget:
		// three components with progressive coefficients, and 16 bits a
		// channel.
		{name: "a progressive JPEG past the decode budget", data: readTestdata(t, "progressive.jpg"), want: errTooManyPixels},
		{name: "a 16-bit PNG past the decode budget", data: readTestdata(t, "deep.png"), want: errTooManyPixels},
		{name: "a progressive JPEG with a junk byte before its frame", data: junkBeforeFrame(t, readTestdata(t, "progressive.jpg")), want: errTooManyPixels},
		// The decoder allocates for a gray PNG as if it carried
		// transparency, which a tRNS chunk can add at four times the
		// bytes, so gray is charged as RGBA.
		{name: "a 16-bit gray PNG past the decode budget", data: readTestdata(t, "gray16.png"), want: errTooManyPixels},
		{name: "a CMYK JPEG past the decode budget", data: readTestdata(t, "cmyk.jpg"), want: errTooManyPixels},
		{name: "a PNG with a chunk before IHDR", data: chunkBeforeIHDR(t, encodePNG(t, gradient(600, 600))), want: errDamaged},
		{name: "a JPEG with more scan markers than any real file", data: scanMarkersAfterScan(t, encodeJPEG(t, gradient(600, 600))), want: errDamaged},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalize(t.Context(), tt.data)
			if !errors.Is(err, tt.want) {
				t.Fatalf("normalize() error = %v, want %v", err, tt.want)
			}
			if got.jpeg != nil {
				t.Errorf("normalize() returned %d bytes beside its refusal", len(got.jpeg))
			}
		})
	}
	// The 41-megapixel file declares sides under the 10,000 px limit, so
	// only the pixel count refuses it.
	if 6403 > maxSide || 6403*6403 <= maxPixels {
		t.Fatal("the declared size no longer isolates the pixel limit")
	}
}

func TestNormalizeScalesAndReencodes(t *testing.T) {
	webpBytes, err := os.ReadFile(filepath.Join("testdata", "landscape.webp"))
	if err != nil {
		t.Fatal(err)
	}
	landscape := gradient(3000, 2000)
	tests := []struct {
		name         string
		data         []byte
		wantW, wantH int
	}{
		{name: "a 3,000 x 2,000 PNG", data: encodePNG(t, landscape), wantW: 1500, wantH: 1000},
		{name: "a 3,000 x 2,000 JPEG", data: encodeJPEG(t, landscape), wantW: 1500, wantH: 1000},
		{name: "a 3,000 x 2,000 WebP", data: webpBytes, wantW: 1500, wantH: 1000},
		{name: "a 2,000 x 3,000 portrait", data: encodePNG(t, gradient(2000, 3000)), wantW: 1000, wantH: 1500},
		{name: "a 600 x 400 PNG", data: encodePNG(t, gradient(600, 400)), wantW: 600, wantH: 400},
		{name: "a 6,000 x 4,000 PNG, shrunk before its last scale", data: encodePNG(t, gradient(6000, 4000)), wantW: 1500, wantH: 1000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalize(t.Context(), tt.data)
			if err != nil {
				t.Fatalf("normalize() error = %v", err)
			}
			if got.width != tt.wantW || got.height != tt.wantH {
				t.Errorf("normalize() size = %d x %d, want %d x %d", got.width, got.height, tt.wantW, tt.wantH)
			}
			cfg, format, err := image.DecodeConfig(bytes.NewReader(got.jpeg))
			if err != nil {
				t.Fatalf("decode the output: %v", err)
			}
			if format != "jpeg" || cfg.Width != tt.wantW || cfg.Height != tt.wantH {
				t.Errorf("output is a %d x %d %s, want a %d x %d jpeg", cfg.Width, cfg.Height, format, tt.wantW, tt.wantH)
			}
		})
	}

	t.Run("a transparent corner comes out white", func(t *testing.T) {
		img := gradient(3000, 2000)
		for y := range 400 {
			for x := range 400 {
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
			}
		}
		got, err := normalize(t.Context(), encodePNG(t, img))
		if err != nil {
			t.Fatalf("normalize() error = %v", err)
		}
		out, err := jpeg.Decode(bytes.NewReader(got.jpeg))
		if err != nil {
			t.Fatal(err)
		}
		r, g, b, _ := out.At(50, 50).RGBA()
		for _, c := range []uint32{r >> 8, g >> 8, b >> 8} {
			if c < 253 {
				t.Errorf("corner pixel = %d,%d,%d, want each within 2 of 255", r>>8, g>>8, b>>8)
				break
			}
		}
	})

	t.Run("the bytes are the standard encoder's at quality 90", func(t *testing.T) {
		src := gradient(3000, 2000)
		got, err := normalize(t.Context(), encodePNG(t, src))
		if err != nil {
			t.Fatalf("normalize() error = %v", err)
		}
		// The expected bytes come from the scaler and encoder the rule
		// names, called here with the rule's literal values.
		dst := image.NewRGBA(image.Rect(0, 0, 1500, 1000))
		draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
		var want bytes.Buffer
		if err := jpeg.Encode(&want, dst, &jpeg.Options{Quality: 90}); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.jpeg, want.Bytes()) {
			t.Errorf("output is %d bytes and differs from the standard encoder's %d at quality 90", len(got.jpeg), want.Len())
		}
	})

	// The committed WebP is what ImageMagick wrote, so its own decoder
	// must read it as the test expects.
	if cfg, err := webp.DecodeConfig(bytes.NewReader(webpBytes)); err != nil || cfg.Width != 3000 || cfg.Height != 2000 {
		t.Fatalf("testdata/landscape.webp: %v, %d x %d; want a 3000 x 2000 WebP", err, cfg.Width, cfg.Height)
	}
}

// TestNormalizeShrinksBeforeItScales bounds what one large decode
// allocates. Fixture: a 6,000 x 6,000 RGBA PNG, within the decode
// budget at 144 MB. Scaled straight to 1,500 px, Catmull-Rom's
// temporary buffer alone is 1,500 x 6,000 x 32 bytes, 288 MB; after a
// shrink to 3,000 px it is 144 MB.
func TestNormalizeShrinksBeforeItScales(t *testing.T) {
	data := readTestdata(t, "square.png")
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	got, err := normalize(t.Context(), data)
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatalf("normalize() error = %v", err)
	}
	if got.width != 1500 || got.height != 1500 {
		t.Errorf("normalize() size = %d x %d, want 1500 x 1500", got.width, got.height)
	}
	const limit = 360 << 20
	if alloc := after.TotalAlloc - before.TotalAlloc; alloc > limit {
		t.Errorf("normalize() allocated %d MB, want under %d MB", alloc>>20, limit>>20)
	}
}

func TestDecodeGateIsOne(t *testing.T) {
	data := encodePNG(t, gradient(800, 600))

	t.Run("the second caller decodes after the first ends", func(t *testing.T) {
		release, err := acquireDecode(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() {
			_, err := normalize(context.Background(), data)
			done <- err
		}()
		select {
		case err := <-done:
			release()
			t.Fatalf("normalize() returned %v while another caller held the slot", err)
		case <-time.After(200 * time.Millisecond):
		}
		release()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("normalize() after the slot freed: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("normalize() did not return after the slot freed")
		}
	})

	t.Run("a caller whose context ends while the slot is held decodes nothing", func(t *testing.T) {
		release, err := acquireDecode(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		got, err := normalize(ctx, data)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("normalize() error = %v, want the context's deadline", err)
		}
		if got.jpeg != nil {
			t.Errorf("normalize() returned %d bytes beside the context's error", len(got.jpeg))
		}
	})
}
