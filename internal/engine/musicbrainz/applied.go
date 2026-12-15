package musicbrainz

import (
	"cmp"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/glw907/dubplate/internal/engine/matcher"
)

// An AppliedRelease is a release as beets applies it to the files it
// tags: the release-wide tag values of AlbumMatch.apply_metadata
// (beets/autotag/match.py:186-200), keyed by beets' item field names.
// An empty value stands for one beets leaves unset, and admission writes
// it as a cleared tag. Every value is MusicBrainz's text as it arrived:
// nothing here takes out a control character or checks an id's shape, so
// a reader that writes a tag or names a path from one sanitizes it first.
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
	// Links are the release's URL relations, such as where it is sold,
	// kept as releaseLinkOf allows. They are no tag.
	Links []ArtistLink `json:"links"`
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
	Arrangers        []string `json:"arrangers"`
	Remixers         []string `json:"remixers"`
	Composers        []string `json:"composers"`
	ComposerSort     string   `json:"composer_sort"`
	Lyricists        []string `json:"lyricists"`
	MBWorkID         string   `json:"mb_workid"`
	ISRC             string   `json:"isrc"`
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
	if n := creditText(rel); n > maxCreditText {
		return nil, fmt.Errorf("musicbrainz: release %s carries %d bytes of artist credits, over %d: %w",
			rel.ID, n, maxCreditText, errMalformed)
	}
	a := albumFields(rel, tun)
	links := releaseLinks(rel)
	if actual != nil {
		if err := actual.validate(); err != nil {
			return nil, err
		}
		a.physical = physicalFields(actual, extractTracks(actual, tun), tun)
		links = releaseLinks(actual)
	}
	applied := a.applied(rel, tun, cfg)
	applied.Links = links
	return applied, nil
}

// releaseLinks are the first maxLinks of rel's URL relations that
// releaseLinkOf keeps, in the order MusicBrainz lists them.
func releaseLinks(rel *Release) []ArtistLink {
	var links []ArtistLink
	for _, r := range rel.Relations {
		if len(links) == maxLinks {
			break
		}
		if l, ok := releaseLinkOf(r); ok {
			links = append(links, l)
		}
	}
	return links
}

// releaseLinkOf is r as a link by linkOf's rules, and only for an https
// address: a release's links are written where a member follows them.
func releaseLinkOf(r relation) (ArtistLink, bool) {
	l, ok := linkOf(r)
	if !ok {
		return ArtistLink{}, false
	}
	// linkOf has parsed the address once already, so this parse succeeds.
	if u, err := url.Parse(l.URL); err != nil || u.Scheme != "https" {
		return ArtistLink{}, false
	}
	return l, true
}

// maxCreditText bounds the artist-credit text of a release the applied
// form is built from. Each credit's names and join phrases are copied
// into several fields and lists, so a hostile response near the body cap
// would otherwise grow many times over in memory and in the stored row.
// The largest box sets credit a few hundred kilobytes.
const maxCreditText = 1 << 20

// creditText is the length of every name and join phrase rel's credits
// carry, the release's and each track's.
func creditText(rel *Release) int {
	n := 0
	count := func(parts []creditPart) {
		for _, p := range parts {
			n += len(p.Name) + len(p.JoinPhrase) + len(p.Artist.Name) + len(p.Artist.SortName)
		}
	}
	count(rel.ArtistCredit)
	for _, m := range rel.Media {
		for _, tr := range assembledTracks(m, true) {
			count(resolvedTrackCredit(tr))
		}
	}
	return n
}

// physical are the album values a pseudo-release takes from the release
// it translates. beets' None is the empty value, which beets and the
// tags read alike.
type physical struct {
	media                      string
	mediums                    int
	country, catalogNum, label string
	barcode, asin              string
	year, month, day           int
	origYear, origMonth        int
	origDay                    int
}

// albumBuild is album_info's result (beetsplug/musicbrainz.py:631-695)
// before the item projection, its credits already kept in step with
// their lists.
type albumBuild struct {
	physical
	artist creditFields
	tracks []builtTrack
}

func albumFields(rel *Release, tun matcher.Tunables) albumBuild {
	built := extractTracks(rel, tun)
	b := albumBuild{physical: physicalFields(rel, built, tun), tracks: built}
	b.artist = artistCredits(rel.ArtistCredit, tun)
	if rel.ArtistCredit[0].Artist.ID == VariousArtistsID {
		va := tun.VAName
		b.artist.name, b.artist.sort, b.artist.credit = va, va, va
		b.artist.names, b.artist.sorts, b.artist.credits = []string{va}, []string{va}, []string{va}
	}
	b.artist = b.artist.synced()
	return b
}

// physicalFields are rel's physical values; built is its kept tracks,
// from which the media name comes.
func physicalFields(rel *Release, built []builtTrack, tun matcher.Tunables) physical {
	p := physical{media: deriveMedia(built), mediums: len(rel.Media)}
	p.origYear, p.origMonth, p.origDay = dateParts(rel.ReleaseGroup.FirstReleaseDate)
	if len(rel.LabelInfo) > 0 {
		li := rel.LabelInfo[0]
		p.catalogNum = deref(li.CatalogNumber)
		if li.Label != nil && li.Label.Name != noLabelSentinel {
			p.label = li.Label.Name
		}
	}
	p.barcode, p.asin = deref(rel.Barcode), deref(rel.ASIN)
	country, date := preferredReleaseEvent(rel, tun)
	p.country = country
	if date != "" {
		p.year, p.month, p.day = dateParts(date)
	} else {
		p.year, p.month, p.day = p.origYear, p.origMonth, p.origDay
	}
	return p
}

// applied projects b into the values beets writes to each item, with
// the date and numbering settings of cfg applied.
func (b albumBuild) applied(rel *Release, tun matcher.Tunables, cfg ApplyConfig) *AppliedRelease {
	albumType, albumTypes := albumTypes(rel.ReleaseGroup)
	a := &AppliedRelease{
		Album:              keyWithPreferredAlias(rel.Aliases, rel.Title, tun),
		AlbumArtist:        b.artist.name,
		AlbumArtistCredit:  b.artist.credit,
		AlbumArtistSort:    b.artist.sort,
		AlbumArtists:       b.artist.names,
		AlbumArtistsCredit: b.artist.credits,
		AlbumArtistsSort:   b.artist.sorts,
		AlbumDisambig:      rel.Disambiguation,
		AlbumStatus:        rel.Status,
		AlbumType:          albumType,
		AlbumTypes:         albumTypes,
		ASIN:               b.asin,
		Barcode:            b.barcode,
		CatalogNum:         b.catalogNum,
		Comp:               rel.ArtistCredit[0].Artist.ID == VariousArtistsID,
		Country:            b.country,
		DiscTotal:          b.mediums,
		Label:              b.label,
		Language:           deref(rel.Text.Language),
		MBAlbumArtistID:    b.artist.id,
		MBAlbumArtistIDs:   b.artist.ids,
		MBAlbumID:          rel.ID,
		MBReleaseGroupID:   rel.ReleaseGroup.ID,
		OriginalYear:       b.origYear,
		OriginalMonth:      b.origMonth,
		OriginalDay:        b.origDay,
		Script:             deref(rel.Text.Script),
		Year:               b.year,
		Month:              b.month,
		Day:                b.day,
	}
	if cfg.OriginalDate && a.OriginalYear != 0 {
		a.Year, a.Month, a.Day = a.OriginalYear, a.OriginalMonth, a.OriginalDay
	}

	a.Tracks = make([]AppliedTrack, len(b.tracks))
	for i, t := range b.tracks {
		a.Tracks[i] = b.appliedTrack(t, tun, cfg)
	}
	return a
}

// appliedTrack is t's own values, its empty ones filled from the album's
// as merge_with_album does.
func (b albumBuild) appliedTrack(t builtTrack, tun matcher.Tunables, cfg ApplyConfig) AppliedTrack {
	artist := artistCredits(resolvedTrackCredit(t.Track), tun).synced().orAlbum(b.artist).synced()
	at := AppliedTrack{
		Title:            t.Info.Title,
		Artist:           artist.name,
		ArtistCredit:     artist.credit,
		ArtistSort:       artist.sort,
		Artists:          artist.names,
		ArtistsCredit:    artist.credits,
		ArtistsSort:      artist.sorts,
		MBArtistID:       artist.id,
		MBArtistIDs:      artist.ids,
		MBTrackID:        t.Info.TrackID,
		MBReleaseTrackID: cmp.Or(t.Track.ID, t.Info.TrackID),
		Disc:             t.Medium.Position,
		DiscTitle:        deref(t.Medium.Title),
		// A track's own format wins; an empty one falls back to the album's.
		Media:      cmp.Or(deref(t.Format), b.media),
		Track:      t.Info.Index,
		TrackTotal: len(b.tracks),
		Length:     t.Info.Length,
	}
	if cfg.PerDiscNumbering {
		at.Track = t.Info.MediumIndex
		if t.Medium.TrackCount != nil {
			at.TrackTotal = *t.Medium.TrackCount
		}
	}
	at.recordingRelations(t.Track.Recording)
	return at
}

// recordingRelations fills at's credits from rec's relations, its works,
// and its ISRCs, as track_info does (beetsplug/musicbrainz.py:359-458).
// Arrangers and remixers are the recording's own artist relations. The
// work id is the last work relation's, of any type, while composers and
// lyricists come only from the works the recording performs. A name is
// the artist's, never an alias or the credited name.
func (at *AppliedTrack) recordingRelations(rec recording) {
	var sorts []string
	for _, r := range rec.Relations {
		switch {
		case r.Artist != nil && r.Type == "arranger":
			at.Arrangers = append(at.Arrangers, r.Artist.Name)
		case r.Artist != nil && r.Type == "remixer":
			at.Remixers = append(at.Remixers, r.Artist.Name)
		case r.TargetType == "work" && r.Work != nil:
			at.MBWorkID = r.Work.ID
			if r.Type != "performance" {
				continue
			}
			for _, wr := range r.Work.Relations {
				switch {
				case wr.Artist != nil && wr.Type == "composer":
					at.Composers = append(at.Composers, wr.Artist.Name)
					sorts = append(sorts, wr.Artist.SortName)
				case wr.Artist != nil && wr.Type == "lyricist":
					at.Lyricists = append(at.Lyricists, wr.Artist.Name)
				}
			}
		}
	}
	at.ComposerSort = strings.Join(sorts, ", ")
	at.ISRC = strings.Join(rec.ISRCs, ";")
}

// albumTypes is _parse_release_group's two type fields
// (beetsplug/musicbrainz.py:466-484), the primary type and every type,
// lowercased, kept in step as correct_list_fields keeps them.
func albumTypes(rg releaseGroup) (string, []string) {
	var primary string
	var types []string
	if p := deref(rg.PrimaryType); p != "" {
		primary = strings.ToLower(p)
		types = append(types, primary)
	}
	for _, st := range rg.SecondaryTypes {
		types = append(types, strings.ToLower(st))
	}
	return syncList(primary, types)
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
	if !slices.Contains(list, single) {
		lower := strings.ToLower(single)
		lowerList := make(map[string]bool, len(list))
		for _, v := range list {
			lowerList[strings.ToLower(v)] = true
		}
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
// month, and day of a partial YYYY-MM-DD, each zero where absent or not
// a number.
func dateParts(s string) (year, month, day int) {
	parts := strings.Split(s, "-")
	at := func(i int) int {
		if i >= len(parts) {
			return 0
		}
		n, err := strconv.Atoi(parts[i])
		if err != nil {
			return 0
		}
		return n
	}
	return at(0), at(1), at(2)
}

// deref is *p, or the zero value for a nil p, as beets reads a None.
func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
