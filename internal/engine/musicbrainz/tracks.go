package musicbrainz

import (
	"cmp"
	"slices"

	"github.com/glw907/dubplate/internal/engine/matcher"
)

// dataTrackTitle is the recording title beets filters out unconditionally,
// regardless of tun.IgnoreDataTracks (musicbrainz.py:573). It is a
// literal comparison, no strip, no case fold.
const dataTrackTitle = "[data track]"

// builtTrack is a TrackInfo plus its medium's format, from which
// AlbumInfo.Media is derived. The track distance never reads per-track
// media, so the format stays here rather than widening
// [matcher.TrackInfo]. Info.Index and Info.DataSource are left for
// extractTracks and TranslateAlbum to fill.
type builtTrack struct {
	Info   matcher.TrackInfo
	Format *string
	// Track and Medium are what Info was built from, which the applied
	// form reads further.
	Track  track
	Medium medium
}

// tracksFromMedium yields one builtTrack per surviving track on m,
// mirroring get_tracks_from_medium (beetsplug/musicbrainz.py:555-600).
func tracksFromMedium(m medium, tun matcher.Tunables) []builtTrack {
	var built []builtTrack
	for _, tr := range assembledTracks(m, !tun.IgnoreDataTracks) {
		if tr.Recording.Title == dataTrackTitle {
			continue
		}
		if tun.IgnoreVideoTracks && tr.Recording.Video {
			continue
		}
		built = append(built, buildTrack(m, tr, tun))
	}
	return built
}

// buildTrack applies the three track-level overrides to tr's recording
// and returns the resulting builtTrack. The length and artist-credit
// overrides are truthiness, not nil-ness (a track length of 0 falls
// back to the recording length exactly as a null does), and a preferred
// recording alias outranks both titles.
func buildTrack(m medium, tr track, tun matcher.Tunables) builtTrack {
	recording := tr.Recording

	length := recording.Length
	if tr.Length != nil && *tr.Length != 0 {
		length = tr.Length
	}
	var lengthMS float64
	if length != nil {
		lengthMS = *length
	}

	return builtTrack{
		Info: matcher.TrackInfo{
			Title:       keyWithPreferredAlias(recording.Aliases, cmp.Or(tr.Title, recording.Title), tun),
			Artist:      parseArtistCredits(resolvedTrackCredit(tr), tun),
			Length:      lengthMS / 1000.0,
			MediumIndex: int(tr.Position),
			Medium:      m.Position,
			TrackID:     recording.ID,
		},
		Format: m.Format,
		Track:  tr,
		Medium: m,
	}
}

// extractTracks runs tracksFromMedium over every medium of rel whose
// format is not in tun.IgnoredMedia, then assigns Index 1-based across
// all surviving tracks in medium order (musicbrainz.py:645-646).
// AlbumInfo.Mediums is not derived from its result: that is
// len(rel.Media), the UNFILTERED count (musicbrainz.py:659).
func extractTracks(rel *Release, tun matcher.Tunables) []builtTrack {
	var all []builtTrack
	for _, m := range rel.Media {
		if m.Format != nil && slices.Contains(tun.IgnoredMedia, *m.Format) {
			continue
		}
		all = append(all, tracksFromMedium(m, tun)...)
	}

	for i := range all {
		all[i].Info.Index = i + 1
	}
	return all
}

// deriveMedia returns AlbumInfo.Media for the given built tracks: the
// single format when exactly one distinct format survives, and
// otherwise the literal "Media" (musicbrainz.py:654-658), which the
// media distance scores as if it were a media name.
//
// A null format counts as one distinct value, as None does in beets'
// set. Alone it yields "", which declines the media penalty; beside
// any other format it yields "Media".
func deriveMedia(tracks []builtTrack) string {
	formats := make(map[string]struct{})
	var sawNilFormat bool
	for _, t := range tracks {
		if t.Format == nil {
			sawNilFormat = true
			continue
		}
		formats[*t.Format] = struct{}{}
	}

	distinct := len(formats)
	if sawNilFormat {
		distinct++
	}
	switch {
	case distinct == 1 && sawNilFormat:
		return ""
	case distinct == 1:
		for format := range formats {
			return format
		}
	}
	return "Media"
}

// assembledTracks returns a medium's pregap, tracks, and data-tracks in
// that fixed order, the same assembly get_tracks_from_medium reads
// through before either filter runs. It is the one copy of that order:
// tracksFromMedium passes withDataTracks as !tun.IgnoreDataTracks, and
// validate passes true, because it has no Tunables to apply a filter
// with and a track later dropped by a filter is still a track this
// boundary check must be able to read without panicking.
func assembledTracks(m medium, withDataTracks bool) []track {
	var tracks []track
	if m.Pregap != nil {
		tracks = append(tracks, *m.Pregap)
	}
	tracks = append(tracks, m.Tracks...)
	if withDataTracks {
		tracks = append(tracks, m.DataTracks...)
	}
	return tracks
}

// resolvedTrackCredit is the track-level artist-credit override: the
// track's own artist-credit when non-empty, the recording's otherwise
// (recording["artist_credit"] = track["artist_credit"] or
// recording["artist_credit"], beetsplug/musicbrainz.py:586-588).
func resolvedTrackCredit(tr track) []creditPart {
	if len(tr.ArtistCredit) > 0 {
		return tr.ArtistCredit
	}
	return tr.Recording.ArtistCredit
}
