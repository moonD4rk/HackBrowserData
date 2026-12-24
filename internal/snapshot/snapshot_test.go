package snapshot

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// userDataDir builds a Chromium-shaped source tree with a WAL database and a LevelDB directory.
func userDataDir(t *testing.T) string {
	t.Helper()
	dirPath := t.TempDir()
	for relativePath, data := range map[string]string{
		"Local State":                              "{}",
		"Default/Network/Cookies":                  "db",
		"Default/Network/Cookies-wal":              "wal",
		"Default/Network/Cookies-shm":              "shm",
		"Default/Network/Cookies-journal":          "journal",
		"Default/Local Storage/leveldb/CURRENT":    "MANIFEST-000001",
		"Default/Local Storage/leveldb/LOCK":       "",
		"Default/Local Storage/leveldb/000003.log": "log",
	} {
		writeFile(t, filepath.Join(dirPath, filepath.FromSlash(relativePath)), []byte(data))
	}
	return dirPath
}

func capture(t *testing.T, dirPath string, relativePaths ...string) *Snapshot {
	t.Helper()
	captured, err := Capture(context.Background(), dirPath, relativePaths)
	require.NoError(t, err)
	t.Cleanup(captured.Close)
	return captured
}

func TestCapture_IsPrivateAndCloseRemovesIt(t *testing.T) {
	captured, err := Capture(context.Background(), userDataDir(t), []string{"Local State"})
	require.NoError(t, err)
	info, err := os.Stat(captured.Path)
	require.NoError(t, err)
	if runtime.GOOS != "windows" {
		assert.Equal(t, fs.FileMode(0o700), info.Mode().Perm())
	}

	captured.Close()
	assert.NoDirExists(t, captured.Path)
}

func TestCapture_FilesWithSidecarsAndDirsWithoutLocks(t *testing.T) {
	captured := capture(t, userDataDir(t),
		"Local State",
		"Default/Network/Cookies",
		"Default/Local Storage/leveldb",
	)

	cookies, err := captured.Lookup("Default/Network/Cookies")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(captured.Path, "Default", "Network", "Cookies"), cookies, "laid out as in the user data dir")
	for suffix, want := range map[string]string{"": "db", "-wal": "wal", "-shm": "shm", "-journal": "journal"} {
		got, err := os.ReadFile(cookies + suffix)
		require.NoError(t, err)
		assert.Equal(t, want, string(got))
	}

	leveldb, err := captured.Lookup("Default/Local Storage/leveldb")
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(leveldb, "CURRENT"))
	assert.FileExists(t, filepath.Join(leveldb, "000003.log"))
	assert.NoFileExists(t, filepath.Join(leveldb, "LOCK"))
}

func TestCapture_KeepsGoingPastFailedFiles(t *testing.T) {
	dirPath := userDataDir(t)
	unreadable := filepath.Join(dirPath, "Default", "Network", "Cookies")
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("mode bits do not restrict reading here")
	}
	require.NoError(t, os.Chmod(unreadable, 0))
	captured := capture(t, dirPath,
		"Default/History", // vanished before Capture reached it
		"Default/Network/Cookies",
		"Local State",
	)

	_, err := captured.Lookup("Default/History")
	require.ErrorIs(t, err, fs.ErrNotExist)

	for _, spelling := range []string{"Default/Network/Cookies", "Default/./Network/Cookies"} {
		_, err = captured.Lookup(spelling)
		require.Error(t, err)
		require.NotErrorIs(t, err, fs.ErrNotExist, "a failed copy reads back as its own error")
	}

	_, err = captured.Lookup("Local State")
	require.NoError(t, err, "one file's failure does not stop the rest")
}

func TestCapture_StopsWhenCancelled(t *testing.T) {
	tempRoot := t.TempDir()
	for _, variable := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(variable, tempRoot)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Capture(ctx, userDataDir(t), []string{"Local State"})
	require.ErrorIs(t, err, context.Canceled)
	leftBehind, err := filepath.Glob(filepath.Join(tempRoot, "hbd-snapshot-*"))
	require.NoError(t, err)
	assert.Empty(t, leftBehind)
}

func TestCapture_StaysInsideTheUserDataDir(t *testing.T) {
	dirPath := filepath.Join(userDataDir(t), "Default")
	captured := capture(t, dirPath, "../Local State")

	_, err := captured.Lookup("../Local State")
	require.Error(t, err)
	copied, err := os.ReadDir(captured.Path)
	require.NoError(t, err)
	assert.Empty(t, copied)
	assert.NoFileExists(t, filepath.Join(filepath.Dir(captured.Path), "Local State"))
}

func TestLookup_FileNeverListedIsNotExist(t *testing.T) {
	_, err := capture(t, userDataDir(t)).Lookup("Default/Login Data")
	require.ErrorIs(t, err, fs.ErrNotExist)
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, data, 0o600))
}
