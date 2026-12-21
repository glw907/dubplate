package catalog

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// SongsByID returns the tracks of ids that v can see, in the order ids
// names them, one for each time an id is named. An id v cannot see and
// an id that names no track are both left out, so the answer never
// tells them apart.
func SongsByID(ctx context.Context, h *store.Handle, v Viewer, ids []id.ID) ([]SongView, error) {
	songs, err := byID(ctx, h, ids, func(rows *sql.Rows) (SongView, error) { return scanSong(rows) },
		func(s SongView) id.ID { return s.ID },
		`SELECT `+songColumns+` FROM tracks t JOIN albums a ON a.id = t.album_id
		WHERE t.collection_id IN (`+visible+`) AND t.id IN `, v)
	if err != nil {
		return nil, fmt.Errorf("read tracks by id: %w", err)
	}
	return songs, nil
}

// AlbumsByID returns the albums of ids that v can see, as [SongsByID]
// returns tracks.
func AlbumsByID(ctx context.Context, h *store.Handle, v Viewer, ids []id.ID) ([]AlbumView, error) {
	albums, err := byID(ctx, h, ids, scanAlbum, func(a AlbumView) id.ID { return a.ID },
		`SELECT `+albumColumns+` FROM albums a WHERE a.collection_id IN (`+visible+`) AND a.id IN `, v)
	if err != nil {
		return nil, fmt.Errorf("read albums by id: %w", err)
	}
	return albums, nil
}

// ArtistsByID returns the artists of ids that v can see, as [SongsByID]
// returns tracks. v sees an artist an album or a track it can see
// credits, as [ArtistAlbums] does, and AlbumCount counts the albums
// crediting it that v can see.
func ArtistsByID(ctx context.Context, h *store.Handle, v Viewer, ids []id.ID) ([]Artist, error) {
	artists, err := byID(ctx, h, ids, scanArtist, func(a Artist) id.ID { return a.ID },
		`SELECT ar.id, ar.name, ar.sort_name, ar.sort_key, coalesce(ar.mb_artist_id, ''),
			(SELECT count(DISTINCT a.id) FROM album_artists aa JOIN albums a ON a.id = aa.album_id
				WHERE aa.artist_id = ar.id AND a.collection_id IN (`+visible+`))
		FROM artists ar
		WHERE (EXISTS (SELECT 1 FROM album_artists aa JOIN albums a ON a.id = aa.album_id
				WHERE aa.artist_id = ar.id AND a.collection_id IN (`+visible+`))
			OR EXISTS (SELECT 1 FROM track_artists ta JOIN tracks t ON t.id = ta.track_id
				WHERE ta.artist_id = ar.id AND t.collection_id IN (`+visible+`)))
			AND ar.id IN `, v, v, v)
	if err != nil {
		return nil, fmt.Errorf("read artists by id: %w", err)
	}
	return artists, nil
}

// byID runs query, which ends in "IN " and binds one viewer for each
// entry of viewers, over the distinct ids of ids, and returns its rows
// in the order ids names them, a row repeated where an id repeats. An
// id with no row is left out.
func byID[T any](ctx context.Context, h *store.Handle, ids []id.ID, scan func(*sql.Rows) (T, error),
	key func(T) id.ID, query string, viewers ...Viewer) ([]T, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	distinct := make([]id.ID, 0, len(ids))
	seen := make(map[id.ID]bool, len(ids))
	for _, i := range ids {
		if !seen[i] {
			seen[i] = true
			distinct = append(distinct, i)
		}
	}
	args := make([]any, 0, len(viewers)+len(distinct))
	for _, v := range viewers {
		args = append(args, string(v))
	}
	for _, i := range distinct {
		args = append(args, i)
	}
	rows, err := store.QueryAll(ctx, h, scan,
		query+`(?`+strings.Repeat(", ?", len(distinct)-1)+`)`, args...)
	if err != nil {
		return nil, err
	}
	found := make(map[id.ID]T, len(rows))
	for _, r := range rows {
		found[key(r)] = r
	}
	out := make([]T, 0, len(ids))
	for _, i := range ids {
		if r, ok := found[i]; ok {
			out = append(out, r)
		}
	}
	return out, nil
}
