//go:build windows

package snapshot

import (
	"bytes"
	"errors"
	"fmt"

	"golang.org/x/sys/windows"

	"github.com/moond4rk/hackbrowserdata/internal/winapi"
)

// retryLocked gets past the exclusive lock that Chromium holds on Cookies, which failed the plain copy with err.
func retryLocked(from, into string, err error) error {
	locked := errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION)
	if !locked {
		return err
	}
	data, lockedErr := winapi.ReadLockedFile(from)
	if lockedErr == nil {
		lockedErr = writeCopy(into, bytes.NewReader(data))
	}
	if lockedErr != nil {
		return errors.Join(err, fmt.Errorf("locked copy: %w", lockedErr))
	}
	return nil
}
