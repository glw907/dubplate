package main

import (
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// shareFixturesDir holds the share data the share page's rendered rows
// answer in place of the share route.
var shareFixturesDir = filepath.Join("..", "..", "web", "scripts", "rendered", "share-fixtures")

// jsonShape maps each key of a JSON object to the kind of its value:
// string, number, bool, array, object, or null.
func jsonShape(t *testing.T, v any) map[string]string {
	t.Helper()
	obj, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("%v is not a JSON object", v)
	}
	shape := make(map[string]string, len(obj))
	for k, val := range obj {
		switch val.(type) {
		case string:
			shape[k] = "string"
		case float64:
			shape[k] = "number"
		case bool:
			shape[k] = "bool"
		case []any:
			shape[k] = "array"
		case map[string]any:
			shape[k] = "object"
		default:
			shape[k] = "null"
		}
	}
	return shape
}

// TestShareFixturesMatchRoute proves the share page's rendered fixtures
// answer what the real share route answers: each fixture's keys, and
// each track's, are the route's keys with the same kinds of value. The
// one key either side may lack is description, which the route leaves
// out when the member wrote none. Fixture state: a member's album shared
// through the music API and read back from the real route (populated).
func TestShareFixturesMatchRoute(t *testing.T) {
	f := newShareFixture(t)
	_, token := f.share(t, f.album)
	w := f.get("/dubplate/share/"+token, "")
	if w.Code != http.StatusOK {
		t.Fatalf("the share's data answered %d %s, want 200", w.Code, w.Body)
	}
	var answer map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil {
		t.Fatalf("decode the route's answer: %v", err)
	}
	route := jsonShape(t, answer)
	tracks, _ := answer["tracks"].([]any)
	if len(tracks) == 0 {
		t.Fatalf("the route's answer holds no tracks: %s", w.Body)
	}
	routeTrack := jsonShape(t, tracks[0])

	names, err := filepath.Glob(filepath.Join(shareFixturesDir, "*.json"))
	if err != nil || len(names) == 0 {
		t.Fatalf("no share fixtures under %s (%v)", shareFixturesDir, err)
	}
	for _, name := range names {
		t.Run(filepath.Base(name), func(t *testing.T) {
			data, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			var fixture map[string]any
			if err := json.Unmarshal(data, &fixture); err != nil {
				t.Fatalf("decode: %v", err)
			}
			got := jsonShape(t, fixture)
			want := maps.Clone(route)
			if _, ok := got["description"]; ok {
				want["description"] = "string"
			}
			if !maps.Equal(got, want) {
				t.Errorf("keys %v, want the route's %v", sortedShape(got), sortedShape(want))
			}
			list, _ := fixture["tracks"].([]any)
			for i, tr := range list {
				if shape := jsonShape(t, tr); !maps.Equal(shape, routeTrack) {
					t.Errorf("track %d keys %v, want the route's %v", i, sortedShape(shape), sortedShape(routeTrack))
				}
			}
		})
	}
}

// sortedShape renders a shape as sorted key:kind pairs, for a message.
func sortedShape(shape map[string]string) []string {
	out := make([]string, 0, len(shape))
	for _, k := range slices.Sorted(maps.Keys(shape)) {
		out = append(out, k+":"+shape[k])
	}
	return out
}
