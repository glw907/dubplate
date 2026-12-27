package gate

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/reject"
)

const countLimit = 5

// manyEntries returns an archive of n empty tracks.
func manyEntries(t *testing.T, n int) []byte {
	t.Helper()
	f := newZIPFixture(t)
	for i := range n {
		f.file(fmt.Sprintf("%02d.flac", i), "")
	}
	return f.bytes()
}

// understated rewrites the end record to claim a single entry, as a hostile
// archive does to slip past a count read from it.
func understated(b []byte) []byte {
	c := bytes.Clone(b)
	end := len(c) - 22 // the writer emits no archive comment
	binary.LittleEndian.PutUint16(c[end+8:], 1)
	binary.LittleEndian.PutUint16(c[end+10:], 1)
	return c
}

// zip64Claiming appends a zip64 end record claiming one entry and points the
// end record at it, the archive the verification probe read 196,609 entries
// from.
func zip64Claiming(b []byte) []byte { return zip64Records(b, 1) }

// zip64Records is zip64Claiming for a record claiming n entries, which
// archive/zip trusts for the size of the slice it preallocates.
func zip64Records(b []byte, n uint64) []byte {
	end := len(b) - 22
	dirSize := binary.LittleEndian.Uint32(b[end+12:])
	dirOffset := binary.LittleEndian.Uint32(b[end+16:])

	rec := make([]byte, 56)
	binary.LittleEndian.PutUint32(rec[0:], 0x06064b50)
	binary.LittleEndian.PutUint64(rec[4:], 44)
	binary.LittleEndian.PutUint64(rec[24:], n+1) // entries on this disk: unequal, so only offset 32 passes
	binary.LittleEndian.PutUint64(rec[32:], n)   // entries
	binary.LittleEndian.PutUint64(rec[40:], uint64(dirSize))
	binary.LittleEndian.PutUint64(rec[48:], uint64(dirOffset))

	loc := make([]byte, 20)
	binary.LittleEndian.PutUint32(loc[0:], 0x07064b50)
	binary.LittleEndian.PutUint64(loc[8:], uint64(end))
	binary.LittleEndian.PutUint32(loc[16:], 1)

	tail := bytes.Clone(b[end:])
	binary.LittleEndian.PutUint16(tail[8:], 0xffff)
	binary.LittleEndian.PutUint16(tail[10:], 0xffff)

	out := bytes.Clone(b[:end])
	out = append(out, rec...)
	out = append(out, loc...)
	return append(out, tail...)
}

// badZip64Probe returns an archive whose end record points the directory
// at offset 0, where a header with a saturated size and no zip64 extra
// sits, followed by the real directory. archive/zip refuses that header, so
// it keeps the prefix the end record implies and reads every real header;
// a probe that only checks the signature takes the header for a one-entry
// directory.
func badZip64Probe(t *testing.T, n int) []byte {
	t.Helper()
	b := manyEntries(t, n)
	end := len(b) - 22
	dirSize := int(binary.LittleEndian.Uint32(b[end+12:]))
	dir := b[end-dirSize : end]

	bad := make([]byte, directoryHeaderLen+4)
	binary.LittleEndian.PutUint32(bad, directoryHeaderSignature)
	binary.LittleEndian.PutUint32(bad[24:], 0xffffffff)        // uncompressed size, kept in the zip64 extra field
	binary.LittleEndian.PutUint16(bad[30:], 4)                 // the extra field's length
	binary.LittleEndian.PutUint16(bad[directoryHeaderLen:], 1) // zip64 extra field, whose 0 bytes cannot hold the size

	tail := bytes.Clone(b[end:])
	binary.LittleEndian.PutUint32(tail[12:], uint32(len(dir)))
	binary.LittleEndian.PutUint32(tail[16:], 0) // the directory "starts" at the bad header

	out := append(bytes.Clone(bad), bytes.Repeat([]byte{'x'}, directoryHeaderLen)...) // not a header
	out = append(out, dir...)
	return append(out, tail...)
}

func prefixed(b []byte) []byte {
	return append(bytes.Repeat([]byte("#!/bin/sh\n"), 10), b...)
}

func TestWalkZIPCountsCentralDirectoryHeaders(t *testing.T) {
	p := zipPolicy()
	p.MaxFiles = countLimit

	tests := []struct {
		name string
		zip  []byte
		want reject.Code // empty: the walk passes
	}{
		{"at the limit", manyEntries(t, countLimit), ""},
		{"one over the limit", manyEntries(t, countLimit+1), reject.TooManyFiles},
		{"an end record that understates the count", understated(manyEntries(t, countLimit+1)), reject.TooManyFiles},
		{"a zip64 end record that claims one entry", zip64Claiming(manyEntries(t, countLimit+1)), reject.TooManyFiles},
		{"a prefix before the archive", prefixed(manyEntries(t, countLimit+1)), reject.TooManyFiles},
		{"a prefixed archive at the limit", prefixed(manyEntries(t, countLimit)), ""},
		{"a probe header the standard reader refuses", badZip64Probe(t, countLimit+3), reject.TooManyFiles},
		// archive/zip preallocates the zip64 record's count, so a record
		// claiming more than the limit is refused whatever it holds.
		{"a zip64 record claiming more entries than the limit", zip64Records(manyEntries(t, 1), 1<<20), reject.TooManyFiles},
		{"a zip64 record claiming exactly the limit", zip64Records(manyEntries(t, countLimit), countLimit), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, w, err := walkStaged(t, tt.zip, p, UnitAlbum)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("walk: %v", err)
				}
				if len(w.Members) != countLimit {
					t.Errorf("members = %d, want %d", len(w.Members), countLimit)
				}
				return
			}
			wantRefusal(t, err, tt.want, "")
		})
	}
}

// TestScanHeaders holds the count at its boundary, on an
// archive the standard reader would hold in memory header by header.
func TestScanHeaders(t *testing.T) {
	data := manyEntries(t, countLimit+1)
	r := &recordedReaderAt{r: bytes.NewReader(data)}
	starts, _, err := directoryStarts(r, int64(len(data)))
	if err != nil || len(starts) != 1 {
		t.Fatalf("directoryStarts = %v, %v, want one offset", starts, err)
	}
	start := starts[0]
	if got := scanHeaders(r, int64(len(data)), start, countLimit); got != reject.TooManyFiles {
		t.Errorf("scanHeaders = %q, want too_many_files for one header over the limit", got)
	}
	if got := scanHeaders(r, int64(len(data)), start, countLimit+1); got != "" {
		t.Errorf("scanHeaders = %q at exactly the limit, want none", got)
	}
	if zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err != nil || len(zr.File) != countLimit+1 {
		t.Errorf("the standard reader reads %d entries, %v: the fixture is not what the test says", len(zr.File), err)
	}
}

func TestDirectoryStarts(t *testing.T) {
	data := manyEntries(t, 2)
	end := len(data) - 22
	dirOffset := int64(binary.LittleEndian.Uint32(data[end+16:]))

	tests := []struct {
		name string
		data []byte
		want []int64
		err  bool
	}{
		{"a plain archive", data, []int64{dirOffset}, false},
		{"a prefixed archive", prefixed(data), []int64{dirOffset + 100}, false},
		{"a zip64 end record", zip64Claiming(data), []int64{dirOffset}, false},
		// 50 bytes of header and 46 of junk put the real directory at 96;
		// the unprefixed reading is the header at 0.
		{"a probe header only archive/zip can refuse", badZip64Probe(t, 3), []int64{96, 0}, false},
		{"not an archive", []byte("plainly not a zip"), nil, true},
		{"an empty file", nil, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _, err := directoryStarts(bytes.NewReader(tt.data), int64(len(tt.data)))
			if (err != nil) != tt.err || !slices.Equal(got, tt.want) {
				t.Errorf("directoryStarts = %v, %v, want %v, error %t", got, err, tt.want, tt.err)
			}
		})
	}
}

// BenchmarkWalkZIPDeepNames is the prefix check's worst archive under the
// directory cap: 127 member names of 65,000 bytes, each "a/" repeated, so
// each name holds 32,500 slashes. A check that hashes every prefix again
// does about 10^11 bytes of work on it.
func BenchmarkWalkZIPDeepNames(b *testing.B) {
	f := newZIPFixture(b)
	deep := strings.Repeat("a/", 32_499)
	for i := range 127 {
		f.file(fmt.Sprintf("%s%03d.flac", deep, i), "a")
	}
	data := f.bytes()
	p := zipPolicy()
	p.MaxFiles = 200
	p.MaxPathDepth = 32_500 // The default refuses a deep name before the prefix check.
	for b.Loop() {
		if _, err := walkZIP(bytes.NewReader(data), int64(len(data)), p, UnitAlbum); err != nil {
			b.Fatal(err)
		}
	}
}

// TestDirectoryBytes holds #87's directory cap: an archive whose central
// directory runs past 8 MiB is unpack_failed before archive/zip allocates a
// name, extra field, or comment, though its entry count is within MaxFiles
// and every member is valid. Each entry carries a 65,000-byte comment, so
// 130 entries are about 8.46 MB of directory and 128 about 8.33 MB, under
// the cap's 8,388,608 bytes.
func TestDirectoryBytes(t *testing.T) {
	comment := strings.Repeat("c", 65000)
	commented := func(t *testing.T, n int) []byte {
		f := newZIPFixture(t)
		for i := range n {
			h := &zip.FileHeader{Name: fmt.Sprintf("%03d.flac", i), Method: zip.Store, Comment: comment}
			w, err := f.w.CreateHeader(h)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte("a")); err != nil {
				t.Fatal(err)
			}
		}
		return f.bytes()
	}
	p := zipPolicy()
	p.MaxFiles = 200

	t.Run("past the cap", func(t *testing.T) {
		_, w, err := walkStaged(t, commented(t, 130), p, UnitAlbum)
		if w != nil {
			t.Fatal("WalkZIP returned a walk, want a refusal")
		}
		wantRefusal(t, err, reject.UnpackFailed, "")
	})
	// An end record that understates the directory's size by a byte claims a
	// one-byte prefix. The prefixed start lands inside a header, and
	// archive/zip reads from the unprefixed one, the second start, where the
	// whole directory sits.
	t.Run("past the cap, at the unprefixed start", func(t *testing.T) {
		data := commented(t, 130)
		end := len(data) - directoryEndLen
		binary.LittleEndian.PutUint32(data[end+12:], binary.LittleEndian.Uint32(data[end+12:])-1)
		dirOffset := int64(binary.LittleEndian.Uint32(data[end+16:]))
		starts, _, err := directoryStarts(bytes.NewReader(data), int64(len(data)))
		if err != nil || !slices.Equal(starts, []int64{dirOffset + 1, dirOffset}) {
			t.Fatalf("directoryStarts = %v, %v, want the prefixed start, then %d", starts, err, dirOffset)
		}
		_, w, err := walkStaged(t, data, p, UnitAlbum)
		if w != nil {
			t.Fatal("WalkZIP returned a walk, want a refusal")
		}
		wantRefusal(t, err, reject.UnpackFailed, "")
	})
	t.Run("under the cap", func(t *testing.T) {
		_, w, err := walkStaged(t, commented(t, 128), p, UnitAlbum)
		if err != nil {
			t.Fatalf("WalkZIP = %v, want a pass", err)
		}
		if len(w.Members) != 128 {
			t.Errorf("members = %d, want 128", len(w.Members))
		}
	})
}
