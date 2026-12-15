//go:build library

package gate

import (
	"bytes"
	"context"
	"flag"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The library check reads a real music folder, so it never runs in the
// gate: `go test -tags library ./internal/intake/gate/ -run
// TestLibraryLoudnessAgrees -args -music "$HOME/Music" -albums 10`. It
// opens every file read-only and writes only to its own temp directory.
var (
	musicDir   = flag.String("music", "", "the music folder whose album folders the library check measures")
	albumCount = flag.Int("albums", 10, "how many album folders, in sorted order, the library check measures")
)

// libraryPolicy admits what a real library holds: the gate's floors and
// formats, with tag and picture bounds no ripped album meets.
func libraryPolicy() Policy {
	return Policy{
		MaxTagBytes:      64 << 20,
		MaxPictureBytes:  64 << 20,
		MinSampleRate:    44100,
		MinBitsPerSample: 16,
		Allowlist:        []string{"flac"},
	}
}

// TestLibraryLoudnessAgrees measures the first -albums album folders under
// -music, each a directory that directly holds FLAC files, with the meter
// and with ffmpeg's ebur128 filter, track by track and each album whole. A
// track or album more than 0.1 loudness units or 0.2 dB from ffmpeg fails.
func TestLibraryLoudnessAgrees(t *testing.T) {
	if *musicDir == "" {
		t.Skip("no -music folder named; the library check runs only on a workstation with a library")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not on PATH; the library check compares against it")
	}
	albums, err := albumFolders(*musicDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(albums) < *albumCount {
		t.Fatalf("%s holds %d album folders, want at least %d", *musicDir, len(albums), *albumCount)
	}
	for _, dir := range albums[:*albumCount] {
		rel, _ := filepath.Rel(*musicDir, dir)
		t.Run(rel, func(t *testing.T) {
			t.Parallel()
			checkLibraryAlbum(t, dir)
		})
	}
}

// albumFolders lists, in sorted order, every directory under root that
// directly holds a .flac file.
func albumFolders(root string) ([]string, error) {
	seen := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.EqualFold(filepath.Ext(path), ".flac") {
			seen[filepath.Dir(path)] = true
		}
		return nil
	})
	return slices.Sorted(func(yield func(string) bool) {
		for dir := range seen {
			if !yield(dir) {
				return
			}
		}
	}), err
}

func checkLibraryAlbum(t *testing.T, dir string) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	var results []FileResult
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".flac") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		res, err := CheckFile(t.Context(), StagedFile{Root: root, Name: e.Name(), Path: e.Name()}, libraryPolicy(), UnitTrack)
		switch {
		case err != nil:
			t.Errorf("%s: the gate could not run: %v", e.Name(), err)
			continue
		case res.Code != "":
			t.Errorf("%s: the gate refused it (%s), so the meter never ran", e.Name(), res.Code)
			continue
		}
		ref := ffmpegLevel(t, path)
		compareLevel(t, e.Name(), res.Loudness, res.TruePeak, ref)
		paths = append(paths, path)
		results = append(results, res)
	}
	loud, peak := albumLevel(results)
	compareLevel(t, "the album whole", loud, peak, ffmpegAlbumLevel(t, paths))
}

// ffmpegReading is ffmpeg's summary of one stream, with the lines it
// printed. A nil member is ffmpeg's -70.0 LUFS floor or -inf peak.
type ffmpegReading struct {
	loudness, truePeak *float64
	lines              string
}

var (
	summaryLoudness = regexp.MustCompile(`(?m)^\s+I:\s+(-?[\d.]+) LUFS$`)
	summaryPeak     = regexp.MustCompile(`(?m)^\s+Peak:\s+(-?[\d.]+|-inf) dBFS$`)
)

// ffmpegLevel runs `ffmpeg -nostats -i <file> -af ebur128=peak=true -f null -`.
func ffmpegLevel(t *testing.T, path string) ffmpegReading {
	return runEBUR128(t, "-nostats", "-i", path, "-af", "ebur128=peak=true", "-f", "null", "-")
}

// ffmpegAlbumLevel plays paths as one stream through ffmpeg's concat
// demuxer, the way an album is heard.
func ffmpegAlbumLevel(t *testing.T, paths []string) ffmpegReading {
	var list strings.Builder
	for _, p := range paths {
		list.WriteString("file '" + strings.ReplaceAll(p, "'", `'\''`) + "'\n")
	}
	listPath := filepath.Join(t.TempDir(), "album.txt")
	if err := os.WriteFile(listPath, []byte(list.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return runEBUR128(t, "-nostats", "-f", "concat", "-safe", "0", "-i", listPath,
		"-af", "ebur128=peak=true", "-f", "null", "-")
}

func runEBUR128(t *testing.T, args ...string) ffmpegReading {
	t.Helper()
	var out bytes.Buffer
	cmd := exec.CommandContext(context.WithoutCancel(t.Context()), "ffmpeg", args...)
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("ffmpeg %v: %v\n%s", args, err, out.String())
	}
	text := out.String()
	ml, mp := summaryLoudness.FindAllStringSubmatch(text, -1), summaryPeak.FindAllStringSubmatch(text, -1)
	if len(ml) == 0 || len(mp) == 0 {
		t.Fatalf("ffmpeg %v printed no summary:\n%s", args, text)
	}
	l, p := ml[len(ml)-1], mp[len(mp)-1]
	r := ffmpegReading{lines: strings.TrimSpace(l[0]) + "; " + strings.TrimSpace(p[0])}
	if v, _ := strconv.ParseFloat(l[1], 64); v > absoluteGate {
		r.loudness = &v
	}
	if p[1] != "-inf" {
		v, _ := strconv.ParseFloat(p[1], 64)
		r.truePeak = &v
	}
	return r
}

// compareLevel logs the meter's reading beside ffmpeg's and fails t on
// any difference past the tolerances.
func compareLevel(t *testing.T, what string, loud, peak *float64, ref ffmpegReading) {
	t.Helper()
	t.Logf("%s: meter %s, %s; ffmpeg %s", what, show(loud, "LUFS"), show(peak, "dBTP"), ref.lines)
	for _, c := range []struct {
		name      string
		got, want *float64
		tol       float64
	}{{"loudness", loud, ref.loudness, loudnessTolerance}, {"true peak", peak, ref.truePeak, truePeakTolerance}} {
		switch {
		case (c.got == nil) != (c.want == nil):
			t.Errorf("%s: %s %s, ffmpeg %s", what, c.name, show(c.got, ""), ref.lines)
		case c.got != nil && math.Abs(*c.got-*c.want) > c.tol:
			t.Errorf("%s: %s %.3f, %.3f from ffmpeg's %s", what, c.name, *c.got, *c.got-*c.want, ref.lines)
		}
	}
}

func show(v *float64, unit string) string {
	if v == nil {
		return "none"
	}
	return strconv.FormatFloat(*v, 'f', 3, 64) + " " + unit
}
