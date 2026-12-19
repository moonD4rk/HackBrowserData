//go:build windows

package winapi

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

// errBadKeyState is NTE_BAD_KEY_STATE: this session's DPAPI key is not the one that protected the data.
const errBadKeyState = syscall.Errno(0x8009000B)

var (
	procCryptUnprotectData = Crypt32.NewProc("CryptUnprotectData")
	procLocalFree          = Kernel32.NewProc("LocalFree")
)

// dataBlob mirrors the DPAPI DATA_BLOB struct.
type dataBlob struct {
	cbData uint32
	pbData *byte
}

func newBlob(d []byte) *dataBlob {
	if len(d) == 0 {
		return &dataBlob{}
	}
	return &dataBlob{pbData: &d[0], cbData: uint32(len(d))}
}

func (b *dataBlob) bytes() []byte {
	d := make([]byte, b.cbData)
	copy(d, (*[1 << 30]byte)(unsafe.Pointer(b.pbData))[:])
	return d
}

// DecryptDPAPI decrypts with the current user's DPAPI key, so it needs that user's logon session.
func DecryptDPAPI(ciphertext []byte) ([]byte, error) {
	var out dataBlob
	r, _, err := procCryptUnprotectData.Call(
		uintptr(unsafe.Pointer(newBlob(ciphertext))),
		0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(&out)),
	)
	if r == 0 {
		if errors.Is(err, errBadKeyState) {
			return nil, fmt.Errorf("CryptUnprotectData: data of another user or machine, or the user has no logon session: %w", err)
		}
		return nil, fmt.Errorf("CryptUnprotectData: %w", err)
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	return out.bytes(), nil
}
