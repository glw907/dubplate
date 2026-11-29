package musicbrainz

import (
	"testing"

	"github.com/glw907/dubplate/internal/engine/matcher"
)

// TestPreferredAlias is the measured alias table, row for row, against one
// fixture alias list carrying two ja primaries of different types, an en
// primary, an uppercase-JA primary, and a ja alias whose primary flag is
// null. The expectations are pinned beets' own answers, not this port's.
//
// Three of the rows are the mutation proofs the plan names: lowercasing
// the locale comparison breaks the JA row, returning nil instead of
// falling through breaks the ignored-artist-name row, and transposing the
// two loops breaks the en-before-ja row, because response order would
// then beat configured order.
func TestPreferredAlias(t *testing.T) {
	aliases := loadTestdata[[]alias](t, "preferred_aliases.json")

	tests := []struct {
		name              string
		languages         []string
		ignoredAliasTypes []string
		want              string // the selected alias name, "" for nil
	}{
		{name: "shipped empty default selects nothing", want: ""},
		{name: "ja takes the first ja primary", languages: []string{"ja"}, want: "JaFirst"},
		{
			name:              "an ignored type falls through to the next ja primary",
			languages:         []string{"ja"},
			ignoredAliasTypes: []string{"artist name"},
			want:              "JaSecond",
		},
		{
			name:              "the ignored set is lowercased",
			languages:         []string{"ja"},
			ignoredAliasTypes: []string{"ARTIST NAME"},
			want:              "JaSecond",
		},
		{name: "the locale comparison is case-sensitive", languages: []string{"JA"}, want: "JaUpperLocale"},
		{name: "configured order beats response order", languages: []string{"en", "ja"}, want: "EnAlias"},
		{name: "the same list in the other order takes ja", languages: []string{"ja", "en"}, want: "JaFirst"},
		{
			name:              "every candidate ignored selects nothing",
			languages:         []string{"ja"},
			ignoredAliasTypes: []string{"artist name", "search hint"},
			want:              "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tun := matcher.DefaultTunables()
			tun.Languages = tt.languages
			tun.IgnoredAliasTypes = tt.ignoredAliasTypes

			got := preferredAlias(aliases, tun)
			if tt.want == "" {
				if got != nil {
					t.Fatalf("preferredAlias() = %q, want nil", got.Name)
				}
				return
			}
			if got == nil {
				t.Fatalf("preferredAlias() = nil, want %q", tt.want)
			}
			if got.Name != tt.want {
				t.Errorf("preferredAlias() = %q, want %q", got.Name, tt.want)
			}
		})
	}
}

// TestPreferredAliasSkipsNullPrimary isolates the rule the eight-row
// table only implies: the wire value is bool | null and a null is falsy
// (_utils/musicbrainz.py:138-155), so the guard is a nil check and a
// dereference. The fixture's null-primary ja alias sits ahead of every
// other ja alias in response order, so a port that treated the pointer
// itself as the flag would select it.
func TestPreferredAliasSkipsNullPrimary(t *testing.T) {
	aliases := loadTestdata[[]alias](t, "preferred_aliases.json")
	if aliases[0].Primary != nil {
		t.Fatalf("fixture alias 0 primary = %v, want a null primary in response-order position 0", *aliases[0].Primary)
	}

	tun := matcher.DefaultTunables()
	tun.Languages = []string{"ja"}

	got := preferredAlias(aliases, tun)
	if got == nil {
		t.Fatal("preferredAlias() = nil, want the first ja primary")
	}
	if got.Name == aliases[0].Name {
		t.Errorf("preferredAlias() = %q, want the null-primary alias skipped", got.Name)
	}
}

// TestPreferredAliasOnEmptyList covers the branch beets short-circuits at
// musicbrainz.py:130 and one deliberate divergence: a
// recording carrying no aliases key at all decodes to a nil slice here,
// where beets raises KeyError at musicbrainz.py:589.
func TestPreferredAliasOnEmptyList(t *testing.T) {
	tun := matcher.DefaultTunables()
	tun.Languages = []string{"ja"}

	if got := preferredAlias(nil, tun); got != nil {
		t.Errorf("preferredAlias(nil) = %q, want nil", got.Name)
	}
}

// TestKeyWithPreferredAlias asserts both arms of the fallback beets
// spells at musicbrainz.py:158-162. The two fallback rows matter
// because the track-title override reads the alias arm as a guard
// rather than for the name it returns (musicbrainz.py:589-590).
func TestKeyWithPreferredAlias(t *testing.T) {
	aliases := loadTestdata[[]alias](t, "preferred_aliases.json")

	tests := []struct {
		name      string
		aliases   []alias
		languages []string
		fallback  string
		want      string
	}{
		{name: "no alias selected keeps the fallback", aliases: aliases, fallback: "WireTitle", want: "WireTitle"},
		{name: "no aliases at all keeps the fallback", languages: []string{"ja"}, fallback: "WireTitle", want: "WireTitle"},
		{name: "a selected alias replaces the fallback", aliases: aliases, languages: []string{"ja"}, fallback: "WireTitle", want: "JaFirst"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tun := matcher.DefaultTunables()
			tun.Languages = tt.languages

			if got := keyWithPreferredAlias(tt.aliases, tt.fallback, tun); got != tt.want {
				t.Errorf("keyWithPreferredAlias() = %q, want %q", got, tt.want)
			}
		})
	}
}

func newCreditPart(joinPhrase, artistID, artistName string) creditPart {
	return creditPart{
		JoinPhrase: joinPhrase,
		Artist:     artist{ID: artistID, Name: artistName},
	}
}

// TestParseArtistCreditsJoinPhrases is the measured trailing-joinphrase
// behavior. beets extends the parts list with [name, joinphrase] per
// element and joins the whole thing (musicbrainz.py:344-349), so the last
// element's joinphrase survives into the weight-3.0 album artist penalty.
// Dropping it from the join leaves the third row's expected trailing
// separator unproduced.
func TestParseArtistCreditsJoinPhrases(t *testing.T) {
	tests := []struct {
		name  string
		parts []creditPart
		want  string
	}{
		{
			name: "an empty final joinphrase joins cleanly",
			parts: []creditPart{
				newCreditPart(" & ", "artist-a", "A"),
				newCreditPart("", "artist-b", "B"),
			},
			want: "A & B",
		},
		{
			name:  "a single credit keeps its trailing joinphrase",
			parts: []creditPart{newCreditPart(" feat. ", "artist-a", "A")},
			want:  "A feat. ",
		},
		{
			name: "a repeated final joinphrase trails the last name",
			parts: []creditPart{
				newCreditPart(" & ", "artist-a", "A"),
				newCreditPart(" & ", "artist-b", "B"),
			},
			want: "A & B & ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseArtistCredits(tt.parts, matcher.DefaultTunables()); got != tt.want {
				t.Errorf("parseArtistCredits = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestParseArtistCreditsPrefersTheAliasName is the alias A/B table. The
// fixture's one credit element carries three distinct names: the credit
// element's own display name, the artist entity's name, and a ja primary
// alias name. Only the entity-or-alias name reaches the artist string,
// because artist_object is `alias or el["artist"]` (musicbrainz.py:328-330)
// while the credit string, which this port does not produce, reads el
// itself. The credit element's display name is not decoded at all, so
// only the alias lookup can move the result: a mutation dropping it
// breaks the second row.
func TestParseArtistCreditsPrefersTheAliasName(t *testing.T) {
	parts := loadTestdata[[]creditPart](t, "artist_credit_alias.json")

	tests := []struct {
		name      string
		languages []string
		want      string
	}{
		{name: "no configured locale takes the entity name", want: "RealName"},
		{name: "a configured locale takes the alias name", languages: []string{"ja"}, want: "AliasName"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tun := matcher.DefaultTunables()
			tun.Languages = tt.languages

			if got := parseArtistCredits(parts, tun); got != tt.want {
				t.Errorf("parseArtistCredits = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestTranslateAlbumAppliesVariousArtists covers both branches of
// musicbrainz.py:673-681 and the mutation the plan names: keying the
// override on the artist name rather than on the first credited
// artist's entity id. The third row is that proof, an artist credited as
// the various-artists string under an ordinary id, which beets leaves
// alone; the fourth keeps the id on the first credit, not any credit.
func TestTranslateAlbumAppliesVariousArtists(t *testing.T) {
	tests := []struct {
		name       string
		credit     []creditPart
		vaName     string
		wantArtist string
		wantVA     bool
	}{
		{
			name:       "the various-artists id fires the override",
			credit:     []creditPart{newCreditPart("", variousArtistsID, "Assorted Credits & ")},
			vaName:     "Various Artists",
			wantArtist: "Various Artists",
			wantVA:     true,
		},
		{
			name:       "the override writes the configured name",
			credit:     []creditPart{newCreditPart("", variousArtistsID, "Assorted Credits & ")},
			vaName:     "Sundry Performers",
			wantArtist: "Sundry Performers",
			wantVA:     true,
		},
		{
			name:       "the name alone does not fire it",
			credit:     []creditPart{newCreditPart("", "artist-ordinary", "Various Artists")},
			vaName:     "Sundry Performers",
			wantArtist: "Various Artists",
			wantVA:     false,
		},
		{
			name: "the id on a later credit does not fire it",
			credit: []creditPart{
				newCreditPart(" & ", "artist-ordinary", "A"),
				newCreditPart("", variousArtistsID, "B"),
			},
			vaName:     "Sundry Performers",
			wantArtist: "A & B",
			wantVA:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tun := matcher.DefaultTunables()
			tun.VAName = tt.vaName

			got, err := TranslateAlbum(&Release{ID: "rel-va", ArtistCredit: tt.credit}, tun)
			if err != nil {
				t.Fatalf("TranslateAlbum: %v", err)
			}
			if got.Artist != tt.wantArtist {
				t.Errorf("Artist = %q, want %q", got.Artist, tt.wantArtist)
			}
			if got.VA != tt.wantVA {
				t.Errorf("VA = %v, want %v", got.VA, tt.wantVA)
			}
		})
	}
}

// TestVariousArtistsID pins the literal against pinned beets'
// VARIOUS_ARTISTS_ID (beetsplug/musicbrainz.py:43). A transcription slip
// in it would silently disable the override on every VA release, which
// the corpus would show only as a moved album artist penalty.
func TestVariousArtistsID(t *testing.T) {
	const want = "89ad4ac3-39f7-470e-963a-56509c546377"
	if variousArtistsID != want {
		t.Errorf("variousArtistsID = %q, want %q", variousArtistsID, want)
	}
}
