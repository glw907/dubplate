package pictures

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"strings"

	"github.com/glw907/dubplate/internal/engine/tagio"
)

// coverNames are the extra files' names, before the extension, that the
// files source takes as a cover, in Navidrome's order of preference.
var coverNames = []string{"cover", "folder", "front"}

// frontCover is the PICTURE block type of a front cover, the APIC
// enumeration's index 3.
const frontCover = 3

// maxTagBytes bounds the Vorbis comment block the files source reads
// past on its way to a picture: the files already passed intake's caps,
// and this one only keeps a damaged file from costing more.
const maxTagBytes = 16 << 20

// files is the album's own uploaded files.
type files struct{ log *slog.Logger }

func newFiles(d sourceDeps) source { return files{log: d.log} }

// find answers the album's cover candidates in order: the first extra
// named cover, then folder, then front, then the first audio file's
// first front-cover picture, at most four. Only the first file of each
// name is read, so an album of many cover files costs a bounded read.
// A file that fails to read is a failure; one that is gone is skipped.
func (s files) find(_ context.Context, t target, _ mode) ([]candidate, error) {
	if t.kind != kindCover {
		return nil, nil
	}
	var found []candidate
	for _, want := range coverNames {
		for _, extra := range t.extras {
			base := path.Base(extra.Name)
			if !strings.EqualFold(strings.TrimSuffix(base, path.Ext(base)), want) {
				continue
			}
			data, err := readCapped(extra.Path)
			if err != nil {
				return nil, err
			}
			if data != nil {
				found = append(found, candidate{data: data})
			}
			break
		}
	}
	if t.audio == "" {
		return found, nil
	}
	c, err := tagio.ParseBounded(t.audio, tagio.Bounds{TagBytes: maxTagBytes, PictureBytes: maxBytes})
	if errors.Is(err, fs.ErrNotExist) {
		return found, nil
	}
	if err != nil {
		s.log.Info("cover fill passed over an audio file", "error", err)
		return found, nil
	}
	for _, p := range c.Pictures {
		if p.Type == frontCover && p.Data != nil {
			return append(found, candidate{data: p.Data}), nil
		}
	}
	return found, nil
}

// readCapped reads at most one byte past maxBytes of the file at path,
// enough for normalize to refuse an oversized one. A file that is gone
// reads as nil.
func readCapped(path string) ([]byte, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open staged file: %w", err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read staged file: %w", err)
	}
	return data, nil
}
