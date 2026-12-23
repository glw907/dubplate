package tagio

import (
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"

	"github.com/glw907/dubplate/internal/atomicfile"
)

// paddingSize is the one PADDING block every write emits, whatever the
// rewritten container carried.
const paddingSize = 8 * 1024

// vendorPrefix marks every vendor string this package creates.
const vendorPrefix = "dubplate "

const developmentVendorMarker = "development"

// vorbisPictureKeys are the comment field names that carry a picture
// outside a PICTURE block.
var vorbisPictureKeys = []string{"METADATA_BLOCK_PICTURE", "COVERART", "COVERARTMIME"}

// Write rewrites path's tags and pictures. Every key ts owns is
// replaced, a comment's field name matching case insensitively as RFC
// 9639 section 8.6 requires. A write that replaces or strips pictures
// also drops the comments that carry one (METADATA_BLOCK_PICTURE,
// COVERART and COVERARTMIME). Every other comment survives in place
// and in order.
//
// pictures carries three states: nil leaves path's pictures untouched,
// a non-nil empty slice strips every picture, and a non-empty slice
// replaces the whole set in the order passed.
//
// A file Sniff does not recognize hands back Sniff's
// [ErrUnsupportedContainer] unchanged. That refusal, a malformed
// container, and a picture whose data matches no recognized image
// format all come back before path is opened for writing, so a refusal
// never half-writes a file. The rewrite is atomic: a crash or a
// concurrent reader never sees a partial file. mode is the file's mode
// afterwards.
func Write(path string, ts TagSet, pictures []Picture, mode os.FileMode) error {
	c, err := parse(path, nil)
	if err != nil {
		return err
	}

	newPictures, err := encodePictures(pictures)
	if err != nil {
		return fmt.Errorf("tagio: %s: %w", path, err)
	}

	blocks := planBlocks(c, ts, pictures != nil, newPictures)
	return atomicfile.WriteStream(path, mode, func(w io.Writer) error {
		if err := writeBlocks(w, blocks); err != nil {
			return err
		}
		return copyFrameRegion(w, path, c.frameOffset, c.frameLength)
	})
}

// planBlocks decides the block chain Write emits, without the trailing
// PADDING block. Every block survives in place except PADDING, which
// is dropped; VORBIS_COMMENT, which carries ts merged onto c's
// comments under c's vendor, less any picture comment when
// replacePictures is true, or is created fresh right after
// STREAMINFO; and PICTURE, which survives when replacePictures is
// false and otherwise gives way to newPictures, placed where the first
// incoming PICTURE sat or at the end. A planned block's last flag is
// ignored, since [writeBlocks] sets it on the PADDING block alone.
func planBlocks(c Container, ts TagSet, replacePictures bool, newPictures []block) []block {
	vendor, existing := freshVendor(), []comment(nil)
	if vc := c.vorbisComment; vc != nil {
		vendor, existing = vc.Vendor, vc.Comments
	}
	if replacePictures {
		existing = deleteKeys(existing, vorbisPictureKeys)
	}
	commentBlock := block{
		typ:     blockVorbisComment,
		payload: encodeVorbisComment(vendor, mergeComments(existing, ts)),
	}

	out := make([]block, 0, len(c.blocks)+1+len(newPictures))
	picturesPlaced := false
	for _, b := range c.blocks {
		switch b.typ {
		case blockPadding:
			continue
		case blockPicture:
			if !replacePictures {
				out = append(out, b)
				continue
			}
			if !picturesPlaced {
				out = append(out, newPictures...)
				picturesPlaced = true
			}
		case blockVorbisComment:
			out = append(out, commentBlock)
		case blockStreamInfo:
			out = append(out, b)
			if c.vorbisComment == nil {
				out = append(out, commentBlock)
			}
		default:
			out = append(out, b)
		}
	}
	if replacePictures && !picturesPlaced {
		out = append(out, newPictures...)
	}
	return out
}

// mergeComments applies serialize(ts) to existing one field at a time,
// in serialize's order: the field's keys are deleted case insensitively
// wherever they sit, then its fresh comments are appended. A key no
// field owns, such as a foreign tagger's, is never deleted. Because a
// colliding pair's plural serializes after its singular, the plural's
// delete removes the singular's comments and its values take their
// place.
func mergeComments(existing []comment, ts TagSet) []comment {
	out := append([]comment(nil), existing...)
	for _, kw := range serialize(ts) {
		out = deleteKeys(out, kw.deletes)
		out = append(out, kw.writes...)
	}
	return out
}

// deleteKeys drops every comment in cs whose name matches one of keys
// case insensitively (RFC 9639 section 8.6), keeping every other
// comment in place and in order.
func deleteKeys(cs []comment, keys []string) []comment {
	if len(keys) == 0 {
		return cs
	}
	out := make([]comment, 0, len(cs))
	for _, c := range cs {
		if !matchesAnyKey(c.Name, keys) {
			out = append(out, c)
		}
	}
	return out
}

func matchesAnyKey(name string, keys []string) bool {
	for _, k := range keys {
		if strings.EqualFold(name, k) {
			return true
		}
	}
	return false
}

// freshVendor names the vendor of a VORBIS_COMMENT block this package
// creates: vendorPrefix and the main module's version, or
// developmentVendorMarker when the build embeds none, as a test binary
// and an unmodulated go build do.
func freshVendor() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return vendorPrefix + developmentVendorMarker
	}
	return vendorPrefix + info.Main.Version
}

// writeBlocks emits the FLAC signature, every block in blocks with the
// last-block flag cleared, then the trailing PADDING block, the only
// block that carries the flag.
func writeBlocks(w io.Writer, blocks []block) error {
	if _, err := w.Write([]byte(flacSignature)); err != nil {
		return fmt.Errorf("tagio: write signature: %w", err)
	}
	for _, b := range blocks {
		if err := emitBlock(w, b.typ, false, b.payload); err != nil {
			return err
		}
	}
	return emitBlock(w, blockPadding, true, make([]byte, paddingSize))
}

// maxBlockPayload is the smallest payload a block header's three-byte
// length field cannot declare (RFC 9639 section 8.1).
const maxBlockPayload = 1 << 24

// emitBlock writes one block header, the last-block flag in its top bit
// and the type in its low seven, then the payload's three-byte
// big-endian length and the payload itself. A payload too long for the
// length field is refused before anything is written.
func emitBlock(w io.Writer, blockType byte, last bool, payload []byte) error {
	length := len(payload)
	if length >= maxBlockPayload {
		return fmt.Errorf("tagio: block payload %d bytes: %w", length, ErrMalformedContainer)
	}
	header := blockType
	if last {
		header |= 0x80
	}
	if _, err := w.Write(appendUint24([]byte{header}, uint32(length))); err != nil {
		return fmt.Errorf("tagio: write block header: %w", err)
	}
	if _, err := w.Write(payload); err != nil {
		return fmt.Errorf("tagio: write block payload: %w", err)
	}
	return nil
}

// copyFrameRegion copies path's frame region into w through a section
// reader, so the audio is never held in memory whatever its size. It
// uses CopyN because a section reader over a file that has shrunk
// since the parse ends early without an error, and a short copy would
// otherwise be renamed into place as a truncated FLAC.
func copyFrameRegion(w io.Writer, path string, offset, length int64) error {
	src, err := openFile(path)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	if _, err := io.CopyN(w, io.NewSectionReader(src, offset, length), length); err != nil {
		return fmt.Errorf("tagio: copy frame region of %s: %w", path, err)
	}
	return nil
}
