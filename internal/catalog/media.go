package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// A SongFile is a track's original as the store records it: its
// collection's root under the library root, and the file's path under
// that root. Neither has been checked against the disk.
type SongFile struct {
	Root, RelPath string
}

// ReadSongFile returns track's file when v can see it, and
// [ErrNotFound] when not.
func ReadSongFile(ctx context.Context, h *store.Handle, v Viewer, track id.ID) (SongFile, error) {
	var root, rel []byte
	err := h.QueryRow(ctx, `SELECT c.root_path, t.rel_path FROM tracks t JOIN collections c ON c.id = t.collection_id
		WHERE t.id = ? AND t.collection_id IN (`+visible+`)`, track, string(v)).Scan(&root, &rel)
	if errors.Is(err, sql.ErrNoRows) {
		return SongFile{}, ErrNotFound
	}
	if err != nil {
		return SongFile{}, fmt.Errorf("read track %s's file: %w", track, err)
	}
	return SongFile{Root: string(root), RelPath: string(rel)}, nil
}

// An AlbumFiles is what a download of an album carries, as the store
// records it: its collection's root under the library root, its
// directory under that root, and its tracks' paths under that root, by
// disc and track. Whole reports a directory the album has to itself, so
// every file in it, extras included, is the album's; the directory a
// separate-tracks upload's albums share is not, and its tracks alone
// are the album's.
type AlbumFiles struct {
	Root, Dir string
	Whole     bool
	Tracks    []string
}

// ReadAlbumFiles returns album's files when v can see it, and
// [ErrNotFound] when not.
func ReadAlbumFiles(ctx context.Context, h *store.Handle, v Viewer, album id.ID) (AlbumFiles, error) {
	var root, dir []byte
	var unit string
	err := h.QueryRow(ctx, `SELECT c.root_path, a.rel_dir, a.unit FROM albums a JOIN collections c ON c.id = a.collection_id
		WHERE a.id = ? AND a.collection_id IN (`+visible+`)`, album, string(v)).Scan(&root, &dir, &unit)
	if errors.Is(err, sql.ErrNoRows) {
		return AlbumFiles{}, ErrNotFound
	}
	if err != nil {
		return AlbumFiles{}, fmt.Errorf("read album %s's directory: %w", album, err)
	}
	tracks, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (string, error) {
		var rel []byte
		err := rows.Scan(&rel)
		return string(rel), err
	}, `SELECT rel_path FROM tracks WHERE album_id = ? ORDER BY disc, track, id`, album)
	if err != nil {
		return AlbumFiles{}, fmt.Errorf("read album %s's track files: %w", album, err)
	}
	return AlbumFiles{Root: string(root), Dir: string(dir), Whole: unit == "album", Tracks: tracks}, nil
}
