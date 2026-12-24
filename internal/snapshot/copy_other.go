//go:build !windows

package snapshot

// retryLocked has nothing to retry: file locks outside Windows are advisory and never block a reader.
func retryLocked(_, _ string, err error) error { return err }
