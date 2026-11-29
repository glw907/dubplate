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

// uint24 decodes the big-endian 24-bit length a block header carries
// in its last three bytes (RFC 9639 section 8.1) from b[:3].
func uint24(b []byte) uint32 {
	return uint32(b[0])<<16 | uint32(b[1])<<8 | uint32(b[2])
}

// appendUint24 appends v's low 24 bits to buf, big-endian, the inverse
// of uint24.
func appendUint24(buf []byte, v uint32) []byte {
	return append(buf, byte(v>>16), byte(v>>8), byte(v))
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
