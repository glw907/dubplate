package copies

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/atomicfile"
)

const (
	// stderrTail caps how much of ffmpeg's error output an error carries.
	stderrTail = 512
	// encodeWait ends an ffmpeg run that has stalled. Encodes run one at a
	// time, so a stalled one would hold every later copy until restart;
	// six copies of a 10-second track take 0.1 seconds on a workstation.
	encodeWait = 30 * time.Minute
)

// encode writes every rung of the track at src, whose audio key is key,
// with one ffmpeg run. Each output goes to a temporary file in the
// track's directory, named with an explicit format, since ffmpeg writes
// an MP3's Info frame, the gapless header, only to a seekable file.
// Only once ffmpeg exits 0 with every output under the size cap is each
// synced and renamed in, so a failed or killed run leaves no file at a
// copy's path, and its temporary files are removed.
func (e *Encoder) encode(ctx context.Context, src string, key []byte) (err error) {
	dir := keyDir(e.dir, key)
	if err := os.MkdirAll(dir, leafPerm); err != nil {
		return fmt.Errorf("make the copies directory: %w", err)
	}
	if err := removeTemps(dir); err != nil {
		return err
	}
	temps := make([]string, 0, len(rungs))
	defer func() {
		if err != nil {
			for _, tmp := range temps {
				_ = os.Remove(tmp)
			}
		}
	}()
	// The input is pinned to a FLAC file: no other demuxer is probed, no
	// network protocol is opened, and the file: prefix keeps a path from
	// reading as an option or a protocol whatever it starts with.
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y",
		"-protocol_whitelist", "file", "-f", "flac", "-i", "file:" + src}
	for _, r := range rungs {
		f, err := os.CreateTemp(dir, "."+r.file()+".*.tmp")
		if err != nil {
			return fmt.Errorf("make a temporary copy: %w", err)
		}
		temps = append(temps, f.Name())
		if err := f.Close(); err != nil {
			return fmt.Errorf("close a temporary copy: %w", err)
		}
		args = append(args, outputArgs(r, e.maxCopyBytes, f.Name())...)
	}

	ctx, cancel := context.WithTimeout(ctx, encodeWait)
	defer cancel()
	stderr := &lastBytes{max: stderrTail}
	cmd := exec.CommandContext(ctx, e.program, args...)
	cmd.Stderr = stderr
	// ffmpeg reads options from its environment (FFREPORT, http_proxy),
	// and serve's holds rendered secrets, so it gets none of it.
	cmd.Env = ffmpegEnv
	// ffmpeg starts no child, so a short wait after the kill is enough
	// for its output to drain.
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg: %w: %s", err, stderr)
	}
	// ffmpeg cuts an output off just past its -fs limit and still exits
	// 0, so a copy at the cap is taken for a truncated one.
	for i, r := range rungs {
		info, err := os.Stat(temps[i])
		if err != nil {
			return fmt.Errorf("read a copy's size: %w", err)
		}
		if info.Size() >= e.maxCopyBytes {
			return fmt.Errorf("%s reached the %d-byte cap on a copy", r.file(), e.maxCopyBytes)
		}
	}

	for i, r := range rungs {
		if err := syncFile(temps[i]); err != nil {
			return err
		}
		if err := os.Rename(temps[i], filepath.Join(dir, r.file())); err != nil {
			return fmt.Errorf("rename a copy in: %w", err)
		}
	}
	return atomicfile.SyncDir(dir)
}

// ffmpegEnv is the whole environment ffmpeg runs with.
var ffmpegEnv = []string{"LC_ALL=C"}

// outputArgs are ffmpeg's arguments for r's output to path, which ffmpeg
// ends just past maxBytes. ffmpeg applies an output option to the next
// output only, so each rung carries its own limit and drops the source's
// tags and chapters itself, and bitexact with an empty encoder tag keeps
// ffmpeg from writing its own: a copy carries no tag.
func outputArgs(r rung, maxBytes int64, path string) []string {
	args := []string{"-map", "0:a:0", "-map_metadata", "-1", "-map_chapters", "-1",
		"-fflags", "+bitexact", "-flags:a", "+bitexact", "-metadata:s:a:0", "encoder=",
		"-b:a", strconv.Itoa(r.bitrate) + "k", "-fs", strconv.FormatInt(maxBytes, 10)}
	return append(append(args, r.codec...), path)
}

// removeTemps removes the temporary files a run that never finished
// left in dir.
func removeTemps(dir string) error {
	left, err := filepath.Glob(filepath.Join(dir, ".*.tmp"))
	if err != nil {
		return fmt.Errorf("list temporary copies: %w", err)
	}
	for _, p := range left {
		if err := os.Remove(p); err != nil {
			return fmt.Errorf("remove a temporary copy: %w", err)
		}
	}
	return nil
}

// syncFile flushes path to disk, since ffmpeg closes its outputs
// without a sync and a rename of unsynced bytes can survive a crash as
// an empty file.
func syncFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open a copy to sync: %w", err)
	}
	return errors.Join(f.Sync(), f.Close())
}

// A lastBytes keeps the last max bytes written to it, so a stream that
// logs an error a frame cannot grow serve's memory.
type lastBytes struct {
	max int
	buf []byte
}

func (b *lastBytes) Write(p []byte) (int, error) {
	b.buf = append(b.buf, p...)
	if over := len(b.buf) - b.max; over > 0 {
		b.buf = append(b.buf[:0], b.buf[over:]...)
	}
	return len(p), nil
}

func (b *lastBytes) String() string {
	return strings.TrimSpace(string(b.buf))
}
