//go:build windows

package winapi

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func TestReadLockedFile_ExclusiveLock(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "locked.db")
	testData := []byte("this is locked file content")

	require.NoError(t, os.WriteFile(src, testData, 0o644))

	handle := openExclusive(t, src)
	defer syscall.CloseHandle(handle)

	_, err := os.ReadFile(src)
	require.Error(t, err, "a plain read should fail on an exclusively locked file")

	data, err := ReadLockedFile(src)
	require.NoError(t, err, "ReadLockedFile should bypass the exclusive lock")
	assert.Equal(t, testData, data, "read content should match original")
}

func TestReadLockedFile_WriteThenRead(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "modified.db")

	require.NoError(t, os.WriteFile(src, []byte("initial"), 0o644))

	handle := openExclusive(t, src)
	defer syscall.CloseHandle(handle)

	_, seekErr := syscall.Seek(handle, 0, 2) // SEEK_END
	require.NoError(t, seekErr)
	additional := []byte(" + appended data")
	var written uint32
	writeErr := syscall.WriteFile(handle, additional, &written, nil)
	require.NoError(t, writeErr)
	require.Equal(t, uint32(len(additional)), written)
	flushErr := syscall.FlushFileBuffers(handle)
	require.NoError(t, flushErr)

	data, err := ReadLockedFile(src)
	require.NoError(t, err)
	assert.Equal(t, "initial + appended data", string(data),
		"should read complete content including data written after lock")
}

func TestReadLockedFile_LargeFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "large.db")

	// Create a file similar in size to a real Cookies database (~64KB)
	want := make([]byte, 65536)
	for i := range want {
		want[i] = byte(i % 256)
	}
	require.NoError(t, os.WriteFile(src, want, 0o644))

	handle := openExclusive(t, src)
	defer syscall.CloseHandle(handle)

	data, err := ReadLockedFile(src)
	require.NoError(t, err)
	assert.Len(t, data, len(want), "file sizes should match")
	assert.True(t, bytes.Equal(want, data), "file content should match byte-for-byte")
}

// TestReadLockedFile_LockGone stands for a browser that closes while the scan looks for its handle.
func TestReadLockedFile_LockGone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Cookies")
	require.NoError(t, os.WriteFile(path, []byte("cookies"), 0o644))

	data, err := ReadLockedFile(path)
	require.NoError(t, err)
	assert.Equal(t, "cookies", string(data))

	require.NoError(t, os.Remove(path))
	_, err = ReadLockedFile(path)
	require.ErrorIs(t, err, fs.ErrNotExist)
}

// TestReadLockedFile_WatchedFolder has a folder watched, whose handle answers no question until something changes there.
func TestReadLockedFile_WatchedFolder(t *testing.T) {
	folder := t.TempDir()
	name, err := windows.UTF16PtrFromString(folder)
	require.NoError(t, err)
	watcher, err := windows.CreateFile(name, windows.FILE_LIST_DIRECTORY, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	require.NoError(t, err)
	watched := make(chan error)
	go func() {
		buffer := make([]byte, 1024)
		var length uint32
		watched <- windows.ReadDirectoryChanges(watcher, &buffer[0], uint32(len(buffer)), false,
			windows.FILE_NOTIFY_CHANGE_FILE_NAME, &length, nil, 0)
	}()
	t.Cleanup(func() {
		require.NoError(t, os.WriteFile(filepath.Join(folder, "change"), nil, 0o644))
		assert.NoError(t, <-watched)
		assert.NoError(t, windows.CloseHandle(watcher))
	})
	time.Sleep(200 * time.Millisecond) // until the goroutine waits in Windows

	path := filepath.Join(t.TempDir(), "Cookies")
	require.NoError(t, os.WriteFile(path, []byte("cookies"), 0o644)) // held by nobody, so the scan passes every handle
	read := make(chan error, 1)
	go func() {
		_, err := ReadLockedFile(path)
		read <- err
	}()
	select {
	case err := <-read:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("ReadLockedFile waits for the watched folder")
	}
}

// TestReadLockedFile_SamePathEnding locks the files of two browsers whose paths differ only at the start.
func TestReadLockedFile_SamePathEnding(t *testing.T) {
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	t.Setenv("TMP", home) // puts t.TempDir outside AppData, as a portable browser's data is
	contents := make(map[string]string)
	for _, content := range []string{"one", "two"} {
		path := filepath.Join(t.TempDir(), "Default", "Network", "Cookies")
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
		handle := openExclusive(t, path)
		t.Cleanup(func() { assert.NoError(t, syscall.CloseHandle(handle)) })
		contents[path] = content
	}
	for path, want := range contents {
		got, err := ReadLockedFile(path)
		require.NoError(t, err)
		assert.Equal(t, want, string(got))
	}
}

// TestReadLockedFile_AttributeOnlyHandles opens many attribute-only handles first, as a virus scanner's can be, to
// check the scan skips handles that cannot read data and still finds the browser's read-write handle.
func TestReadLockedFile_AttributeOnlyHandles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Cookies")
	require.NoError(t, os.WriteFile(path, []byte("cookies"), 0o644))
	name, err := syscall.UTF16PtrFromString(path)
	require.NoError(t, err)
	for i := 0; i < 100; i++ {
		handle, err := syscall.CreateFile(name, windows.FILE_READ_ATTRIBUTES, 0, nil, syscall.OPEN_EXISTING, 0, 0)
		require.NoError(t, err)
		t.Cleanup(func() { assert.NoError(t, syscall.CloseHandle(handle)) })
	}
	handle := openExclusive(t, path)
	defer syscall.CloseHandle(handle)

	data, err := ReadLockedFile(path)
	require.NoError(t, err)
	assert.Equal(t, "cookies", string(data))
}

// TestReadLockedFile_KeepsTheOwnersPosition checks the read leaves the owner's file position, where SQLite truncates.
func TestReadLockedFile_KeepsTheOwnersPosition(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Cookies")
	require.NoError(t, os.WriteFile(path, []byte("cookies"), 0o644))
	handle := openExclusive(t, path)
	defer syscall.CloseHandle(handle)
	_, err := syscall.Seek(handle, 3, io.SeekStart)
	require.NoError(t, err)

	_, err = ReadLockedFile(path)
	require.NoError(t, err)
	position, err := syscall.Seek(handle, 0, io.SeekCurrent)
	require.NoError(t, err)
	assert.EqualValues(t, 3, position)
}

// openExclusive uses share mode 0, which locks the file the way Chrome's locking_mode=EXCLUSIVE does.
func openExclusive(t *testing.T, path string) syscall.Handle {
	t.Helper()
	srcPtr, err := syscall.UTF16PtrFromString(path)
	require.NoError(t, err)

	handle, err := syscall.CreateFile(
		srcPtr,
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		0, // exclusive: no sharing
		nil,
		syscall.OPEN_EXISTING,
		syscall.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	require.NoError(t, err)
	return handle
}
