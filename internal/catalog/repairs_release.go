package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// ReleaseBars is what stands against giving an album another release.
type ReleaseBars struct {
	// Separate is set for a separate track, whose directory other albums
	// share.
	Separate bool
	// Busy is set while a repair of the album is unfinished.
	Busy bool
	// Collection is the album's, and Files lists its tracks and their
	// paths in the order [ReleaseFiles] gives, so that two equal reads found
	// the album the same.
	Collection id.ID
	Files      string
}

// ReadReleaseBars reads in tx what stands against giving album another
// release, whatever the release. It returns [ErrNotFound] when album has
// no row.
func ReadReleaseBars(ctx context.Context, tx *store.Tx, album id.ID) (ReleaseBars, error) {
	var b ReleaseBars
	err := tx.QueryRow(ctx, `SELECT a.unit != 'album',
			EXISTS (SELECT 1 FROM album_repairs r WHERE r.album_id = a.id AND r.state IN ('waiting', 'building', 'open')),
			a.collection_id, coalesce((SELECT group_concat(hex(t.id) || ' ' || hex(t.rel_path), ',' ORDER BY t.rel_path)
				FROM tracks t WHERE t.album_id = a.id), '')
		FROM albums a WHERE a.id = ?`, album).Scan(&b.Separate, &b.Busy, &b.Collection, &b.Files)
	if errors.Is(err, sql.ErrNoRows) {
		return ReleaseBars{}, ErrNotFound
	}
	if err != nil {
		return ReleaseBars{}, fmt.Errorf("read what stands against a change of release: %w", err)
	}
	return b, nil
}

// A ReleaseFile is one track's file: its path under the library, and the
// length of its audio in seconds.
type ReleaseFile struct {
	Path   string
	Length float64
}

// ReleaseFiles lists the files of album's tracks in the order of their
// paths, which is the order a repair lists the tracks in.
func ReleaseFiles(ctx context.Context, h *store.Handle, album id.ID) ([]ReleaseFile, error) {
	files, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (ReleaseFile, error) {
		var f ReleaseFile
		var root, rel []byte
		err := rows.Scan(&root, &rel, &f.Length)
		f.Path = path.Join(string(root), string(rel))
		return f, err
	}, `SELECT c.root_path, t.rel_path, coalesce(CAST(t.samples AS REAL) / t.sample_rate, 0)
		FROM tracks t JOIN collections c ON c.id = t.collection_id WHERE t.album_id = ? ORDER BY t.rel_path`, album)
	if err != nil {
		return nil, fmt.Errorf("list the files of album %s: %w", album, err)
	}
	return files, nil
}

// QueueRelease records in tx a waiting repair that gives album the
// release candidate describes, a JSON object with the release's id as
// release_id. admin asked for it, from the report report when that is
// not nil. The caller has read in tx that nothing stands against it.
func QueueRelease(ctx context.Context, tx *store.Tx, album id.ID, candidate string, admin identity.UserID, report *id.ID, at int64) error {
	_, err := tx.Exec(ctx, `INSERT INTO album_repairs (id, album_id, kind, requested_by, report_id, release_candidate, state, requested_at, at)
		VALUES (?, ?, 'release', ?, ?, ?, 'waiting', ?, ?)`, id.New(), album, admin, report, candidate, at, at)
	if err != nil {
		return fmt.Errorf("queue a change of release: %w", err)
	}
	return nil
}
