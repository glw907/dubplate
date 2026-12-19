package catalog

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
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
// The text is lowercased and its white space folded, as [SortKey] does
// with no transliteration table; a name typed with its accents is found
// by its name as written. A result whose sort key begins with the text
// comes first; then, for text of three or more characters, each result
// holding every word of three or more characters in its sort key or its
// name; and, among albums, the albums of each artist found. Each of
// those tiers is in sort key order. The empty text returns everything,
// by sort key. A folder v cannot see, or none, returns [ErrNotFound].
func Search(ctx context.Context, h *store.Handle, v Viewer, q SearchQuery) (Found, error) {
	scope, scopeArgs, err := folderScope(ctx, h, v, q.Folder)
	if err != nil {
		return Found{}, err
	}
	key := SortKey(q.Text, "", nil)
	match := trigramQuery(key)
	var found Found

	// Each kind pages bare ids first, as the lists do, so a row's
	// columns are read only for the rows its page keeps.
	artistHits, artistArgs := hits(key, match, "artist", "artists", "sort_key", "")
	found.Artists, err = store.QueryAll(ctx, h, scanArtist, `SELECT `+artistColumns+` FROM (`+
		page(`ar.id`, `artists ar`+join(artistHits, "ar.id"),
			`EXISTS (SELECT 1 FROM album_artists aa JOIN albums a ON a.id = aa.album_id
				WHERE aa.artist_id = ar.id AND a.collection_id IN (`+scope+`))`,
			order(artistHits)+`ar.sort_key, ar.name, ar.id`)+`) p
		JOIN artists ar ON ar.id = p.id JOIN album_artists aa ON aa.artist_id = ar.id JOIN albums a ON a.id = aa.album_id
		WHERE a.collection_id IN (`+scope+`) GROUP BY p.n ORDER BY p.n`,
		append(searchArgs(artistArgs, scopeArgs, q.Artists), scopeArgs...)...)
	if err != nil {
		return Found{}, fmt.Errorf("search artists: %w", err)
	}

	// An album is also found by an artist found, after every album
	// found by its own title.
	byArtist := ""
	if artistHits != "" {
		byArtist = ` UNION ALL SELECT album_id, 2 FROM album_artists
			WHERE artist_id IN (SELECT ref FROM (` + artistHits + `))`
	}
	albumHits, albumArgs := hits(key, match, "album", "albums", "title_sort_key", byArtist)
	if artistHits != "" {
		albumArgs = append(albumArgs, artistArgs...)
	}
	found.Albums, err = store.QueryAll(ctx, h, scanAlbum, `SELECT `+albumColumns+` FROM (`+
		page(`a.id`, `albums a`+join(albumHits, "a.id"), `a.collection_id IN (`+scope+`)`,
			order(albumHits)+`a.title_sort_key, a.id`)+`) p
		JOIN albums a ON a.id = p.id ORDER BY p.n`,
		searchArgs(albumArgs, scopeArgs, q.Albums)...)
	if err != nil {
		return Found{}, fmt.Errorf("search albums: %w", err)
	}

	songHits, songArgs := hits(key, match, "track", "tracks", "title_sort_key", "")
	found.Songs, err = store.QueryAll(ctx, h, func(rows *sql.Rows) (SongView, error) { return scanSong(rows) },
		`SELECT `+songColumns+` FROM (`+
			page(`t.id`, `tracks t`+join(songHits, "t.id"), `t.collection_id IN (`+scope+`)`,
				order(songHits)+`t.title_sort_key, t.id`)+`) p
		JOIN tracks t ON t.id = p.id JOIN albums a ON a.id = t.album_id ORDER BY p.n`,
		searchArgs(songArgs, scopeArgs, q.Songs)...)
	if err != nil {
		return Found{}, fmt.Errorf("search songs: %w", err)
	}
	return found, nil
}

// maxTerms is the most words a trigram match requires. A match's cost
// grows with its terms, so the words past it are dropped.
const maxTerms = 8

// trigramQuery is the FTS5 query for key: each distinct word of key
// long enough for a trigram match, up to maxTerms of them, quoted as a
// string, all of them required. It is empty when key holds no such
// word, and the search then runs by prefix alone.
func trigramQuery(key string) string {
	var terms []string
	for w := range strings.FieldsSeq(key) {
		term := `"` + strings.ReplaceAll(w, `"`, `""`) + `"`
		if utf8.RuneCountInString(w) >= minTrigram && !slices.Contains(terms, term) {
			terms = append(terms, term)
		}
		if len(terms) == maxTerms {
			break
		}
	}
	return strings.Join(terms, " AND ")
}

// hits selects, for a non-empty key, each row of one kind the search
// finds as (ref, tier): rows of table whose column begins with key, at
// tier 0; the index's entries of kind that match, at tier 1; and the
// rows more selects, a UNION ALL arm whose arguments the caller
// appends. A row found more than once keeps its first tier. It returns
// "" for the empty key, which finds everything.
//
// A tier is ordered by sort key, never by FTS5's rank: bm25 weighs a
// term by every row in the index, other members' private rows among
// them, so an order by rank would shift with what the viewer cannot see.
func hits(key, match, kind, table, column, more string) (string, []any) {
	if key == "" {
		return "", nil
	}
	// Every key that begins with key sorts from key up to key followed
	// by the highest code point, and an index on column reads that range.
	arms := `SELECT id AS ref, 0 AS tier FROM ` + table + ` WHERE ` + column + ` >= ? AND ` + column + ` < ?`
	args := []any{key, key + string(utf8.MaxRune)}
	if match != "" {
		arms += ` UNION ALL SELECT ref, 1 FROM search_index WHERE search_index MATCH ? AND kind = ?`
		args = append(args, match, kind)
	}
	return `SELECT ref, min(tier) AS tier FROM (` + arms + more + `) GROUP BY ref`, args
}

func join(hits, column string) string {
	if hits == "" {
		return ""
	}
	return ` JOIN (` + hits + `) h ON h.ref = ` + column
}

func order(hits string) string {
	if hits == "" {
		return ""
	}
	return `h.tier, `
}

func searchArgs(hitArgs, scopeArgs []any, p Page) []any {
	args := append(append([]any{}, hitArgs...), scopeArgs...)
	return append(args, p.Count, p.Offset)
}
