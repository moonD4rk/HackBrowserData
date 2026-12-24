//go:build !windows

package masterkey

import "errors"

func DecryptDPAPI(_ []byte) ([]byte, error) {
	return nil, errors.New("DPAPI values open only on Windows")
}
