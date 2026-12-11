package pictures

import (
	"bytes"
	"errors"
	"image"
	"image/color"
)

// maxDecodeBytes bounds what one decode may allocate, as the cost
// functions estimate it from the image's header. The pixel limits alone
// don't: a 36-megapixel progressive JPEG of 200 KB decodes into more
// than half a gigabyte. Every estimate errs high where the header
// leaves the decoder's path open.
const maxDecodeBytes = 256 << 20

// maxScans bounds the start-of-scan markers a JPEG may hold. The
// progressive decoder walks every block once a scan, so a file of many
// tiny scans holds the decode slot for minutes. Entropy-coded data
// escapes 0xFF, so counting the marker's two bytes can only overcount.
const maxScans = 100

var (
	errTooManyScans = errors.New("too many scans")
	errIHDRNotFirst = errors.New("IHDR is not the first chunk")
)

// jpegCost estimates a JPEG decode, in bytes a pixel by the decoder's
// output model: the component planes, any conversion copy, and for a
// progressive file the coefficient blocks, 64 int32 values for every 64
// pixels of each component. A file it can't show is baseline is
// charged as progressive. A three-component file is charged its RGBA
// copy whatever its header says, since segments after the first scan
// (an Adobe transform, or a second APP0 that clears the decoder's JFIF
// flag) can make the decoder build one.
func jpegCost(data []byte, cfg image.Config) (int64, error) {
	baseline, scan := walkJPEG(data)
	if bytes.Count(data[scan:], []byte{0xff, 0xda}) > maxScans {
		return 0, errTooManyScans
	}
	base, progressive := int64(7), int64(12) // YCbCr or RGB, with the RGBA copy
	switch cfg.ColorModel {
	case color.GrayModel:
		base, progressive = 1, 4
	case color.CMYKModel:
		// YCbCr planes, the black plane, and a CMYK copy.
		base, progressive = 8, 16
	case color.RGBAModel:
		// The planes and an RGBA copy.
		base, progressive = 7, 12
	}
	perPixel := base
	if !baseline {
		perPixel += progressive
	}
	return int64(cfg.Width) * int64(cfg.Height) * perPixel, nil
}

// walkJPEG steps through data's marker segments from SOI as Go's
// decoder does: it skips a byte that is not 0xFF, an FF 00 pair, and
// fill bytes, and reads a length for every marker but RSTn. It reports
// whether the frame header it reaches is not progressive (SOF2, SOF6,
// SOF10, and SOF14 are), and the offset of the first start-of-scan
// marker, so that a marker's bytes inside an APP payload are never
// counted as a scan. A walk that ends before a frame answers false, and
// one that ends before a scan answers offset 0, so the whole file is
// counted.
func walkJPEG(data []byte) (baseline bool, scan int) {
	i := 2 // past SOI
	for {
		for i < len(data) && data[i] != 0xff {
			i++
		}
		if i+1 >= len(data) {
			return baseline, 0
		}
		marker := data[i+1]
		if marker == 0x00 {
			i += 2
			continue
		}
		i += 2
		for marker == 0xff {
			if i >= len(data) {
				return baseline, 0
			}
			marker = data[i]
			i++
		}
		switch {
		case marker == 0xd9: // EOI
			return baseline, 0
		case marker >= 0xd0 && marker <= 0xd7: // RSTn carries no length
			continue
		case marker == 0xda:
			return baseline, i - 2
		case marker >= 0xc0 && marker <= 0xcf && marker != 0xc4 && marker != 0xc8 && marker != 0xcc:
			baseline = marker != 0xc2 && marker != 0xc6 && marker != 0xca && marker != 0xce
		}
		if i+2 > len(data) {
			return baseline, 0
		}
		length := int(data[i])<<8 | int(data[i+1])
		if length < 2 {
			return baseline, 0
		}
		i += length
	}
}

// pngCost estimates a PNG decode by the bytes a pixel of its output
// takes, doubled for an interlaced file, whose decoder builds an image
// for each pass. A gray file is charged as the RGBA it becomes when a
// tRNS chunk follows the header. IHDR must be the first chunk, as the
// PNG standard requires, so the interlace byte is read where it is.
func pngCost(data []byte, cfg image.Config) (int64, error) {
	if len(data) < 29 || string(data[12:16]) != "IHDR" {
		return 0, errIHDRNotFirst
	}
	perPixel := int64(8)
	if _, ok := cfg.ColorModel.(color.Palette); ok {
		perPixel = 4
	}
	switch cfg.ColorModel {
	case color.GrayModel, color.RGBAModel, color.NRGBAModel:
		perPixel = 4
	}
	cost := int64(cfg.Width) * int64(cfg.Height) * perPixel
	if data[28] == 1 {
		cost *= 2
	}
	return cost, nil
}

// webpCost estimates a WebP decode: a lossy VP8 image is YCbCr at 4:2:0,
// under two bytes a pixel, and a lossless or extended one is taken at
// eight, its pixels and a transform's copy of them.
func webpCost(data []byte, cfg image.Config) (int64, error) {
	perPixel := int64(8)
	if len(data) >= 16 && string(data[12:16]) == "VP8 " {
		perPixel = 2
	}
	return int64(cfg.Width) * int64(cfg.Height) * perPixel, nil
}
