//go:build windows

package winapi

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// errBadKeyState is NTE_BAD_KEY_STATE: this session's DPAPI key is not the one that protected the data.
const errBadKeyState = syscall.Errno(0x8009000B)

func newBlob(d []byte) *windows.DataBlob {
	if len(d) == 0 {
		return &windows.DataBlob{}
	}
	return &windows.DataBlob{Data: &d[0], Size: uint32(len(d))}
}

// DecryptDPAPI decrypts with the current user's DPAPI key, so it needs that user's logon session.
func DecryptDPAPI(ciphertext []byte) ([]byte, error) {
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(newBlob(ciphertext), nil, nil, 0, nil, 0, &out); err != nil {
		if errors.Is(err, errBadKeyState) {
			return nil, fmt.Errorf("CryptUnprotectData: data of another user or machine, or the user has no logon session: %w", err)
		}
		return nil, fmt.Errorf("CryptUnprotectData: %w", err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))

	plaintext := make([]byte, out.Size)
	copy(plaintext, unsafe.Slice(out.Data, out.Size))
	return plaintext, nil
}
