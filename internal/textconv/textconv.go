// Package textconv decodes the two string encodings browsers store besides UTF-8: Latin-1 and UTF-16 little-endian.
package textconv

import (
	"encoding/binary"
	"fmt"
	"unicode/utf16"
)

// Latin1 never fails: every byte is the code point of the same value.
func Latin1(encoded []byte) string {
	runes := make([]rune, len(encoded))
	for i, char := range encoded {
		runes[i] = rune(char)
	}
	return string(runes)
}

// UTF16LE rejects an odd byte count, which leaves its last code unit unfinished.
func UTF16LE(encoded []byte) (string, error) {
	if len(encoded)%2 != 0 {
		return "", fmt.Errorf("invalid UTF-16 byte length %d", len(encoded))
	}
	units := make([]uint16, len(encoded)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(encoded[i*2:])
	}
	return string(utf16.Decode(units)), nil
}
