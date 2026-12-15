package gate

import (
	"maps"
	"math"
	"slices"

	"github.com/mewkiz/flac/frame"
)

// The meter follows ITU-R BS.1770-4 the way ffmpeg's ebur128 filter and
// libebur128 read it. Each channel passes the K-weighting (a high shelf,
// then the RLB high-pass), its squares are summed over 100 ms segments, and
// every run of four segments is a 400 ms gating block, so blocks overlap by
// 75 percent. A block's energy is the channel-weighted mean square, and its
// loudness -0.691 + 10 log10 of that. Integrated loudness keeps the blocks
// at or above the absolute gate of -70 LUFS, then those at or above the
// relative gate, 10 LU under the loudness of the kept blocks' mean energy.
const (
	loudnessOffset = -0.691
	absoluteGate   = -70.0
	relativeGate   = -10.0
	segmentsPer400 = 4
	// oversample is the true-peak upsampling factor BS.1770-4 Annex 2
	// gives for 48 kHz, applied at every rate.
	oversample = 4
	// peakTaps is each interpolating phase's length in input samples. At
	// 16 the filter's roll-off below Nyquist read two clipped masters
	// 0.22 and 0.25 dB under ffmpeg; at 48 they read within 0.06.
	peakTaps = 48
)

// absoluteEnergy is the block energy at the absolute gate.
var absoluteEnergy = math.Pow(10, (absoluteGate-loudnessOffset)/10)

// histogram holds a stream's gating blocks at or above the absolute gate,
// as libebur128 and ffmpeg's ebur128 filter keep them: by loudness in
// bins of 0.01 LU, each with its count and its exact energy sum. A
// stream's blocks then take at most one bin each per 0.01 LU of range,
// however long the stream runs, and an album pools its tracks by adding
// their bins.
type histogram map[int]bin

type bin struct {
	n   int
	sum float64
}

// binsPerLU is the histogram's resolution.
const binsPerLU = 100

func (h histogram) add(e float64) {
	i := int(math.Floor((loudnessOffset + 10*math.Log10(e) - absoluteGate) * binsPerLU))
	b := h[i]
	b.n++
	b.sum += e
	h[i] = b
}

// merge adds o's blocks to h.
func (h histogram) merge(o histogram) {
	for i, ob := range o {
		b := h[i]
		b.n += ob.n
		b.sum += ob.sum
		h[i] = b
	}
}

// loudness is the integrated loudness in LUFS of h, or nil when it holds no
// block. The relative gate keeps or drops a whole bin by its mean energy, so
// a block within 0.01 LU of the gate may fall on the other side of it.
//
// The bins are summed in order, so the same blocks give the same bits: a
// map's own order would change the rounding, and could tip a bin that sits
// on the relative gate from one run to the next.
func loudness(h histogram) *float64 {
	bins := slices.Sorted(maps.Keys(h))
	var total float64
	var count int
	for _, i := range bins {
		total += h[i].sum
		count += h[i].n
	}
	if count == 0 {
		return nil
	}
	threshold := total / float64(count) * math.Pow(10, relativeGate/10)
	var sum float64
	var n int
	for _, i := range bins {
		if b := h[i]; b.sum/float64(b.n) >= threshold {
			sum += b.sum
			n += b.n
		}
	}
	return finite(loudnessOffset + 10*math.Log10(sum/float64(n)))
}

// truePeak is peak, a linear value where 1 is full scale, in dBTP, or nil
// for a stream of digital silence.
func truePeak(peak float64) *float64 {
	if peak == 0 {
		return nil
	}
	return finite(20 * math.Log10(peak))
}

// finite returns v, or nil when v is an infinity or NaN, which no column
// should hold.
func finite(v float64) *float64 {
	if math.IsInf(v, 0) || math.IsNaN(v) {
		return nil
	}
	return &v
}

// meter measures one stream frame by frame.
type meter struct {
	scale      float64 // full scale's reciprocal
	lo, hi     int32   // the declared depth's range
	weights    []float64
	shelf, rlb []biquad
	peaks      []peakFinder

	segmentLen, filled int
	segment            float64
	segments           [segmentsPer400]float64
	seen               int // segments completed
	blocks             histogram
}

func newMeter(rate, bits, channels int) *meter {
	m := &meter{
		scale:      1 / float64(int64(1)<<(bits-1)),
		lo:         -1 << (bits - 1),
		hi:         1<<(bits-1) - 1,
		weights:    channelWeights(channels),
		shelf:      make([]biquad, channels),
		rlb:        make([]biquad, channels),
		peaks:      make([]peakFinder, channels),
		segmentLen: rate / 10,
		blocks:     histogram{},
	}
	shelf, rlb := kWeighting(float64(rate))
	for ch := range channels {
		m.shelf[ch], m.rlb[ch] = shelf, rlb
	}
	return m
}

// add measures fr, a parsed and decorrelated frame of the stream.
//
// mewkiz/flac adds an LPC residual into int32 with no range check, and
// Frame.Hash keeps only the declared depth's bytes, so a hostile stream
// can decode, with a matching MD5, to samples past its depth. The meter
// reads each such sample as full scale, which keeps a stored level within
// what a stream of that depth can reach.
func (m *meter) add(fr *frame.Frame) {
	for i := range int(fr.BlockSize) {
		var sq float64
		for ch, sf := range fr.Subframes {
			x := float64(min(max(sf.Samples[i], m.lo), m.hi)) * m.scale
			m.peaks[ch].add(x)
			y := m.rlb[ch].filter(m.shelf[ch].filter(x))
			sq += m.weights[ch] * y * y
		}
		m.segment += sq
		if m.filled++; m.filled == m.segmentLen {
			m.endSegment()
		}
	}
}

// endSegment closes a 100 ms segment and, once four have closed, keeps
// the block they make when it clears the absolute gate. A trailing
// segment shorter than 100 ms is never closed, as in ffmpeg.
func (m *meter) endSegment() {
	m.segments[m.seen%segmentsPer400] = m.segment
	m.seen++
	m.segment, m.filled = 0, 0
	if m.seen < segmentsPer400 {
		return
	}
	var sum float64
	for _, s := range m.segments {
		sum += s
	}
	if e := sum / float64(segmentsPer400*m.segmentLen); e >= absoluteEnergy {
		m.blocks.add(e)
	}
}

// peak flushes the peak finders and returns the stream's highest absolute
// value after oversampling, where 1 is full scale.
func (m *meter) peak() float64 {
	var peak float64
	for ch := range m.peaks {
		peak = max(peak, m.peaks[ch].flush())
	}
	return peak
}

// channelWeights are BS.1770's weights for FLAC's channel orders (RFC
// 9639 section 9.1.3), as ffmpeg assigns them: 0 for the LFE, 1.41 for
// each back or side channel, 1 for the rest.
func channelWeights(channels int) []float64 {
	const s = 1.41
	switch channels {
	case 4: // FL FR BL BR
		return []float64{1, 1, s, s}
	case 5: // FL FR FC BL BR
		return []float64{1, 1, 1, s, s}
	case 6: // FL FR FC LFE BL BR
		return []float64{1, 1, 1, 0, s, s}
	case 7: // FL FR FC LFE BC SL SR
		return []float64{1, 1, 1, 0, s, s, s}
	case 8: // FL FR FC LFE BL BR SL SR
		return []float64{1, 1, 1, 0, s, s, s, s}
	}
	w := make([]float64, channels)
	for i := range w {
		w[i] = 1
	}
	return w
}

// biquad is a second-order IIR section in direct form I, normalized so
// its a0 is 1.
type biquad struct {
	b0, b1, b2, a1, a2 float64
	x1, x2, y1, y2     float64
}

// filter runs one sample through f. An output under 1e-30, some 580 dB
// below full scale, is taken as zero: after sound turns to silence the
// state otherwise decays into subnormal floats and sticks there, and Go,
// which never flushes them, makes every silent sample several times slower.
func (f *biquad) filter(x float64) float64 {
	y := f.b0*x + f.b1*f.x1 + f.b2*f.x2 - f.a1*f.y1 - f.a2*f.y2
	if math.Abs(y) < 1e-30 {
		y = 0
	}
	f.x2, f.x1 = f.x1, x
	f.y2, f.y1 = f.y1, y
	return y
}

// kWeighting returns the two K-weighting stages for rate. BS.1770 gives
// their coefficients at 48 kHz only; these are libebur128's analog
// prototypes through the bilinear transform, which ffmpeg also uses, and
// at 48 kHz they reproduce the standard's values.
func kWeighting(rate float64) (shelf, rlb biquad) {
	const (
		shelfF0   = 1681.974450955533
		shelfGain = 3.999843853973347
		shelfQ    = 0.7071752369554196
		rlbF0     = 38.13547087602444
		rlbQ      = 0.5003270373238773
	)
	k := math.Tan(math.Pi * shelfF0 / rate)
	vh := math.Pow(10, shelfGain/20)
	vb := math.Pow(vh, 0.4996667741545416)
	a0 := 1 + k/shelfQ + k*k
	shelf = biquad{
		b0: (vh + vb*k/shelfQ + k*k) / a0,
		b1: 2 * (k*k - vh) / a0,
		b2: (vh - vb*k/shelfQ + k*k) / a0,
		a1: 2 * (k*k - 1) / a0,
		a2: (1 - k/shelfQ + k*k) / a0,
	}
	k = math.Tan(math.Pi * rlbF0 / rate)
	a0 = 1 + k/rlbQ + k*k
	rlb = biquad{
		b0: 1, b1: -2, b2: 1,
		a1: 2 * (k*k - 1) / a0,
		a2: (1 - k/rlbQ + k*k) / a0,
	}
	return shelf, rlb
}

// peakPhases holds the interpolating filters for the oversampled points
// between two input samples: phase p estimates the signal p/oversample of a
// sample after the history's centre. Each is a Hann-windowed sinc over
// peakTaps samples, scaled to unit gain at DC; the zeroth phase, the
// sample itself, needs no filter.
var peakPhases = func() [oversample - 1][peakTaps]float64 {
	var phases [oversample - 1][peakTaps]float64
	const half = peakTaps / 2
	for p := 1; p < oversample; p++ {
		var sum float64
		for j := range peakTaps {
			// The distance, in input samples, from tap j to the point.
			u := float64(j-half+1) - float64(p)/oversample
			c := sinc(u) * 0.5 * (1 + math.Cos(math.Pi*u/half))
			phases[p-1][j] = c
			sum += c
		}
		for j := range peakTaps {
			phases[p-1][j] /= sum
		}
	}
	return phases
}()

func sinc(x float64) float64 {
	if x == 0 {
		return 1
	}
	return math.Sin(math.Pi*x) / (math.Pi * x)
}

// peakFinder keeps one channel's highest oversampled absolute value. Its
// history is written twice, peakTaps apart, so the latest peakTaps samples
// are always one contiguous slice.
type peakFinder struct {
	hist [2 * peakTaps]float64
	pos  int
	peak float64
}

func (f *peakFinder) add(x float64) {
	f.peak = max(f.peak, math.Abs(x))
	f.hist[f.pos], f.hist[f.pos+peakTaps] = x, x
	f.pos = (f.pos + 1) % peakTaps
	// The three phases share one pass over the window, so their sums run
	// as independent chains; this loop is most of the meter's time.
	win := (*[peakTaps]float64)(f.hist[f.pos : f.pos+peakTaps])
	p1, p2, p3 := &peakPhases[0], &peakPhases[1], &peakPhases[2]
	var y1, y2, y3 float64
	for j, w := range win {
		y1 += p1[j] * w
		y2 += p2[j] * w
		y3 += p3[j] * w
	}
	f.peak = max(f.peak, math.Abs(y1), math.Abs(y2), math.Abs(y3))
}

// flush runs silence through the history, so the points after the last
// samples are measured too, and returns the peak.
func (f *peakFinder) flush() float64 {
	for range peakTaps {
		f.add(0)
	}
	return f.peak
}
