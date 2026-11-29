package tagio

// TagSet is tagio's own vocabulary for the 69 fields mediafile 0.17.0
// (the version corpus/manifest.json pins) writes to a FLAC container:
// the intersection of beets' Item._media_fields and
// MediaFile.sorted_fields(), matching corpus/README.md's handoff
// section key for key. No consumer's type appears here; a reader or
// writer that wants a beets Item or a matcher type converts at its own
// boundary.
//
// Every member carries a presence bit rather than a Go zero value,
// because a Go string's zero value and a Go slice's zero value are
// the same in Go and are not the same on disk: MediaFile.update
// deletes a key on None and sets it on everything else, so a string
// field's empty value writes a comment with an empty value while a
// list field's empty value writes no comment at all. A string
// member is *string: nil is absent, a non-nil pointer to "" is
// present-but-empty, and a non-nil pointer to a non-empty string is a
// value. A list member is a plain slice, not a pointer: a nil slice
// is absent and a non-nil zero-length slice is present-but-empty,
// which is idiomatic Go's own nil/non-nil-empty distinction rather
// than a pointer indirection, so a non-nil []string{} carries
// meaning a bare append never would. A numeric or bool member is a
// pointer (*int, *float64, *bool) with only two reachable states, nil
// absent and a value, because mediafile's ledger records no "empty
// int" or "empty bool": zero is a value like any other.
//
// Every member carries a JSON tag naming the ledger's own field name,
// which is also its row's name in the field table. No tag carries
// omitempty: a ledger row records all 69 keys, an absent value as an
// explicit null, and an omitted member would drop it.
type TagSet struct {
	AcoustIDFingerprint *string  `json:"acoustid_fingerprint"`
	AcoustIDID          *string  `json:"acoustid_id"`
	Album               *string  `json:"album"`
	AlbumArtist         *string  `json:"albumartist"`
	AlbumArtistCredit   *string  `json:"albumartist_credit"`
	AlbumArtistSort     *string  `json:"albumartist_sort"`
	AlbumArtists        []string `json:"albumartists"`
	AlbumArtistsCredit  []string `json:"albumartists_credit"`
	AlbumArtistsSort    []string `json:"albumartists_sort"`
	AlbumDisambig       *string  `json:"albumdisambig"`
	AlbumStatus         *string  `json:"albumstatus"`
	AlbumType           *string  `json:"albumtype"`
	AlbumTypes          []string `json:"albumtypes"`
	Arrangers           []string `json:"arrangers"`
	Artist              *string  `json:"artist"`
	ArtistCredit        *string  `json:"artist_credit"`
	ArtistSort          *string  `json:"artist_sort"`
	Artists             []string `json:"artists"`
	ArtistsCredit       []string `json:"artists_credit"`
	ArtistsSort         []string `json:"artists_sort"`
	ASIN                *string  `json:"asin"`
	Barcode             *string  `json:"barcode"`
	BPM                 *int     `json:"bpm"`
	CatalogNum          *string  `json:"catalognum"`
	Comments            *string  `json:"comments"`
	Comp                *bool    `json:"comp"`
	ComposerSort        *string  `json:"composer_sort"`
	Composers           []string `json:"composers"`
	Country             *string  `json:"country"`
	Year                *int     `json:"year"`
	Month               *int     `json:"month"`
	Day                 *int     `json:"day"`
	Disc                *int     `json:"disc"`
	DiscTitle           *string  `json:"disctitle"`
	DiscTotal           *int     `json:"disctotal"`
	Encoder             *string  `json:"encoder"`
	Genres              []string `json:"genres"`
	Grouping            *string  `json:"grouping"`
	InitialKey          *string  `json:"initial_key"`
	ISRC                *string  `json:"isrc"`
	Label               *string  `json:"label"`
	Language            *string  `json:"language"`
	Lyricists           []string `json:"lyricists"`
	Lyrics              *string  `json:"lyrics"`
	MBAlbumArtistID     *string  `json:"mb_albumartistid"`
	MBAlbumArtistIDs    []string `json:"mb_albumartistids"`
	MBAlbumID           *string  `json:"mb_albumid"`
	MBArtistID          *string  `json:"mb_artistid"`
	MBArtistIDs         []string `json:"mb_artistids"`
	MBReleaseGroupID    *string  `json:"mb_releasegroupid"`
	MBReleaseTrackID    *string  `json:"mb_releasetrackid"`
	MBTrackID           *string  `json:"mb_trackid"`
	MBWorkID            *string  `json:"mb_workid"`
	Media               *string  `json:"media"`
	OriginalYear        *int     `json:"original_year"`
	OriginalMonth       *int     `json:"original_month"`
	OriginalDay         *int     `json:"original_day"`
	R128AlbumGain       *float64 `json:"r128_album_gain"`
	R128TrackGain       *float64 `json:"r128_track_gain"`
	Remixers            []string `json:"remixers"`
	RGAlbumGain         *float64 `json:"rg_album_gain"`
	RGAlbumPeak         *float64 `json:"rg_album_peak"`
	RGTrackGain         *float64 `json:"rg_track_gain"`
	RGTrackPeak         *float64 `json:"rg_track_peak"`
	Script              *string  `json:"script"`
	Subtitle            *string  `json:"subtitle"`
	Title               *string  `json:"title"`
	Track               *int     `json:"track"`
	TrackTotal          *int     `json:"tracktotal"`
}
