package oracle

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/glw907/dubplate/internal/harness"
)

// metadataSourcePlugins are the beets plugins that supply match
// candidates (beetsplug/musicbrainz.py and its siblings); fetchart,
// embedart, and replaygain never count even if a profile listed them,
// since they are matching-inert.
var metadataSourcePlugins = map[string]bool{
	"musicbrainz": true,
	"discogs":     true,
	"spotify":     true,
	"deezer":      true,
	"beatport":    true,
}

// loadProfile reads the named profile's raw YAML from corpus/profiles
// under the repository root. Tests substitute this var to exercise
// Derive against profile content the checked-in corpus never carries.
var loadProfile = func(name string) ([]byte, error) {
	root, err := harness.RepoRoot()
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(root, "corpus", "profiles", name+".yaml"))
}

// renderProfile loads the named profile, substitutes its box-path
// placeholders with libDir/libDB and appends a musicbrainz: block
// pointed at host ({host, https: no, ratelimit: 100}),
// after checking the profile resolves to exactly one metadata source.
func renderProfile(name, libDir, libDB, host string) ([]byte, error) {
	raw, err := loadProfile(name)
	if err != nil {
		return nil, fmt.Errorf("load profile %s: %w", name, err)
	}

	rendered := strings.NewReplacer(
		"{{DUBPLATE_LIBRARY_DIR}}", libDir,
		"{{DUBPLATE_LIBRARY_DB}}", libDB,
	).Replace(string(raw))

	if n := countMetadataSources(rendered); n != 1 {
		return nil, fmt.Errorf("profile %s: rendered plugins line names %d metadata sources, want exactly 1", name, n)
	}

	rendered += fmt.Sprintf("\nmusicbrainz:\n  host: %q\n  https: no\n  ratelimit: 100\n", host)
	return []byte(rendered), nil
}

// countMetadataSources returns how many recognized metadata-source
// plugins profile's plugins: line names. It returns 0 when the
// profile carries no plugins: line at all.
func countMetadataSources(profile string) int {
	for line := range strings.SplitSeq(profile, "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "plugins:")
		if !ok {
			continue
		}
		n := 0
		for p := range strings.FieldsSeq(rest) {
			if metadataSourcePlugins[p] {
				n++
			}
		}
		return n
	}
	return 0
}
