package catalog

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// GenreKey returns the key under which genre names that differ only in
// case, spaces, punctuation, or accents are one name: "Hip-Hop" and "hip
// hop" are both "hiphop", and "R&B" is "randb". A name with no letter,
// digit, or "&" has an empty key, and no genre may take it.
func GenreKey(name string) string {
	name = strings.ReplaceAll(strings.ToLower(name), "&", "and")
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, norm.NFD.String(name))
}
