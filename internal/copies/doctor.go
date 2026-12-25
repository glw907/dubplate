package copies

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/doctor"
	"github.com/glw907/dubplate/internal/store"
)

// tracksVersion is the lowest store version whose tracks carry an audio
// key (0012_catalog.sql).
const tracksVersion = 12

// versionWait bounds the doctor's run of ffmpeg -version.
const versionWait = 10 * time.Second

// Facts are what a store inspection reads for the doctor command: the
// distinct audio keys of the catalog's tracks.
type Facts struct {
	keys [][]byte
}

// Reader returns the [store.Reader] that fills f from the tracks table.
func (f *Facts) Reader() store.Reader {
	return func(ctx context.Context, q store.Querier, version int) error {
		if version < tracksVersion {
			return nil
		}
		rows, err := q.QueryContext(ctx, `SELECT DISTINCT audio_key FROM tracks`)
		if err != nil {
			return fmt.Errorf("list the tracks' audio keys: %w", err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var key []byte
			if err := rows.Scan(&key); err != nil {
				return fmt.Errorf("scan an audio key: %w", err)
			}
			f.keys = append(f.keys, key)
		}
		return rows.Err()
	}
}

// DoctorRows renders the ffmpeg row, which names the program serve runs
// and its version, and the lossy copies row, which counts the tracks
// still without copies and those whose encode failed, under stateDir's
// copies leaf, and says when too little space is free to make more.
// stateDir is "" when the environment does not set it. DoctorRows reads
// f only when report shows f's reader ran.
func DoctorRows(ctx context.Context, stateDir string, report store.Report, f Facts) []doctor.Row {
	program := doctor.Row{Name: "ffmpeg"}
	program.Status, program.Failed = programStatus(ctx)
	copies := doctor.Row{Name: "lossy copies"}
	switch {
	case stateDir == "" || report.Facts == nil:
		copies.Status = "not checked"
	default:
		copies.Status, copies.Failed = copiesStatus(filepath.Join(stateDir, leafName), f.keys, readSpace)
	}
	return []doctor.Row{program, copies}
}

// programStatus words the ffmpeg row: the path and the first line of
// ffmpeg -version, or a failure naming what serve does without it.
func programStatus(ctx context.Context) (status string, failed bool) {
	path, err := lookFFmpeg()
	if err != nil {
		return "not found on PATH; every stream serves the original", true
	}
	ctx, cancel := context.WithTimeout(ctx, versionWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-hide_banner", "-version")
	cmd.Env = ffmpegEnv
	out, err := cmd.Output()
	if err != nil {
		return fmt.Sprintf("%s does not run (%v); every stream serves the original", path, err), true
	}
	first, _, _ := bytes.Cut(out, []byte("\n"))
	return path + ": " + strings.TrimSpace(string(first)), false
}

// copiesStatus words the lossy copies row for the leaf at dir and the
// audio keys keys, with the leaf's free space read by readSpace. A
// missing leaf is named without failing the row, as the auth dir row
// names its own before serve first starts: deployment or serve creates
// it, and serve refuses to start where neither did. Space under the
// floor is named without failing the row too, since a track without
// copies streams its original.
func copiesStatus(dir string, keys [][]byte, readSpace func(string) (space, error)) (status string, failed bool) {
	if _, err := os.Stat(dir); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Sprintf("%d tracks; %s absent; deployment or serve creates it", len(keys), dir), false
		}
		return err.Error(), true
	}
	var waiting, broken int
	for _, key := range keys {
		kd := keyDir(dir, key)
		switch {
		case complete(kd):
		case statOK(filepath.Join(kd, failedMarker)):
			broken++
		default:
			waiting++
		}
	}
	status = fmt.Sprintf("%d tracks: %d without copies, %d failed", len(keys), waiting, broken)
	s, err := readSpace(dir)
	if err != nil {
		return status + "; " + err.Error(), true
	}
	if s.underFloor() {
		status += fmt.Sprintf("; under %d percent of the file system is free, so no new copy is made", minFreePercent)
	}
	return status, false
}

func statOK(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
