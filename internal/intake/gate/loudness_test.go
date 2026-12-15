package gate

import (
	"math"
	"os"
	"strings"
	"testing"
)

// The tolerances the meter is held to against ffmpeg's ebur128 filter:
// integrated loudness in loudness units and true peak in dB.
const (
	loudnessTolerance = 0.1
	truePeakTolerance = 0.2
)

// level is one reference measurement. A nil member is one ffmpeg reports as
// absent: -70.0 LUFS, its floor, for loudness, and -inf for peak.
type level struct {
	loudness, truePeak *float64
}

func lv(loudness, truePeak float64) level { return level{&loudness, &truePeak} }

// loudnessFixtures are the files under testdata/loudness, each with the I:
// and Peak: lines of `ffmpeg -nostats -i <file> -af ebur128=peak=true -f null -`
// (ffmpeg 9.1). Each tone mix holds a 70 or 90 Hz tone, a 2.5 or 3.1 kHz
// tone, and a tone at a quarter of the rate whose samples fall 45 degrees
// off its crests; the single files drop 26 dB at 2 seconds, below the
// relative gate.
var loudnessFixtures = []struct {
	name, file string
	want       level
}{
	{"16-bit stereo at 44.1 kHz", "stereo16.flac", lv(-4.8, -1.9)},
	{"24-bit stereo at 48 kHz", "depth24.flac", lv(-7.9, -5.0)},
	{"24-bit stereo at 96 kHz", "rate96.flac", lv(-12.7, -9.9)},
	{"16-bit mono", "mono.flac", lv(-7.8, -1.9)},
	{"digital silence", "silent.flac", level{}},
	{"album track 1", "album-1.flac", lv(-4.4, -1.9)},
	{"album track 2, 6 dB down", "album-2.flac", lv(-10.5, -8.0)},
	{"album track 3, falling 30 dB at 2 seconds", "album-3.flac", lv(-4.8, -1.9)},
}

// albumWhole is ffmpeg's reading of the three album tracks played as one
// stream, through its concat demuxer: I: -6.1 LUFS, Peak: -1.9 dBFS.
var albumWhole = lv(-6.1, -1.9)

// checkFixture runs CheckFile over one file under testdata/loudness, as an
// album's track when the file carries a track number.
func checkFixture(t *testing.T, name string) FileResult {
	t.Helper()
	root, err := os.OpenRoot("testdata/loudness")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	unit := UnitTrack
	if strings.HasPrefix(name, "album-") {
		unit = UnitAlbum
	}
	res, err := CheckFile(t.Context(), StagedFile{Root: root, Name: name, Path: name}, testPolicy(), unit)
	if err != nil {
		t.Fatalf("CheckFile(%s) error = %v, want a verdict", name, err)
	}
	if res.Code != "" {
		t.Fatalf("CheckFile(%s) code = %q, want a pass", name, res.Code)
	}
	return res
}

func TestLoudness(t *testing.T) {
	for _, tt := range loudnessFixtures {
		t.Run(tt.name, func(t *testing.T) {
			res := checkFixture(t, tt.file)
			agree(t, "loudness", res.Loudness, tt.want.loudness, loudnessTolerance)
			agree(t, "true peak", res.TruePeak, tt.want.truePeak, truePeakTolerance)
		})
	}
	t.Run("a three-track album measured whole", func(t *testing.T) {
		var files []FileResult
		for _, name := range []string{"album-1.flac", "album-2.flac", "album-3.flac"} {
			files = append(files, checkFixture(t, name))
		}
		album := CheckAlbum(files, []string{"cover.jpg"})
		if album.Verdict != "" {
			t.Fatalf("CheckAlbum verdict = %q, want a pass", album.Verdict)
		}
		agree(t, "album loudness", album.Loudness, albumWhole.loudness, loudnessTolerance)
		agree(t, "album true peak", album.TruePeak, albumWhole.truePeak, truePeakTolerance)
	})
}

// agree fails t unless got and want are both absent, or both present and
// within tol of each other.
func agree(t *testing.T, what string, got, want *float64, tol float64) {
	t.Helper()
	if got != nil {
		t.Logf("%s = %.3f", what, *got)
	}
	switch {
	case want == nil && got != nil:
		t.Errorf("%s = %.3f, want none", what, *got)
	case want != nil && got == nil:
		t.Errorf("%s = none, want %.2f", what, *want)
	case want != nil && math.Abs(*got-*want) > tol:
		t.Errorf("%s = %.3f, want %.2f within %.1f", what, *got, *want, tol)
	}
}
