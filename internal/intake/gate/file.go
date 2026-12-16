package gate

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/glw907/dubplate/internal/engine/tagio"
	"github.com/glw907/dubplate/internal/reject"
)

// StagedFile is one received audio file, named the way staging keeps it.
type StagedFile struct {
	// Root is the staging directory's root. The gate opens Name through it
	// and hands tagio the joined path, a name no member chooses.
	Root *os.Root
	// Name is the server-minted path of the file under Root.
	Name string
	// Path is the member's relative path; only its extension is read.
	Path string
}

// FileResult is what the gate learned about one file. Code is empty for a
// pass and otherwise the first failing check's code; the fields filled
// before that check stay set, so a refused file still records its stream and
// hashes. A nil HeaderMD5 is the stream header's all-zero value, which means
// absent.
type FileResult struct {
	Code reject.Code

	SampleRate, BitsPerSample, Channels int
	Samples                             uint64
	AudioKey, HeaderMD5                 []byte // 16 bytes, or nil
	FileHash                            []byte // 32 bytes, or nil
	HasPicture                          bool

	// Loudness is the file's integrated loudness in LUFS and TruePeak its
	// highest four-times oversampled peak in dBTP, both by ITU-R BS.1770.
	// Each is nil where the gate refused the file before its stream proved
	// whole; Loudness is also nil when no gating block reached -70 LUFS,
	// and TruePeak when every sample is zero.
	Loudness, TruePeak *float64
	// blocks are the file's gating blocks at or above the absolute gate,
	// which [CheckAlbum] pools into the album's loudness.
	blocks histogram

	// OriginalTags is the tag set of a file the gate passed, encoded as the
	// JSON object a submission_files row stores. It is empty for a refused
	// file and for a set that encodes past maxStoredTags. The result holds
	// only this capped encoding, never the parsed set, because an album's
	// results all wait in memory for its verdict.
	OriginalTags string

	// Disc, Track, TrackTotal, and DiscTotal are read only for an album.
	// Disc is at least 1; a total of 0 is one the tags do not carry.
	Disc, Track, TrackTotal, DiscTotal int
}

// CheckFile runs a file's checks in order and stops at the first that
// fails: the container and format, the metadata bounds, the stream format,
// one pass of decode, hashing, and metering, and, for an album, the disc
// and track tags. A separate track's tags only prefill a form, so no check
// reads them, though the result keeps them.
//
// A non-nil error is not a verdict. [ErrCouldNotRun] says the server failed
// to read or run; ctx's own error says the check was cancelled, which it
// notices between frames.
func CheckFile(ctx context.Context, f StagedFile, p Policy, unit Unit) (FileResult, error) {
	var res FileResult
	refuse := func(code reject.Code) (FileResult, error) {
		res.Code = code
		return res, nil
	}

	file, err := f.Root.Open(f.Name)
	if err != nil {
		return res, couldNotRun("open", err)
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return res, couldNotRun("stat", err)
	}
	size := info.Size()

	// The ID3 test comes before the sniff, which would misreport a prefixed
	// FLAC as some other format.
	var head [3]byte
	if _, err := io.ReadFull(file, head[:]); err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return res, couldNotRun("read", err)
	}
	if string(head[:]) == "ID3" {
		return refuse(reject.ID3Tags)
	}
	row, ok := p.admitted(extension(f.Path))
	if !ok {
		return refuse(reject.BadExtension)
	}
	path := filepath.Join(f.Root.Name(), f.Name)
	format, err := tagio.Sniff(path)
	if err != nil {
		return codeOrError(res, err)
	}
	if format != row.Format {
		return refuse(reject.BadExtension)
	}

	c, err := tagio.ParseBounded(path, tagio.Bounds{TagBytes: p.MaxTagBytes, PictureBytes: p.MaxPictureBytes})
	if err != nil {
		return codeOrError(res, err)
	}
	si := c.StreamInfo
	res.SampleRate, res.BitsPerSample, res.Channels = int(si.SampleRate), int(si.BitsPerSample), int(si.Channels)
	res.HasPicture = len(c.Pictures) > 0
	ts := c.Tags()
	pass := func() (FileResult, error) {
		tags, err := encodeTags(&ts)
		if err != nil {
			return res, couldNotRun("encode tags", err)
		}
		res.OriginalTags = tags
		return res, nil
	}

	if res.SampleRate < p.MinSampleRate || res.BitsPerSample < p.MinBitsPerSample {
		return refuse(reject.BelowCDQuality)
	}
	if !slices.Contains([]int{16, 20, 24}, res.BitsPerSample) ||
		res.SampleRate > maxSampleRate || res.SampleRate == untestedSampleRate {
		return refuse(reject.UnsupportedFLAC)
	}

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return res, couldNotRun("rewind", err)
	}
	d, err := decode(ctx, file, size, si, decodeLimits{
		maxSamples:   uint64(si.SampleRate) * maxTrackSeconds,
		pcmAllowance: pcmAllowance,
		pcmPerByte:   pcmPerByte,
	})
	switch {
	case errors.Is(err, errOverrun):
		return refuse(reject.SourceDamaged)
	case errors.Is(err, errUndecodable):
		tagged, err := endsWithID3v1(file, size)
		if err != nil {
			return res, err
		}
		if tagged {
			return refuse(reject.ID3Tags)
		}
		return refuse(reject.Corrupt)
	case err != nil:
		return res, err
	}
	res.Samples, res.AudioKey, res.FileHash = d.samples, d.audioKey, d.fileHash
	if !isZero(si.MD5[:]) {
		res.HeaderMD5 = si.MD5[:]
	}
	switch {
	case d.samples == 0:
		return refuse(reject.EmptyTrack)
	case res.HeaderMD5 != nil && !bytes.Equal(res.HeaderMD5, d.audioKey):
		return refuse(reject.SourceDamaged)
	case si.TotalSamples != 0 && si.TotalSamples != d.samples:
		return refuse(reject.SourceDamaged)
	}
	res.blocks, res.Loudness, res.TruePeak = d.blocks, loudness(d.blocks), truePeak(d.peak)

	if unit != UnitAlbum {
		return pass()
	}
	res.Disc, res.Track = max(1, deref(ts.Disc)), deref(ts.Track)
	res.TrackTotal, res.DiscTotal = max(0, deref(ts.TrackTotal)), max(0, deref(ts.DiscTotal))
	if res.Track <= 0 {
		return refuse(reject.MissingTrackNumber)
	}
	return pass()
}

func deref(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}

func isZero(b []byte) bool {
	return !slices.ContainsFunc(b, func(c byte) bool { return c != 0 })
}

// codeOrError turns a tagio error into the file's reject code when it
// names one, and into a could-not-run error when it does not.
func codeOrError(res FileResult, err error) (FileResult, error) {
	code, ok := codeOf(err)
	if !ok {
		return res, couldNotRun("read tags", err)
	}
	res.Code = code
	return res, nil
}

// codeOf classifies a tagio error: the five sentinels are reasons to
// refuse the file, and anything else, a wrapped *fs.PathError among them, says the
// server could not read it. A chain past the block bound is corrupt: its
// blocks may carry no tag at all, so tags_too_large would misname it.
func codeOf(err error) (reject.Code, bool) {
	switch {
	case errors.Is(err, tagio.ErrMalformedContainer), errors.Is(err, tagio.ErrTooManyBlocks):
		return reject.Corrupt, true
	case errors.Is(err, tagio.ErrUnsupportedContainer):
		return reject.BadExtension, true
	case errors.Is(err, tagio.ErrTagsTooLarge):
		return reject.TagsTooLarge, true
	case errors.Is(err, tagio.ErrPictureTooLarge):
		return reject.PictureTooLarge, true
	}
	return "", false
}

// The rates the gate admits. mewkiz/flac logs a line on every frame whose
// header names 176.4 kHz and says it has no test file at that rate, so the
// gate refuses a stream declared there instead of decoding it unverified.
// 768 kHz is the highest rate a real converter writes.
const (
	maxSampleRate      = 768000
	untestedSampleRate = 176400
)

// endsWithID3v1 reports whether the last 128 bytes of the file begin with
// the ID3v1 identifier. mutagen finds the record the same way (seek 128
// from the end, look for "TAG"), and a decode error is the only reason to
// look, so a valid FLAC whose last bytes happen to spell TAG still passes.
func endsWithID3v1(file *os.File, size int64) (bool, error) {
	if size < 128 {
		return false, nil
	}
	var id [3]byte
	if _, err := file.ReadAt(id[:], size-128); err != nil {
		return false, couldNotRun("read trailer", err)
	}
	return string(id[:]) == "TAG", nil
}
