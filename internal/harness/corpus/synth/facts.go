package synth

import (
	"fmt"
	"slices"
	"strings"
)

// FactsText reads doc, a captured release document's raw bytes, and
// renders its structural facts as the deterministic text
// `harness corpus seed-items --facts` prints: the release date, its
// release-group's first-release-date, its status, each disc's track
// count, and its documented aliases (the release's own plus each
// artist-credit entry's artist aliases). It never touches a case's
// items, so it can run against a case already projected by
// [ProjectItems] without perturbing it.
//
// Every fact prints on its own line so a golden-file diff isolates
// exactly which fact changed, and an absent alias list prints as an
// explicit "none" so a document with no aliases never reads the same
// as one whose aliases were dropped.
func FactsText(doc []byte) (string, error) {
	rel, err := decodeRelease(doc)
	if err != nil {
		return "", err
	}

	var b strings.Builder
	fmt.Fprintf(&b, "release date: %s\n", rel.Date)
	fmt.Fprintf(&b, "release-group first-release-date: %s\n", rel.ReleaseGroup.FirstReleaseDate)
	fmt.Fprintf(&b, "release status: %s\n", rel.Status)
	fmt.Fprintf(&b, "discs: %d\n", len(rel.Media))
	for i, m := range rel.Media {
		fmt.Fprintf(&b, "  disc %d: %d tracks\n", i+1, len(m.Tracks))
	}
	writeAliases(&b, rel)
	return b.String(), nil
}

// writeAliases writes a single "aliases: none" line when neither the
// release nor any artist-credit entry documents an alias, else a header,
// the release's own list, and one indented block per artist-credit
// entry that carries an alias.
func writeAliases(b *strings.Builder, rel *releaseDoc) {
	creditHasAlias := slices.ContainsFunc(rel.ArtistCredit, func(c docCredit) bool {
		return len(c.Artist.Aliases) > 0
	})
	if len(rel.Aliases) == 0 && !creditHasAlias {
		b.WriteString("aliases: none\n")
		return
	}

	b.WriteString("aliases:\n")
	b.WriteString("  release:\n")
	writeAliasList(b, "    ", rel.Aliases)
	for _, c := range rel.ArtistCredit {
		if len(c.Artist.Aliases) == 0 {
			continue
		}
		fmt.Fprintf(b, "  artist-credit %q:\n", c.Name)
		writeAliasList(b, "    ", c.Artist.Aliases)
	}
}

// writeAliasList writes one alias per line at indent, each carrying
// its type and locale in parentheses when the document names them; an
// empty list writes a single "none" line rather than nothing.
func writeAliasList(b *strings.Builder, indent string, aliases []alias) {
	if len(aliases) == 0 {
		fmt.Fprintf(b, "%snone\n", indent)
		return
	}
	for _, a := range aliases {
		b.WriteString(indent)
		b.WriteString(a.Name)
		var parts []string
		if a.Type != "" {
			parts = append(parts, "type: "+a.Type)
		}
		if a.Locale != "" {
			parts = append(parts, "locale: "+a.Locale)
		}
		if len(parts) > 0 {
			b.WriteString(" (")
			b.WriteString(strings.Join(parts, ", "))
			b.WriteString(")")
		}
		b.WriteString("\n")
	}
}
