package copies

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fixtureKey stands in for the fixture's audio key. The encoder never
// reads a key's bytes, only names a directory by them.
var fixtureKey = []byte{0x3f, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f}

// The fixture is a 440 Hz mono sine at 44.1 kHz whose 441,547 samples
// fill no whole frame of either codec, made by
//
//	ffmpeg -f lavfi -i "aevalsrc=0.01*sin(2*PI*440*t):s=44100:d=10.0124" \
//	  -ac 1 -sample_fmt s16 -compression_level 12 -map_metadata -1 \
//	  -fflags +bitexact -flags:a +bitexact sine-441547.flac
const (
	fixture         = "testdata/sine-441547.flac"
	fixtureSamples  = 441547
	fixtureAt48kHz  = 480596 // ceil(441547 * 48000 / 44100)
	infoFrameWindow = 4096
)

// TestCopiesAreGapless encodes the fixture with the ffmpeg on PATH and
// decodes each copy back. An MP3 copy carries no ID3 tag. An MP3 copy decodes to the source's samples
// only when ffmpeg wrote its Info frame, which it does only to a
// seekable file, and an Opus copy to the source's length at 48 kHz.
// ffmpeg's absence fails the test, so a green CI run proves CI's build.
func TestCopiesAreGapless(t *testing.T) {
	program, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatalf("ffmpeg is required: %v", err)
	}
	leaf := t.TempDir()
	e := copyCapEncoder(leaf, program)
	src, err := filepath.Abs(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.encode(t.Context(), src, fixtureKey); err != nil {
		t.Fatalf("encode: %v", err)
	}

	for _, r := range rungs {
		t.Run(r.file(), func(t *testing.T) {
			path := filepath.Join(leaf, "3f", hex.EncodeToString(fixtureKey), r.file())
			want := fixtureAt48kHz
			if r.ext == ".mp3" {
				want = fixtureSamples
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if bytes.HasPrefix(data, []byte("ID3")) {
					t.Errorf("%s starts with an ID3 tag; a copy carries none", r.file())
				}
				if !bytes.Contains(data[:min(len(data), infoFrameWindow)], []byte("Info")) {
					t.Errorf("%s has no Info frame in its first %d bytes", r.file(), infoFrameWindow)
				}
			}
			if got := decodedSamples(t, program, path); got != want {
				t.Errorf("%s decodes to %d samples, want %d", r.file(), got, want)
			}
		})
	}
}

// TestCopiesCarryNoTags tags the fixture with a title and an artist and
// encodes it. No copy carries either, nor an encoder tag: ffmpeg applies
// an output option to the next output only, so each rung needs its own.
func TestCopiesCarryNoTags(t *testing.T) {
	program, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatalf("ffmpeg is required: %v", err)
	}
	src := filepath.Join(t.TempDir(), "tagged.flac")
	tag := exec.CommandContext(t.Context(), program, "-nostdin", "-v", "error", "-i", fixture,
		"-metadata", "title=PLANTEDTITLE", "-metadata", "artist=PLANTEDARTIST", "-c", "copy", src)
	if out, err := tag.CombinedOutput(); err != nil {
		t.Fatalf("tag the fixture: %v: %s", err, out)
	}
	leaf := t.TempDir()
	e := copyCapEncoder(leaf, program)
	if err := e.encode(t.Context(), src, fixtureKey); err != nil {
		t.Fatalf("encode: %v", err)
	}
	for _, r := range rungs {
		data, err := os.ReadFile(filepath.Join(leaf, "3f", hex.EncodeToString(fixtureKey), r.file()))
		if err != nil {
			t.Fatal(err)
		}
		for _, planted := range []string{"PLANTED", "encoder="} {
			if bytes.Contains(data, []byte(planted)) {
				t.Errorf("%s carries %q", r.file(), planted)
			}
		}
	}
}

// decodedSamples decodes path to 16-bit mono PCM with program and
// counts the samples.
func decodedSamples(t *testing.T, program, path string) int {
	t.Helper()
	var pcm, stderr bytes.Buffer
	cmd := exec.CommandContext(t.Context(), program, "-nostdin", "-v", "error", "-i", path,
		"-map", "0:a", "-ac", "1", "-f", "s16le", "-")
	cmd.Stdout, cmd.Stderr = &pcm, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("decode %s: %v: %s", path, err, stderr.String())
	}
	return pcm.Len() / 2
}

// fakeFFmpeg writes a program that stands in for ffmpeg. It adds a line
// holding its arguments to log, writes a few bytes to every argument
// ending in .tmp, as ffmpeg would begin its outputs, and then runs tail,
// or exits 0 when tail is "".
func fakeFFmpeg(t *testing.T, tail string) (program, log string) {
	t.Helper()
	dir := t.TempDir()
	program, log = filepath.Join(dir, "ffmpeg"), filepath.Join(dir, "runs")
	script := "#!/bin/sh\necho \"$*\" >> " + log +
		"\nfor a; do case $a in *.tmp) printf partial > \"$a\";; esac; done\n" + tail + "\n"
	if err := os.WriteFile(program, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return program, log
}

// copyCapRuns returns [fakeFFmpeg]'s log, one element a run.
func copyCapRuns(t *testing.T, log string) []string {
	t.Helper()
	data, err := os.ReadFile(log)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// TestEncodeFails runs a stand-in for ffmpeg that writes part of every
// output and then fails, by a nonzero exit or by being killed when the
// encode's context ends. Neither leaves a file at a copy's path or a
// temporary file behind.
func TestEncodeFails(t *testing.T) {
	for _, mode := range []string{"nonzero exit", "killed"} {
		t.Run(mode, func(t *testing.T) {
			leaf := t.TempDir()
			tail := "exit 3"
			if mode == "killed" {
				tail = "exec sleep 30"
			}
			program, _ := fakeFFmpeg(t, tail)
			e := copyCapEncoder(leaf, program)
			dir := filepath.Join(leaf, "3f", hex.EncodeToString(fixtureKey))

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if mode == "killed" {
				go func() {
					// Cancel once the stand-in has begun every output.
					for range 500 {
						if begun, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(begun) == len(rungs) && allWritten(begun) {
							break
						}
						time.Sleep(10 * time.Millisecond)
					}
					cancel()
				}()
			}
			err := e.encode(ctx, "/nonexistent/source.flac", fixtureKey)
			if err == nil {
				t.Fatal("encode = nil, want the stand-in's failure")
			}

			for _, r := range rungs {
				if _, err := os.Stat(filepath.Join(dir, r.file())); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("%s: stat = %v, want no file at the copy's path", r.file(), err)
				}
			}
			left, err := filepath.Glob(filepath.Join(dir, "*.tmp"))
			if err != nil {
				t.Fatal(err)
			}
			if len(left) != 0 {
				t.Errorf("temporary files left: %q", left)
			}
		})
	}
}

// allWritten reports whether every file in paths has bytes in it.
func allWritten(paths []string) bool {
	for _, p := range paths {
		if info, err := os.Stat(p); err != nil || info.Size() == 0 {
			return false
		}
	}
	return true
}

// TestSweepPassesOverAFailedTrack sweeps twice over two tracks with a
// stand-in that always fails: the first sweep tries both and marks each
// failed, and the second tries neither. A track whose copies are all
// present is never tried.
func TestSweepPassesOverAFailedTrack(t *testing.T) {
	leaf := t.TempDir()
	program, log := fakeFFmpeg(t, "exit 3")
	e := copyCapEncoder(leaf, program)

	done := bytes.Repeat([]byte{0xaa}, 16)
	doneDir := filepath.Join(leaf, "aa", hex.EncodeToString(done))
	if err := os.MkdirAll(doneDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, r := range rungs {
		if err := os.WriteFile(filepath.Join(doneDir, r.file()), []byte("copy"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	music := t.TempDir()
	tracks := []track{
		{key: done, path: filepath.Join(music, "done.flac")},
		{key: bytes.Repeat([]byte{0x01}, 16), path: filepath.Join(music, "a.flac")},
		{key: bytes.Repeat([]byte{0x02}, 16), path: filepath.Join(music, "b.flac")},
		{key: bytes.Repeat([]byte{0x02}, 16), path: filepath.Join(music, "b-again.flac")},
	}
	for _, tr := range tracks {
		touch(t, tr.path)
	}

	for sweep := 1; sweep <= 2; sweep++ {
		e.sweepTracks(t.Context(), tracks)
		if got := len(copyCapRuns(t, log)); got != 2 {
			t.Errorf("after sweep %d: %d runs, want 2", sweep, got)
		}
	}
	for _, k := range [][]byte{tracks[1].key, tracks[2].key} {
		marker := filepath.Join(leaf, hex.EncodeToString(k)[:2], hex.EncodeToString(k), failedMarker)
		if _, err := os.Stat(marker); err != nil {
			t.Errorf("failed marker for %x: %v", k, err)
		}
	}
	if _, err := os.Stat(filepath.Join(doneDir, failedMarker)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("complete track's marker: stat = %v, want none", err)
	}
}

// TestOpen refuses a leaf the state directory can't hold and a leaf
// wider than 0700, and opens one that exists.
func TestOpen(t *testing.T) {
	t.Run("missing and uncreatable", func(t *testing.T) {
		state := t.TempDir()
		if err := os.Chmod(state, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(state, 0o700) })
		if _, err := Open(state); err == nil || !strings.Contains(err.Error(), "can't be created") {
			t.Fatalf("Open = %v, want the leaf refused", err)
		}
	})
	t.Run("too wide", func(t *testing.T) {
		state := t.TempDir()
		if err := os.Mkdir(filepath.Join(state, leafName), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(state); err == nil || !strings.Contains(err.Error(), "has mode 755") {
			t.Fatalf("Open = %v, want the mode refused", err)
		}
	})
	t.Run("present", func(t *testing.T) {
		state := t.TempDir()
		if err := os.Mkdir(filepath.Join(state, leafName), 0o700); err != nil {
			t.Fatal(err)
		}
		leaf, err := Open(state)
		if err != nil {
			t.Fatalf("Open = %v", err)
		}
		if want := filepath.Join(state, "copies"); leaf.dir != want {
			t.Errorf("leaf dir = %q, want %q", leaf.dir, want)
		}
	})
}

// TestLastBytes writes past the cap and keeps only the newest bytes.
func TestLastBytes(t *testing.T) {
	b := &lastBytes{max: 5}
	for _, s := range []string{"abc", "defg", "h"} {
		if n, err := b.Write([]byte(s)); n != len(s) || err != nil {
			t.Fatalf("Write(%q) = %d, %v", s, n, err)
		}
	}
	if got := b.String(); got != "defgh" {
		t.Errorf("String() = %q, want %q", got, "defgh")
	}
}
