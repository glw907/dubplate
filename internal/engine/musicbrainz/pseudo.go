package musicbrainz

import "github.com/glw907/dubplate/internal/engine/matcher"

// pseudoReleaseStatus is the exact status string album_for_id compares
// against (beetsplug/musicbrainz.py:785, "Pseudo-Release").
const pseudoReleaseStatus = "Pseudo-Release"

// PseudoReleaseTarget reports the release id whose AlbumInfo must be
// merged into rel's, and whether rel is a pseudo-release at all,
// mirroring album_for_id's own check (beetsplug/musicbrainz.py:785-798):
// rel.Status is exactly "Pseudo-Release" and some release relation
// carries type "transl-tracklisting" with direction "backward".
func PseudoReleaseTarget(rel *Release) (releaseID string, ok bool) {
	if rel.Status != pseudoReleaseStatus {
		return "", false
	}

	for _, r := range rel.Relations {
		if isTranslSource(r) {
			return r.Release.ID, true
		}
	}
	return "", false
}

// isTranslSource reports whether r is a release relation of type
// "transl-tracklisting" pointing backward, the link from a pseudo-release
// to the release it translates. beets reads these through the
// release_relations group it regroups out of the generic relations array
// (beetsplug/_utils/musicbrainz.py:759-772); filtering by target type
// here gives the same relations in the same response order.
func isTranslSource(r relation) bool {
	return r.TargetType == "release" && r.Type == "transl-tracklisting" && r.Direction == "backward"
}

// MergePseudoRelease folds an actual release's own fields into a
// pseudo-release candidate, mirroring _merge_pseudo_and_actual_album
// (beetsplug/musicbrainz.py:203-240): the pseudo supplies identity and
// titles, the actual supplies the physical and date fields. Seven fields
// move: Media, Mediums, Country, CatalogNum, Year, OriginalYear, and
// Label. It returns a new value and mutates neither argument.
//
// The copy is shallow, where beets' pseudo.copy() is a deepcopy:
// merged.Tracks shares the pseudo's backing array, so a caller that
// mutates a merged track element writes through to the pseudo
// candidate. A caller that retains both values must clone Tracks.
func MergePseudoRelease(pseudo, actual *matcher.AlbumInfo) *matcher.AlbumInfo {
	merged := *pseudo
	merged.Media = actual.Media
	merged.Mediums = actual.Mediums
	merged.Country = actual.Country
	merged.CatalogNum = actual.CatalogNum
	merged.Year = actual.Year
	merged.OriginalYear = actual.OriginalYear
	merged.Label = actual.Label
	return &merged
}
