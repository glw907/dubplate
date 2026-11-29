package matcher

// AlbumInfo is the matcher's vocabulary for a candidate release: the
// fourteen fields the album-level distance path reads off beets'
// AlbumInfo (autotag/hooks.py:263-384), and nothing else. It carries no
// applied field, no path, and does no tag I/O: the matcher computes no
// applied field and writes no file. The translation layer populates an
// AlbumInfo from a real metadata-source response; this type only
// defines the shape and its zero value.
type AlbumInfo struct {
	// Artist is the release's artist credit (album_info.artist, set
	// through the Info base class).
	Artist string

	// Album is the release title (album_info.album, set through the
	// Info base class).
	Album string

	// VA reports whether this is a various-artists release
	// (album_info.va, hooks.py:381). When true, the album-level artist
	// component is skipped entirely (distance.py:457-459).
	VA bool

	// Media is the release's media type string, for example "CD"
	// (album_info.media, set through the Info base class).
	Media string

	// Mediums is the disc count (album_info.mediums, hooks.py:371).
	Mediums int

	// Year is the release year (album_info.year, hooks.py:382).
	Year int

	// OriginalYear is the original release year, distinct from Year
	// when this is a reissue (album_info.original_year,
	// hooks.py:375). Read by the year component only when
	// Tunables.Preferred.OriginalYear is set.
	OriginalYear int

	// Country is the release country code (album_info.country,
	// hooks.py:364).
	Country string

	// Label is the release label (album_info.label, hooks.py:369).
	Label string

	// CatalogNum is the label's catalog number (album_info.catalognum,
	// hooks.py:363).
	CatalogNum string

	// AlbumDisambig is the release disambiguation string
	// (album_info.albumdisambig, hooks.py:357).
	AlbumDisambig string

	// AlbumID is the release's source-specific identifier
	// (album_info.album_id, hooks.py:356).
	AlbumID string

	// DataSource names the metadata source this candidate came from,
	// for example "MusicBrainz" (album_info.data_source, set through
	// the Info base class).
	DataSource string

	// Tracks is the release's candidate track list, in the source's
	// own order (album_info.tracks, hooks.py:355).
	Tracks []TrackInfo
}

// TrackInfo is the matcher's vocabulary for one candidate track: the
// eight fields the track-level distance path reads off beets'
// TrackInfo (autotag/hooks.py:386-497), and nothing else. As with
// [AlbumInfo], this type carries no applied field and does no tag I/O.
type TrackInfo struct {
	// Title is the track title (track_info.title, hooks.py:491).
	Title string

	// Artist is the track's own artist credit, distinct from the
	// album's (track_info.artist, set through the Info base class).
	Artist string

	// Length is the track duration in seconds (track_info.length,
	// hooks.py:481).
	Length float64

	// Index is the track's position in the source's own numbering
	// (track_info.index, hooks.py:479).
	Index int

	// MediumIndex is the track's position within its disc
	// (track_info.medium_index, hooks.py:486).
	MediumIndex int

	// Medium is the disc number this track belongs to
	// (track_info.medium, hooks.py:485).
	Medium int

	// TrackID is the track's source-specific identifier
	// (track_info.track_id, hooks.py:493).
	TrackID string

	// DataSource names the metadata source this candidate came from,
	// for example "MusicBrainz" (track_info.data_source, set through
	// the Info base class).
	DataSource string
}

// ItemFields is the typed field bag the distance and search paths read
// off one user item: nineteen fields, eighteen touched between
// get_most_common_tags (util/__init__.py:822-836) and track_distance
// (autotag/distance.py:394-424), each in beets' own type, plus Comp,
// read by the search path alone. Artist and DataSource are read by both
// distance call sites and appear once here. A field outside this set is
// not read by either path; adding one is a finding, not a convenience.
//
// data_source is the one field whose true beets default is None rather
// than the empty string beets projects every other unset string field
// to (it lives in Item._types rather than Item._fields,
// library/models.py:66-70). The outcomes are
// identical through both consumers of it (add_data_source treats None
// as unset; plurality counts None as its own value), so this field is
// modeled with the same "" default as every other unset string field.
type ItemFields struct {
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
	Length        float64
	Title         string
	Track         int
	MBTrackID     string
	Disc          int

	// Comp is the beets comp flag. It is the one field here the
	// distance path never reads: va_likely's third disjunct is
	// any(item.comp for item in items) (autotag/match.py:454), which is
	// the SEARCH path, and internal/engine/musicbrainz's query builder
	// is its only consumer. It lives on this type rather than in a
	// second projection of the same item bag because two decoders over
	// one field bag drift silently.
	Comp bool
}
