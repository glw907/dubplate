package tagio

// TagSet holds the 69 fields mediafile 0.17.0 writes to a FLAC
// container. Every member carries a presence bit, because mediafile
// deletes a key on None and writes an empty comment for "": a nil
// *string is absent and a pointer to "" is present but empty; a nil
// slice is absent and a non-nil empty slice is present but empty; a
// numeric or bool pointer is nil or a value, zero included. Each JSON
// tag is the mediafile field name, and none carries omitempty, so an
// absent member marshals as an explicit null.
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
