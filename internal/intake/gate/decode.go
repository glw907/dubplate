package gate

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"

	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"

	"github.com/glw907/dubplate/internal/engine/tagio"
)

// errUndecodable marks a stream the decoder refused while every read
// succeeded: the file's fault, never the server's.
var errUndecodable = errors.New("not a decodable FLAC stream")

// errOverrun says a stream ran past its own sample count or past the longest
// track the gate decodes.
var errOverrun = errors.New("stream longer than it declares or the gate allows")

// decoded is the product of one pass over a file.
type decoded struct {
	samples            uint64
	audioKey, fileHash []byte
	// blocks are the energies of the gating blocks at or above the absolute
	// gate, and peak the highest oversampled absolute value.
	blocks []float64
	peak   float64
}

// maxTrackSeconds bounds the audio one file may hold. No track on an album
// runs a day, and the bound caps the work a low-rate stream of near-empty
// frames can cost; at higher rates the PCM budget below binds first.
const maxTrackSeconds = 24 * 60 * 60

// The decoded-work budget: a file may decode to pcmAllowance bytes of PCM
// plus pcmPerByte times the bytes read so far. Music compresses to about a
// quarter to two thirds of its size and digital silence to a few hundred
// times smaller, so the allowance covers a long silent track and the ratio
// holds a hostile stream of near-empty frames to a few times the work of a
// legitimate file of its size. That work was measured at 29 ns of MD5 per
// 2-byte sample, and the loudness meter adds about 75 ns per channel
// sample (24 s an hour of CD audio), so a hostile file costs about 30
// minutes at the 4 GiB default album cap and about 95 at its 16 GiB
// ceiling, plus the decode.
const (
	pcmAllowance = 16 << 30
	pcmPerByte   = 4
)

// decodeLimits bound one decode. CheckFile passes maxTrackSeconds at the
// stream's rate and the budget above; a test passes bounds a short file
// reaches.
type decodeLimits struct {
	maxSamples   uint64
	pcmAllowance int64
	pcmPerByte   int64
}

// decode makes the one pass over r: a SHA-256 over every byte and a decode
// of every frame into the audio key and the loudness meter, checking ctx
// between frames.
//
// mewkiz/flac checks no frame against STREAMINFO, so decode does, header
// first: a frame whose depth, channel count, rate, or block size disagrees
// is undecodable before its subframes are parsed, which keeps Frame.Hash on
// the depths it implements, and a parsed frame whose subframes do not hold
// its block size is undecodable before Hash indexes them. The pass ends with
// [errOverrun] at the frame that takes the samples past STREAMINFO's own
// count, when it states one, past lim.maxSamples, or the decoded PCM past
// the budget.
//
// A frame shorter than STREAMINFO's minimum block size passes wherever it
// falls. A stream-copied file carries one mid-stream, and the rule would buy
// nothing: the minimum is the file's own claim, and a hostile file states 1.
//
// Neither decoder's error says whose fault it was (mewkiz/flac returns its
// bit reader's error raw), so decode classifies by its own I/O: a read that
// failed with anything but io.EOF is [ErrCouldNotRun] whatever the decoder
// then said, and any other failure, or a stream whose bytes do not add up
// to size, is [errUndecodable].
func decode(ctx context.Context, r io.Reader, size int64, si tagio.StreamInfo, lim decodeLimits) (decoded, error) {
	rec := &recordedReader{r: r}
	sum := sha256.New()
	stream, err := flac.New(io.TeeReader(rec, sum))
	if err != nil {
		return decoded{}, rec.fault(err)
	}
	key := md5.New()
	m := newMeter(int(si.SampleRate), int(si.BitsPerSample), int(si.Channels))
	var samples uint64
	var pcm int64
	pcmPerSample := int64(si.Channels) * int64((si.BitsPerSample+7)/8)
	for {
		if err := ctx.Err(); err != nil {
			return decoded{}, err
		}
		fr, err := stream.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return decoded{}, rec.fault(err)
		}
		if err := headerAgrees(fr, si); err != nil {
			return decoded{}, err
		}
		samples += uint64(fr.BlockSize)
		pcm += int64(fr.BlockSize) * pcmPerSample
		switch {
		case samples > lim.maxSamples, si.TotalSamples != 0 && samples > si.TotalSamples:
			return decoded{}, fmt.Errorf("%w: %d samples", errOverrun, samples)
		case pcm > lim.pcmAllowance+lim.pcmPerByte*rec.n:
			return decoded{}, fmt.Errorf("%w: %d bytes of PCM from %d bytes read", errOverrun, pcm, rec.n)
		}
		if err := fr.Parse(); err != nil {
			return decoded{}, rec.fault(err)
		}
		if err := subframesAgree(fr); err != nil {
			return decoded{}, err
		}
		fr.Hash(key)
		m.add(fr)
	}
	if rec.err != nil {
		return decoded{}, rec.fault(nil)
	}
	if rec.n != size {
		return decoded{}, fmt.Errorf("%w: hashed %d of %d bytes", errUndecodable, rec.n, size)
	}
	return decoded{samples: samples, audioKey: key.Sum(nil), fileHash: sum.Sum(nil), blocks: m.blocks, peak: m.peak()}, nil
}

// headerAgrees reports how fr's header contradicts STREAMINFO, as an
// [errUndecodable] error, or nil when it does not. A frame rate of 0 is the
// header's "take it from STREAMINFO"; a depth of 0 is too, but mewkiz/flac
// decodes such a frame's subframes at 0 bits, so it reads as a
// disagreement. No libFLAC or ffmpeg encoder writes that code.
func headerAgrees(fr *frame.Frame, si tagio.StreamInfo) error {
	switch {
	case fr.BitsPerSample != si.BitsPerSample:
		return fmt.Errorf("%w: frame has %d bits per sample, STREAMINFO %d", errUndecodable, fr.BitsPerSample, si.BitsPerSample)
	case fr.Channels.Count() != int(si.Channels):
		return fmt.Errorf("%w: frame has %d channels, STREAMINFO %d", errUndecodable, fr.Channels.Count(), si.Channels)
	case fr.SampleRate != 0 && fr.SampleRate != si.SampleRate:
		return fmt.Errorf("%w: frame has rate %d, STREAMINFO %d", errUndecodable, fr.SampleRate, si.SampleRate)
	case fr.BlockSize == 0:
		return fmt.Errorf("%w: frame of no samples", errUndecodable)
	case si.MaxBlockSize != 0 && fr.BlockSize > si.MaxBlockSize:
		return fmt.Errorf("%w: frame has %d samples, STREAMINFO's maximum is %d", errUndecodable, fr.BlockSize, si.MaxBlockSize)
	}
	return nil
}

// subframesAgree reports whether every subframe of fr holds exactly the
// frame's block size. mewkiz/flac v1.0.14 already refuses a subframe whose
// decoded length differs (decodeLPC), so this never fires on a real stream;
// it keeps Frame.Hash from indexing past a short subframe if a later
// release stops refusing it.
func subframesAgree(fr *frame.Frame) error {
	for i, sf := range fr.Subframes {
		if len(sf.Samples) != int(fr.BlockSize) {
			return fmt.Errorf("%w: subframe %d holds %d samples, the frame %d", errUndecodable, i, len(sf.Samples), fr.BlockSize)
		}
	}
	return nil
}

// recordedReader counts the bytes it passes and remembers the first read
// error that is not io.EOF.
type recordedReader struct {
	r   io.Reader
	n   int64
	err error
}

func (r *recordedReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	r.n += int64(n)
	if err != nil && !errors.Is(err, io.EOF) && r.err == nil {
		r.err = err
	}
	return n, err
}

// fault classifies a decoder failure by what the reads did.
func (r *recordedReader) fault(decodeErr error) error {
	if r.err != nil {
		return couldNotRun("read staged file", r.err)
	}
	return fmt.Errorf("%w: %w", errUndecodable, decodeErr)
}
