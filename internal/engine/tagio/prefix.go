package tagio

import (
	"encoding/binary"
	"fmt"
)

// appendLengthPrefixed appends s to buf behind its length as a uint32
// in order, the framing VORBIS_COMMENT and PICTURE share apart from
// byte order.
func appendLengthPrefixed(order binary.AppendByteOrder, buf []byte, s string) []byte {
	buf = order.AppendUint32(buf, uint32(len(s)))
	return append(buf, s...)
}

// cutLengthPrefixed splits one field framed as appendLengthPrefixed
// frames it off the front of b. The declared length is checked against
// what remains before any slice is taken.
func cutLengthPrefixed(order binary.ByteOrder, b []byte) (field, rest []byte, err error) {
	if len(b) < 4 {
		return nil, nil, fmt.Errorf("length wants 4 bytes, %d remain", len(b))
	}
	size := order.Uint32(b[:4])
	if uint64(4)+uint64(size) > uint64(len(b)) {
		return nil, nil, fmt.Errorf("field declares %d bytes, %d remain", size, len(b)-4)
	}
	return b[4 : 4+size], b[4+size:], nil
}
