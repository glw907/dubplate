package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// Art names the picture an id is drawn with. An album or a song is
// drawn with the album's cover, Cover, the SHA-256 of the picture its
// files carry, nil when they carry none. An artist sets Artist and is
// drawn with the photo kept for ArtistMBID, which is empty for an
// artist with no MusicBrainz id.
type Art struct {
	Cover      []byte
	Artist     bool
	ArtistMBID string
}

// ArtOf returns what item, an album, song, or artist id, is drawn with,
// when v can see it, and [ErrNotFound] when not. An artist is known
// exactly as [ArtistAlbums] knows it.
func ArtOf(ctx context.Context, h *store.Handle, v Viewer, item id.ID) (Art, error) {
	var cover []byte
	err := h.QueryRow(ctx, `SELECT cover_hash FROM albums WHERE id = ? AND collection_id IN (`+visible+`)
		UNION ALL
		SELECT a.cover_hash FROM tracks t JOIN albums a ON a.id = t.album_id
		WHERE t.id = ? AND t.collection_id IN (`+visible+`)`, item, string(v), item, string(v)).Scan(&cover)
	if err == nil {
		return Art{Cover: cover}, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Art{}, fmt.Errorf("read the cover of %s: %w", item, err)
	}
	a, _, err := ArtistAlbums(ctx, h, v, item)
	if err != nil {
		return Art{}, err
	}
	return Art{Artist: true, ArtistMBID: a.MBID}, nil
}
