package snapshot

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCopyPath_LevelDBWithoutItsLock(t *testing.T) {
	from := t.TempDir()
	for _, name := range []string{"LOCK", "CURRENT", "000003.log"} {
		writeFile(t, filepath.Join(from, name), []byte(name))
	}
	writeFile(t, filepath.Join(from, "lost", "000001.ldb"), []byte("moved here by a repair"))

	into := filepath.Join(t.TempDir(), "leveldb")
	require.NoError(t, copyPath(from, into))
	assert.Equal(t, map[string]string{"CURRENT": "CURRENT", "000003.log": "000003.log"}, readFiles(t, into))
}

func TestCopyPath_MissingSourceFails(t *testing.T) {
	dir := t.TempDir()
	require.Error(t, copyPath(filepath.Join(dir, "missing"), filepath.Join(dir, "file")))
}

// TestCopyFile_FailedReadLeavesNoPartialFile matters to archive, which zips every file left in the snapshot.
func TestCopyFile_FailedReadLeavesNoPartialFile(t *testing.T) {
	unreadable := t.TempDir() // opening a directory succeeds; reading it as a file fails
	into := filepath.Join(t.TempDir(), "History")
	require.Error(t, copyFile(unreadable, into))
	assert.NoFileExists(t, into)
}

func TestCopyPath_FileWithoutSidecarsCopiesOnlyTheFile(t *testing.T) {
	from := filepath.Join(t.TempDir(), "History")
	writeFile(t, from, []byte("history"))
	writeFile(t, from+"-journal", nil) // as SQLite leaves it between two writes

	into := t.TempDir()
	require.NoError(t, copyPath(from, filepath.Join(into, "History")))

	got, err := os.ReadFile(filepath.Join(into, "History"))
	require.NoError(t, err)
	assert.Equal(t, "history", string(got))
	copied, err := os.ReadDir(into)
	require.NoError(t, err)
	assert.Len(t, copied, 1)
}

// TestCopyPath_LinksInALevelDB copies what a link leads to, as a copied link would hand out the live file.
func TestCopyPath_LinksInALevelDB(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra privileges on Windows")
	}
	moved := t.TempDir()
	writeFile(t, filepath.Join(moved, "000005.ldb"), []byte("ldb"))
	require.NoError(t, os.Symlink("000005.ldb", filepath.Join(moved, "000006.ldb")))
	from := filepath.Join(t.TempDir(), "leveldb")
	require.NoError(t, os.Symlink(moved, from))

	into := filepath.Join(t.TempDir(), "copy")
	require.NoError(t, copyPath(from, into))
	assert.Equal(t, map[string]string{"000005.ldb": "ldb", "000006.ldb": "ldb"}, readFiles(t, into))
	for _, copied := range []string{into, filepath.Join(into, "000006.ldb")} {
		info, err := os.Lstat(copied)
		require.NoError(t, err)
		assert.Zerof(t, info.Mode()&os.ModeSymlink, "%s is a link", copied)
	}
}

// TestCopyPath_FileGoneFromALevelDB tells a file that vanished once it was listed, for which a dangling link stands in,
// from a copy that could not be written. Both fail with fs.ErrNotExist, but the second one loses data.
func TestCopyPath_FileGoneFromALevelDB(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra privileges on Windows")
	}
	from, into := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(from, "000005.ldb"), []byte("ldb"))
	missing := filepath.Join(t.TempDir(), "gone", "file")
	require.NoError(t, os.Symlink(missing, filepath.Join(from, "000004.ldb")))
	require.NoError(t, copyPath(from, into))
	assert.Equal(t, map[string]string{"000005.ldb": "ldb"}, readFiles(t, into))

	require.NoError(t, os.Remove(filepath.Join(into, "000005.ldb")))
	require.NoError(t, os.Symlink(missing, filepath.Join(into, "000005.ldb")))
	require.ErrorIs(t, copyPath(from, into), fs.ErrNotExist)
}

func readFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	files := make(map[string]string)
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		require.NoError(t, err)
		files[entry.Name()] = string(data)
	}
	return files
}
