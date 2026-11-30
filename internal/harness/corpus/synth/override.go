package synth

import (
	"fmt"
	"maps"

	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
)

// mbAlbumIDField is the item field the override fence protects: beets
// picks the looked-up release id from current_metadata's most-common
// value across items, and perturbing it on enough items changes which
// release gets fetched, which is unanswerable under the no-failing-
// request constraint (corpus/README.md, "The synth tool").
const mbAlbumIDField = "mb_albumid"

// applyOverrides perturbs items per overrides: OpField merges Fields
// onto the item at Index, OpMissing drops it, and OpExtra appends a
// brand-new item carrying Fields plus the release's own albumID, so an
// extra item matches every other item's mb_albumid without the author
// restating it. An out-of-range Index is an error, never clamped.
func applyOverrides(items []cassette.ItemFields, overrides []Override, albumID string, allowAlbumIDOverride bool) ([]cassette.ItemFields, error) {
	kept := make([]bool, len(items))
	for i := range kept {
		kept[i] = true
	}
	merges := make(map[int]cassette.ItemFields, len(overrides))
	var extras []cassette.ItemFields

	for i, ov := range overrides {
		if !allowAlbumIDOverride {
			if _, ok := ov.Fields[mbAlbumIDField]; ok {
				return nil, fmt.Errorf("synth: overrides[%d]: %s is fenced off the override list; set allow_album_id_override to lift it", i, mbAlbumIDField)
			}
		}

		if (ov.Op == OpField || ov.Op == OpMissing) && (ov.Index < 0 || ov.Index >= len(items)) {
			return nil, fmt.Errorf("synth: overrides[%d]: index %d out of range for %d derived items", i, ov.Index, len(items))
		}

		switch ov.Op {
		case OpField:
			if merges[ov.Index] == nil {
				merges[ov.Index] = cassette.ItemFields{}
			}
			maps.Copy(merges[ov.Index], ov.Fields)
		case OpMissing:
			kept[ov.Index] = false
		case OpExtra:
			extra := maps.Clone(ov.Fields)
			if extra == nil {
				extra = cassette.ItemFields{}
			}
			extra[mbAlbumIDField] = albumID
			extras = append(extras, extra)
		default:
			return nil, fmt.Errorf("synth: overrides[%d]: unknown op %q", i, ov.Op)
		}
	}

	result := make([]cassette.ItemFields, 0, len(items)+len(extras))
	for i, item := range items {
		if !kept[i] {
			continue
		}
		if fields, ok := merges[i]; ok {
			merged := maps.Clone(item)
			maps.Copy(merged, fields)
			item = merged
		}
		result = append(result, item)
	}
	result = append(result, extras...)
	return result, nil
}
