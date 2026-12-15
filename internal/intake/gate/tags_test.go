package gate

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/glw907/dubplate/internal/engine/tagio"
	"github.com/glw907/dubplate/internal/reject"
)

// TestFileResultHoldsNoParsedTags: an album's results all wait in memory
// for its verdict, so a result keeps a passing file's capped encoding and
// never the parsed set, which is bounded only by the policy's tag bytes.
// The test walks FileResult's type, so a field that holds a TagSet at any
// depth fails it.
func TestFileResultHoldsNoParsedTags(t *testing.T) {
	tagSet := reflect.TypeFor[tagio.TagSet]()
	seen := map[reflect.Type]bool{}
	var walk func(path string, ty reflect.Type)
	walk = func(path string, ty reflect.Type) {
		if ty == tagSet {
			t.Errorf("FileResult%s holds a tagio.TagSet", path)
			return
		}
		if seen[ty] {
			return
		}
		seen[ty] = true
		switch ty.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array:
			walk(path+"[]", ty.Elem())
		case reflect.Map:
			walk(path+"[key]", ty.Key())
			walk(path+"[value]", ty.Elem())
		case reflect.Struct:
			for f := range ty.Fields() {
				walk(path+"."+f.Name, f.Type)
			}
		}
	}
	walk("", reflect.TypeFor[FileResult]())
}

// TestCheckFile_OriginalTags: a passing file's result carries its tags as
// the stored JSON object, and a refused file's carries none.
func TestCheckFile_OriginalTags(t *testing.T) {
	tags := [][2]string{{"TITLE", "Two <&> Three"}, {"ALBUM", "Fixture"}, {"TRACKNUMBER", "2"}}
	str := func(s string) *string { return &s }
	num := func(n int) *int { return &n }

	passed := check(t, cd(31, 2, tags...).encode(t), testPolicy(), UnitAlbum)
	if passed.Code != "" {
		t.Fatalf("verdict = %q, want a pass", passed.Code)
	}
	if !strings.Contains(passed.OriginalTags, `"title":"Two <&> Three"`) {
		t.Errorf("original tags = %s, want the title unescaped", passed.OriginalTags)
	}
	var got tagio.TagSet
	if err := json.Unmarshal([]byte(passed.OriginalTags), &got); err != nil {
		t.Fatalf("decode original tags %q: %v", passed.OriginalTags, err)
	}
	want := tagio.TagSet{Title: str("Two <&> Three"), Album: str("Fixture"), Track: num(2)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("original tags = %+v, want %+v", got, want)
	}

	refused := check(t, cd(32, 2, tags[:2]...).encode(t), testPolicy(), UnitAlbum)
	if refused.Code != reject.MissingTrackNumber {
		t.Fatalf("verdict = %q, want missing_track_number", refused.Code)
	}
	if refused.OriginalTags != "" {
		t.Errorf("a refused file's original tags = %s, want none", refused.OriginalTags)
	}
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
