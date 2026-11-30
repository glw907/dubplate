package fixture

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/engine/tagio"
)

const committedManifest = "../data/fixture/manifest.json"

// readTree maps every regular file under root, by slash path, to its bytes.
func readTree(t *testing.T, root string) map[string][]byte {
	t.Helper()
	files := make(map[string][]byte)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		files[filepath.ToSlash(rel)] = b
		return err
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return files
}

func TestBuildIsDeterministic(t *testing.T) {
	lib, err := Load(committedManifest)
	if err != nil {
		t.Fatalf("load committed manifest: %v", err)
	}
	want := 0
	for _, a := range lib.manifest.Albums {
		want += len(a.Tracks)
		if a.Cover != nil {
			want++
		}
	}
	if want < 20 {
		t.Fatalf("committed manifest declares %d files, want at least 20", want)
	}

	dirA, dirB := t.TempDir(), t.TempDir()
	digestA, err := lib.build(dirA)
	if err != nil {
		t.Fatalf("first build: %v", err)
	}
	digestB, err := lib.build(dirB)
	if err != nil {
		t.Fatalf("second build: %v", err)
	}
	filesA, filesB := readTree(t, dirA), readTree(t, dirB)
	if len(filesA) != want {
		t.Errorf("built %d files, manifest declares %d", len(filesA), want)
	}
	if !reflect.DeepEqual(filesA, filesB) {
		t.Errorf("two builds differ")
	}
	if digestA != digestB {
		t.Errorf("digests differ: %s and %s", digestA, digestB)
	}

	var lines []string
	for rel, b := range filesA {
		lines = append(lines, fmt.Sprintf("%s\t%d\t%x\n", rel, len(b), sha256.Sum256(b)))
	}
	slices.Sort(lines)
	if got := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(lines, "")))); digestA != got {
		t.Errorf("digest = %s, want %s over the sorted path, size, sha256 lines", digestA, got)
	}
}

func TestBuildRoundTripsEveryTrack(t *testing.T) {
	lib, err := Load(committedManifest)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	dir := t.TempDir()
	if _, err := lib.build(dir); err != nil {
		t.Fatalf("build: %v", err)
	}
	tracks := 0
	for _, a := range lib.manifest.Albums {
		for _, tr := range a.Tracks {
			tracks++
			path := filepath.Join(dir, filepath.FromSlash(tr.Path))
			built, err := tagio.Parse(path)
			if err != nil {
				t.Errorf("%s: parse: %v", tr.Path, err)
				continue
			}
			// An empty list leaves nothing on disk and reads back
			// absent, so the comparison treats the two as one.
			if got := built.Tags(); !reflect.DeepEqual(emptyListsNil(got), emptyListsNil(tr.Tags)) {
				t.Errorf("%s: tags read back differ from the manifest\n got %+v\nwant %+v", tr.Path, got, tr.Tags)
			}

			seedPath := filepath.Join("..", "data", "fixture", "seeds", tr.Seed)
			builtVendor, seedVendor := vendorOf(t, path), vendorOf(t, seedPath)
			if builtVendor != seedVendor || !strings.HasPrefix(seedVendor, "reference libFLAC") {
				t.Errorf("%s: vendor %q, want the seed's %q", tr.Path, builtVendor, seedVendor)
			}

			wantPictures := 0
			if tr.PictureSeed != "" {
				wantPictures = 1
			}
			if len(built.Pictures) != wantPictures {
				t.Errorf("%s: %d pictures, want %d", tr.Path, len(built.Pictures), wantPictures)
			} else if wantPictures == 1 && !bytes.Equal(built.Pictures[0].Data, lib.seeds[tr.PictureSeed]) {
				t.Errorf("%s: embedded picture differs from seed %s", tr.Path, tr.PictureSeed)
			}
		}
	}
	if tracks < 20 {
		t.Errorf("round-tripped %d tracks, want at least 20", tracks)
	}
}

// emptyListsNil returns ts with every empty list member set to nil.
func emptyListsNil(ts tagio.TagSet) tagio.TagSet {
	v := reflect.ValueOf(&ts).Elem()
	for _, f := range v.Fields() {
		if f.Kind() == reflect.Slice && f.Len() == 0 {
			f.SetZero()
		}
	}
	return ts
}

func TestCommittedFixtureStaysUnderBudget(t *testing.T) {
	var total int64
	err := filepath.WalkDir("../data/fixture", func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		total += info.Size()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if total == 0 || total >= 512*1024 {
		t.Errorf("committed fixture bytes = %d, want between 1 and %d", total, 512*1024-1)
	}
}

// vorbisCommentBlock is VORBIS_COMMENT's block type (RFC 9639 section 8.1).
const vorbisCommentBlock = 4

// rawBlock is one metadata block as its header framed it.
type rawBlock struct {
	typ     byte
	payload []byte
}

// readBlocks cuts src's metadata chain into its blocks, walking each
// header's 24-bit length through the one that sets the last-block flag
// (RFC 9639 section 8.1), and returns them with the file's bytes and the
// offset where its audio frames begin.
func readBlocks(t *testing.T, src string) (blocks []rawBlock, raw []byte, frames int) {
	t.Helper()
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	off := 4
	for {
		header := raw[off]
		n := int(raw[off+1])<<16 | int(raw[off+2])<<8 | int(raw[off+3])
		blocks = append(blocks, rawBlock{typ: header & 0x7f, payload: raw[off+4 : off+4+n]})
		off += 4 + n
		if header&0x80 != 0 {
			return blocks, raw, off
		}
	}
}

// vendorOf returns the vendor string opening src's VORBIS_COMMENT block,
// framed by a little-endian length (RFC 9639 section 8.6).
func vendorOf(t *testing.T, src string) string {
	t.Helper()
	blocks, _, _ := readBlocks(t, src)
	for _, b := range blocks {
		if b.typ == vorbisCommentBlock {
			n := binary.LittleEndian.Uint32(b.payload[:4])
			return string(b.payload[4 : 4+n])
		}
	}
	t.Fatalf("%s carries no VORBIS_COMMENT block", src)
	return ""
}

func TestSeedManifestDigestIsUnchanged(t *testing.T) {
	lib, err := Load(committedManifest)
	if err != nil {
		t.Fatal(err)
	}
	got, err := lib.build(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got != seedLibraryDigest {
		t.Errorf("seed library digest = %s, want %s", got, seedLibraryDigest)
	}
}
