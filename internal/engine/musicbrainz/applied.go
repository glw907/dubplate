package musicbrainz

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/glw907/dubplate/internal/engine/matcher"
)

// An AppliedRelease is a release as beets applies it to the files it
// tags: the release-wide tag values of AlbumMatch.apply_metadata
// (beets/autotag/match.py:186-200), keyed by beets' item field names.
// An empty value stands for one beets leaves unset, and admission writes
// it as a cleared tag.
type AppliedRelease struct {
	Album              string   `json:"album"`
	AlbumArtist        string   `json:"albumartist"`
	AlbumArtistCredit  string   `json:"albumartist_credit"`
	AlbumArtistSort    string   `json:"albumartist_sort"`
	AlbumArtists       []string `json:"albumartists"`
	AlbumArtistsCredit []string `json:"albumartists_credit"`
	AlbumArtistsSort   []string `json:"albumartists_sort"`
	AlbumDisambig      string   `json:"albumdisambig"`
	AlbumStatus        string   `json:"albumstatus"`
	AlbumType          string   `json:"albumtype"`
	AlbumTypes         []string `json:"albumtypes"`
	ASIN               string   `json:"asin"`
	Barcode            string   `json:"barcode"`
	CatalogNum         string   `json:"catalognum"`
	Comp               bool     `json:"comp"`
	Country            string   `json:"country"`
	Year               int      `json:"year"`
	Month              int      `json:"month"`
	Day                int      `json:"day"`
	DiscTotal          int      `json:"disctotal"`
	Label              string   `json:"label"`
	Language           string   `json:"language"`
	MBAlbumArtistID    string   `json:"mb_albumartistid"`
	MBAlbumArtistIDs   []string `json:"mb_albumartistids"`
	MBAlbumID          string   `json:"mb_albumid"`
	MBReleaseGroupID   string   `json:"mb_releasegroupid"`
	OriginalYear       int      `json:"original_year"`
	OriginalMonth      int      `json:"original_month"`
	OriginalDay        int      `json:"original_day"`
	Script             string   `json:"script"`
	// Tracks are every track of the release beets keeps, in its order,
	// whether or not a file matched it.
	Tracks []AppliedTrack `json:"tracks"`
}

// An AppliedTrack is one track's own tag values, which beets lays over
// the release's for the file it matched (TrackInfo.merge_with_album,
// beets/autotag/hooks.py:449-470).
type AppliedTrack struct {
	Title            string   `json:"title"`
	Artist           string   `json:"artist"`
	ArtistCredit     string   `json:"artist_credit"`
	ArtistSort       string   `json:"artist_sort"`
	Artists          []string `json:"artists"`
	ArtistsCredit    []string `json:"artists_credit"`
	ArtistsSort      []string `json:"artists_sort"`
	MBArtistID       string   `json:"mb_artistid"`
	MBArtistIDs      []string `json:"mb_artistids"`
	MBTrackID        string   `json:"mb_trackid"`
	MBReleaseTrackID string   `json:"mb_releasetrackid"`
	Disc             int      `json:"disc"`
	DiscTitle        string   `json:"disctitle"`
	Media            string   `json:"media"`
	Track            int      `json:"track"`
	TrackTotal       int      `json:"tracktotal"`
	// Length is the track's length in seconds, zero when MusicBrainz
	// gives none. It is no tag.
	Length float64 `json:"length"`
}

// ApplyConfig holds the two beets settings that change applied values
// without touching a match.
type ApplyConfig struct {
	// OriginalDate tags the release group's first date in place of the
	// release's own (beets' original_date).
	OriginalDate bool
	// PerDiscNumbering numbers tracks within each disc and counts a
	// disc's tracks as the total (beets' per_disc_numbering).
	PerDiscNumbering bool
}

// libraryApply is the setting the library's tags are written under,
// beets' original_date and per_disc_numbering both on, as in the
// importer profile the corpus calls estate.
var libraryApply = ApplyConfig{OriginalDate: true, PerDiscNumbering: true}

// ApplyRelease is rel as beets applies it under cfg. When rel is a
// pseudo-release, actual is the release it translates, and the dates,
// the label, the catalog number, the barcode, the ASIN, the country, and
// the disc count are actual's, as in _merge_pseudo_and_actual_album
// (beetsplug/musicbrainz.py:203-240); actual is nil otherwise.
func ApplyRelease(rel, actual *Release, tun matcher.Tunables, cfg ApplyConfig) (*AppliedRelease, error) {
	if err := rel.validate(); err != nil {
		return nil, err
	}
	a := albumFields(rel, tun)
	if actual != nil {
		if err := actual.validate(); err != nil {
			return nil, err
		}
		a.physical = albumFields(actual, tun).physical
	}
	return a.applied(rel, tun, cfg), nil
}

// physical are the album values a pseudo-release takes from the release
// it translates. A nil pointer is beets' None.
type physical struct {
	media                      *string
	mediums                    int
	country, catalogNum, label *string
	barcode, asin              *string
	year, month, day           *int
	origYear, origMonth        *int
	origDay                    *int
}

// albumBuild is album_info's result (beetsplug/musicbrainz.py:631-695)
// before the item projection.
type albumBuild struct {
	physical
	artist creditFields
	tracks []trackBuild
}

type trackBuild struct {
	tr     track
	medium medium
	index  int
	artist creditFields
}

func albumFields(rel *Release, tun matcher.Tunables) albumBuild {
	var b albumBuild
	for _, m := range rel.Media {
		if m.Format != nil && slices.Contains(tun.IgnoredMedia, *m.Format) {
			continue
		}
		for _, tr := range assembledTracks(m, !tun.IgnoreDataTracks) {
			if tr.Recording.Title == dataTrackTitle || (tun.IgnoreVideoTracks && tr.Recording.Video) {
				continue
			}
			b.tracks = append(b.tracks, trackBuild{tr: tr, medium: m, index: len(b.tracks) + 1,
				artist: artistCredits(resolvedTrackCredit(tr), tun)})
		}
	}

	formats := make(map[string]*string)
	for _, t := range b.tracks {
		key := "\x00nil"
		if t.medium.Format != nil {
			key = *t.medium.Format
		}
		formats[key] = t.medium.Format
	}
	if len(formats) == 1 {
		for _, f := range formats {
			b.media = f
		}
	} else {
		media := "Media"
		b.media = &media
	}
	b.mediums = len(rel.Media)

	b.artist = artistCredits(rel.ArtistCredit, tun)
	if rel.ArtistCredit[0].Artist.ID == VariousArtistsID {
		va := tun.VAName
		b.artist.name, b.artist.sort, b.artist.credit = va, va, va
		b.artist.names, b.artist.sorts, b.artist.credits = []string{va}, []string{va}, []string{va}
	}

	b.origYear, b.origMonth, b.origDay = dateParts(rel.ReleaseGroup.FirstReleaseDate)
	if len(rel.LabelInfo) > 0 {
		li := rel.LabelInfo[0]
		b.catalogNum = li.CatalogNumber
		if li.Label != nil && li.Label.Name != noLabelSentinel {
			b.label = &li.Label.Name
		}
	}
	b.barcode, b.asin = rel.Barcode, rel.ASIN

	country, date := preferredReleaseEvent(rel, tun)
	if country != "" {
		b.country = &country
	}
	if date != "" {
		b.year, b.month, b.day = dateParts(date)
	} else {
		b.year, b.month, b.day = b.origYear, b.origMonth, b.origDay
	}
	return b
}

// applied projects b into the values beets writes to each item: the
// list fields kept in step with their single values, the date and
// numbering settings of cfg applied, and None read as empty.
func (b albumBuild) applied(rel *Release, tun matcher.Tunables, cfg ApplyConfig) *AppliedRelease {
	artist := b.artist.synced()
	albumType, albumTypes := albumTypes(rel.ReleaseGroup)
	albumType, albumTypes = syncList(albumType, albumTypes)

	a := &AppliedRelease{
		Album:              keyWithPreferredAlias(rel.Aliases, rel.Title, tun),
		AlbumArtist:        artist.name,
		AlbumArtistCredit:  artist.credit,
		AlbumArtistSort:    artist.sort,
		AlbumArtists:       artist.names,
		AlbumArtistsCredit: artist.credits,
		AlbumArtistsSort:   artist.sorts,
		AlbumDisambig:      rel.Disambiguation,
		AlbumStatus:        rel.Status,
		AlbumType:          albumType,
		AlbumTypes:         albumTypes,
		ASIN:               deref(b.asin),
		Barcode:            deref(b.barcode),
		CatalogNum:         deref(b.catalogNum),
		Comp:               rel.ArtistCredit[0].Artist.ID == VariousArtistsID,
		Country:            deref(b.country),
		DiscTotal:          b.mediums,
		Label:              deref(b.label),
		Language:           deref(rel.Text.Language),
		MBAlbumArtistID:    artist.id,
		MBAlbumArtistIDs:   artist.ids,
		MBAlbumID:          rel.ID,
		MBReleaseGroupID:   rel.ReleaseGroup.ID,
		OriginalYear:       derefInt(b.origYear),
		OriginalMonth:      derefInt(b.origMonth),
		OriginalDay:        derefInt(b.origDay),
		Script:             deref(rel.Text.Script),
		Year:               derefInt(b.year),
		Month:              derefInt(b.month),
		Day:                derefInt(b.day),
	}
	if cfg.OriginalDate && a.OriginalYear != 0 {
		a.Year, a.Month, a.Day = a.OriginalYear, a.OriginalMonth, a.OriginalDay
	}

	a.Tracks = make([]AppliedTrack, len(b.tracks))
	for i, t := range b.tracks {
		a.Tracks[i] = t.applied(b, tun, cfg)
	}
	return a
}

func (t trackBuild) applied(b albumBuild, tun matcher.Tunables, cfg ApplyConfig) AppliedTrack {
	rec := t.tr.Recording
	length := rec.Length
	if t.tr.Length != nil && *t.tr.Length != 0 {
		length = t.tr.Length
	}
	artist := t.artist.synced().orAlbum(b.artist.synced()).synced()

	at := AppliedTrack{
		Title:            keyWithPreferredAlias(rec.Aliases, cmp.Or(t.tr.Title, rec.Title), tun),
		Artist:           artist.name,
		ArtistCredit:     artist.credit,
		ArtistSort:       artist.sort,
		Artists:          artist.names,
		ArtistsCredit:    artist.credits,
		ArtistsSort:      artist.sorts,
		MBArtistID:       artist.id,
		MBArtistIDs:      artist.ids,
		MBTrackID:        rec.ID,
		MBReleaseTrackID: cmp.Or(t.tr.ID, rec.ID),
		Disc:             t.medium.Position,
		DiscTitle:        deref(t.medium.Title),
		Track:            t.index,
		TrackTotal:       len(b.tracks),
	}
	if length != nil {
		at.Length = *length / 1000.0
	}
	// A track's own format wins; an empty one falls back to the album's.
	at.Media = cmp.Or(deref(t.medium.Format), deref(b.media))
	if cfg.PerDiscNumbering {
		at.Track = int(t.tr.Position)
		if t.medium.TrackCount != nil {
			at.TrackTotal = *t.medium.TrackCount
		}
	}
	return at
}

// albumTypes is _parse_release_group's two type fields
// (beetsplug/musicbrainz.py:466-484): the primary type, lowercased, then
// each secondary type, lowercased.
func albumTypes(rg releaseGroup) (string, []string) {
	var primary string
	var types []string
	if rg.PrimaryType != nil && *rg.PrimaryType != "" {
		primary = strings.ToLower(*rg.PrimaryType)
		types = append(types, primary)
	}
	for _, st := range rg.SecondaryTypes {
		types = append(types, strings.ToLower(st))
	}
	return primary, types
}

// creditFields are _parse_artist_credits' fields
// (beetsplug/musicbrainz.py:301-357).
type creditFields struct {
	name, sort, credit    string
	names, sorts, credits []string
	ids                   []string
	id                    string
}

// artistCredits flattens an artist-credit array as
// _parse_artist_credits does: a preferred alias supplies the name and the
// sort name, and the credited name is the credit's own.
func artistCredits(parts []creditPart, tun matcher.Tunables) creditFields {
	var c creditFields
	var name, sort, credit strings.Builder
	for _, p := range parts {
		n, s := p.Artist.Name, p.Artist.SortName
		if al := preferredAlias(p.Artist.Aliases, tun); al != nil {
			n, s = al.Name, al.SortName
		}
		c.ids = append(c.ids, p.Artist.ID)
		name.WriteString(n + p.JoinPhrase)
		sort.WriteString(s + p.JoinPhrase)
		credit.WriteString(p.Name + p.JoinPhrase)
		c.names = append(c.names, n)
		c.sorts = append(c.sorts, s)
		c.credits = append(c.credits, p.Name)
	}
	c.name, c.sort, c.credit = name.String(), sort.String(), credit.String()
	if len(c.ids) > 0 {
		c.id = c.ids[0]
	}
	return c
}

// synced is c with each single value and its list kept in step, as
// correct_list_fields does (beets/autotag/hooks.py:30-83).
func (c creditFields) synced() creditFields {
	c.name, c.names = syncList(c.name, c.names)
	c.id, c.ids = syncList(c.id, c.ids)
	c.sort, c.sorts = syncList(c.sort, c.sorts)
	c.credit, c.credits = syncList(c.credit, c.credits)
	return c
}

// orAlbum fills each of a track's empty artist values from the album's,
// as merge_with_album does, except the credited name, which a track
// never inherits (beets/autotag/hooks.py:458-465).
func (c creditFields) orAlbum(album creditFields) creditFields {
	c.name = cmp.Or(c.name, album.name)
	c.sort = cmp.Or(c.sort, album.sort)
	c.id = cmp.Or(c.id, album.id)
	for _, f := range []struct{ track, album *[]string }{
		{&c.names, &album.names}, {&c.sorts, &album.sorts}, {&c.credits, &album.credits}, {&c.ids, &album.ids},
	} {
		if len(*f.track) == 0 {
			*f.track = *f.album
		}
	}
	return c
}

// syncList is correct_list_fields' ensure_first_value: it puts single
// first in list, or fills an empty single from the list, except where
// single already reads as a join of the list's values.
func syncList(single string, list []string) (string, []string) {
	lower := strings.ToLower(single)
	lowerList := make(map[string]bool, len(list))
	for _, v := range list {
		lowerList[strings.ToLower(v)] = true
	}
	if !slices.Contains(list, single) {
		shared := slices.ContainsFunc(strings.Fields(lower), func(w string) bool { return lowerList[w] })
		every := len(list) > 1
		for v := range lowerList {
			every = every && strings.Contains(lower, v)
		}
		if shared || every {
			return single, list
		}
	}
	switch {
	case single != "":
		out := []string{single}
		for _, v := range list {
			if !slices.Contains(out, v) {
				out = append(out, v)
			}
		}
		return single, out
	case len(list) > 0:
		return list[0], list
	}
	return single, list
}

// dateParts is _get_date (beetsplug/musicbrainz.py:180-200): the year,
// month, and day of a partial YYYY-MM-DD, each nil where absent or not a
// number.
func dateParts(s string) (year, month, day *int) {
	if s == "" {
		return nil, nil, nil
	}
	parts := strings.Split(s, "-")
	at := func(i int) *int {
		if i >= len(parts) {
			return nil
		}
		n, err := strconv.Atoi(parts[i])
		if err != nil {
			return nil
		}
		return &n
	}
	return at(0), at(1), at(2)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func derefInt(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}
