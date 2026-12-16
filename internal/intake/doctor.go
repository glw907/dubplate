package intake

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/doctor"
	"github.com/glw907/dubplate/internal/intake/volume"
	"github.com/glw907/dubplate/internal/store"
)

// collectionsVersion is the lowest store version holding the
// collections table (0003_catalog.sql).
const collectionsVersion = 3

// stateNamesVersion is the lowest store version whose submissions name
// their states as intake writes them today (0007_snake_case.sql).
const stateNamesVersion = 7

// Facts are what a store inspection reads for the doctor command: the
// collection roots, relative to the library root, and the accepted
// uploads waiting for admission.
type Facts struct {
	roots [][]byte
	// waiting counts the accepted uploads, and oldest is when the one
	// that has waited longest reached accepted, in microseconds.
	waiting int
	oldest  int64
}

// Reader returns the [store.Reader] that fills f from the collections
// and submissions tables.
func (f *Facts) Reader() store.Reader {
	return func(ctx context.Context, q store.Querier, version int) error {
		if version < collectionsVersion {
			return nil
		}
		if version >= stateNamesVersion {
			var oldest sql.NullInt64
			err := q.QueryRowContext(ctx, `SELECT count(*), min(updated_at) FROM submissions WHERE state = ?`,
				stateAccepted).Scan(&f.waiting, &oldest)
			if err != nil {
				return fmt.Errorf("count the uploads waiting for admission: %w", err)
			}
			f.oldest = oldest.Int64
		}
		rows, err := q.QueryContext(ctx, `SELECT root_path FROM collections ORDER BY root_path`)
		if err != nil {
			return fmt.Errorf("list collection roots: %w", err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var root []byte
			if err := rows.Scan(&root); err != nil {
				return fmt.Errorf("scan a collection root: %w", err)
			}
			f.roots = append(f.roots, root)
		}
		return rows.Err()
	}
}

// volumeRowName is the name of the row reporting the music volume:
// staging, the library root, and the collection roots under it.
const volumeRowName = "music volume"

// DoctorRows renders the music volume row for cfg and, while accepted
// uploads wait for admission, the admission queue row: how many wait and
// since when the oldest has. It reads f only when report shows f's
// reader ran, since a refused inspection may leave f partly filled.
func DoctorRows(cfg *config.Config, report store.Report, f Facts) []doctor.Row {
	if report.Facts == nil {
		f = Facts{}
	}
	row := doctor.Row{Name: volumeRowName}
	row.Status, row.Failed = volumeStatus(cfg, f.roots)
	rows := []doctor.Row{row}
	if f.waiting > 0 {
		rows = append(rows, doctor.Row{Name: "admission queue", Status: fmt.Sprintf("%d accepted uploads waiting; the oldest since %s",
			f.waiting, store.TimeFromMicros(f.oldest).Format(time.RFC3339))})
	}
	return rows
}

// volumeStatus renders the music volume row: what the check serve runs
// at startup finds of staging and the library root, then where each of
// roots sits.
//
// A directory not created yet is named without failing the row, as on
// a fresh box before deploy.sh runs, and a collection root not created
// yet reads "not created", since the store can list a root before it
// is made. Any other refusal from the startup check fails the row, as
// does a collection root outside the library root's mount. A nil cfg
// ([config.Load] refused the environment) reads "not checked".
func volumeStatus(cfg *config.Config, roots [][]byte) (status string, failed bool) {
	if cfg == nil {
		return "not checked", false
	}
	staging, library := volume.Stat(cfg.WallValue(StagingKey)), volume.Stat(cfg.LibraryRoot)
	var absent []string
	for _, d := range []struct {
		role string
		dir  volume.Dir
	}{{"staging directory", staging}, {"library root", library}} {
		if errors.Is(d.dir.Err, fs.ErrNotExist) {
			absent = append(absent, d.role+" "+d.dir.Path+" does not exist")
		}
	}
	if len(absent) > 0 {
		return strings.Join(absent, "; "), false
	}
	if err := volume.Check(staging, library); err != nil {
		return err.Error(), true
	}

	parts := []string{"ok: staging and the library root share one mount"}
	for _, root := range roots {
		path := filepath.Join(cfg.LibraryRoot, string(root))
		part, bad := collectionRootPart(path, volume.SameMount(volume.Stat(path), library))
		parts, failed = append(parts, part), failed || bad
	}
	return strings.Join(parts, "; "), failed
}

// collectionRootPart words the volume row's part for the collection root
// at path from err, what [volume.SameMount] said of it beside the library
// root, and reports whether that part fails the row.
func collectionRootPart(path string, err error) (string, bool) {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "collection root " + path + " not created", false
	case errors.Is(err, volume.ErrDifferentMounts):
		return "collection root " + path + " sits outside the library root's mount", true
	case err != nil:
		return "collection root: " + err.Error(), true
	default:
		return "collection root " + path + " on the library root's mount", false
	}
}
