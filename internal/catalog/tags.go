package catalog

import (
	"math"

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
	ts := tagio.TagSet{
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

		Album:       &n.Album,
		AlbumArtist: &n.AlbumArtist,
		Artist:      &n.Artist,
		Title:       &n.Title,
		Year:        n.Year,
		Disc:        &n.Disc,
		Track:       &n.Track,
		TrackTotal:  &n.TrackTotal,
		DiscTotal:   &n.DiscTotal,
	}
	ts.RGTrackGain, ts.RGTrackPeak = gain(track)
	ts.RGAlbumGain, ts.RGAlbumPeak = gain(album)
	return ts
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
