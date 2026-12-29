package catalog

import (
	"context"
	"fmt"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// RetagAlbum records in tx the cover the files of the album at dir carry
// now. The row keeps its id, so all that members keep about the album
// stays. An album no longer at dir is refused.
func RetagAlbum(ctx context.Context, tx *store.Tx, album id.ID, dir string, cover []byte) error {
	if err := updateOne(ctx, tx, `UPDATE albums SET cover_hash = ? WHERE id = ? AND rel_dir = ?`,
		cover, album, []byte(dir)); err != nil {
		return fmt.Errorf("update album %s: %w", album, err)
	}
	return nil
}

// RetagTrack records in tx the file album's track holds now: its path
// under the collection's root, its hash, and its size. The row takes its
// album's collection in the same statement, since a path is unique in
// one: another album's track may hold this one's old path in the new
// collection, or its new path in the old. The row keeps its id.
func RetagTrack(ctx context.Context, tx *store.Tx, album, track id.ID, relPath string, hash []byte, size int64) error {
	if err := updateOne(ctx, tx, `UPDATE tracks SET collection_id = (SELECT collection_id FROM albums WHERE id = tracks.album_id),
		rel_path = ?, file_hash = ?, size = ? WHERE id = ? AND album_id = ?`,
		[]byte(relPath), hash, size, track, album); err != nil {
		return fmt.Errorf("update track %s: %w", track, err)
	}
	return nil
}
