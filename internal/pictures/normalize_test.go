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

func TestNormalizeRefuses(t *testing.T) {
	var gifBuf bytes.Buffer
	if err := gif.Encode(&gifBuf, gradient(600, 600), nil); err != nil {
		t.Fatal(err)
	}
	oversize := make([]byte, 11<<20)
	copy(oversize, encodeJPEG(t, gradient(600, 600)))
	whole := encodePNG(t, gradient(800, 800))

	tests := []struct {
		name string
		data []byte
		want error
	}{
		{name: "11 MB", data: oversize, want: errTooManyBytes},
		{name: "an HTML file", data: []byte("<!DOCTYPE html><html><body>not a picture</body></html>"), want: errFormat},
		{name: "a GIF", data: gifBuf.Bytes(), want: errFormat},
		{name: "a 10,001 px side", data: encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 10001, 1))), want: errTooManyPixels},
		{name: "41 megapixels declared in a small file", data: pngDeclaring(t, 6403, 6403), want: errTooManyPixels},
		{name: "a truncated PNG", data: whole[:len(whole)/2], want: errDamaged},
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
