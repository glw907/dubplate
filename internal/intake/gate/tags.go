package gate

import (
	"encoding/json"
	"strings"

	"github.com/glw907/dubplate/internal/engine/tagio"
)

// maxStoredTags is the most bytes of encoded tags a file's row keeps,
// matching migration 0011's CHECK. A real file's tags, lyrics included,
// encode to a few kilobytes; the cap keeps one member's upload of crafted
// tag blocks, which encode up to about twelve times their size, from
// writing gigabytes into the store.
const maxStoredTags = 64 << 10

// encodeTags returns ts as the JSON object stored in original_tags, or ""
// when it encodes past maxStoredTags, and the row then keeps none. The
// tags are the member's text, kept as read: no HTML escaping, which would
// store each <, >, and & six bytes long. The string it returns is a copy
// of exactly its length, since a result holds it until the album's verdict.
func encodeTags(ts *tagio.TagSet) (string, error) {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(ts); err != nil {
		return "", err
	}
	s := strings.TrimSuffix(b.String(), "\n")
	if len(s) > maxStoredTags {
		return "", nil
	}
	return strings.Clone(s), nil
}
