package pictures

import (
	"slices"
	"testing"

	"github.com/glw907/dubplate/internal/tokens"
)

// TestPlanReadsTheSettings proves the plan follows the admin's order and
// switches as stored, ranks a source the order omits after it, and
// passes over a source that takes a token until one is saved. Fixture
// states: defaults, reordered, a source off, Discogs on with no token,
// then with one saved.
func TestPlanReadsTheSettings(t *testing.T) {
	_, h, stateDir := openTestPictures(t)
	leaf := tokens.Leaf(stateDir)
	p := newPlanner(h, leaf)
	names := func(k kind) ([]string, []map[string]string) {
		t.Helper()
		plan, err := p.sources(t.Context(), k)
		if err != nil {
			t.Fatalf("sources: %v", err)
		}
		var n []string
		var v []map[string]string
		for _, s := range plan {
			n, v = append(n, s.name), append(v, s.values)
		}
		return n, v
	}
	check := func(name string, k kind, want []string) []map[string]string {
		t.Helper()
		got, values := names(k)
		if !slices.Equal(got, want) {
			t.Errorf("%s: plan = %q, want %q", name, got, want)
		}
		return values
	}

	check("default covers", kindCover, []string{"cover_art_archive", "files"})
	check("default photos", kindPhoto, []string{"wikimedia_commons"})

	setList(t, h, coverSourcesSetting.Key, "cover_art_archive,files,deezer")
	setList(t, h, coverOrderSetting.Key, "deezer,files")
	check("reordered, the omitted source after", kindCover, []string{"deezer", "files", "cover_art_archive"})

	setList(t, h, coverSourcesSetting.Key, "files,deezer")
	check("a source off", kindCover, []string{"deezer", "files"})

	setList(t, h, photoSourcesSetting.Key, "wikimedia_commons,discogs")
	setList(t, h, photoOrderSetting.Key, "discogs,wikimedia_commons")
	check("Discogs on with no token saved", kindPhoto, []string{"wikimedia_commons"})

	const token = "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789abcd"
	if err := leaf.Write("discogs", map[string]string{"token": token}); err != nil {
		t.Fatal(err)
	}
	values := check("Discogs with its token saved", kindPhoto, []string{"discogs", "wikimedia_commons"})
	if len(values) != 2 || values[0]["token"] != token || values[1] != nil {
		t.Errorf("values = %v, want Discogs' token and none for Commons", values)
	}
}
