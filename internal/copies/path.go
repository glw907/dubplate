// Package copies makes the lossy copies a music app streams: one ffmpeg
// run a track writes Ogg Opus at 128, 96, and 64 kbps and MP3 CBR at
// 256, 192, and 128 kbps, ahead of any request (record 0084).
//
// A copy lives at copies/<first 2 hex>/<audio key hex>/<rung> under the
// state directory, keyed by the track's audio key, so a retag or a new
// cover keeps it. Copies carry no tags and sit outside every backup: the
// encoder's sweep makes any that are missing, after admission and after
// a restore alike.
package copies

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

const (
	leafName = "copies"
	// leafPerm keeps copies private to the service user, as the unit's
	// UMask=0027 and deploy.sh's 0700 do.
	leafPerm = 0o700
)

// A rung is one copy of a track: its bit rate in kbps, its file
// extension, and the ffmpeg arguments that select its encoder and
// container.
type rung struct {
	bitrate int
	ext     string
	codec   []string
}

var (
	opus = []string{"-c:a", "libopus", "-vbr", "on", "-f", "ogg"}
	mp3  = []string{"-c:a", "libmp3lame", "-id3v2_version", "0", "-f", "mp3"}
)

// rungs are the copies every track gets, Opus first.
var rungs = []rung{
	{128, ".ogg", opus}, {96, ".ogg", opus}, {64, ".ogg", opus},
	{256, ".mp3", mp3}, {192, ".mp3", mp3}, {128, ".mp3", mp3},
}

// file is the rung's file name in its track's directory, such as
// 128.ogg or 256.mp3.
func (r rung) file() string {
	return strconv.Itoa(r.bitrate) + r.ext
}

// A Leaf is the state directory's copies leaf.
type Leaf struct {
	dir string
}

// Open returns stateDir's copies leaf, creating it when stateDir lets
// it. Deployed, the service's sandbox grants only the leaves deploy.sh
// created. A leaf deployment never made is refused, and serve refuses to
// start. A leaf wider than 0700 is refused too: os.Mkdir leaves an
// existing directory's mode alone.
func Open(stateDir string) (*Leaf, error) {
	dir := filepath.Join(stateDir, leafName)
	if err := os.Mkdir(dir, leafPerm); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, fmt.Errorf("copies leaf %s does not exist and can't be created (%v); deployment creates it", dir, err)
	}
	info, err := os.Stat(dir)
	switch {
	case err != nil:
		return nil, fmt.Errorf("copies leaf: %w", err)
	case !info.IsDir():
		return nil, fmt.Errorf("copies leaf %s is not a directory", dir)
	case info.Mode().Perm()&^leafPerm != 0:
		return nil, fmt.Errorf("copies leaf %s has mode %o, want at most %o", dir, info.Mode().Perm(), leafPerm)
	}
	return &Leaf{dir: dir}, nil
}

// keyDir is the directory under leaf that holds the copies of the track
// whose audio key is key.
func keyDir(leaf string, key []byte) string {
	name := hex.EncodeToString(key)
	return filepath.Join(leaf, name[:2], name)
}

// A Copy names one lossy copy of a track: one rung of one format.
type Copy struct {
	r rung
}

// File is the copy's file name in its track's directory, such as
// 128.ogg or 256.mp3.
func (c Copy) File() string {
	return c.r.file()
}

// ContentType is the copy's media type: audio/ogg for an Opus copy and
// audio/mpeg for an MP3 one.
func (c Copy) ContentType() string {
	if c.r.ext == ".ogg" {
		return "audio/ogg"
	}
	return "audio/mpeg"
}

// Pick returns the copy a stream request asks for by its format and its
// maxBitRate, a cap in kbps where 0 or less is none. Format "raw", or
// no format and no cap, asks for the original, and Pick reports false. "opus", or no format with a cap,
// picks an Opus rung; any other format picks an MP3 one. A cap picks the
// highest rung at or under it, and a cap below the lowest rung picks
// the lowest; with no cap the highest rung is picked. format is read
// with its case folded.
func Pick(format string, maxBitRate int) (Copy, bool) {
	format = strings.ToLower(format)
	switch {
	case format == "raw", format == "" && maxBitRate <= 0:
		return Copy{}, false
	case format == "opus", format == "":
		return Copy{pickRung(".ogg", maxBitRate)}, true
	default:
		return Copy{pickRung(".mp3", maxBitRate)}, true
	}
}

// pickRung returns the rung with extension ext that a cap of maxBitRate
// kbps picks. rungs lists each format's rungs from highest to lowest.
func pickRung(ext string, maxBitRate int) rung {
	var lowest rung
	for _, r := range rungs {
		if r.ext != ext {
			continue
		}
		if maxBitRate <= 0 || r.bitrate <= maxBitRate {
			return r
		}
		lowest = r
	}
	return lowest
}

// OpenCopy opens c's copy of the track whose id is track, from the
// copies leaf under stateDir, when it is a regular file. It returns an
// error wrapping [fs.ErrNotExist] when the encoder has not made the copy
// yet, and an error for a leaf that is missing. The caller has already
// checked that the member may play track: OpenCopy reads its audio key
// and nothing else. The copy is opened under the leaf as an [os.Root],
// so nothing planted in the leaf reaches a file outside it.
func OpenCopy(ctx context.Context, h *store.Handle, stateDir string, track id.ID, c Copy) (*os.File, fs.FileInfo, error) {
	var key []byte
	err := h.QueryRow(ctx, `SELECT audio_key FROM tracks WHERE id = ?`, track).Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, fmt.Errorf("track %s: %w", track, fs.ErrNotExist)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read track %s's audio key: %w", track, err)
	}
	if len(key) == 0 {
		return nil, nil, fmt.Errorf("track %s has no audio key: %w", track, fs.ErrNotExist)
	}
	leaf, err := os.OpenRoot(filepath.Join(stateDir, leafName))
	if err != nil {
		return nil, nil, fmt.Errorf("open the copies leaf: %w", err)
	}
	defer func() { _ = leaf.Close() }()
	file, err := leaf.Open(filepath.Join(keyDir("", key), c.File()))
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("copy %s is not a regular file", file.Name())
	}
	if err != nil {
		_ = file.Close()
		return nil, nil, err
	}
	return file, info, nil
}
