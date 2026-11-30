package main

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/glw907/dubplate/internal/harness/subsonic/fixture"
	"github.com/glw907/dubplate/internal/harness/subsonic/stack"
	"github.com/spf13/cobra"
)

// parseCollections reads repeated name=manifest flag values. Whether a name
// is acceptable is the stack's to decide.
func parseCollections(values []string) ([]fixture.Collection, error) {
	var cols []fixture.Collection
	for _, v := range values {
		name, manifest, ok := strings.Cut(v, "=")
		if !ok || manifest == "" {
			return nil, fmt.Errorf("collection %q: want name=manifest", v)
		}
		cols = append(cols, fixture.Collection{Name: name, Manifest: manifest})
	}
	return cols, nil
}

// collectionFlags holds the fixture-library flags that reference-up and
// record-reference share.
type collectionFlags struct {
	manifest, digests string
	collections       []string
}

// register declares the flags on cmd.
func (f *collectionFlags) register(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.manifest, "manifest", "", "fixture manifest, the only collection (default: the committed one)")
	cmd.Flags().StringArrayVar(&f.collections, "collection", nil, "collection as name=manifest; repeat for several")
	cmd.MarkFlagsMutuallyExclusive("manifest", "collection")
	cmd.Flags().StringVar(&f.digests, "digests", "", "reference image digest file (default: the committed one)")
}

// resolve returns the collection list and the digest file a run uses:
// the --collection values when given, otherwise one collection from
// --manifest, with p's committed manifest and digest file filling any gap.
func (f collectionFlags) resolve(p subsonicPaths) ([]fixture.Collection, string, error) {
	cols, err := parseCollections(f.collections)
	if err != nil {
		return nil, "", err
	}
	if len(cols) == 0 {
		cols = []fixture.Collection{{Name: fixture.DefaultCollectionName, Manifest: cmp.Or(f.manifest, p.manifest)}}
	}
	return cols, cmp.Or(f.digests, p.digests), nil
}

// stackCollections returns the built collections as the stack mounts them.
func stackCollections(built []fixture.BuiltCollection) []stack.Collection {
	cols := make([]stack.Collection, len(built))
	for i, b := range built {
		cols[i] = stack.Collection{Name: b.Name, Dir: b.Dir, Tracks: len(b.Library.Tracks())}
	}
	return cols
}
