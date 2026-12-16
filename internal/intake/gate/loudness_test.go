package gate

import (
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/mewkiz/flac/frame"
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
		album := CheckAlbum(files, []string{"cover.jpg"}, testPolicy())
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

// meterOver runs the meter over one second of a 44.1 kHz, 16-bit stream
// whose every channel holds sample(i), in 4410-sample frames.
func meterOver(rate, channels int, sample func(i int) int32) *meter {
	m := newMeter(rate, 16, channels)
	const frameLen = 4410
	for start := 0; start < rate; start += frameLen {
		fr := new(frame.Frame)
		fr.BlockSize = frameLen
		for range channels {
			s := make([]int32, frameLen)
			for i := range s {
				s[i] = sample(start + i)
			}
			fr.Subframes = append(fr.Subframes, &frame.Subframe{Samples: s})
		}
		m.add(fr)
	}
	return m
}

// TestLoudnessOfSamplesPastTheDeclaredDepth: mewkiz/flac adds an LPC
// residual into int32 with no range check, so a hostile stream can decode
// to samples far past its 16 bits. The meter reads such a sample as full
// scale, so a stored level stays one a real 16-bit stream can reach: a
// full-scale square wave measures about +3 LUFS and +3 dBTP, and the same
// wave at four times full scale, unclamped, would read 12 dB higher.
func TestLoudnessOfSamplesPastTheDeclaredDepth(t *testing.T) {
	m := meterOver(44100, 2, func(i int) int32 {
		if i/50%2 == 0 {
			return 4 << 15
		}
		return -4 << 15
	})
	loud, peak := loudness(m.blocks), truePeak(m.peak())
	if loud == nil || *loud > 6 {
		t.Errorf("loudness = %v, want at most +6 LUFS", show3(loud))
	}
	if peak == nil || *peak > 6 {
		t.Errorf("true peak = %v, want at most +6 dBTP", show3(peak))
	}
}

// TestLoudnessIsNeverInfinite: below twice the K-weighting shelf's
// 1682 Hz the bilinear transform's prewarp passes pi/2 and the filter
// diverges. The gate's policy floor keeps such rates out, but a level that
// is not finite is stored as none, never as an infinity.
func TestLoudnessIsNeverInfinite(t *testing.T) {
	m := meterOver(1000, 1, func(i int) int32 { return int32(10000 * math.Sin(float64(i))) })
	if l := loudness(m.blocks); l != nil {
		t.Errorf("loudness at 1000 Hz = %.3f, want none", *l)
	}
	if p := truePeak(math.Inf(1)); p != nil {
		t.Errorf("true peak of an infinite peak = %.3f, want none", *p)
	}
}

func show3(v *float64) string {
	if v == nil {
		return "none"
	}
	return strconv.FormatFloat(*v, 'f', 3, 64)
}

// TestKWeightingSettlesToZero: once the input falls silent, each
// K-weighting stage's state reaches exactly zero. Left alone, the state
// decays into subnormal floats and stays there, and Go, which never
// flushes them, then runs every silent sample several times slower.
func TestKWeightingSettlesToZero(t *testing.T) {
	shelf, rlb := kWeighting(44100)
	for i := range 4410 {
		rlb.filter(shelf.filter(0.5 * math.Sin(float64(i)/7)))
	}
	for range 441000 {
		rlb.filter(shelf.filter(0))
	}
	for name, f := range map[string]biquad{"shelf": shelf, "rlb": rlb} {
		if f.x1 != 0 || f.x2 != 0 || f.y1 != 0 || f.y2 != 0 {
			t.Errorf("%s state after 10 s of silence = %g %g %g %g, want all zero", name, f.x1, f.x2, f.y1, f.y2)
		}
	}
}

// TestLoudnessHoldsBinsNotBlocks: ten minutes of a steady tone make about
// 6,000 gating blocks, which the meter keeps as a few bins, so a long or
// hostile stream holds no more memory than one bin per 0.01 LU it spans.
func TestLoudnessHoldsBinsNotBlocks(t *testing.T) {
	m := newMeter(44100, 16, 2)
	const frameLen = 4410
	for start := 0; start < 600*44100; start += frameLen {
		fr := new(frame.Frame)
		fr.BlockSize = frameLen
		for range 2 {
			s := make([]int32, frameLen)
			for i := range s {
				s[i] = int32(10000 * math.Sin(2*math.Pi*1000*float64(start+i)/44100))
			}
			fr.Subframes = append(fr.Subframes, &frame.Subframe{Samples: s})
		}
		m.add(fr)
	}
	var blocks int
	for _, b := range m.blocks {
		blocks += b.n
	}
	if blocks < 5990 || len(m.blocks) > 5 {
		t.Errorf("%d blocks in %d bins, want about 6,000 in at most 5", blocks, len(m.blocks))
	}
}
