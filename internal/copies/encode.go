package copies

import (
	"bytes"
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

// stderrTail caps how much of ffmpeg's error output an error carries.
const stderrTail = 512

// encode writes every rung of the track at src, whose audio key is key,
// with one ffmpeg run. Each output goes to a temporary file in the
// track's directory, named with an explicit format, since ffmpeg writes
// an MP3's Info frame, the gapless header, only to a seekable file.
// Only once ffmpeg exits 0 is each output synced and renamed in, so a
// failed or killed run leaves no file at a copy's path, and its
// temporary files are removed.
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
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y",
		"-i", src, "-map_metadata", "-1", "-vn"}
	for _, r := range rungs {
		f, err := os.CreateTemp(dir, "."+r.file()+".*.tmp")
		if err != nil {
			return fmt.Errorf("make a temporary copy: %w", err)
		}
		temps = append(temps, f.Name())
		if err := f.Close(); err != nil {
			return fmt.Errorf("close a temporary copy: %w", err)
		}
		args = append(args, outputArgs(r, f.Name())...)
	}

	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, e.program, args...)
	cmd.Stderr = &stderr
	// ffmpeg starts no child, so a short wait after the kill is enough
	// for its output to drain.
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg: %w: %s", err, tail(stderr.String()))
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

// outputArgs are ffmpeg's arguments for r's output to path.
func outputArgs(r rung, path string) []string {
	rate := strconv.Itoa(r.bitrate) + "k"
	if r.codec == mp3 {
		return []string{"-map", "0:a", "-c:a", "libmp3lame", "-b:a", rate, "-f", "mp3", path}
	}
	return []string{"-map", "0:a", "-c:a", "libopus", "-b:a", rate, "-vbr", "on", "-f", "ogg", path}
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

// tail is the last stderrTail bytes of s, trimmed.
func tail(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > stderrTail {
		s = "..." + s[len(s)-stderrTail:]
	}
	return s
}
