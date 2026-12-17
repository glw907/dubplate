package conform

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
	"github.com/glw907/dubplate/internal/harness/corpus/cassette"
)

// appliedKeys are the 53 tag keys a release sets in the corpus: its own
// values, and the seven it fills from a recording's relations, works,
// and ISRCs.
var appliedKeys = []string{
	"album", "albumartist", "albumartist_credit", "albumartist_sort", "albumartists",
	"albumartists_credit", "albumartists_sort", "albumdisambig", "albumstatus", "albumtype",
	"albumtypes", "artist", "artist_credit", "artist_sort", "artists", "artists_credit",
	"artists_sort", "asin", "barcode", "catalognum", "comp", "country", "year", "month", "day",
	"disc", "disctitle", "disctotal", "label", "language", "mb_albumartistid",
	"mb_albumartistids", "mb_albumid", "mb_artistid", "mb_artistids", "mb_releasegroupid",
	"mb_releasetrackid", "mb_trackid", "media", "original_year", "original_month",
	"original_day", "script", "title", "track", "tracktotal",
	"arrangers", "composers", "composer_sort", "lyricists", "remixers", "mb_workid", "isrc",
}

// unsetKeys are the keys beets can leave unapplied, because the release
// gives None for them, so the item keeps the value it came in with. The
// applied form spells None as the empty value, which admission writes as
// a cleared tag; beets' items keep theirs, and the comparison reads the
// input item's value wherever the mapping's is empty.
var unsetKeys = map[string]bool{
	"albumdisambig": true, "albumstatus": true, "albumtype": true, "albumtypes": true,
	"asin": true, "barcode": true, "catalognum": true, "country": true, "year": true,
	"month": true, "day": true, "disctitle": true, "label": true, "language": true,
	"media": true, "original_year": true, "original_month": true, "original_day": true,
	"script": true,
}

// applyConfigFor is the apply settings each corpus profile runs under:
// estate.yaml and locale.yaml set original_date and per_disc_numbering,
// and stock.yaml leaves both at beets' default, off.
func applyConfigFor(profile string) (musicbrainz.ApplyConfig, error) {
	switch profile {
	case "estate", "locale":
		return musicbrainz.ApplyConfig{OriginalDate: true, PerDiscNumbering: true}, nil
	case "stock":
		return musicbrainz.ApplyConfig{}, nil
	}
	return musicbrainz.ApplyConfig{}, fmt.Errorf("profile %q is not a recognized profile name", profile)
}

// TestAppliedFieldsAgreeWithCorpus maps each case's best candidate into
// its applied form, applies the recorded assignment to the case's input
// items, and compares each of appliedKeys with expected.applied_fields,
// the values beets left on each item.
func TestAppliedFieldsAgreeWithCorpus(t *testing.T) {
	if len(appliedKeys) != 53 {
		t.Fatalf("appliedKeys holds %d keys, want 53", len(appliedKeys))
	}
	cases, err := committedCases()
	if err != nil {
		t.Fatal(err)
	}
	var graded, items, compared int
	var withoutFields []string
	for _, cc := range cases {
		exp := cc.c.Expected
		if exp == nil || len(exp.AppliedFields) == 0 {
			withoutFields = append(withoutFields, cc.c.ID)
			continue
		}
		n, err := compareApplied(cc.dir, cc.c)
		if err != nil {
			t.Error(err)
			continue
		}
		graded++
		items += len(exp.AppliedFields)
		compared += n
	}
	t.Logf("compared %d values: %d keys over %d items in %d cases", compared, len(appliedKeys), items, graded)
	if !slices.Equal(withoutFields, []string{"admit-zero-track-dropped"}) {
		t.Errorf("cases without applied fields = %q, want only admit-zero-track-dropped", withoutFields)
	}
	if graded != 215 || items != 5472 || compared != 290016 {
		t.Errorf("graded %d cases, %d items, %d values; want 215, 5472, 290016", graded, items, compared)
	}
}

// compareApplied grades one case and returns how many values it compared.
func compareApplied(dir string, c *cassette.Case) (int, error) {
	exp := c.Expected
	if len(exp.Candidates) == 0 {
		return 0, fmt.Errorf("case %s: applied fields but no candidate", c.ID)
	}
	mbid := exp.Candidates[0].AlbumID
	rel, err := loadRelease(dir, c, mbid)
	if err != nil {
		return 0, err
	}
	var actual *musicbrainz.Release
	if target, ok := musicbrainz.PseudoReleaseTarget(rel); ok {
		if actual, err = loadRelease(dir, c, target); err != nil {
			return 0, err
		}
	}
	tun, opts, err := mergeProfile(matcher.DefaultTunables(), c.Profile)
	if err != nil {
		return 0, fmt.Errorf("case %s: %w", c.ID, err)
	}
	cfg, err := applyConfigFor(c.Profile)
	if err != nil {
		return 0, fmt.Errorf("case %s: %w", c.ID, err)
	}
	applied, err := musicbrainz.ApplyRelease(rel, actual, opts, tun.Preferred.Countries, cfg)
	if err != nil {
		return 0, fmt.Errorf("case %s: apply: %w", c.ID, err)
	}
	album, err := jsonFields(applied)
	if err != nil {
		return 0, fmt.Errorf("case %s: %w", c.ID, err)
	}
	delete(album, "tracks")
	// unapplied is an item beets applies nothing to: every key at its
	// type's zero, for the item's input values to stand over.
	unapplied, err := jsonFields(struct {
		musicbrainz.AppliedRelease
		musicbrainz.AppliedTrack
	}{})
	if err != nil {
		return 0, fmt.Errorf("case %s: %w", c.ID, err)
	}

	var errs []error
	compared := 0
	for _, key := range slices.Sorted(maps.Keys(exp.AppliedFields)) {
		i, err := strconv.Atoi(key)
		if err != nil || i < 0 || i >= len(c.Input.Items) {
			errs = append(errs, fmt.Errorf("case %s: applied item %q is not an input index", c.ID, key))
			continue
		}
		want, ok := exp.AppliedFields[key].(map[string]any)
		if !ok {
			errs = append(errs, fmt.Errorf("case %s: item %d: applied fields are not an object", c.ID, i))
			continue
		}
		// beets applies nothing to an item the assignment leaves out, so
		// it keeps its input values, and the type's zero where it has none.
		j, assigned := exp.Assignment[i]
		got := unapplied
		if assigned {
			if j < 0 || j >= len(applied.Tracks) {
				errs = append(errs, fmt.Errorf("case %s: item %d: assigned track %d of %d", c.ID, i, j, len(applied.Tracks)))
				continue
			}
			track, err := jsonFields(applied.Tracks[j])
			if err != nil {
				errs = append(errs, fmt.Errorf("case %s: %w", c.ID, err))
				continue
			}
			got = maps.Clone(album)
			maps.Copy(got, track)
		}
		for _, k := range appliedKeys {
			g, ok := got[k]
			if !ok {
				errs = append(errs, fmt.Errorf("case %s: item %d: %s: the applied form has no such key", c.ID, i, k))
				continue
			}
			if !assigned || unsetKeys[k] && isEmpty(g) {
				if in, ok := c.Input.Items[i][k]; ok {
					g = in
				}
			}
			if !sameValue(want[k], g) {
				errs = append(errs, fmt.Errorf("case %s: item %d: %s: got %#v, want %#v", c.ID, i, k, g, want[k]))
			}
			compared++
		}
	}
	return compared, errors.Join(errs...)
}

// jsonFields is v's JSON object, decoded as encoding/json decodes the
// corpus, so both sides of a comparison carry the same Go types.
func jsonFields(v any) (map[string]any, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("encode the applied form: %w", err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("decode the applied form: %w", err)
	}
	return m, nil
}

// isEmpty reports whether v is a decoded JSON value beets would read as
// unset: null, "", 0, false, or an empty list.
func isEmpty(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case float64:
		return x == 0
	case bool:
		return !x
	case []any:
		return len(x) == 0
	}
	return false
}

// sameValue compares two decoded JSON values, reading a null list and an
// empty one as the same.
func sameValue(want, got any) bool {
	if isList(want) && isList(got) && isEmpty(want) && isEmpty(got) {
		return true
	}
	return reflect.DeepEqual(want, got)
}

func isList(v any) bool {
	if v == nil {
		return true
	}
	_, ok := v.([]any)
	return ok
}
