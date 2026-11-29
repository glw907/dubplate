package matcher

// Likelies is beets' Likelies, the result of get_most_common_tags
// (util/__init__.py:814-842), typed with the thirteen album-level
// [ItemFields] fields. Each field holds the plurality value across
// items, with ties broken by first-seen insertion order, which is item
// order.
type Likelies struct {
	Artist        string
	Album         string
	AlbumArtist   string
	Year          int
	DiscTotal     int
	MBAlbumID     string
	Label         string
	Barcode       string
	CatalogNum    string
	Country       string
	Media         string
	AlbumDisambig string
	DataSource    string
}

// Consensus reports, for each [Likelies] field, whether every item
// agreed on it. beets 2.14.1 has no such per-field record: its
// get_most_common_tags returns only the Likelies, and the one
// agreement it checks, on mb_albumid, lives in Source.from_items
// (autotag/source.py:43).
type Consensus struct {
	Artist        bool
	Album         bool
	AlbumArtist   bool
	Year          bool
	DiscTotal     bool
	MBAlbumID     bool
	Label         bool
	Barcode       bool
	CatalogNum    bool
	Country       bool
	Media         bool
	AlbumDisambig bool
	DataSource    bool
}

// MostCommonTags is beets' get_most_common_tags (util/__init__.py:
// 814-842): the plurality value of each of the thirteen album-level
// fields across items, in beets' own field order, plus whether every
// item agreed on each. An albumartist consensus, non-empty, overrides
// the returned Likelies.Artist (util/__init__.py:839-840).
//
// Every item in items counts toward both the plurality and the
// agreement test.
func MostCommonTags(items []ItemFields) (Likelies, Consensus) {
	var c Consensus
	likelies := Likelies{
		Artist:        likely(items, &c.Artist, func(i ItemFields) string { return i.Artist }),
		Album:         likely(items, &c.Album, func(i ItemFields) string { return i.Album }),
		AlbumArtist:   likely(items, &c.AlbumArtist, func(i ItemFields) string { return i.AlbumArtist }),
		Year:          likely(items, &c.Year, func(i ItemFields) int { return i.Year }),
		DiscTotal:     likely(items, &c.DiscTotal, func(i ItemFields) int { return i.DiscTotal }),
		MBAlbumID:     likely(items, &c.MBAlbumID, func(i ItemFields) string { return i.MBAlbumID }),
		Label:         likely(items, &c.Label, func(i ItemFields) string { return i.Label }),
		Barcode:       likely(items, &c.Barcode, func(i ItemFields) string { return i.Barcode }),
		CatalogNum:    likely(items, &c.CatalogNum, func(i ItemFields) string { return i.CatalogNum }),
		Country:       likely(items, &c.Country, func(i ItemFields) string { return i.Country }),
		Media:         likely(items, &c.Media, func(i ItemFields) string { return i.Media }),
		AlbumDisambig: likely(items, &c.AlbumDisambig, func(i ItemFields) string { return i.AlbumDisambig }),
		DataSource:    likely(items, &c.DataSource, func(i ItemFields) string { return i.DataSource }),
	}

	if c.AlbumArtist && likelies.AlbumArtist != "" {
		likelies.Artist = likelies.AlbumArtist
	}

	return likelies, c
}

// likely returns the plurality of get over items and sets *agreed to
// whether every item carried that value.
func likely[T comparable](items []ItemFields, agreed *bool, get func(ItemFields) T) T {
	values := make([]T, len(items))
	for i, item := range items {
		values[i] = get(item)
	}
	value, freq := plurality(values)
	*agreed = freq == len(items)
	return value
}

// plurality is Counter.most_common(1)[0] (util/__init__.py:803-811):
// the most common value in values and its count. Ties break by the
// value's first-seen index, as Counter's insertion order does, rather
// than by Go's randomized map order: order records each distinct
// value's first appearance, and the strict ">" below leaves the
// earliest of a tied pair in place. An empty values returns T's zero
// value and a count of zero, reachable only when items itself is empty.
func plurality[T comparable](values []T) (T, int) {
	counts := make(map[T]int, len(values))
	var order []T
	for _, v := range values {
		if _, seen := counts[v]; !seen {
			order = append(order, v)
		}
		counts[v]++
	}
	if len(order) == 0 {
		var zero T
		return zero, 0
	}
	best := order[0]
	for _, v := range order[1:] {
		if counts[v] > counts[best] {
			best = v
		}
	}
	return best, counts[best]
}
