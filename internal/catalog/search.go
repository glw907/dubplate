package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/glw907/dubplate/internal/store"
)

// A Page is the slice of one kind of result a search returns: at most
// Count results, after skipping the first Offset.
type Page struct {
	Count, Offset int
}

// A SearchQuery is one search of the library. Text is the query as
// typed, and the empty text matches everything. A Folder other than 0
// narrows the search to the collection with that wire id.
type SearchQuery struct {
	Text                   string
	Folder                 int64
	Artists, Albums, Songs Page
}

// Found is what a search found, each kind in its page.
type Found struct {
	Artists []Artist
	Albums  []AlbumView
	Songs   []SongView
}

// minTrigram is the shortest text a trigram match finds anything for:
// SQLite's trigram tokenizer matches no row for a shorter substring.
const minTrigram = 3

// Search returns what q finds among the artists, albums, and songs v
// can see, each kind paged by its own Page. An artist is found when an
// album v can see credits it, as [Artists] lists it.
//
// The text is folded as a sort key is. A result whose sort key begins
// with the text comes first, by sort key; then, for text of three or
// more characters, each result holding every word of three or more
// characters in its sort key or its name, best match first; and, among
// albums, the albums of each artist found. The empty text returns
// everything, by sort key. A folder v cannot see, or none, returns
// [ErrNotFound].
func Search(ctx context.Context, h *store.Handle, v Viewer, q SearchQuery) (Found, error) {
	scope, scopeArgs, err := folderScope(ctx, h, v, q.Folder)
	if err != nil {
		return Found{}, err
	}
	key := SortKey(q.Text, "", nil)
	match := trigramQuery(key)
	var found Found

	artistHits, artistArgs := hits(key, match, "artist", "artists", "sort_key", "")
	found.Artists, err = store.QueryAll(ctx, h, scanArtist, `SELECT `+artistColumns+`
		FROM artists ar JOIN album_artists aa ON aa.artist_id = ar.id JOIN albums a ON a.id = aa.album_id`+
		join(artistHits, "ar.id")+` WHERE a.collection_id IN (`+scope+`)
		GROUP BY ar.id ORDER BY `+order(artistHits)+`ar.sort_key, ar.name, ar.id LIMIT ? OFFSET ?`,
		page(artistArgs, scopeArgs, q.Artists)...)
	if err != nil {
		return Found{}, fmt.Errorf("search artists: %w", err)
	}

	// An album is also found by an artist found, after every album
	// found by its own title.
	byArtist := ""
	var byArtistArgs []any
	if artistHits != "" {
		byArtist = ` UNION ALL SELECT album_id, 2, NULL FROM album_artists
			WHERE artist_id IN (SELECT ref FROM (` + artistHits + `))`
		byArtistArgs = artistArgs
	}
	albumHits, albumArgs := hits(key, match, "album", "albums", "title_sort_key", byArtist)
	albumArgs = append(albumArgs, byArtistArgs...)
	found.Albums, err = store.QueryAll(ctx, h, scanAlbum, `SELECT `+albumColumns+` FROM albums a`+
		join(albumHits, "a.id")+` WHERE a.collection_id IN (`+scope+`)
		ORDER BY `+order(albumHits)+`a.title_sort_key, a.id LIMIT ? OFFSET ?`,
		page(albumArgs, scopeArgs, q.Albums)...)
	if err != nil {
		return Found{}, fmt.Errorf("search albums: %w", err)
	}

	songHits, songArgs := hits(key, match, "track", "tracks", "title_sort_key", "")
	found.Songs, err = store.QueryAll(ctx, h, func(rows *sql.Rows) (SongView, error) { return scanSong(rows) },
		`SELECT `+songColumns+` FROM tracks t JOIN albums a ON a.id = t.album_id`+
			join(songHits, "t.id")+` WHERE t.collection_id IN (`+scope+`)
		ORDER BY `+order(songHits)+`t.title_sort_key, t.id LIMIT ? OFFSET ?`,
		page(songArgs, scopeArgs, q.Songs)...)
	if err != nil {
		return Found{}, fmt.Errorf("search songs: %w", err)
	}
	return found, nil
}

// folderScope selects the ids of the collections a read of v's library
// covers: every one v can see, or with a folder other than 0, the one
// with that wire id, when v can see it.
func folderScope(ctx context.Context, h *store.Handle, v Viewer, folder int64) (string, []any, error) {
	if folder == 0 {
		return visible, []any{string(v)}, nil
	}
	var coll []byte
	err := h.QueryRow(ctx, `SELECT id FROM collections WHERE wire_id = ? AND id IN (`+visible+`)`, folder, string(v)).Scan(&coll)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	if err != nil {
		return "", nil, fmt.Errorf("read music folder %d: %w", folder, err)
	}
	return `?`, []any{coll}, nil
}

// trigramQuery is the FTS5 query for key: each word of key long
// enough for a trigram match, quoted as a string, all of them required.
// It is empty when key holds no such word, and the search then runs by
// prefix alone.
func trigramQuery(key string) string {
	var terms []string
	for w := range strings.FieldsSeq(key) {
		if utf8.RuneCountInString(w) >= minTrigram {
			terms = append(terms, `"`+strings.ReplaceAll(w, `"`, `""`)+`"`)
		}
	}
	return strings.Join(terms, " AND ")
}

// hits selects, for a non-empty key, each row of one kind the search
// finds as (ref, tier, rank): rows of table whose column begins with
// key, at tier 0; the index's entries of kind that match, at tier 1,
// with FTS5's rank; and the rows more selects, a UNION ALL arm whose
// arguments the caller appends. A row found more than once keeps its
// first tier. It returns "" for the empty key, which finds everything.
func hits(key, match, kind, table, column, more string) (string, []any) {
	if key == "" {
		return "", nil
	}
	// Every key that begins with key sorts from key up to key followed
	// by the highest code point, and an index on column reads that range.
	arms := `SELECT id AS ref, 0 AS tier, NULL AS rank FROM ` + table + ` WHERE ` + column + ` >= ? AND ` + column + ` < ?`
	args := []any{key, key + string(utf8.MaxRune)}
	if match != "" {
		arms += ` UNION ALL SELECT ref, 1, rank FROM search_index WHERE search_index MATCH ? AND kind = ?`
		args = append(args, match, kind)
	}
	return `SELECT ref, min(tier) AS tier, min(rank) AS rank FROM (` + arms + more + `) GROUP BY ref`, args
}

// join is the join of hits to the row whose id is column, or nothing
// when hits is empty.
func join(hits, column string) string {
	if hits == "" {
		return ""
	}
	return ` JOIN (` + hits + `) h ON h.ref = ` + column
}

// order is the leading ORDER BY terms for hits: by tier, then, past
// the prefix tier, by rank, best first.
func order(hits string) string {
	if hits == "" {
		return ""
	}
	return `h.tier, iif(h.tier = 0, NULL, h.rank), `
}

// page is a search statement's arguments: its hits', its scope's, then
// the page's.
func page(hitArgs, scopeArgs []any, p Page) []any {
	args := append(append([]any{}, hitArgs...), scopeArgs...)
	return append(args, p.Count, p.Offset)
}
