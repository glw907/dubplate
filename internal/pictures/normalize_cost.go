package pictures

import (
	"image"
	"image/color"
)

// maxDecodeBytes bounds what one decode may allocate, as decodeCost
// estimates it from the image's header. The pixel limits alone don't:
// a 36-megapixel progressive JPEG of 200 KB decodes into more than half
// a gigabyte.
const maxDecodeBytes = 256 << 20

// jpegCost estimates a JPEG decode: a full-resolution plane for each
// component, and for a progressive file the decoder's coefficient
// blocks as well, 64 int32 values for every 64 pixels of each
// component.
func jpegCost(data []byte, cfg image.Config) int64 {
	px := int64(cfg.Width) * int64(cfg.Height)
	components := int64(3)
	switch cfg.ColorModel {
	case color.GrayModel:
		components = 1
	case color.CMYKModel:
		components = 4
	}
	cost := px * components
	if progressiveJPEG(data) {
		cost += px * components * 4
	}
	return cost
}

// progressiveJPEG reports whether data's first frame header is a
// progressive one: SOF2, SOF6, SOF10, or SOF14. It walks the marker
// segments from the start of the file and stops at the first frame
// header, a scan, or bytes it can't read as a segment.
func progressiveJPEG(data []byte) bool {
	i := 2 // past SOI
	for i+4 <= len(data) {
		if data[i] != 0xff {
			return false
		}
		marker := data[i+1]
		switch {
		case marker == 0xff:
			i++ // a fill byte
			continue
		case marker >= 0xd0 && marker <= 0xd7, marker == 0x01:
			i += 2 // RSTn and TEM carry no length
			continue
		case marker == 0xda:
			return false
		case marker >= 0xc0 && marker <= 0xcf && marker != 0xc4 && marker != 0xc8 && marker != 0xcc:
			return marker == 0xc2 || marker == 0xc6 || marker == 0xca || marker == 0xce
		}
		i += 2 + (int(data[i+2])<<8 | int(data[i+3]))
	}
	return false
}

// pngCost estimates a PNG decode by the bytes a pixel of its color
// model takes, doubled for an interlaced file, whose decoder builds an
// image for each pass.
func pngCost(data []byte, cfg image.Config) int64 {
	perPixel := int64(8)
	if _, ok := cfg.ColorModel.(color.Palette); ok {
		perPixel = 1
	}
	switch cfg.ColorModel {
	case color.GrayModel:
		perPixel = 1
	case color.Gray16Model:
		perPixel = 2
	case color.RGBAModel, color.NRGBAModel:
		perPixel = 4
	}
	cost := int64(cfg.Width) * int64(cfg.Height) * perPixel
	// The IHDR chunk's interlace method sits at byte 28 of the file.
	if len(data) > 28 && data[28] == 1 {
		cost *= 2
	}
	return cost
}

// webpCost estimates a WebP decode: a lossy VP8 image is YCbCr at 4:2:0,
// under two bytes a pixel, and a lossless or extended one is taken at
// eight, its pixels and a transform's copy of them.
func webpCost(data []byte, cfg image.Config) int64 {
	perPixel := int64(8)
	if len(data) >= 16 && string(data[12:16]) == "VP8 " {
		perPixel = 2
	}
	return int64(cfg.Width) * int64(cfg.Height) * perPixel
}
