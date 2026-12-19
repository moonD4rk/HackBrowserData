//go:build windows

package chromium

import (
	"fmt"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"

	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

func encryptWithDPAPI(plaintext []byte) ([]byte, error) {
	inBlob := &windows.DataBlob{Size: uint32(len(plaintext))}
	if len(plaintext) > 0 {
		inBlob.Data = &plaintext[0]
	}
	var outBlob windows.DataBlob
	if err := windows.CryptProtectData(inBlob, nil, nil, 0, nil, 0, &outBlob); err != nil {
		return nil, fmt.Errorf("CryptProtectData: %w", err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(outBlob.Data)))

	result := make([]byte, outBlob.Size)
	copy(result, unsafe.Slice(outBlob.Data, outBlob.Size))
	return result, nil
}

func TestDecryptValue_DPAPI_Windows(t *testing.T) {
	plaintext := []byte("dpapi_test_secret")

	encrypted, err := encryptWithDPAPI(plaintext)
	require.NoError(t, err)
	require.NotEmpty(t, encrypted)

	// No v10/v20 prefix → decryptValue routes to DPAPI path; no per-tier key needed.
	got, err := decryptValue(masterkey.Set{}, encrypted)
	require.NoError(t, err)
	assert.Equal(t, plaintext, got)
}
