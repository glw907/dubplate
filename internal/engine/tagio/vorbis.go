package tagio

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// comment is one VORBIS_COMMENT entry, its field name and value cut
// apart at the first '=' the way RFC 9639 section 8.6 defines a
// comment.
type comment struct {
	Name  string
	Value string
}

// vorbisComment is the decoded VORBIS_COMMENT block: the vendor
// string and every comment as a sequence, not a map, because a key
// may repeat and a map would keep only one occurrence.
type vorbisComment struct {
	Vendor   string
	Comments []comment
}

// decodeVorbisComment decodes a VORBIS_COMMENT payload. The block is
// little-endian throughout: a vendor length and string, a comment
// count, then each comment's length and its NAME=VALUE bytes.
func decodeVorbisComment(payload []byte) (vorbisComment, error) {
	vendor, rest, err := cutLengthPrefixed(binary.LittleEndian, payload)
	if err != nil {
		return vorbisComment{}, fmt.Errorf("vendor string: %w", err)
	}
	if len(rest) < 4 {
		return vorbisComment{}, fmt.Errorf("VORBIS_COMMENT carries no comment count, %d bytes remain", len(rest))
	}
	count := binary.LittleEndian.Uint32(rest[:4])
	rest = rest[4:]

	var comments []comment
	for i := range count {
		field, remainder, err := cutLengthPrefixed(binary.LittleEndian, rest)
		if err != nil {
			return vorbisComment{}, fmt.Errorf("comment %d: %w", i, err)
		}
		rest = remainder
		name, value, found := strings.Cut(string(field), "=")
		if !found {
			return vorbisComment{}, fmt.Errorf("comment %d: %q carries no '='", i, field)
		}
		if err := validateFieldName(name); err != nil {
			return vorbisComment{}, fmt.Errorf("comment %d: %w", i, err)
		}
		comments = append(comments, comment{Name: name, Value: value})
	}
	return vorbisComment{Vendor: string(vendor), Comments: comments}, nil
}

// validateFieldName refuses a comment field name carrying a code point
// outside U+0020 through U+007E, RFC 9639 section 8.6's bound, which
// admits U+007E where mutagen's is_valid_key does not
// (mutagen/_vorbis.py:25-41).
func validateFieldName(name string) error {
	for _, r := range name {
		if r < 0x20 || r > 0x7e {
			return fmt.Errorf("comment field name %q carries a code point outside U+0020-U+007E", name)
		}
	}
	return nil
}

// encodeVorbisComment lays out a VORBIS_COMMENT payload in the shape
// decodeVorbisComment reads.
func encodeVorbisComment(vendor string, comments []comment) []byte {
	buf := appendLengthPrefixed(binary.LittleEndian, nil, vendor)
	buf = binary.LittleEndian.AppendUint32(buf, uint32(len(comments)))
	for _, c := range comments {
		buf = appendLengthPrefixed(binary.LittleEndian, buf, c.Name+"="+c.Value)
	}
	return buf
}
