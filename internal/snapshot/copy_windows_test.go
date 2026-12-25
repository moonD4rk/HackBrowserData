//go:build windows

package snapshot

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func TestCopyPath_FallsBackToTheLockedRead(t *testing.T) {
	from := filepath.Join(t.TempDir(), "cookies.db")
	testData := []byte("cookie data")
	require.NoError(t, os.WriteFile(from, testData, 0o644))

	handle := openExclusive(t, from)
	defer syscall.CloseHandle(handle)

	into := filepath.Join(t.TempDir(), "cookies.db")
	require.NoError(t, copyPath(from, into), "copyPath should succeed via the locked-file fallback")

	copied, err := os.ReadFile(into)
	require.NoError(t, err)
	assert.Equal(t, testData, copied)
}

// TestCopyPath_LockedJournal: Chromium locks the journal together with Cookies.
func TestCopyPath_LockedJournal(t *testing.T) {
	from := filepath.Join(t.TempDir(), "Cookies")
	for _, name := range []string{from, from + "-journal"} {
		require.NoError(t, os.WriteFile(name, []byte(filepath.Base(name)), 0o644))
		handle := openExclusive(t, name)
		t.Cleanup(func() { assert.NoError(t, syscall.CloseHandle(handle)) })
	}

	into := filepath.Join(t.TempDir(), "Cookies")
	require.NoError(t, copyPath(from, into))
	for _, name := range []string{into, into + "-journal"} {
		copied, err := os.ReadFile(name)
		require.NoError(t, err)
		assert.Equal(t, filepath.Base(name), string(copied))
	}
}

// TestCopyPath_PartLocked: SQLite locks bytes past the first gigabyte, so a larger database opens but does not read.
func TestCopyPath_PartLocked(t *testing.T) {
	from := filepath.Join(t.TempDir(), "History")
	require.NoError(t, os.WriteFile(from, []byte("history"), 0o644))
	browser, err := os.OpenFile(from, os.O_RDWR, 0)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, browser.Close()) })
	require.NoError(t, windows.LockFileEx(windows.Handle(browser.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, new(windows.Overlapped)))

	into := filepath.Join(t.TempDir(), "History")
	require.NoError(t, copyPath(from, into))
	copied, err := os.ReadFile(into)
	require.NoError(t, err)
	assert.Equal(t, "history", string(copied))
}

func TestCopyPath_PlainWhenNotLocked(t *testing.T) {
	from := filepath.Join(t.TempDir(), "unlocked.db")
	testData := []byte("unlocked data")
	require.NoError(t, os.WriteFile(from, testData, 0o644))

	into := filepath.Join(t.TempDir(), "unlocked.db")
	require.NoError(t, copyPath(from, into))

	copied, err := os.ReadFile(into)
	require.NoError(t, err)
	assert.Equal(t, testData, copied)
}

// openExclusive uses share mode 0, which locks the file the way Chrome's locking_mode=EXCLUSIVE does.
func openExclusive(t *testing.T, path string) syscall.Handle {
	t.Helper()
	srcPtr, err := syscall.UTF16PtrFromString(path)
	require.NoError(t, err)

	handle, err := syscall.CreateFile(
		srcPtr,
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		0,
		nil,
		syscall.OPEN_EXISTING,
		syscall.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	require.NoError(t, err)
	return handle
}
