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

// RenameAlbum gives a's row in tx the names, dates, and release facts of
// a, and a's credits in place of the ones it has. It picks the album's
// genres again, which reads its tracks' order, so [RenameTrack] runs on
// each of them first. The row keeps its id, and its tracks give up their
// paths for ones no album uses, so that [RetagTrack] can hand one track
// the path another had.
func RenameAlbum(ctx context.Context, tx *store.Tx, a Album) error {
	missing, err := jsonList(a.MissingTracks)
	if err != nil {
		return err
	}
	links, err := jsonList(a.Links)
	if err != nil {
		return err
	}
	kind, others, discs, err := kindColumns(a)
	if err != nil {
		return err
	}
	genres, err := genresColumn(a.Genres)
	if err != nil {
		return err
	}
	if err := updateOne(ctx, tx, `UPDATE albums SET title = ?, artist = ?, title_sort_key = ?, artist_sort_key = ?,
		year = ?, month = ?, day = ?, original_year = ?, disc_total = ?, missing_tracks = ?, release_links = ?,
		kind = ?, other_kinds = ?, compilation = ?, disc_titles = ?, mb_genres = ?,
		mb_release_id = ?, mb_release_group_id = ? WHERE id = ?`,
		a.Title, a.Artist, a.TitleSortKey, a.ArtistSortKey, a.Year, a.Month, a.Day, a.OriginalYear, a.DiscTotal,
		missing, links, kind, others, a.Compilation, discs, genres, nullable(a.ReleaseID), nullable(a.ReleaseGroupID), a.ID); err != nil {
		return fmt.Errorf("rename album %s: %w", a.ID, err)
	}
	if err := FillGenres(ctx, tx, a.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE tracks SET rel_path = CAST('.repair/' || hex(id) AS BLOB) WHERE album_id = ?`, a.ID); err != nil {
		return fmt.Errorf("clear the track paths of album %s: %w", a.ID, err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM album_artists WHERE album_id = ?`, a.ID); err != nil {
		return fmt.Errorf("clear the credits of album %s: %w", a.ID, err)
	}
	return addCredits(ctx, tx, albumCredit, a.ID, albumCredits(a))
}

// RenameTrack gives t's row in tx the names, position, and release facts
// of t, and t's credits in place of the ones it has. The row keeps its
// id.
func RenameTrack(ctx context.Context, tx *store.Tx, album id.ID, t Track) error {
	if err := updateOne(ctx, tx, `UPDATE tracks SET title = ?, artist = ?, disc = ?, track = ?, title_sort_key = ?,
		mb_recording_id = ?, mb_track_id = ? WHERE id = ? AND album_id = ?`,
		t.Title, t.Artist, t.Disc, t.Track, t.TitleSortKey, nullable(t.RecordingID), nullable(t.TrackID), t.ID, album); err != nil {
		return fmt.Errorf("rename track %s: %w", t.ID, err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM track_artists WHERE track_id = ?`, t.ID); err != nil {
		return fmt.Errorf("clear the credits of track %s: %w", t.ID, err)
	}
	return addCredits(ctx, tx, trackCredit, t.ID, t.Artists)
}
