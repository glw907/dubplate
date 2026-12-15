package intake

import (
	"database/sql"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/engine/tagio"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/store"
)

// loudnessFixture reads one of the gate's loudness fixtures: tone mixes
// ffmpeg made, whose levels the gate's TestLoudness holds against ffmpeg.
func loudnessFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("gate", "testdata", "loudness", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// levelRow is a row's loudness and true peak; a NULL column is nil.
type levelRow struct {
	loudness, truePeak *float64
}

func readLevel(t *testing.T, h *store.Handle, query string, arg any) levelRow {
	t.Helper()
	var r levelRow
	if err := h.QueryRow(deadline(t), query, arg).Scan(&r.loudness, &r.truePeak); err != nil {
		t.Fatal(err)
	}
	return r
}

// sameLevel fails t unless got carries want's values to the thousandth, or
// NULL where want is nil.
func sameLevel(t *testing.T, what string, got levelRow, want levelRow) {
	t.Helper()
	for _, c := range []struct {
		name      string
		got, want *float64
	}{{"loudness", got.loudness, want.loudness}, {"true peak", got.truePeak, want.truePeak}} {
		switch {
		case c.want == nil && c.got != nil:
			t.Errorf("%s %s = %.4f, want NULL", what, c.name, *c.got)
		case c.want != nil && c.got == nil:
			t.Errorf("%s %s = NULL, want %.3f", what, c.name, *c.want)
		case c.want != nil && math.Abs(*c.got-*c.want) > 0.0005:
			t.Errorf("%s %s = %.4f, want %.3f", what, c.name, *c.got, *c.want)
		}
	}
}

func lvl(loudness, truePeak float64) levelRow { return levelRow{&loudness, &truePeak} }

// TestVerdictStoresLoudness: an album checked to matching stores each
// track's loudness and true peak on its row and the album's, pooled, on
// the submission; a silent separate track stores both NULL.
func TestVerdictStoresLoudness(t *testing.T) {
	t.Run("an album", func(t *testing.T) {
		f := newIntakeFixture(t)
		m := member(t, f.h)
		tracks := [][]byte{loudnessFixture(t, "album-1.flac"), loudnessFixture(t, "album-2.flac"), loudnessFixture(t, "album-3.flac")}
		c := f.checkingWith(t, m, albumOf(tracks...), tracks...)

		f.in.check(deadline(t), c.id)

		if got := stateOf(t, f.h, c.id); got != "matching" {
			t.Fatalf("state = %q (%s), want matching", got, eventKinds(t, f.h, c.id))
		}
		want := []levelRow{lvl(-4.420, -1.939), lvl(-10.441, -7.960), lvl(-4.758, -1.939)}
		for i, file := range c.files {
			got := readLevel(t, f.h, `SELECT loudness, true_peak FROM submission_files WHERE id = ?`, file.id)
			sameLevel(t, file.path, got, want[i])
		}
		got := readLevel(t, f.h, `SELECT loudness, true_peak FROM submissions WHERE id = ?`, c.id)
		sameLevel(t, "the album", got, lvl(-6.039, -1.939))
	})
	t.Run("a silent separate track", func(t *testing.T) {
		f := newIntakeFixture(t)
		m := member(t, f.h)
		silent := loudnessFixture(t, "silent.flac")
		c := f.checkingWith(t, m, tracksOf(silent), silent)

		f.in.check(deadline(t), c.id)

		if got := stateOf(t, f.h, c.id); got != "accepted" {
			t.Fatalf("state = %q (%s), want accepted", got, eventKinds(t, f.h, c.id))
		}
		got := readLevel(t, f.h, `SELECT loudness, true_peak FROM submission_files WHERE id = ?`, c.files[0].id)
		sameLevel(t, "the silent track", got, levelRow{})
		got = readLevel(t, f.h, `SELECT loudness, true_peak FROM submissions WHERE id = ?`, c.id)
		sameLevel(t, "the submission", got, levelRow{})
	})
}

// TestVerdictStoresTheOriginalTags: each file's row keeps the tag set the
// gate read, so the tags outlive the staged file.
func TestVerdictStoresTheOriginalTags(t *testing.T) {
	f := newIntakeFixture(t)
	m := member(t, f.h)
	tracks := [][]byte{loudnessFixture(t, "album-1.flac"), loudnessFixture(t, "album-2.flac"), loudnessFixture(t, "album-3.flac")}
	c := f.checkingWith(t, m, albumOf(tracks...), tracks...)

	f.in.check(deadline(t), c.id)

	if got := stateOf(t, f.h, c.id); got != "matching" {
		t.Fatalf("state = %q (%s), want matching", got, eventKinds(t, f.h, c.id))
	}
	str := func(s string) *string { return &s }
	num := func(n int) *int { return &n }
	// ffmpeg wrote TRACKNUMBER=2/3 and no TRACKTOTAL, and tagio, like
	// mediafile, reads a total only from its own key.
	want := tagio.TagSet{
		Album: str("Loudness"), Artist: str("Fixture"), Title: str("Two"),
		Track: num(2), Encoder: str("Lavf63.16.100"),
	}
	got := originalTags(t, f.h, c.files[1].id)
	if !reflect.DeepEqual(got, want) {
		gotJSON, _ := json.Marshal(got)
		wantJSON, _ := json.Marshal(want)
		t.Errorf("original tags =\n%s\nwant\n%s", gotJSON, wantJSON)
	}
}

// TestVerdictKeepsNoTagsForARejectedAlbum: the tags outlive a staged file
// only for admission, so a rejected album's rows, the passing tracks'
// included, store none. A member's refused upload adds no tag text to the
// store.
func TestVerdictKeepsNoTagsForARejectedAlbum(t *testing.T) {
	f := newIntakeFixture(t)
	m := member(t, f.h)
	tracks := [][]byte{loudnessFixture(t, "album-1.flac"), flipped(loudnessFixture(t, "album-2.flac")), loudnessFixture(t, "album-3.flac")}
	c := f.checkingWith(t, m, albumOf(tracks...), tracks...)

	f.in.check(deadline(t), c.id)

	if got := stateOf(t, f.h, c.id); got != "rejected" {
		t.Fatalf("state = %q (%s), want rejected", got, eventKinds(t, f.h, c.id))
	}
	var kept int
	if err := f.h.QueryRow(deadline(t), `SELECT count(original_tags) FROM submission_files WHERE submission_id = ?`, c.id).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if kept != 0 {
		t.Errorf("%d rows keep their tags, want none", kept)
	}
}

// TestVerdictKeepsNoTagsForATwinTrack: a separate track accept refuses as
// already in the library stores no tags, while the new track beside it,
// accepted, keeps its own.
func TestVerdictKeepsNoTagsForATwinTrack(t *testing.T) {
	f := newIntakeFixture(t)
	m := member(t, f.h)
	one, two := loudnessFixture(t, "album-1.flac"), loudnessFixture(t, "album-2.flac")
	first := f.checkingWith(t, m, tracksOf(one), one)
	f.in.check(deadline(t), first.id)
	if got := stateOf(t, f.h, first.id); got != "accepted" {
		t.Fatalf("first state = %q (%s), want accepted", got, eventKinds(t, f.h, first.id))
	}

	second := f.checkingWith(t, m, tracksOf(one, two), one, two)
	f.in.check(deadline(t), second.id)

	if got := stateOf(t, f.h, second.id); got != "accepted" {
		t.Fatalf("second state = %q (%s), want accepted", got, eventKinds(t, f.h, second.id))
	}
	for i, wantKept := range []bool{false, true} {
		var verdict, tags sql.NullString
		if err := f.h.QueryRow(deadline(t), `SELECT verdict, original_tags FROM submission_files WHERE id = ?`,
			second.files[i].id).Scan(&verdict, &tags); err != nil {
			t.Fatal(err)
		}
		if tags.Valid != wantKept {
			t.Errorf("%s (verdict %q): tags kept = %v, want %v", second.files[i].path, verdict.String, tags.Valid, wantKept)
		}
	}
}

func originalTags(t *testing.T, h *store.Handle, file id.ID) tagio.TagSet {
	t.Helper()
	var raw string
	if err := h.QueryRow(deadline(t), `SELECT original_tags FROM submission_files WHERE id = ?`, file).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var ts tagio.TagSet
	if err := json.Unmarshal([]byte(raw), &ts); err != nil {
		t.Fatalf("decode original tags %q: %v", raw, err)
	}
	return ts
}

// TestEncodeTagsKeepsNoneTooLarge: a tag set that encodes past 64 KiB is
// stored as none. Each control byte encodes as six (\u0001), so 12,000
// of them in one value encode to 72,000 bytes, and 1,000 to 6,000, which
// is kept.
func TestEncodeTagsKeepsNoneTooLarge(t *testing.T) {
	str := func(s string) *string { return &s }
	for _, tt := range []struct {
		name   string
		lyrics string
		kept   bool
	}{
		{name: "12,000 control bytes", lyrics: strings.Repeat("\x01", 12000)},
		{name: "1,000 control bytes", lyrics: strings.Repeat("\x01", 1000), kept: true},
		{name: "a short value", lyrics: "la la", kept: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := encodeTags(&tagio.TagSet{Lyrics: str(tt.lyrics)})
			if err != nil {
				t.Fatal(err)
			}
			if kept := got != ""; kept != tt.kept {
				t.Errorf("kept = %v (%d bytes), want %v", kept, len(got), tt.kept)
			}
		})
	}
}
