//go:build windows

package snapshot

import (
	"bytes"

	"github.com/moond4rk/hackbrowserdata/internal/winapi"
)

func copyLocked(from, into string) error {
	data, err := winapi.ReadLockedFile(from)
	if err != nil {
		return err
	}
	return writeCopy(into, bytes.NewReader(data))
}
