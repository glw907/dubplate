package copies

import (
	"bytes"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// roomy is a space reader that answers half a file system free, so a
// test that is not about the floor never meets the host's.
func roomy(string) (space, error) {
	return space{size: 1000, free: 500}, nil
}

// readings returns a space reader that answers each of free in turn, of
// a 1,000-byte file system, and fails t when asked for more.
func readings(t *testing.T, free ...uint64) func(string) (space, error) {
	return func(string) (space, error) {
		if len(free) == 0 {
			t.Error("free space read more often than the test planned")
			return space{}, errors.New("no reading left")
		}
		next := free[0]
		free = free[1:]
		return space{size: 1000, free: next}, nil
	}
}

// testEncoder returns the Encoder [NewEncoder] makes over leaf, with
// roomy space, a discarded log, and program in ffmpeg's place.
func testEncoder(leaf, program string) *Encoder {
	e := NewEncoder(EncoderConfig{Leaf: &Leaf{dir: leaf}, Logger: slog.New(slog.DiscardHandler)})
	e.program = program
	e.readSpace = roomy
	return e
}

// captureLog sends e's log to the returned buffer, one line a record.
func captureLog(e *Encoder) *bytes.Buffer {
	var logged bytes.Buffer
	e.logger = slog.New(slog.NewTextHandler(&logged, nil))
	return &logged
}

// wantRecords fails t unless logged holds n records.
func wantRecords(t *testing.T, logged *bytes.Buffer, n int, when string) {
	t.Helper()
	if got := strings.Count(logged.String(), "\n"); got != n {
		t.Errorf("%d log records %s, want %d:\n%s", got, when, n, logged)
	}
}

// copyFiles returns the names in key's directory under leaf, sorted.
func copyFiles(t *testing.T, leaf string, key []byte) []string {
	t.Helper()
	name := hex.EncodeToString(key)
	entries, err := os.ReadDir(filepath.Join(leaf, name[:2], name))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// TestCopySizeCap holds the cap each copy is written under. The fixture
// is 10 seconds long, so its 256 kbps MP3 is about 320,000 bytes and
// every other rung is under 250,000.
func TestCopySizeCap(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatalf("ffmpeg is required: %v", err)
	}
	src, err := filepath.Abs(fixture)
	if err != nil {
		t.Fatal(err)
	}
	allSix := []string{"128.mp3", "128.ogg", "192.mp3", "256.mp3", "64.ogg", "96.ogg"}

	t.Run("each output carries the limit", func(t *testing.T) {
		program, log := fakeFFmpeg(t, "")
		if err := testEncoder(t.TempDir(), program).encode(t.Context(), src, fixtureKey); err != nil {
			t.Fatalf("encode: %v", err)
		}
		runs := runLines(t, log)
		if len(runs) != 1 {
			t.Fatalf("%d ffmpeg runs, want 1", len(runs))
		}
		// ffmpeg applies an output option to the next output only, so the
		// limit must stand among each output's own arguments.
		outputs := strings.Split(runs[0], ".tmp")
		if len(outputs) != 7 || outputs[6] != "" {
			t.Fatalf("the run names %d outputs, want 6: %q", len(outputs)-1, runs[0])
		}
		for i, args := range outputs[:6] {
			if got := strings.Count(args, " -fs 536870912 "); got != 1 {
				t.Errorf("output %d carries the limit %d times, want once: %q", i, got, args)
			}
		}
	})

	t.Run("a rung past the cap fails the track", func(t *testing.T) {
		leaf := t.TempDir()
		e := testEncoder(leaf, ffmpeg)
		e.maxCopyBytes = 300_000
		e.sweepTracks(t.Context(), []track{{key: fixtureKey, path: src}})

		if got, want := copyFiles(t, leaf, fixtureKey), []string{"failed"}; !slices.Equal(got, want) {
			t.Fatalf("the track's directory holds %q, want %q", got, want)
		}
		name := hex.EncodeToString(fixtureKey)
		reason, err := os.ReadFile(filepath.Join(leaf, name[:2], name, "failed"))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range allSix {
			if got, want := strings.Contains(string(reason), file), file == "256.mp3"; got != want {
				t.Errorf("the error names %s: %v, want %v: %q", file, got, want, reason)
			}
		}
	})

	t.Run("the shipped cap makes all six", func(t *testing.T) {
		leaf := t.TempDir()
		testEncoder(leaf, ffmpeg).sweepTracks(t.Context(), []track{{key: fixtureKey, path: src}})
		if got := copyFiles(t, leaf, fixtureKey); !slices.Equal(got, allSix) {
			t.Errorf("the track's directory holds %q, want %q", got, allSix)
		}
	})
}

// TestFreeSpaceFloor holds the free space an encode needs: the reader,
// the edge of the floor, a reading before every encode, and the doctor
// row.
func TestFreeSpaceFloor(t *testing.T) {
	tracks := []track{
		{key: bytes.Repeat([]byte{0x01}, 16), path: "/music/a.flac"},
		{key: bytes.Repeat([]byte{0x02}, 16), path: "/music/b.flac"},
		{key: bytes.Repeat([]byte{0x03}, 16), path: "/music/c.flac"},
	}

	t.Run("the real reader", func(t *testing.T) {
		e := NewEncoder(EncoderConfig{Leaf: &Leaf{dir: t.TempDir()}, Logger: slog.New(slog.DiscardHandler)})
		got, err := e.readSpace(e.dir)
		if err != nil {
			t.Fatalf("read space: %v", err)
		}
		if got.size == 0 || got.free > got.size {
			t.Errorf("space = %+v, want a size above 0 and free space at most the size", got)
		}
		if _, err := e.readSpace(filepath.Join(e.dir, "absent")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("space of an absent path = %v, want it to wrap fs.ErrNotExist", err)
		}
	})

	for _, tt := range []struct {
		name string
		free uint64
		runs int
	}{
		{"exactly 10 percent encodes", 100, 1},
		{"one byte less does not", 99, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			program, log := fakeFFmpeg(t, "")
			leaf := t.TempDir()
			e := testEncoder(leaf, program)
			e.readSpace = readings(t, tt.free)
			e.sweepTracks(t.Context(), tracks[:1])
			if got := len(runLines(t, log)); got != tt.runs {
				t.Errorf("%d ffmpeg runs, want %d", got, tt.runs)
			}
			// A held track is not a failed one.
			if slices.Contains(copyFiles(t, leaf, tracks[0].key), "failed") {
				t.Error("the track is marked failed")
			}
		})
	}

	t.Run("a sweep stops once under the floor", func(t *testing.T) {
		program, log := fakeFFmpeg(t, "")
		e := testEncoder(t.TempDir(), program)
		logged := captureLog(e)
		e.readSpace = readings(t, 500, 90)
		e.sweepTracks(t.Context(), tracks)
		if got := len(runLines(t, log)); got != 1 {
			t.Errorf("%d ffmpeg runs, want 1", got)
		}
		wantRecords(t, logged, 1, "after the first held sweep")
		if !strings.Contains(logged.String(), "free_bytes=90") {
			t.Errorf("the record does not give free_bytes=90:\n%s", logged)
		}

		// A later sweep still under the floor stays quiet; with room again
		// the held tracks encode, and the next hold is logged.
		e.readSpace = readings(t, 90)
		e.sweepTracks(t.Context(), tracks)
		wantRecords(t, logged, 1, "after a second held sweep")
		e.readSpace = readings(t, 500, 90)
		e.sweepTracks(t.Context(), tracks)
		if got := len(runLines(t, log)); got != 2 {
			t.Errorf("%d ffmpeg runs once there is room, want 2", got)
		}
		wantRecords(t, logged, 2, "after a second hold")
	})

	t.Run("an unread file system holds encodes", func(t *testing.T) {
		program, log := fakeFFmpeg(t, "")
		e := testEncoder(t.TempDir(), program)
		logged := captureLog(e)
		e.readSpace = func(string) (space, error) { return space{}, errors.New("planted") }
		e.sweepTracks(t.Context(), tracks)
		if got := len(runLines(t, log)); got != 0 {
			t.Errorf("%d ffmpeg runs, want 0", got)
		}
		wantRecords(t, logged, 1, "after an unread volume")
		if !strings.Contains(logged.String(), "planted") {
			t.Errorf("the record does not name the error:\n%s", logged)
		}
	})

	t.Run("the doctor row", func(t *testing.T) {
		leaf := t.TempDir()
		keys := [][]byte{tracks[0].key, tracks[1].key}
		for _, tt := range []struct {
			free uint64
			want string
		}{
			{100, "2 tracks: 2 without copies, 0 failed"},
			{99, "2 tracks: 2 without copies, 0 failed; under 10 percent of the file system is free, so no new copy is made"},
		} {
			status, failed := copiesStatus(leaf, keys, readings(t, tt.free))
			if status != tt.want || failed {
				t.Errorf("with %d of 1000 bytes free, copiesStatus = %q, %v; want %q, false", tt.free, status, failed, tt.want)
			}
		}
		status, failed := copiesStatus(leaf, keys, func(string) (space, error) { return space{}, errors.New("planted") })
		if want := "2 tracks: 2 without copies, 0 failed; planted"; status != want || !failed {
			t.Errorf("with no reading, copiesStatus = %q, %v; want %q, true", status, failed, want)
		}
	})
}
