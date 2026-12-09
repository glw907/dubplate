package gate

import (
	"testing"

	"github.com/glw907/dubplate/internal/reject"
)

// checkTrack stages data as a separate track and returns the gate's code,
// failing the test on an error that is not a verdict.
func checkTrack(t *testing.T, data []byte) reject.Code {
	t.Helper()
	f := stage(t, data)
	f.Path = "t.flac"
	res, err := CheckFile(t.Context(), f, testPolicy(), UnitTrack)
	if err != nil {
		t.Fatalf("CheckFile error = %v, want a verdict", err)
	}
	return res.Code
}

// TestDecodeAdmitsAShortFrameMidStream holds #92's ruling: a stream-copied
// file can carry a frame shorter than STREAMINFO's minimum before its last,
// and the gate admits it. The file is otherwise clean, its sample count and
// MD5 the encoder's own; only the minimum is raised above the short frame.
func TestDecodeAdmitsAShortFrameMidStream(t *testing.T) {
	c := &clip{rate: 44100, bits: 16, channels: 2, seed: 50, sizes: []int{1024, 1024, 100, 1024, 1024}}
	data := patchMinBlockSize(c.encode(t), 1024)
	if got := checkTrack(t, data); got != "" {
		t.Errorf("verdict = %q, want a pass", got)
	}
}

// TestDecodeAdmitsAShortFinalFrame is the end every encoder writes: a last
// frame below STREAMINFO's minimum.
func TestDecodeAdmitsAShortFinalFrame(t *testing.T) {
	c := &clip{rate: 44100, bits: 16, channels: 2, seed: 51, sizes: []int{1024, 1024, 1024, 100}}
	data := patchMinBlockSize(c.encode(t), 1024)
	if got := checkTrack(t, data); got != "" {
		t.Errorf("verdict = %q, want a pass", got)
	}
}

// TestDecodeAdmitsALongSilentTrack runs the production decode budget over
// 20 minutes of digital silence: 52,920,000 samples a channel, 211,680,000
// bytes of PCM from a file of a few hundred kilobytes. The allowance, not
// the per-byte ratio, is what admits it.
func TestDecodeAdmitsALongSilentTrack(t *testing.T) {
	const frame, total = 4096, 44100 * 20 * 60
	sizes := make([]int, 0, total/frame+1)
	for left := total; left > 0; left -= frame {
		sizes = append(sizes, min(frame, left))
	}
	c := &clip{rate: 44100, bits: 16, channels: 2, sizes: sizes, silent: true}
	data := c.encode(t)
	if len(data) > 1<<20 {
		t.Fatalf("fixture is %d bytes, want a compressed silent track under 1 MiB", len(data))
	}
	f := stage(t, data)
	f.Path = "t.flac"
	res, err := CheckFile(t.Context(), f, testPolicy(), UnitTrack)
	if err != nil {
		t.Fatalf("CheckFile error = %v, want a verdict", err)
	}
	if res.Code != "" || res.Samples != total {
		t.Errorf("verdict = %q over %d samples, want a pass over %d", res.Code, res.Samples, total)
	}
}
