package synth

import (
	"fmt"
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
	return extractFacts(rel).String(), nil
}

// facts is the structural fact set the fact-verified axes (reissue and
// remaster, multi-disc and box-set, non-Latin, two-release) confirm
// without reading responses/ directly (corpus/README.md, "The
// seed-items tool").
type facts struct {
	date            string
	groupFirstDate  string
	status          string
	discTrackCounts []int
	releaseAliases  []alias
	creditAliases   []artistAliases
}

// artistAliases is one artist-credit entry's documented aliases, under
// the entry's display name. [extractFacts] omits an entry whose artist
// carries none.
type artistAliases struct {
	artist  string
	aliases []alias
}

func extractFacts(rel *releaseDoc) *facts {
	discs := make([]int, len(rel.Media))
	for i, m := range rel.Media {
		discs[i] = len(m.Tracks)
	}

	var credits []artistAliases
	for _, c := range rel.ArtistCredit {
		if len(c.Artist.Aliases) == 0 {
			continue
		}
		credits = append(credits, artistAliases{artist: c.Name, aliases: c.Artist.Aliases})
	}

	return &facts{
		date:            rel.Date,
		groupFirstDate:  rel.ReleaseGroup.FirstReleaseDate,
		status:          rel.Status,
		discTrackCounts: discs,
		releaseAliases:  rel.Aliases,
		creditAliases:   credits,
	}
}

// String renders f in the form [FactsText] documents.
func (f *facts) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "release date: %s\n", f.date)
	fmt.Fprintf(&b, "release-group first-release-date: %s\n", f.groupFirstDate)
	fmt.Fprintf(&b, "release status: %s\n", f.status)
	fmt.Fprintf(&b, "discs: %d\n", len(f.discTrackCounts))
	for i, n := range f.discTrackCounts {
		fmt.Fprintf(&b, "  disc %d: %d tracks\n", i+1, n)
	}
	f.writeAliases(&b)
	return b.String()
}

// writeAliases writes a single "aliases: none" line when neither the
// release nor any artist-credit entry documents an alias, else a header,
// the release's own list, and one indented block per artist-credit
// entry that carries an alias.
func (f *facts) writeAliases(b *strings.Builder) {
	if len(f.releaseAliases) == 0 && len(f.creditAliases) == 0 {
		b.WriteString("aliases: none\n")
		return
	}

	b.WriteString("aliases:\n")
	b.WriteString("  release:\n")
	writeAliasList(b, "    ", f.releaseAliases)
	for _, ac := range f.creditAliases {
		fmt.Fprintf(b, "  artist-credit %q:\n", ac.artist)
		writeAliasList(b, "    ", ac.aliases)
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
