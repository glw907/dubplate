package tagio

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// goldenTagSet is the tag set golden.txt's INPUT section records,
// field by field, transcribed from the provenance record rather than
// computed from anything golden.flac's bytes or this package's code
// produce. It is the input a write of the golden's own recorded input
// applies to a copy of the golden.
func goldenTagSet() TagSet {
	return TagSet{
		Album:               new("Al"),
		AlbumArtists:        []string{"X", "Y"},
		Artist:              new("A"),
		BPM:                 new(120),
		Comp:                new(true),
		Disc:                new(1),
		DiscTotal:           new(2),
		Title:               new("T"),
		Track:               new(3),
		TrackTotal:          new(12),
		AlbumType:           new("album"),
		AlbumTypes:          []string{"album", "live"},
		Year:                new(0),
		OriginalYear:        new(1999),
		OriginalMonth:       new(3),
		OriginalDay:         new(4),
		Arrangers:           []string{},
		CatalogNum:          new(""),
		Barcode:             new(""),
		AcoustIDFingerprint: new("invented-fingerprint-value"),
		AcoustIDID:          new("11111111-2222-3333-4444-555555555555"),
		Comments:            new("Invented comment text."),
		Encoder:             new("Invented Encoder 1.0"),
		Genres:              []string{"Ambient", "Drone"},
		Grouping:            new("Invented Grouping"),
		InitialKey:          new("Am"),
		Lyrics:              new("la la la"),
		R128AlbumGain:       new(-2.25),
		R128TrackGain:       new(-1.5),
		Remixers:            []string{"Invented Remixer"},
		RGAlbumGain:         new(-6.5),
		RGAlbumPeak:         new(0.654321),
		RGTrackGain:         new(-7.25),
		RGTrackPeak:         new(0.123456),
		Subtitle:            new("Invented Subtitle"),
	}
}

// copyFixture copies src into a fresh file under t.TempDir(), so a
// test that rewrites a fixture never touches the committed original.
func copyFixture(t *testing.T, src string) string {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read %s: %v", src, err)
	}
	return writeFixture(t, data)
}

// blockHeaderAndPayload reads path's raw bytes and slices out the
// header and payload of the block at index in that file's own block
// chain, computed by summing the declared lengths Parse already
// decoded rather than by re-deriving them.
func blockHeaderAndPayload(t *testing.T, path string, index int) (header, payload []byte) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	c, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse %s: %v", path, err)
	}
	offset := int64(len(flacSignature))
	for i, b := range c.blocks {
		if i == index {
			return data[offset : offset+4], data[offset+4 : offset+4+int64(len(b.payload))]
		}
		offset += 4 + int64(len(b.payload))
	}
	t.Fatalf("%s: block index %d out of range, chain carries %d blocks", path, index, len(c.blocks))
	return nil, nil
}

// frameHash digests path's frame region alone, at the offset and
// length Parse records, so a test can compare it before and after a
// write without comparing the rest of the file.
func frameHash(t *testing.T, path string) [32]byte {
	t.Helper()
	c, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse %s: %v", path, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return sha256.Sum256(data[c.frameOffset : c.frameOffset+c.frameLength])
}

// goldenPicture is the golden's own recorded picture, hand-transcribed
// from the provenance record (golden.txt:71-74 and
// gen_golden_flac.py:115 and :131) rather than produced by Parse or
// decodePicture. Type, description and Data are the values
// gen_golden_flac.py's Image() call actually took; mediafile's own
// Image() never takes a declared mime or geometry at all, so
// mediaType and the geometry fields carry no provenance literal to
// transcribe and are instead set deliberately wrong (a foreign
// declared type, non-zero dimensions): the golden byte assertion below
// only passes if Write sniffs image/png from Data rather than writing
// the declared mediaType through, and zeros the geometry regardless
// of what was carried in.
func goldenPicture() Picture {
	data := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, "invented-picture-payload"...)
	return Picture{
		Type:        3,
		mediaType:   "application/octet-stream",
		description: "cover",
		width:       640,
		height:      480,
		depth:       24,
		colors:      16,
		Data:        data,
	}
}

// TestWriteGoldenBytes pins that a write of the golden's own recorded
// input, applied to a copy of the golden, emits a VORBIS_COMMENT
// header and payload byte-identical to the golden's own, and a
// PICTURE header and payload byte-identical to the golden's own too.
// The header comparisons pin the three-byte big-endian length and the
// cleared last-block flag together, the big-endian header framing a
// little-endian comment payload; the PICTURE comparison additionally
// pins the sniffed, not declared, media type and the zeroed geometry
// against the golden's own bytes.
func TestWriteGoldenBytes(t *testing.T) {
	goldenPath := filepath.Join("testdata", "golden.flac")
	copyPath := copyFixture(t, goldenPath)

	if err := Write(copyPath, goldenTagSet(), []Picture{goldenPicture()}, 0o644); err != nil {
		t.Fatalf("Write: %v", err)
	}

	wantHeader, wantPayload := blockHeaderAndPayload(t, goldenPath, 1)
	gotHeader, gotPayload := blockHeaderAndPayload(t, copyPath, 1)
	if !bytes.Equal(wantHeader, gotHeader) {
		t.Errorf("VORBIS_COMMENT header = % x, want % x", gotHeader, wantHeader)
	}
	if !bytes.Equal(wantPayload, gotPayload) {
		t.Errorf("VORBIS_COMMENT payload differs from the golden's")
	}

	wantPictureHeader, wantPicturePayload := blockHeaderAndPayload(t, goldenPath, 2)
	gotPictureHeader, gotPicturePayload := blockHeaderAndPayload(t, copyPath, 2)
	if !bytes.Equal(wantPictureHeader, gotPictureHeader) {
		t.Errorf("PICTURE header = % x, want % x", gotPictureHeader, wantPictureHeader)
	}
	if !bytes.Equal(wantPicturePayload, gotPicturePayload) {
		t.Errorf("PICTURE payload differs from the golden's")
	}
}

// TestWriteCommentSet asserts the emitted comment set key by key
// against golden.txt's recorded sequence, including the
// absence of a key for an absent value and the absence of ALBUM
// ARTISTS, a read-only style, anywhere in the output.
func TestWriteCommentSet(t *testing.T) {
	copyPath := copyFixture(t, filepath.Join("testdata", "golden.flac"))
	if err := Write(copyPath, goldenTagSet(), nil, 0o644); err != nil {
		t.Fatalf("Write: %v", err)
	}

	c, err := Parse(copyPath)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := commentsFrom(goldenComments...)
	if !reflect.DeepEqual(c.vorbisComment.Comments, want) {
		t.Errorf("comment set =\n%+v\nwant\n%+v", c.vorbisComment.Comments, want)
	}
	for _, c := range c.vorbisComment.Comments {
		if c.Name == "ALBUM ARTISTS" {
			t.Errorf("read-only style ALBUM ARTISTS present in a write's output")
		}
	}
}

// TestWriteRoundTripEveryBlockType covers a container carrying one
// block of every type, 0 through 6, plus one reserved type: every
// preserved payload survives byte for byte, in the original relative
// order, under a re-emitted header. The fixture comes from
// buildContainer, a helper that frames blocks the way the writer does,
// because no well-formed round-trip fixture can carry a reserved block
// type any other way.
func TestWriteRoundTripEveryBlockType(t *testing.T) {
	streamInfo := streamInfoPayload(48000, 2, 16, 1000)
	application := []byte("APPLpayload")
	seekTable := []byte{1, 2, 3, 4, 5}
	vcPayload := vorbisCommentPayload("existing vendor", []string{"TITLE=old"})
	cueSheet := []byte("cuesheetpayload")
	// Parse decodes a PICTURE block rather than only preserving it, so
	// this fixture needs a well-formed picture payload rather than
	// arbitrary bytes.
	picture := picturePayload(0, 0, "", 0, "", uint32(len([]byte("picturepayload"))), []byte("picturepayload"))
	reserved := []byte{0xDE, 0xAD, 0xBE, 0xEF}

	blocks := []testBlock{
		{Type: blockStreamInfo, Payload: streamInfo},
		{Type: blockPadding, Payload: make([]byte, 16)},
		{Type: 2, Payload: application},
		{Type: blockSeekTable, Payload: seekTable},
		{Type: blockVorbisComment, Payload: vcPayload},
		{Type: 5, Payload: cueSheet},
		{Type: 6, Payload: picture},
		{Type: 50, Last: true, Payload: reserved},
	}
	path := writeFixture(t, buildContainer(blocks, nil))

	if err := Write(path, TagSet{Title: new("new")}, nil, 0o644); err != nil {
		t.Fatalf("Write: %v", err)
	}

	c, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	wantOrder := []byte{blockStreamInfo, 2, blockSeekTable, blockVorbisComment, 5, 6, 50, blockPadding}
	if len(c.blocks) != len(wantOrder) {
		t.Fatalf("got %d blocks, want %d: %+v", len(c.blocks), len(wantOrder), c.blocks)
	}
	for i, b := range c.blocks {
		if b.typ != wantOrder[i] {
			t.Errorf("block %d: type = %d, want %d", i, b.typ, wantOrder[i])
		}
	}
	if !bytes.Equal(c.blocks[0].payload, streamInfo) {
		t.Errorf("STREAMINFO payload changed")
	}
	if !bytes.Equal(c.blocks[1].payload, application) {
		t.Errorf("APPLICATION payload changed")
	}
	if !bytes.Equal(c.blocks[2].payload, seekTable) {
		t.Errorf("SEEKTABLE payload changed")
	}
	if !bytes.Equal(c.blocks[4].payload, cueSheet) {
		t.Errorf("CUESHEET payload changed")
	}
	if !bytes.Equal(c.blocks[5].payload, picture) {
		t.Errorf("PICTURE payload changed")
	}
	if !bytes.Equal(c.blocks[6].payload, reserved) {
		t.Errorf("reserved-type payload changed")
	}
}

// TestWriteForeignKeyPreserved covers a fixture whose comment block
// carries a foreign key, one of the 69 never own: COPYRIGHT and
// ORGANIZATION, keys real taggers emit. A write asserts that
// key intact, with its value and its position, afterward.
func TestWriteForeignKeyPreserved(t *testing.T) {
	vcPayload := vorbisCommentPayload("vendor", []string{"COPYRIGHT=(c) someone", "TITLE=old", "ORGANIZATION=a label"})
	blocks := []testBlock{
		{Type: blockStreamInfo, Payload: streamInfoPayload(44100, 1, 16, 0)},
		{Type: blockVorbisComment, Payload: vcPayload},
		{Type: blockPadding, Last: true, Payload: make([]byte, 16)},
	}
	path := writeFixture(t, buildContainer(blocks, nil))

	if err := Write(path, TagSet{Title: new("new")}, nil, 0o644); err != nil {
		t.Fatalf("Write: %v", err)
	}

	c, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	// TITLE is one of the 69 keys, so its delete removes the loaded
	// TITLE=old wherever it sat and its write lands at the running
	// end, after the two foreign keys neither delete nor write ever
	// touches; COPYRIGHT and ORGANIZATION keep both their value and
	// their relative order.
	want := []comment{{Name: "COPYRIGHT", Value: "(c) someone"}, {Name: "ORGANIZATION", Value: "a label"}, {Name: "TITLE", Value: "new"}}
	if !reflect.DeepEqual(c.vorbisComment.Comments, want) {
		t.Errorf("comments = %+v, want %+v", c.vorbisComment.Comments, want)
	}
}

// TestWriteReplacesLowercaseTitleCaseInsensitively pins RFC 9639
// section 8.6's case-insensitive key match: a fixture whose comment block carries
// title=old in lowercase is replaced, rather than duplicated, by a
// write of the title field, leaving exactly one title comment.
func TestWriteReplacesLowercaseTitleCaseInsensitively(t *testing.T) {
	vcPayload := vorbisCommentPayload("vendor", []string{"title=old"})
	blocks := []testBlock{
		{Type: blockStreamInfo, Payload: streamInfoPayload(96000, 2, 24, 0)},
		{Type: blockVorbisComment, Payload: vcPayload},
		{Type: blockPadding, Last: true, Payload: make([]byte, 16)},
	}
	path := writeFixture(t, buildContainer(blocks, nil))

	if err := Write(path, TagSet{Title: new("new")}, nil, 0o644); err != nil {
		t.Fatalf("Write: %v", err)
	}

	c, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := []comment{{Name: "TITLE", Value: "new"}}
	if !reflect.DeepEqual(c.vorbisComment.Comments, want) {
		t.Errorf("comments = %+v, want %+v (exactly one title comment)", c.vorbisComment.Comments, want)
	}
}

// TestWriteCollidingPairLeavesPluralComments grades that writing both
// members of each colliding pair in one call leaves the plural's
// comments. All three colliding pairs are covered here at the
// surviving-comments level that Write owns; tagset_test.go covers
// serialize's order only.
func TestWriteCollidingPairLeavesPluralComments(t *testing.T) {
	tests := []struct {
		name string
		ts   TagSet
		want []comment
	}{
		{
			name: "AlbumType/AlbumTypes",
			ts:   TagSet{AlbumType: new("album"), AlbumTypes: []string{"album", "live"}},
			want: []comment{
				{Name: "RELEASETYPE", Value: "album"},
				{Name: "RELEASETYPE", Value: "live"},
				{Name: "MUSICBRAINZ_ALBUMTYPE", Value: "album"},
				{Name: "MUSICBRAINZ_ALBUMTYPE", Value: "live"},
			},
		},
		{
			name: "MBArtistID/MBArtistIDs",
			ts:   TagSet{MBArtistID: new("single-id"), MBArtistIDs: []string{"id-1", "id-2"}},
			want: []comment{
				{Name: "MUSICBRAINZ_ARTISTID", Value: "id-1"},
				{Name: "MUSICBRAINZ_ARTISTID", Value: "id-2"},
			},
		},
		{
			name: "MBAlbumArtistID/MBAlbumArtistIDs",
			ts:   TagSet{MBAlbumArtistID: new("single-id"), MBAlbumArtistIDs: []string{"id-1", "id-2"}},
			want: []comment{
				{Name: "MUSICBRAINZ_ALBUMARTISTID", Value: "id-1"},
				{Name: "MUSICBRAINZ_ALBUMARTISTID", Value: "id-2"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			blocks := []testBlock{
				{Type: blockStreamInfo, Payload: streamInfoPayload(22050, 1, 8, 0)},
				{Type: blockPadding, Last: true, Payload: make([]byte, 16)},
			}
			path := writeFixture(t, buildContainer(blocks, nil))

			if err := Write(path, tt.ts, nil, 0o644); err != nil {
				t.Fatalf("Write: %v", err)
			}

			c, err := Parse(path)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if !reflect.DeepEqual(c.vorbisComment.Comments, tt.want) {
				t.Errorf("comments = %+v, want %+v", c.vorbisComment.Comments, tt.want)
			}
		})
	}
}

// TestWriteBlockChainPaddingPolicy pins the padding policy: the block
// chain after a write reads exactly one PADDING block, 8 KiB, last,
// and writing twice over the same file yields the same padding as
// writing once. Every incoming PADDING block is dropped.
func TestWriteBlockChainPaddingPolicy(t *testing.T) {
	blocks := []testBlock{
		{Type: blockStreamInfo, Payload: streamInfoPayload(44100, 2, 24, 0)},
		{Type: blockPadding, Payload: make([]byte, 4096)},
		{Type: blockPadding, Last: true, Payload: make([]byte, 128)},
	}
	path := writeFixture(t, buildContainer(blocks, nil))

	if err := Write(path, TagSet{Title: new("A")}, nil, 0o644); err != nil {
		t.Fatalf("Write: %v", err)
	}
	sizeOnce, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}

	if err := Write(path, TagSet{Title: new("A")}, nil, 0o644); err != nil {
		t.Fatalf("second Write: %v", err)
	}
	sizeTwice, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if sizeOnce.Size() != sizeTwice.Size() {
		t.Errorf("file size after two writes = %d, after one write = %d", sizeTwice.Size(), sizeOnce.Size())
	}

	c, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	last := c.blocks[len(c.blocks)-1]
	paddingCount := 0
	for _, b := range c.blocks {
		if b.typ == blockPadding {
			paddingCount++
		}
	}
	if paddingCount != 1 {
		t.Errorf("PADDING block count = %d, want 1", paddingCount)
	}
	if last.typ != blockPadding || !last.last || len(last.payload) != 8192 {
		t.Errorf("trailing block = %+v, want PADDING, last=true, length=8192", last)
	}
}

// TestWriteFrameRegionUnchanged pins the frame region's byte-for-byte
// survival on a fixture carrying real
// frame bytes rather than the 42-byte template alone: the frame
// region's hash is equal before and after a write.
func TestWriteFrameRegionUnchanged(t *testing.T) {
	frame := bytes.Repeat([]byte{0xFF, 0xAB, 0x12, 0x34, 0x56}, 500)
	blocks := []testBlock{
		{Type: blockStreamInfo, Payload: streamInfoPayload(48000, 6, 16, 0)},
		{Type: blockPadding, Last: true, Payload: make([]byte, 16)},
	}
	path := writeFixture(t, buildContainer(blocks, frame))

	before := frameHash(t, path)
	if err := Write(path, TagSet{Title: new("A")}, nil, 0o644); err != nil {
		t.Fatalf("Write: %v", err)
	}
	after := frameHash(t, path)
	if before != after {
		t.Errorf("frame region hash changed: before %x, after %x", before, after)
	}

	c, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Equal(data[c.frameOffset:c.frameOffset+c.frameLength], frame) {
		t.Errorf("frame region bytes differ from the source frame")
	}
}

// TestWriteModeIsCallerMode asserts the renamed file carries the mode
// the caller passed, with a mode that is not 0600 (os.CreateTemp's
// default) and not the fixture's own default (0644).
func TestWriteModeIsCallerMode(t *testing.T) {
	blocks := []testBlock{
		{Type: blockStreamInfo, Payload: streamInfoPayload(44100, 2, 16, 0)},
		{Type: blockPadding, Last: true, Payload: make([]byte, 16)},
	}
	path := writeFixture(t, buildContainer(blocks, nil))

	const mode = 0o640
	if err := Write(path, TagSet{Title: new("A")}, nil, mode); err != nil {
		t.Fatalf("Write: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode().Perm() != mode {
		t.Errorf("mode = %o, want %o", info.Mode().Perm(), mode)
	}
}

// TestWriteVendorRewritePreservesLoaded pins the vendor's rewrite half: a
// container that already carries a VORBIS_COMMENT block keeps its
// loaded vendor exactly.
func TestWriteVendorRewritePreservesLoaded(t *testing.T) {
	vcPayload := vorbisCommentPayload("Some Existing Tagger 1.0", []string{"TITLE=old"})
	blocks := []testBlock{
		{Type: blockStreamInfo, Payload: streamInfoPayload(44100, 1, 16, 0)},
		{Type: blockVorbisComment, Payload: vcPayload},
		{Type: blockPadding, Last: true, Payload: make([]byte, 16)},
	}
	path := writeFixture(t, buildContainer(blocks, nil))

	if err := Write(path, TagSet{Title: new("new")}, nil, 0o644); err != nil {
		t.Fatalf("Write: %v", err)
	}
	c, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if c.vorbisComment.Vendor != "Some Existing Tagger 1.0" {
		t.Errorf("vendor = %q, want the preserved loaded vendor", c.vorbisComment.Vendor)
	}
}

// TestWriteVendorFreshOnCreatePrefixed pins the vendor's create half: a
// write into a container carrying no VORBIS_COMMENT block emits a
// fresh vendor carrying the dubplate prefix. The assertion is the
// prefix rather than the exact string, because a test binary and a
// release build report different versions.
func TestWriteVendorFreshOnCreatePrefixed(t *testing.T) {
	blocks := []testBlock{
		{Type: blockStreamInfo, Payload: streamInfoPayload(44100, 2, 24, 0)},
		{Type: blockPadding, Last: true, Payload: make([]byte, 16)},
	}
	path := writeFixture(t, buildContainer(blocks, nil))

	if err := Write(path, TagSet{Title: new("A")}, nil, 0o644); err != nil {
		t.Fatalf("Write: %v", err)
	}
	c, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !strings.HasPrefix(c.vorbisComment.Vendor, "dubplate ") {
		t.Errorf("vendor = %q, want a %q prefix", c.vorbisComment.Vendor, "dubplate ")
	}
}

// TestWriteNoCommentBlockInsertsAfterStreamInfo pins that a write
// into a container with no VORBIS_COMMENT block places the new block
// immediately after STREAMINFO, on a buildContainer fixture carrying
// STREAMINFO only, since the golden already has a block.
func TestWriteNoCommentBlockInsertsAfterStreamInfo(t *testing.T) {
	blocks := []testBlock{
		{Type: blockStreamInfo, Last: true, Payload: streamInfoPayload(44100, 2, 16, 0)},
	}
	path := writeFixture(t, buildContainer(blocks, nil))

	if err := Write(path, TagSet{Title: new("A")}, nil, 0o644); err != nil {
		t.Fatalf("Write: %v", err)
	}
	c, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(c.blocks) < 2 || c.blocks[0].typ != blockStreamInfo || c.blocks[1].typ != blockVorbisComment {
		t.Fatalf("block chain = %+v, want STREAMINFO then VORBIS_COMMENT", c.blocks)
	}
}

// TestEmitBlockPayloadBound grades emitBlock's length guard at its
// boundary: a block header's three-byte length field holds at most
// 16 MiB minus one, so a payload of exactly 16 MiB is refused. The
// bound is the literal 1<<24, not maxBlockPayload, so the test fails if
// the constant drifts.
func TestEmitBlockPayloadBound(t *testing.T) {
	const bound = 1 << 24
	buf := make([]byte, bound+1)
	tests := []struct {
		name    string
		length  int
		wantErr bool
	}{
		{"one byte under the bound", bound - 1, false},
		{"exactly at the bound", bound, true},
		{"one byte over the bound", bound + 1, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := emitBlock(io.Discard, blockPadding, true, buf[:tt.length])
			if tt.wantErr && !errors.Is(err, ErrMalformedContainer) {
				t.Errorf("emitBlock of %d bytes = %v, want errors.Is(err, ErrMalformedContainer)", tt.length, err)
			}
			if !tt.wantErr && err != nil {
				t.Errorf("emitBlock of %d bytes = %v, want nil", tt.length, err)
			}
		})
	}
}

// TestWriteRefusalNeverCreatesTempFile proves the container is
// validated before the target is ever opened for writing, on a
// directory Write itself cannot write into: if Write tried
// atomicfile.WriteStream's os.CreateTemp before Parse ran, this fixture
// would fail with a permission error instead of ErrMalformedContainer.
// A refusal that reports the right sentinel here proves the ordering a
// bytes-unchanged assertion alone cannot, because atomicfile.WriteStream
// cleans up its own temp file on any error regardless of when that
// error happens.
func TestWriteRefusalNeverCreatesTempFile(t *testing.T) {
	blocks := wellFormedBlocks()
	blocks[0].Payload = blocks[0].Payload[:30] // STREAMINFO not 34 bytes
	dir := t.TempDir()
	path := filepath.Join(dir, "fixture.flac")
	if err := os.WriteFile(path, buildContainer(blocks, nil), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	err := Write(path, TagSet{Title: new("A")}, nil, 0o644)
	if !errors.Is(err, ErrMalformedContainer) {
		t.Errorf("err = %v, want errors.Is(err, ErrMalformedContainer): a permission error here means the target directory was opened for writing before the container was validated", err)
	}
}

// TestWriteRefusals covers one refusal test per malformed shape,
// reusing TestParseRefusals's own fixture generators (container_test.go),
// each asserting the target file is unchanged on disk: a refusal never
// half-writes a file.
func TestWriteRefusals(t *testing.T) {
	tests := []struct {
		name    string
		data    func() []byte
		wantErr error
	}{
		{
			name: "second VORBIS_COMMENT block",
			data: func() []byte {
				blocks := wellFormedBlocks()
				dup := testBlock{Type: blockVorbisComment, Payload: vorbisCommentPayload("dup", []string{"X=Y"})}
				blocks = append(blocks[:2], append([]testBlock{dup}, blocks[2:]...)...)
				return buildContainer(blocks, nil)
			},
			wantErr: ErrMalformedContainer,
		},
		{
			name: "STREAMINFO not 34 bytes",
			data: func() []byte {
				blocks := wellFormedBlocks()
				blocks[0].Payload = blocks[0].Payload[:30]
				return buildContainer(blocks, nil)
			},
			wantErr: ErrMalformedContainer,
		},
		{
			name: "block after a header whose last-block flag is set",
			data: func() []byte {
				blocks := wellFormedBlocks()
				blocks[1].Last = true
				return buildContainer(blocks, nil)
			},
			wantErr: ErrMalformedContainer,
		},
		{
			name: "declared length running past the end",
			data: func() []byte {
				blocks := wellFormedBlocks()
				data := buildContainer(blocks, nil)
				headerOffset := len(flacSignature) + 4 + len(blocks[0].Payload)
				data[headerOffset+1] = 0xff
				return data
			},
			wantErr: ErrMalformedContainer,
		},
		{
			name: "comment field name above U+007E",
			data: func() []byte {
				blocks := wellFormedBlocks()
				blocks[1].Payload = vorbisCommentPayload("tagio test", []string{"X\x7f=y"})
				return buildContainer(blocks, nil)
			},
			wantErr: ErrMalformedContainer,
		},
		{
			name: "second SEEKTABLE block",
			data: func() []byte {
				blocks := wellFormedBlocks()
				st1 := testBlock{Type: blockSeekTable, Payload: []byte{1, 2, 3}}
				st2 := testBlock{Type: blockSeekTable, Payload: []byte{4, 5, 6}}
				blocks = append(blocks[:1], append([]testBlock{st1, st2}, blocks[1:]...)...)
				return buildContainer(blocks, nil)
			},
			wantErr: ErrMalformedContainer,
		},
		{
			name: "signature is not fLaC",
			data: func() []byte {
				data := buildContainer(wellFormedBlocks(), nil)
				data[0] = 'X'
				return data
			},
			wantErr: ErrUnsupportedContainer,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := tt.data()
			path := writeFixture(t, data)

			err := Write(path, TagSet{Title: new("A")}, nil, 0o644)
			if err == nil {
				t.Fatalf("Write: got nil error, want %v", tt.wantErr)
			}
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Write: err = %v, want errors.Is(err, %v)", err, tt.wantErr)
			}
			got, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatalf("read %s after refusal: %v", path, readErr)
			}
			if !bytes.Equal(got, data) {
				t.Errorf("target file changed on disk after a refused write")
			}
		})
	}
}

// TestWritePicturesNilLeavesExistingUntouched covers the pictures
// argument's leave-alone state on a file that already carries a picture: a nil picture set
// leaves the PICTURE block untouched byte for byte.
func TestWritePicturesNilLeavesExistingUntouched(t *testing.T) {
	copyPath := copyFixture(t, filepath.Join("testdata", "golden.flac"))
	wantHeader, wantPayload := blockHeaderAndPayload(t, copyPath, 2)

	if err := Write(copyPath, TagSet{Title: new("new title")}, nil, 0o644); err != nil {
		t.Fatalf("Write: %v", err)
	}

	gotHeader, gotPayload := blockHeaderAndPayload(t, copyPath, 2)
	if !bytes.Equal(wantHeader, gotHeader) {
		t.Errorf("PICTURE header = % x, want % x", gotHeader, wantHeader)
	}
	if !bytes.Equal(wantPayload, gotPayload) {
		t.Errorf("PICTURE payload changed by a nil picture set")
	}
}

// TestWritePicturesEmptySliceStrips covers the pictures argument's
// strip state on a file
// that already carries a picture: a non-nil empty set leaves no
// PICTURE block in the chain.
func TestWritePicturesEmptySliceStrips(t *testing.T) {
	copyPath := copyFixture(t, filepath.Join("testdata", "golden.flac"))

	if err := Write(copyPath, TagSet{Title: new("new title")}, []Picture{}, 0o644); err != nil {
		t.Fatalf("Write: %v", err)
	}

	c, err := Parse(copyPath)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	for _, b := range c.blocks {
		if b.typ == blockPicture {
			t.Fatalf("PICTURE block survived a non-nil empty picture set: %+v", c.blocks)
		}
	}
	if len(c.Pictures) != 0 {
		t.Errorf("got %d pictures, want 0", len(c.Pictures))
	}
}

// TestWriteEmptyPictureSetLeavesCommentsUnchanged proves the strip
// does not disturb the tags: a write with a non-nil empty picture set
// leaves every VORBIS_COMMENT behavior 8a's own merge-contract
// assertions already cover, graded here against the same golden
// comment sequence TestWriteCommentSet grades.
func TestWriteEmptyPictureSetLeavesCommentsUnchanged(t *testing.T) {
	copyPath := copyFixture(t, filepath.Join("testdata", "golden.flac"))

	if err := Write(copyPath, goldenTagSet(), []Picture{}, 0o644); err != nil {
		t.Fatalf("Write: %v", err)
	}

	c, err := Parse(copyPath)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := commentsFrom(goldenComments...)
	if !reflect.DeepEqual(c.vorbisComment.Comments, want) {
		t.Errorf("comment set =\n%+v\nwant\n%+v", c.vorbisComment.Comments, want)
	}
	if len(c.Pictures) != 0 {
		t.Errorf("got %d pictures, want 0 (strip)", len(c.Pictures))
	}
}

// TestWritePicturesReplaceTwoPictures covers the pictures argument's
// replace state: a
// two-picture set over a file that already carries one picture leaves
// exactly two PICTURE blocks, in the order passed, with both type
// indexes intact.
func TestWritePicturesReplaceTwoPictures(t *testing.T) {
	copyPath := copyFixture(t, filepath.Join("testdata", "golden.flac"))
	first := Picture{Type: 3, mediaType: "image/png", description: "front", Data: []byte{0x89, 'P', 'N', 'G', 0, 0, 0, 0}}
	second := Picture{Type: 4, mediaType: "image/jpeg", description: "back", Data: []byte{0xFF, 0xD8, 0xFF, 0, 0, 0}}

	if err := Write(copyPath, TagSet{Title: new("new title")}, []Picture{first, second}, 0o644); err != nil {
		t.Fatalf("Write: %v", err)
	}

	c, err := Parse(copyPath)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(c.Pictures) != 2 {
		t.Fatalf("got %d pictures, want 2: %+v", len(c.Pictures), c.Pictures)
	}
	if c.Pictures[0].Type != 3 || c.Pictures[1].Type != 4 {
		t.Errorf("Pictures = %+v, want type indexes [3 4] in order", c.Pictures)
	}
	pictureBlocks := 0
	for _, b := range c.blocks {
		if b.typ == blockPicture {
			pictureBlocks++
		}
	}
	if pictureBlocks != 2 {
		t.Errorf("PICTURE block count = %d, want 2", pictureBlocks)
	}
}

// TestWriteMediaTypeSniffOverridesDeclared pins that a picture whose
// declared media type disagrees with its data (a PNG blob declared
// image/jpeg) writes image/png, read back to prove the sniff overrides
// rather than defaults.
func TestWriteMediaTypeSniffOverridesDeclared(t *testing.T) {
	blocks := wellFormedBlocks()
	path := writeFixture(t, buildContainer(blocks, nil))

	png := Picture{Type: 3, mediaType: "image/jpeg", description: "cover", Data: []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0xAB, 0xCD}}
	if err := Write(path, TagSet{Title: new("A")}, []Picture{png}, 0o644); err != nil {
		t.Fatalf("Write: %v", err)
	}

	c, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(c.Pictures) != 1 {
		t.Fatalf("got %d pictures, want 1", len(c.Pictures))
	}
	if c.Pictures[0].mediaType != "image/png" {
		t.Errorf("MediaType = %q, want the sniffed %q, not the declared %q", c.Pictures[0].mediaType, "image/png", "image/jpeg")
	}
}

// TestWriteGeometryAlwaysZero pins the zeroed geometry at the full
// write pipeline: a
// picture carrying non-zero geometry writes zero for all four fields,
// asserted on the emitted block's own bytes and on the read-back round
// trip.
func TestWriteGeometryAlwaysZero(t *testing.T) {
	blocks := []testBlock{
		{Type: blockStreamInfo, Payload: streamInfoPayload(44100, 2, 16, 0)},
		{Type: blockVorbisComment, Payload: vorbisCommentPayload("vendor", []string{"TITLE=old"})},
		{Type: blockPadding, Last: true, Payload: make([]byte, 16)},
	}
	path := writeFixture(t, buildContainer(blocks, nil))

	p := Picture{Type: 3, mediaType: "image/png", description: "cover", width: 640, height: 480, depth: 24, colors: 16, Data: []byte{0x89, 'P', 'N', 'G', 0, 0, 0, 0}}
	if err := Write(path, TagSet{Title: new("A")}, []Picture{p}, 0o644); err != nil {
		t.Fatalf("Write: %v", err)
	}

	// STREAMINFO(0), VORBIS_COMMENT(1), PICTURE(2): the fixture carries
	// no incoming PICTURE block, so the new one lands right after
	// VORBIS_COMMENT.
	_, payload := blockHeaderAndPayload(t, path, 2)
	geomStart := 4 + 4 + len(p.mediaType) + 4 + len(p.description)
	geometry := payload[geomStart : geomStart+16]
	for _, b := range geometry {
		if b != 0 {
			t.Fatalf("geometry bytes = % x, want all zero", geometry)
		}
	}

	c, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(c.Pictures) != 1 {
		t.Fatalf("got %d pictures, want 1", len(c.Pictures))
	}
	got := c.Pictures[0]
	if got.width != 0 || got.height != 0 || got.depth != 0 || got.colors != 0 {
		t.Errorf("geometry = {%d %d %d %d}, want all zero", got.width, got.height, got.depth, got.colors)
	}
}

// TestWriteRefusalLeavesFileUnchanged covers the media-type sniff's
// refusing rows at the write level: a picture whose data sniffs to no recognized format
// refuses the write and leaves the target file unchanged on disk. The
// table covers the two prefix-only-sniff traps (RIFF WEBP without VP,
// a CR2-prefixed blob) plus a blob matching nothing.
func TestWriteRefusalLeavesFileUnchanged(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{"RIFF WEBP without VP at 12", []byte("RIFF\x00\x00\x00\x00WEBPAVIF")},
		{"CR2-prefixed", []byte{0x49, 0x49, 0x2A, 0x00, 0, 0, 0, 0, 'C', 'R'}},
		{"no match", []byte{0x01, 0x02, 0x03, 0x04}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := buildContainer(wellFormedBlocks(), nil)
			path := writeFixture(t, data)

			p := Picture{Type: 0, mediaType: "image/png", description: "d", Data: tt.data}
			err := Write(path, TagSet{Title: new("A")}, []Picture{p}, 0o644)
			if err == nil {
				t.Fatalf("Write: got nil error, want a refusal")
			}
			want := "tagio: " + path + ": picture 0: picture data matches no recognized image format"
			if err.Error() != want {
				t.Errorf("Write error = %q, want %q", err, want)
			}
			got, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatalf("read %s after refusal: %v", path, readErr)
			}
			if !bytes.Equal(got, data) {
				t.Errorf("target file changed on disk after a refused write")
			}
		})
	}
}

// TestCopyFrameRegionRefusesAShortSource proves a region longer than the
// file is an error rather than a silently truncated copy.
func TestCopyFrameRegionRefusesAShortSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "short.bin")
	if err := os.WriteFile(path, []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name           string
		offset, length int64
		wantErr        bool
		want           string
	}{
		{"region inside the file", 2, 5, false, "23456"},
		{"region ends at the file end", 4, 6, false, "456789"},
		{"region runs past the file end", 4, 7, true, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := copyFrameRegion(&out, path, tc.offset, tc.length)
			if (err != nil) != tc.wantErr {
				t.Fatalf("copyFrameRegion error = %v, want error %v", err, tc.wantErr)
			}
			if !tc.wantErr && out.String() != tc.want {
				t.Errorf("copied %q, want %q", out.String(), tc.want)
			}
		})
	}
}

// TestWriteBlockChainOrderPictureReplacedInPlace pins a picture
// replacement's placement on the golden, which already carries a picture: the
// emitted chain reads STREAMINFO, VORBIS_COMMENT, PICTURE, PADDING,
// with the picture replaced in place, exactly one PADDING block, 8
// KiB, last, and the frame region's hash unchanged.
func TestWriteBlockChainOrderPictureReplacedInPlace(t *testing.T) {
	copyPath := copyFixture(t, filepath.Join("testdata", "golden.flac"))
	before := frameHash(t, copyPath)

	if err := Write(copyPath, goldenTagSet(), []Picture{goldenPicture()}, 0o644); err != nil {
		t.Fatalf("Write: %v", err)
	}

	c, err := Parse(copyPath)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	assertBlockOrder(t, c, []byte{blockStreamInfo, blockVorbisComment, blockPicture, blockPadding})
	assertSinglePadding(t, c)
	if after := frameHash(t, copyPath); before != after {
		t.Errorf("frame region hash changed: before %x, after %x", before, after)
	}
}

// TestWriteBlockChainOrderPictureNewlyPlaced pins the picture placement
// rule on a container carrying no PICTURE block: the new picture lands
// after VORBIS_COMMENT and before the trailing PADDING block.
func TestWriteBlockChainOrderPictureNewlyPlaced(t *testing.T) {
	blocks := []testBlock{
		{Type: blockStreamInfo, Payload: streamInfoPayload(44100, 2, 16, 0)},
		{Type: blockVorbisComment, Payload: vorbisCommentPayload("existing vendor", []string{"TITLE=old"})},
		{Type: blockPadding, Last: true, Payload: make([]byte, 16)},
	}
	path := writeFixture(t, buildContainer(blocks, nil))

	if err := Write(path, TagSet{Title: new("new")}, []Picture{goldenPicture()}, 0o644); err != nil {
		t.Fatalf("Write: %v", err)
	}

	c, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	assertBlockOrder(t, c, []byte{blockStreamInfo, blockVorbisComment, blockPicture, blockPadding})
	assertSinglePadding(t, c)
}

// assertBlockOrder fails the test unless c.Blocks carries exactly
// want's types, in order.
func assertBlockOrder(t *testing.T, c Container, want []byte) {
	t.Helper()
	if len(c.blocks) != len(want) {
		t.Fatalf("got %d blocks, want %d: %+v", len(c.blocks), len(want), c.blocks)
	}
	for i, b := range c.blocks {
		if b.typ != want[i] {
			t.Errorf("block %d: type = %d, want %d", i, b.typ, want[i])
		}
	}
}

// assertSinglePadding fails the test unless c.blocks carries exactly
// one PADDING block, last, 8 KiB.
func assertSinglePadding(t *testing.T, c Container) {
	t.Helper()
	last := c.blocks[len(c.blocks)-1]
	count := 0
	for _, b := range c.blocks {
		if b.typ == blockPadding {
			count++
		}
	}
	if count != 1 {
		t.Errorf("PADDING block count = %d, want 1", count)
	}
	if last.typ != blockPadding || !last.last || len(last.payload) != 8192 {
		t.Errorf("trailing block = %+v, want PADDING, last=true, length=8192", last)
	}
}

// TestWriteDropsVorbisPictures pins that a picture kept in a
// VORBIS_COMMENT goes when the file's pictures are replaced or
// stripped, and survives a write that keeps them. The field names are
// matched without regard to case.
func TestWriteDropsVorbisPictures(t *testing.T) {
	keys := []string{"Metadata_Block_Picture=a", "coverart=b", "COVERARTMIME=image/png"}
	stripped := []string{"MYTAG=kept", "TITLE=t"}
	tests := []struct {
		name     string
		pictures []Picture
		want     []string
	}{
		{"replace", []Picture{{Type: 3, Data: []byte{0xFF, 0xD8, 0xFF}}}, stripped},
		{"strip", []Picture{}, stripped},
		{"keep", nil, append(append([]string(nil), keys...), stripped...)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeFixture(t, buildContainer([]testBlock{
				{Type: blockStreamInfo, Payload: streamInfoPayload(44100, 2, 16, 1000)},
				{Type: blockVorbisComment, Last: true, Payload: vorbisCommentPayload("v", append(append([]string(nil), keys...), "MYTAG=kept"))},
			}, nil))

			if err := Write(path, TagSet{Title: new("t")}, tt.pictures, 0o644); err != nil {
				t.Fatalf("Write: %v", err)
			}

			c, err := Parse(path)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if want := commentsFrom(tt.want...); !reflect.DeepEqual(c.vorbisComment.Comments, want) {
				t.Errorf("comment set =\n%+v\nwant\n%+v", c.vorbisComment.Comments, want)
			}
		})
	}
}
