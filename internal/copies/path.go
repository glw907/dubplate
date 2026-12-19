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
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
)

const (
	leafName = "copies"
	// leafPerm keeps copies private to the service user, as the unit's
	// UMask=0027 and deploy.sh's 0700 do.
	leafPerm = 0o700
)

// A codec is the format a rung's copy is written in.
type codec int

const (
	opus codec = iota
	mp3
)

// A rung is one copy of a track: its codec and its bit rate in kbps.
type rung struct {
	codec   codec
	bitrate int
}

// rungs are the copies every track gets, Opus first.
var rungs = []rung{
	{opus, 128}, {opus, 96}, {opus, 64},
	{mp3, 256}, {mp3, 192}, {mp3, 128},
}

// file is the rung's file name in its track's directory, such as
// 128.ogg or 256.mp3.
func (r rung) file() string {
	ext := ".ogg"
	if r.codec == mp3 {
		ext = ".mp3"
	}
	return strconv.Itoa(r.bitrate) + ext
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
