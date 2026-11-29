package opensubsonic

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

const (
	modulePrefix = "github.com/glw907/dubplate/"
	layerRoot    = modulePrefix + "internal/opensubsonic"
)

// boundaryViolations returns the module-internal paths in a
// `go list -deps -test` listing that lie outside the protocol layer. Each
// line is cut at its first space, which drops the test-variant annotation.
// The layer keeps its own copy of this parser, since it may import no helper
// from the rest of the module.
func boundaryViolations(listing string) []string {
	var bad []string
	for line := range strings.Lines(listing) {
		path, _, _ := strings.Cut(strings.TrimSpace(line), " ")
		path = strings.TrimSuffix(path, ".test")
		if !strings.HasPrefix(path, modulePrefix) {
			continue
		}
		if path == layerRoot || strings.HasPrefix(path, layerRoot+"/") {
			continue
		}
		bad = append(bad, path)
	}
	return bad
}

// listing renders paths as `go list` prints them, one per line.
func listing(paths ...string) string {
	var b strings.Builder
	for _, p := range paths {
		b.WriteString(p + "\n")
	}
	return b.String()
}

func TestBoundaryCheckFiresOnItsOwnListing(t *testing.T) {
	tests := []struct {
		name    string
		listing string
		want    []string
	}{
		{
			name: "stdlib and layer only",
			listing: listing(
				"net/http",
				layerRoot,
				layerRoot+" ["+layerRoot+".test]",
				layerRoot+".test",
				layerRoot+"/conformance",
			),
		},
		{
			name:    "third party is fine",
			listing: listing("github.com/getkin/kin-openapi/openapi3"),
		},
		{
			name:    "one module-internal path",
			listing: listing("net/http", modulePrefix+"internal/atomicfile"),
			want:    []string{modulePrefix + "internal/atomicfile"},
		},
		{
			name:    "sibling with the layer's name as a prefix",
			listing: listing(modulePrefix + "internal/opensubsonicx"),
			want:    []string{modulePrefix + "internal/opensubsonicx"},
		},
		{
			name:    "violation in a test variant line",
			listing: listing(modulePrefix + "internal/config [" + layerRoot + ".test]"),
			want:    []string{modulePrefix + "internal/config"},
		},
		{
			name:    "several",
			listing: listing(modulePrefix+"internal/a", modulePrefix+"internal/b"),
			want:    []string{modulePrefix + "internal/a", modulePrefix + "internal/b"},
		},
		{
			name:    "empty",
			listing: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := boundaryViolations(tt.listing); !slices.Equal(got, tt.want) {
				t.Errorf("boundaryViolations = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLayerImportsNothingOutsideItself(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", "-test", "./...").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), layerRoot+"\n") {
		t.Fatalf("listing never names the layer root; the leg proves nothing:\n%s", out)
	}
	if bad := boundaryViolations(string(out)); len(bad) > 0 {
		t.Errorf("the protocol layer depends on module-internal paths outside internal/opensubsonic:\n%s", strings.Join(bad, "\n"))
	}
}
