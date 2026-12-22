package catalog

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// An AddedAlbum is one album with who added it and when.
type AddedAlbum struct {
	ID            id.ID
	Title, Artist string
	// Cover is the album's cover, as [Art] names it, nil when it has none.
	Cover    []byte
	Admitted time.Time
	User     identity.UserID
	// AdderName and Source are as an [Adder]'s Name and Source.
	AdderName, Source string
}

// An AddedQuery names one page of albums: the ones User added, or, with
// All, the ones anyone did. Text, when not empty, keeps the albums
// [Search] finds for it.
type AddedQuery struct {
	User identity.UserID
	All  bool
	Text string
	Page Page
}

// AddedAlbums returns q's page of the albums v can see, the most
// recently admitted first, and how many albums q names on every page.
func AddedAlbums(ctx context.Context, h *store.Handle, v Viewer, q AddedQuery) ([]AddedAlbum, int, error) {
	where, args := `a.collection_id IN (`+visible+`)`, []any{string(v)}
	if !q.All {
		where += ` AND a.user_id = ?`
		args = append(args, q.User)
	}
	if found, foundArgs := albumHits(q.Text); found != "" {
		where += ` AND a.id IN (SELECT ref FROM (` + found + `))`
		args = append(args, foundArgs...)
	}
	var total int
	if err := h.QueryRow(ctx, `SELECT count(*) FROM albums a WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count the albums members added: %w", err)
	}
	albums, err := store.QueryAll(ctx, h, func(rows *sql.Rows) (AddedAlbum, error) {
		var a AddedAlbum
		var admitted int64
		err := rows.Scan(&a.ID, &a.Title, &a.Artist, &a.Cover, &admitted, &a.User, &a.AdderName, &a.Source)
		a.Admitted = store.TimeFromMicros(admitted)
		return a, err
	}, `SELECT a.id, a.title, a.artist, a.cover_hash, a.admitted_at, a.user_id, u.display_name, a.source
		FROM (`+page(`a.id`, `albums a`, where, albumOrders[Newest])+`) p
		JOIN albums a ON a.id = p.id JOIN users u ON u.id = a.user_id ORDER BY p.n`, append(args, q.Page.Count, q.Page.Offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("list the albums members added: %w", err)
	}
	return albums, total, nil
}

// albumHits selects the albums [Search] finds for text, by title or by
// an artist they credit, as [hits] does, or returns "" for text that
// finds everything. A control character reads as a space, because the
// index's query language ends at a NUL.
func albumHits(text string) (string, []any) {
	key := SortKey(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text), "", nil)
	if key == "" {
		return "", nil
	}
	match := trigramQuery(key)
	artists, artistArgs := hits(key, match, "artist", "artists", "sort_key", "")
	found, args := hits(key, match, "album", "albums", "title_sort_key",
		` UNION ALL SELECT album_id, 2 FROM album_artists WHERE artist_id IN (SELECT ref FROM (`+artists+`))`)
	return found, append(args, artistArgs...)
}
