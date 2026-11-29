package matcher

import (
	"regexp"
	"strings"
)

// StringDist is beets' string_dist (autotag/distance.py:64-119): an edit
// distance normalized by string length, discounted for the parts of a
// title that carry little identifying weight.
//
// beets also accepts None, scoring two Nones 0.0 and one None 1.0. No
// field this package scores is ever absent, so the Go form takes plain
// strings.
//
// The pipeline runs lowercase, article rotation, SD_REPLACE, then the
// pattern loop, in that order (distance.py:75-119), and the order is
// load-bearing at every step. The lowercase happens here and again inside
// sdStrip after transliteration, and both are needed, because
// transliteration can turn a capital into different letters than its
// lowercase form: unidecode maps "Ξ" to "Ks" but "ξ" to "x".
//
// The pattern table is the one tun.Compat selects.
func StringDist(tun Tunables, str1, str2 string) float64 {
	a := applySDReplace(rotateEndWords(strings.ToLower(str1)))
	b := applySDReplace(rotateEndWords(strings.ToLower(str2)))

	baseDist := stringDistBasic(tun.Transliterate, a, b)
	var penalty float64
	for _, pattern := range tun.Compat.stringDistPatterns() {
		caseA := pattern.Pattern.ReplaceAllString(a, pattern.Replacement)
		caseB := pattern.Pattern.ReplaceAllString(b, pattern.Replacement)
		if caseA == a && caseB == b {
			continue
		}
		// A pattern that deletes text the two strings disagree about
		// earns its discount and shifts the baseline. One that deletes
		// text they already agreed on earns nothing and must leave the
		// baseline alone, because the strings it would install decide
		// what the remaining patterns match. That is why the six
		// patterns do not commute, and adopting on a zero delta is the
		// easiest way to get this loop wrong.
		caseDist := stringDistBasic(tun.Transliterate, caseA, caseB)
		caseDelta := max(0, baseDist-caseDist)
		if caseDelta == 0 {
			continue
		}
		a, b = caseA, caseB
		baseDist = caseDist
		penalty += pattern.Weight * caseDelta
	}
	return baseDist + penalty
}

// AddString adds the string distance between str1 and str2 under key
// (distance.py:350-355).
func (d *Distance) AddString(key, str1, str2 string) {
	d.Add(key, StringDist(d.tun, str1, str2))
}

// stringDistBasic is _string_dist_basic (distance.py:47-61): the edit
// distance between two strings reduced to their ASCII alphanumerics,
// normalized by the longer of the two.
//
// The normalizing length is the byte length of the stripped string,
// which is the same as its rune count because the strip leaves only
// [a-z0-9]. Do not "fix" it to utf8.RuneCountInString: the two agree
// here, and the byte form says the strip already happened.
//
// Two strings that strip to nothing score 0.0 rather than dividing by
// zero, so a pair that is all punctuation reads as agreement.
func stringDistBasic(translit func(rune) (string, bool), str1, str2 string) float64 {
	a, b := sdStrip(translit, str1), sdStrip(translit, str2)
	if a == "" && b == "" {
		return 0
	}
	return float64(levenshtein(a, b)) / float64(max(len(a), len(b)))
}

// levenshtein is jellyfish.levenshtein_distance's plain-unit-cost edit
// distance over Unicode code points: the minimum number of single-rune
// insertions, deletions, and substitutions turning a into b.
func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	if len(ra) == 0 {
		return len(rb)
	}
	if len(rb) == 0 {
		return len(ra)
	}

	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	curr := make([]int, len(rb)+1)
	for i := 1; i <= len(ra); i++ {
		curr[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			curr[j] = min(prev[j]+1, curr[j-1]+1, prev[j-1]+cost)
		}
		prev, curr = curr, prev
	}
	return prev[len(rb)]
}

// sdStrip transliterates s through translit, lowercases it, and drops
// every character outside [a-z0-9], which is the normalization both
// halves of _string_dist_basic perform before measuring.
//
// The lowercase after transliteration is not redundant with the one
// [StringDist] applies before it: unidecode maps an uppercase source
// rune to uppercase ASCII, and it maps some runes to different letters
// depending on their case.
func sdStrip(translit func(rune) (string, bool), s string) string {
	var stripped strings.Builder
	stripped.Grow(len(s))
	for _, r := range strings.ToLower(transliterate(translit, s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			stripped.WriteByte(byte(r))
		}
	}
	return stripped.String()
}

// rotateEndWords moves a trailing ", the", ", a", or ", an" to the
// front of s, so that "something, the" scores equal to "the something"
// (distance.py:80-84).
//
// The three words are tried in sdEndWords order and each rotation
// feeds the next, so "harbour, a, the" rotates twice.
func rotateEndWords(s string) string {
	for _, word := range sdEndWords {
		if prefix, found := strings.CutSuffix(s, ", "+word); found {
			s = word + " " + prefix
		}
	}
	return s
}

// applySDReplace applies SD_REPLACE (distance.py:45, 87-89), whose one
// entry substitutes "and" for every "&". The pattern holds no regular
// expression metacharacter, so a literal replacement is exact.
func applySDReplace(s string) string {
	return strings.ReplaceAll(s, "&", "and")
}

// sdPattern is one entry in string_dist's pattern-discount table:
// Pattern is deleted from both inputs wherever it matches, unanchored,
// over the whole string, because SD_PATTERNS are re.sub arguments and
// re.sub never anchors; the only "^" in beets' table is its own in
// "^the ". The anchoring [CompilePatternOption] applies belongs to
// Distance._eq's options and to nothing here. Weight is the penalty
// added to the base distance for each side the deletion changed.
//
// Replacement is a [regexp.Regexp.Expand] template substituted for the
// match instead of Python's empty string. Every row carries the zero
// value except the featuring row, whose rewrite must keep the
// character its Unicode-aware boundary consumed; see beetsSDPatterns'
// doc comment.
type sdPattern struct {
	Pattern     *regexp.Regexp
	Weight      float64
	Replacement string
}

// sdEndWords is SD_END_WORDS (autotag/distance.py:34): words moved
// from a trailing ", <word>" to the front of the string before the
// pattern loop runs, so "something, the" scores equal to "the
// something".
var sdEndWords = []string{"the", "a", "an"}

// The rows beetsSDPatterns and sdPatternsNoBracketDiscount share are
// compiled once and held here, so the two tables cannot drift apart on
// them.
var (
	sdArticle   = sdPattern{Pattern: regexp.MustCompile(`^the `), Weight: 0.1}
	sdEPSingle  = sdPattern{Pattern: regexp.MustCompile(`[\[\(]?(ep|single)[\]\)]?`), Weight: 0.0}
	sdFeaturing = sdPattern{Pattern: regexp.MustCompile(sdFeaturingPattern), Weight: 0.1, Replacement: `${1}`}
	sdPart      = sdPattern{Pattern: regexp.MustCompile(`(, )?(pt\.|part) .+`), Weight: 0.2}
)

// sdFeaturingPattern is the featuring row's Go form.
//
// Beets' own featuring pattern is
// [\[\(]?\b(featuring|feat|ft)\b[\. :].+ (autotag/distance.py:39).
// Python re's \b is Unicode-aware and Go RE2's \b is ASCII-only, so a
// straight port sees a word boundary inside "Geschäft" that Python does
// not. sdFeaturingPattern translates the two \b checks into two
// branches instead: a leading bracket needs no boundary check of its
// own, because the trailing \b always holds (the separator class
// [\. :] that must follow it carries no word character) and the
// leading one is automatic after a bracket (a bracket is never a word
// character, so the boundary there is already satisfied); every other
// case reads the leading boundary as the start of the string or a rune
// outside letters, digits, and underscore. That second branch keeps
// the boundary rune in its own group, and the row's `${1}` Replacement
// reinserts it, because beets' Unicode-aware \b consumes no character
// while the translated branch's [^\pL\pN_] does; without the
// replacement the rewrite would delete the non-word rune before the
// trigger, which matters because unidecode maps some of those runes to
// ASCII letters ("©" to "(c)", "™" to "(tm)").
const sdFeaturingPattern = `[\[\(](?:featuring|feat|ft)[\. :].+|(^|[^\pL\pN_])(?:featuring|feat|ft)[\. :].+`

// beetsSDPatterns is SD_PATTERNS (autotag/distance.py:36-42), beets'
// six shipped discounts in their fixed order, held to beets' literals
// one for one, with one named departure:
// the featuring row carries sdFeaturingPattern and a `${1}`
// Replacement, two ASCII-boundary branches sharing a
// kept-character group, in place of beets' own literal and its empty
// substitution, because Go RE2's \b is ASCII-only where Python re's is
// Unicode-aware; see sdFeaturingPattern's doc comment above for the
// full translation. The featuring pattern carries the word boundaries
// upstream shipped in beets 2.14.0 (19d091440), so "ft" inside an
// ordinary word such as "Draft" no longer reads as a featuring credit.
var beetsSDPatterns = []sdPattern{
	sdArticle,
	sdEPSingle,
	sdFeaturing,
	{Pattern: regexp.MustCompile(`\(.*?\)`), Weight: 0.3},
	{Pattern: regexp.MustCompile(`\[.*?\]`), Weight: 0.3},
	sdPart,
}

// sdPatternsNoBracketDiscount carries beetsSDPatterns' six discounts
// with the two 0.3-weight bracket patterns removed. The corpus README
// calls that "arithmetically the same as charging a parenthetical at
// full weight", which holds only while no later pattern fires: a
// full-weight discount still shifts str1, str2 and base_dist for the
// rest of the loop where a removed pattern does not
// (beets/autotag/distance.py:98-120). The two agree on all four
// adv-remix-* pairs, so the committed figures stand; the table is
// defined by what it removes, not by that equivalence. It is the
// corrected behavior for the adjudicated bug-remix-parenthetical defect
// (#5868), selected when [Compat.RemixParenthetical] is false.
var sdPatternsNoBracketDiscount = []sdPattern{
	sdArticle,
	sdEPSingle,
	sdFeaturing,
	sdPart,
}
