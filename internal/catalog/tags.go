package catalog

import (
	"math"

	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/engine/tagio"
)

// referenceLoudness is ReplayGain 2.0's reference level, in LUFS.
const referenceLoudness = -18

// Names are what an unlisted track's tags say: the names a member
// entered (record 0065) and the track's place on the album.
type Names struct {
	Album, AlbumArtist, Artist, Title string
	// Year is nil when the member gave none.
	Year                               *int
	Disc, Track, TrackTotal, DiscTotal int
}

// A Level is a loudness in LUFS and a true peak in dBTP, either nil
// where the gate measured none.
type Level struct {
	Loudness, TruePeak *float64
}

// UnlistedTags is the tag set admission writes to a track with no
// release. The ten keys a release never owns stay as file has them;
// every key a release owns is cleared, so no stale release id
// survives, then the names and positions are set from n. The four
// ReplayGain keys are worked out from track and album against -18 LUFS,
// and the two R128 keys are cleared.
func UnlistedTags(file tagio.TagSet, n Names, track, album Level) tagio.TagSet {
	ts := keptTags(file)
	ts.Album, ts.AlbumArtist, ts.Artist, ts.Title = &n.Album, &n.AlbumArtist, &n.Artist, &n.Title
	ts.Year, ts.Disc, ts.Track, ts.TrackTotal, ts.DiscTotal = n.Year, &n.Disc, &n.Track, &n.TrackTotal, &n.DiscTotal
	setGain(&ts, track, album)
	return ts
}

// MatchedTags is the tag set admission writes to a file that matched
// track tr of release rel (record 0077). The ten keys a release never
// owns stay as file has them; each of the 53 a release owns is rel's or
// tr's value, and one they leave empty is cleared, so no stale release id
// or disambiguation survives. The gain keys are set as UnlistedTags sets
// them. The caller has made every text value safe to write.
func MatchedTags(file tagio.TagSet, rel *musicbrainz.AppliedRelease, tr musicbrainz.AppliedTrack, track, album Level) tagio.TagSet {
	ts := keptTags(file)

	ts.Album, ts.AlbumArtist, ts.AlbumArtistCredit = text(rel.Album), text(rel.AlbumArtist), text(rel.AlbumArtistCredit)
	ts.AlbumArtistSort, ts.AlbumArtists = text(rel.AlbumArtistSort), list(rel.AlbumArtists)
	ts.AlbumArtistsCredit, ts.AlbumArtistsSort = list(rel.AlbumArtistsCredit), list(rel.AlbumArtistsSort)
	ts.AlbumDisambig, ts.AlbumStatus, ts.AlbumType = text(rel.AlbumDisambig), text(rel.AlbumStatus), text(rel.AlbumType)
	ts.AlbumTypes, ts.ASIN, ts.Barcode = list(rel.AlbumTypes), text(rel.ASIN), text(rel.Barcode)
	ts.CatalogNum, ts.Country, ts.Label = text(rel.CatalogNum), text(rel.Country), text(rel.Label)
	ts.Language, ts.Script = text(rel.Language), text(rel.Script)
	if rel.Comp {
		ts.Comp = &rel.Comp
	}
	ts.Year, ts.Month, ts.Day = number(rel.Year), number(rel.Month), number(rel.Day)
	ts.OriginalYear, ts.OriginalMonth, ts.OriginalDay = number(rel.OriginalYear), number(rel.OriginalMonth), number(rel.OriginalDay)
	ts.DiscTotal = number(rel.DiscTotal)
	ts.MBAlbumArtistID, ts.MBAlbumArtistIDs = text(rel.MBAlbumArtistID), list(rel.MBAlbumArtistIDs)
	ts.MBAlbumID, ts.MBReleaseGroupID = text(rel.MBAlbumID), text(rel.MBReleaseGroupID)

	ts.Title, ts.Artist, ts.ArtistCredit, ts.ArtistSort = text(tr.Title), text(tr.Artist), text(tr.ArtistCredit), text(tr.ArtistSort)
	ts.Artists, ts.ArtistsCredit, ts.ArtistsSort = list(tr.Artists), list(tr.ArtistsCredit), list(tr.ArtistsSort)
	ts.MBArtistID, ts.MBArtistIDs = text(tr.MBArtistID), list(tr.MBArtistIDs)
	ts.MBTrackID, ts.MBReleaseTrackID = text(tr.MBTrackID), text(tr.MBReleaseTrackID)
	ts.Disc, ts.DiscTitle, ts.Media = number(tr.Disc), text(tr.DiscTitle), text(tr.Media)
	ts.Track, ts.TrackTotal = number(tr.Track), number(tr.TrackTotal)
	ts.Arrangers, ts.Remixers, ts.Composers = list(tr.Arrangers), list(tr.Remixers), list(tr.Composers)
	ts.ComposerSort, ts.Lyricists = text(tr.ComposerSort), list(tr.Lyricists)
	ts.MBWorkID, ts.ISRC = text(tr.MBWorkID), text(tr.ISRC)

	setGain(&ts, track, album)
	return ts
}

// keptTags is a tag set holding only the ten keys a release never owns,
// as file has them.
func keptTags(file tagio.TagSet) tagio.TagSet {
	return tagio.TagSet{
		AcoustIDFingerprint: file.AcoustIDFingerprint,
		AcoustIDID:          file.AcoustIDID,
		BPM:                 file.BPM,
		Comments:            file.Comments,
		Encoder:             file.Encoder,
		Genres:              file.Genres,
		Grouping:            file.Grouping,
		InitialKey:          file.InitialKey,
		Lyrics:              file.Lyrics,
		Subtitle:            file.Subtitle,
	}
}

// setGain sets ts's four ReplayGain keys from track and album against
// -18 LUFS. The two R128 keys stay cleared.
func setGain(ts *tagio.TagSet, track, album Level) {
	ts.RGTrackGain, ts.RGTrackPeak = gain(track)
	ts.RGAlbumGain, ts.RGAlbumPeak = gain(album)
}

// text is s as a tag value, nil when empty.
func text(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// number is n as a tag value, nil when zero.
func number(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}

// list is l as a tag value, nil when empty.
func list(l []string) []string {
	if len(l) == 0 {
		return nil
	}
	return l
}

// gain is a level's ReplayGain gain in dB, to two decimals, and its peak
// as a linear amplitude, to six; each is nil where the level is.
func gain(l Level) (g, peak *float64) {
	if l.Loudness != nil {
		v := math.Round((referenceLoudness-*l.Loudness)*100) / 100
		g = &v
	}
	if l.TruePeak != nil {
		v := math.Round(math.Pow(10, *l.TruePeak/20)*1e6) / 1e6
		peak = &v
	}
	return g, peak
}
