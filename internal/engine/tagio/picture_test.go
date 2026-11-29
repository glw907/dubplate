package tagio

import (
	"encoding/binary"
	"errors"
	"path/filepath"
	"testing"
)

// picturePayload assembles a PICTURE block payload (RFC 9639 section
// 8.8, Table 12) from its seven variable inputs, big-endian
// throughout, with every declared length taken from the caller rather
// than derived from the byte slice it prefixes, so a refusal fixture
// can declare a length its own bytes do not back. Geometry (width,
// height, depth, colours) is fixed at zero: every write emits zero,
// and no test here needs a nonzero value.
func picturePayload(typeIndex, mediaTypeLen uint32, mediaType string, descLen uint32, description string, dataLen uint32, data []byte) []byte {
	var buf []byte
	buf = binary.BigEndian.AppendUint32(buf, typeIndex)
	buf = binary.BigEndian.AppendUint32(buf, mediaTypeLen)
	buf = append(buf, mediaType...)
	buf = binary.BigEndian.AppendUint32(buf, descLen)
	buf = append(buf, description...)
	buf = binary.BigEndian.AppendUint32(buf, 0) // width
	buf = binary.BigEndian.AppendUint32(buf, 0) // height
	buf = binary.BigEndian.AppendUint32(buf, 0) // depth
	buf = binary.BigEndian.AppendUint32(buf, 0) // colours
	buf = binary.BigEndian.AppendUint32(buf, dataLen)
	buf = append(buf, data...)
	return buf
}

// wellFormedPicturePayload builds a PICTURE payload whose three
// declared lengths match the bytes that follow them, so a test can
// vary one field, typeIndex, without every row restating the rest.
func wellFormedPicturePayload(typeIndex uint32) []byte {
	data := []byte{0xAA, 0xBB}
	return picturePayload(typeIndex, uint32(len("image/png")), "image/png", uint32(len("cover")), "cover", uint32(len(data)), data)
}

// shortGeometryPicturePayload builds a 32-byte payload, exactly
// picturePayloadMin, whose media-type field (5 bytes, "image") and
// zero-length description consume 17 of those 32 bytes, leaving 15
// for geometry where decodePicture wants 20: the "carries no
// geometry" refusal, which needs a payload that clears the 32-byte
// floor but still runs out of room past the variable-length fields.
func shortGeometryPicturePayload() []byte {
	var buf []byte
	buf = binary.BigEndian.AppendUint32(buf, 3) // type
	buf = binary.BigEndian.AppendUint32(buf, uint32(len("image")))
	buf = append(buf, "image"...)
	buf = binary.BigEndian.AppendUint32(buf, 0) // description length
	buf = append(buf, make([]byte, 32-len(buf))...)
	return buf
}

// TestDecodePictureTypeIndex pins the type index's degrade to 0 above
// 20; front cover (3) and the boundary at 20 do not degrade.
func TestDecodePictureTypeIndex(t *testing.T) {
	tests := []struct {
		name  string
		index uint32
		want  int
	}{
		{"other, 0", 0, 0},
		{"front cover, 3", 3, 3},
		{"boundary, 20 does not degrade", 20, 20},
		{"just above the boundary, 21 degrades", 21, 0},
		{"far above the boundary, 255 degrades", 255, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := decodePicture(wellFormedPicturePayload(tt.index), 0)
			if err != nil {
				t.Fatalf("decodePicture: %v", err)
			}
			if p.Type != tt.want {
				t.Errorf("Type = %d, want %d", p.Type, tt.want)
			}
		})
	}
}

// TestParsePictureRefusals pins the refusal of each of the block's
// three declared lengths overdeclaring against its own payload extent,
// and of a block shorter than the 32-byte minimum. Every row goes
// through Parse and asserts both the sentinel and a zero-value
// container, since a malformed picture block refuses the whole file
// the way every other malformed shape does.
func TestParsePictureRefusals(t *testing.T) {
	data := []byte{0xAA, 0xBB, 0xCC, 0xDD}
	tests := []struct {
		name    string
		payload []byte
	}{
		{
			name:    "media type length overdeclares",
			payload: picturePayload(3, 100, "image/png", uint32(len("cover")), "cover", uint32(len(data)), data),
		},
		{
			name:    "description length overdeclares",
			payload: picturePayload(3, uint32(len("image/png")), "image/png", 100, "cover", uint32(len(data)), data),
		},
		{
			name:    "data length overdeclares near the block header's own 3-byte maximum",
			payload: picturePayload(3, uint32(len("image/png")), "image/png", uint32(len("cover")), "cover", 0xFFFFFF, data),
		},
		{
			name:    "block shorter than the 32-byte minimum",
			payload: wellFormedPicturePayload(3)[:20],
		},
		{
			// Exactly picturePayloadMin (32) bytes total, so the
			// length-against-32 check passes, but a nonzero
			// media-type length (5, "image") plus a zero-length
			// description leaves only 15 bytes remaining where
			// geometry needs 20: the "carries no geometry" branch,
			// distinct from the block-too-short row above.
			name:    "media type consumes the block, no room left for geometry",
			payload: shortGeometryPicturePayload(),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			blocks := append(wellFormedBlocks()[:2], testBlock{Type: blockPicture, Payload: tt.payload})
			blocks = append(blocks, wellFormedBlocks()[3])
			path := writeFixture(t, buildContainer(blocks, nil))

			c, err := Parse(path)
			if err == nil {
				t.Fatalf("Parse: got nil error, want errors.Is(err, ErrMalformedContainer)")
			}
			if !errors.Is(err, ErrMalformedContainer) {
				t.Errorf("Parse: err = %v, want errors.Is(err, ErrMalformedContainer)", err)
			}
			if len(c.blocks) != 0 || len(c.Pictures) != 0 || c.vorbisComment != nil || c.frameOffset != 0 || c.frameLength != 0 {
				t.Errorf("Parse: returned a partly filled container on refusal: %+v", c)
			}
		})
	}
}

// TestParseTwoPictureBlocks proves a second PICTURE block is legal,
// not a refusal, and that both decode in on-disk order.
func TestParseTwoPictureBlocks(t *testing.T) {
	first := wellFormedPicturePayload(3)
	second := wellFormedPicturePayload(4)
	blocks := append(wellFormedBlocks()[:2],
		testBlock{Type: blockPicture, Payload: first},
		testBlock{Type: blockPicture, Payload: second},
		wellFormedBlocks()[3],
	)
	path := writeFixture(t, buildContainer(blocks, nil))

	c, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(c.Pictures) != 2 {
		t.Fatalf("got %d pictures, want 2", len(c.Pictures))
	}
	if c.Pictures[0].Type != 3 || c.Pictures[1].Type != 4 {
		t.Errorf("Pictures = %+v, want types [3 4] in order", c.Pictures)
	}
}

// goldenPictureData is golden.txt:203-210's recorded picture data:
// PNG's eight-byte signature followed by the invented payload bytes
// gen_golden_flac.py wrote, transcribed from the provenance record
// rather than computed from this package's own decode.
var goldenPictureData = append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, "invented-picture-payload"...)

// TestPictureGoldenDecode parses testdata/golden.flac and checks its
// PICTURE block decodes field by field to the values golden.txt:203-210
// records, transcribed from that provenance record rather than
// produced by calling this package's own decode. It also checks the
// decoded field widths sum to the block's declared length of 78,
// which catches a field read at the wrong offset even when every
// individual value still looks plausible.
func TestPictureGoldenDecode(t *testing.T) {
	c, err := Parse(filepath.Join("testdata", "golden.flac"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(c.Pictures) != 1 {
		t.Fatalf("got %d pictures, want 1", len(c.Pictures))
	}
	p := c.Pictures[0]

	if p.Type != 3 {
		t.Errorf("Type = %d, want 3", p.Type)
	}
	if p.mediaType != "image/png" {
		t.Errorf("MediaType = %q, want %q", p.mediaType, "image/png")
	}
	if p.description != "cover" {
		t.Errorf("Description = %q, want %q", p.description, "cover")
	}
	if p.width != 0 || p.height != 0 || p.depth != 0 || p.colors != 0 {
		t.Errorf("geometry = {%d %d %d %d}, want all zero", p.width, p.height, p.depth, p.colors)
	}
	if string(p.Data) != string(goldenPictureData) {
		t.Errorf("Data = %x, want %x", p.Data, goldenPictureData)
	}

	// The block's own arithmetic: eight u(32) fields (32 bytes) plus
	// the three variable-length fields sums to the declared length of
	// 78 (golden.txt PICTURE block). 78 is hard-coded rather than read
	// back from len(c.Blocks[2].Payload), which is the very value this
	// assertion exists to catch drifting from a field read at the
	// wrong offset.
	const wantPictureBlockLength = 78
	sum := picturePayloadMin + len(p.mediaType) + len(p.description) + len(p.Data)
	if sum != wantPictureBlockLength {
		t.Errorf("field widths sum to %d, want %d (the block's declared length)", sum, wantPictureBlockLength)
	}
}

// TestSniffMediaType covers the six recognized rows by their whole
// magic-byte test rather than a leading prefix, plus a no-match
// refusal. Four rows exist for the shapes a prefix-only sniff gets
// wrong: a RIFF blob carrying WEBP at 8 and VP at 12 (accepted), a
// RIFF blob carrying WEBP at 8 without VP (refused), a TIFF-prefixed
// blob without CR at 8 (accepted), and a CR2-prefixed blob (refused,
// the package doc's divergence 8). Every expected media type is hard-coded from
// filetype's own MIME constant rather than derived from this package.
func TestSniffMediaType(t *testing.T) {
	tests := []struct {
		name    string
		data    []byte
		want    string
		wantErr bool
	}{
		{"JPEG whole magic", []byte{0xFF, 0xD8, 0xFF, 0x00}, "image/jpeg", false},
		{"PNG whole magic", []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}, "image/png", false},
		{"GIF whole magic", []byte("GIF89a"), "image/gif", false},
		{"BMP whole magic", []byte{0x42, 0x4D, 0x00, 0x00}, "image/bmp", false},
		{"RIFF WEBP with VP at 12 accepted", []byte("RIFF\x00\x00\x00\x00WEBPVP8 "), "image/webp", false},
		{"RIFF WEBP without VP at 12 refused", []byte("RIFF\x00\x00\x00\x00WEBPAVIF"), "", true},
		{"TIFF-prefixed without CR at 8 accepted", []byte{0x49, 0x49, 0x2A, 0x00, 0, 0, 0, 0, 0, 0}, "image/tiff", false},
		{"CR2-prefixed refused", []byte{0x49, 0x49, 0x2A, 0x00, 0, 0, 0, 0, 'C', 'R'}, "", true},
		{"no match refused", []byte{0x01, 0x02, 0x03, 0x04}, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := sniffMediaType(tt.data)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("sniffMediaType: got nil error, want a refusal")
				}
				return
			}
			if err != nil {
				t.Fatalf("sniffMediaType: %v", err)
			}
			if got != tt.want {
				t.Errorf("sniffMediaType = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestEncodePictureZerosGeometry pins the zeroed geometry and the
// sniffed media type together at the encode level: a picture carrying non-zero geometry and a declared
// media type that disagrees with its data encodes with all four
// geometry fields zero and the sniffed media type, asserted both on
// the payload's own bytes and on decodePicture's round trip.
func TestEncodePictureZerosGeometry(t *testing.T) {
	p := Picture{
		Type:        3,
		mediaType:   "image/jpeg", // declared, disagrees with the PNG-signed data
		description: "cover",
		width:       100,
		height:      200,
		depth:       24,
		colors:      5,
		Data:        []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0xAA},
	}
	b, err := encodePicture(p)
	if err != nil {
		t.Fatalf("encodePicture: %v", err)
	}
	if b.typ != blockPicture {
		t.Fatalf("block type = %d, want %d", b.typ, blockPicture)
	}

	const wantMediaType = "image/png"
	const wantDesc = "cover"
	geomStart := 4 + 4 + len(wantMediaType) + 4 + len(wantDesc)
	geometryBytes := b.payload[geomStart : geomStart+16]
	for _, by := range geometryBytes {
		if by != 0 {
			t.Fatalf("geometry bytes = % x, want all zero", geometryBytes)
		}
	}

	got, err := decodePicture(b.payload, 0)
	if err != nil {
		t.Fatalf("decodePicture(encodePicture(p)): %v", err)
	}
	if got.width != 0 || got.height != 0 || got.depth != 0 || got.colors != 0 {
		t.Errorf("geometry = {%d %d %d %d}, want all zero", got.width, got.height, got.depth, got.colors)
	}
	if got.mediaType != wantMediaType {
		t.Errorf("MediaType = %q, want the sniffed %q, not the declared %q", got.mediaType, wantMediaType, p.mediaType)
	}
}
