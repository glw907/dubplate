package conform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/glw907/dubplate/internal/engine/matcher"
	"github.com/glw907/dubplate/internal/engine/musicbrainz"
)

// gradeTunables is the configuration every conformance sweep runs
// under: Tunables' and Options' beets defaults merged with the case's
// profile, in that order, with import.quiet forced true and
// testTransliterate installed.
//
// The quiet overlay lives here and outside mergeProfile, because
// mergeProfile models the three committed profile FILES and
// checkProfileKeyDrift's allowlist is honest only while that stays
// true. quiet is in no profile: derive_oracle.py sets
// config["import"]["quiet"] = True before calling beets' own mapping because dubplate
// imports with `beet import -q` and quiet is a CLI flag. Without the
// overlay every committed action would grade as "ask".
func gradeTunables(profile string) (matcher.Tunables, musicbrainz.Options, error) {
	tun, opts, err := mergeProfile(matcher.DefaultTunables(), profile)
	if err != nil {
		return matcher.Tunables{}, musicbrainz.Options{}, err
	}
	tun.Quiet = true
	tun.Transliterate = testTransliterate
	return tun, opts, nil
}

// mergeProfile applies profile's overlay atop base and atop
// musicbrainz's default Options, in defaults-then-profile order. It is
// a profile-name-to-overlay table
// because the module has no YAML parser. An unrecognized profile name is
// the failure.
//
// stock overlays nothing: corpus/profiles/stock.yaml sets only the
// plugin line. estate and locale both set the three import: keys their
// files carry, and locale adds Languages and IgnoredAliasTypes.
// none_rec_action is the one of the three whose value differs from
// beets' shipped default (config_default.yaml:34 is "ask", both
// profiles say "skip"), so a merge that stopped at the two locale keys
// left a value the profile sets reading beets' own. It is unreachable
// under the conformance sweep's quiet overlay, so only a direct
// comparison with the profile file can check it.
func mergeProfile(base matcher.Tunables, profile string) (matcher.Tunables, musicbrainz.Options, error) {
	opts := musicbrainz.DefaultOptions()
	switch profile {
	case "stock":
		return base, opts, nil
	case "estate":
		return withImportKeys(base), opts, nil
	case "locale":
		opts.Languages = []string{"ja"}
		opts.IgnoredAliasTypes = []string{}
		return withImportKeys(base), opts, nil
	default:
		return matcher.Tunables{}, musicbrainz.Options{}, fmt.Errorf("profile %q is not a recognized profile name (stock, estate, locale)", profile)
	}
}

// withImportKeys applies the three import: keys estate.yaml and
// locale.yaml both set .
func withImportKeys(t matcher.Tunables) matcher.Tunables {
	t.QuietFallback = matcher.ActionSkip
	t.NoneRecAction = matcher.ActionSkip
	t.Timid = false
	return t
}

// profileKeyAllowlist names every top-level and import: key the three
// committed profiles (corpus/profiles/*.yaml) use today, each with
// either its Tunables field or the reason it has none. A key missing
// from the list fails, so a new match: key cannot land in a profile
// without reaching the translation.
var profileKeyAllowlist = map[string]string{
	"plugins":                    "no Tunables home: the metadata-source list, not a value the translation reads",
	"directory":                  "no Tunables home: a box path substituted at derivation time, not corpus data",
	"library":                    "no Tunables home: a box path substituted at derivation time, not corpus data",
	"original_date":              "no Tunables home by design: read only in AlbumInfo.item_data, never on the distance path",
	"per_disc_numbering":         "no Tunables home by design: read only in TrackInfo.raw_data, never on the distance path",
	"import.quiet_fallback":      "matcher.Tunables.QuietFallback",
	"import.none_rec_action":     "matcher.Tunables.NoneRecAction",
	"import.timid":               "matcher.Tunables.Timid",
	"import.languages":           "musicbrainz.Options.Languages",
	"import.ignored_alias_types": "musicbrainz.Options.IgnoredAliasTypes",
}

// checkProfileKeys scans contents (one profile's raw YAML text) line by
// line,
// and fails naming any top-level or import: key profileKeyAllowlist
// does not carry. It never parses YAML; it only recognizes a key line
// by its leading indentation and a colon, which is all the allowlist
// needs to catch a future key landing in a profile unnoticed.
func checkProfileKeys(name, contents string) error {
	var errs []error
	inImport := false
	for line := range strings.SplitSeq(contents, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "-") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		key, _, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		if indent == 0 {
			inImport = trimmed == "import:"
			if inImport {
				continue
			}
			if _, allowed := profileKeyAllowlist[key]; !allowed {
				errs = append(errs, fmt.Errorf("profile %s: top-level key %q is not in the allowlist", name, key))
			}
			continue
		}
		if inImport {
			full := "import." + key
			if _, allowed := profileKeyAllowlist[full]; !allowed {
				errs = append(errs, fmt.Errorf("profile %s: import key %q is not in the allowlist", name, full))
			}
		}
	}
	return errors.Join(errs...)
}

// checkProfileKeyDrift runs checkProfileKeys against every committed
// corpus/profiles/*.yaml, found by glob so a new profile cannot escape
// the allowlist. Finding no profile at all is a failure.
func checkProfileKeyDrift() error {
	paths, err := filepath.Glob(filepath.Join(repo, "corpus", "profiles", "*.yaml"))
	if err != nil {
		return fmt.Errorf("glob corpus/profiles: %w", err)
	}
	if len(paths) == 0 {
		return errors.New("corpus/profiles carries no *.yaml profile")
	}
	var errs []error
	for _, path := range paths {
		name := strings.TrimSuffix(filepath.Base(path), ".yaml")
		data, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("profile %s: %w", name, err))
			continue
		}
		if err := checkProfileKeys(name, string(data)); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
