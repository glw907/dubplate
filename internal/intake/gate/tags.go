package gate

import (
	"encoding/json"
	"reflect"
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
	// JSON never writes a string shorter than its bytes, so a set whose text
	// alone passes the cap is dropped before the encoder, which would
	// otherwise buffer up to twelve times the policy's tag bound.
	if textBytes(ts) > maxStoredTags {
		return "", nil
	}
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

// textBytes sums the bytes of every string and string list value in ts.
func textBytes(ts *tagio.TagSet) int {
	n := 0
	for _, f := range reflect.ValueOf(ts).Elem().Fields() {
		switch f.Kind() {
		case reflect.Pointer:
			if !f.IsNil() && f.Elem().Kind() == reflect.String {
				n += f.Elem().Len()
			}
		case reflect.String:
			n += f.Len()
		case reflect.Slice:
			if f.Type().Elem().Kind() == reflect.String {
				for j := range f.Len() {
					n += f.Index(j).Len()
				}
			}
		}
	}
	return n
}
