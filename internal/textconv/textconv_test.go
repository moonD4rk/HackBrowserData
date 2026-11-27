package textconv

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLatin1(t *testing.T) {
	assert.Equal(t, "café", Latin1([]byte{'c', 'a', 'f', 0xe9}))
	assert.Equal(t, "hello", Latin1([]byte("hello")))
	assert.Empty(t, Latin1(nil))
}

func TestUTF16LE(t *testing.T) {
	for _, text := range []string{"", "hello", "你好世界", "hello 世界 🌍"} {
		units := utf16.Encode([]rune(text))
		encoded := make([]byte, 2*len(units))
		for i, unit := range units {
			binary.LittleEndian.PutUint16(encoded[i*2:], unit)
		}
		decoded, err := UTF16LE(encoded)
		require.NoError(t, err)
		assert.Equal(t, text, decoded)
	}

	_, err := UTF16LE([]byte("abc"))
	require.EqualError(t, err, "invalid UTF-16 byte length 3")
}
