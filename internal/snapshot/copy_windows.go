//go:build windows

package snapshot

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/moond4rk/hackbrowserdata/internal/winapi"
)

// retryLocked gets past the exclusive lock that Chromium holds on Cookies, which failed the plain copy with err.
func retryLocked(from, into string, err error) error {
	data, lockedErr := winapi.ReadLockedFile(from)
	if lockedErr == nil {
		lockedErr = writeCopy(into, bytes.NewReader(data))
	}
	if lockedErr != nil {
		return errors.Join(err, fmt.Errorf("locked copy: %w", lockedErr))
	}
	return nil
}
