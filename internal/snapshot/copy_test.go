package snapshot

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCopyPath_SkipsEveryEntryEndingInLock(t *testing.T) {
	from := t.TempDir()
	for _, name := range []string{"LOCK", "db.lock", "Block", "LOCKED", "000003.log"} {
		writeFile(t, filepath.Join(from, name), []byte(name))
	}
	writeFile(t, filepath.Join(from, "unlock", "inner"), []byte("inner"))

	into := filepath.Join(t.TempDir(), "leveldb")
	require.NoError(t, copyPath(from, into, true, ""))

	for _, skipped := range []string{"LOCK", "db.lock", "Block"} {
		assert.NoFileExists(t, filepath.Join(into, skipped))
	}
	assert.NoDirExists(t, filepath.Join(into, "unlock"), "a directory whose name ends in lock is skipped whole")
	assert.FileExists(t, filepath.Join(into, "LOCKED"))
	assert.FileExists(t, filepath.Join(into, "000003.log"))
}

func TestCopyPath_IncludeGlobKeepsOnlyMatches(t *testing.T) {
	from := t.TempDir()
	writeFile(t, filepath.Join(from, "site.a", "ls", "data.sqlite"), []byte("ls"))
	writeFile(t, filepath.Join(from, "site.a", "idb", "big.sqlite"), []byte("idb"))
	writeFile(t, filepath.Join(from, "site.b", "ls", "data.sqlite"), []byte("ls"))

	into := filepath.Join(t.TempDir(), "default")
	require.NoError(t, copyPath(from, into, true, "*/ls/*"))

	assert.FileExists(t, filepath.Join(into, "site.a", "ls", "data.sqlite"))
	assert.FileExists(t, filepath.Join(into, "site.b", "ls", "data.sqlite"))
	assert.NoDirExists(t, filepath.Join(into, "site.a", "idb"), "IndexedDB is left out of the copy")
}

func TestCopyPath_MissingSourceFails(t *testing.T) {
	dir := t.TempDir()
	require.Error(t, copyPath(filepath.Join(dir, "missing"), filepath.Join(dir, "file"), false, ""))
	require.Error(t, copyPath(filepath.Join(dir, "missing"), filepath.Join(dir, "dir"), true, ""))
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

	into := filepath.Join(t.TempDir(), "History")
	require.NoError(t, copyPath(from, into, false, ""))

	got, err := os.ReadFile(into)
	require.NoError(t, err)
	assert.Equal(t, "history", string(got))
	assert.NoFileExists(t, into+"-wal")
	assert.NoFileExists(t, into+"-shm")
}

func TestCopyPath_SymlinkInADirectoryStaysALink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra privileges on Windows")
	}
	from := t.TempDir()
	writeFile(t, filepath.Join(from, "target"), []byte("target"))
	require.NoError(t, os.Symlink("target", filepath.Join(from, "link")))

	into := filepath.Join(t.TempDir(), "copy")
	require.NoError(t, copyPath(from, into, true, ""))

	got, err := os.Readlink(filepath.Join(into, "link"))
	require.NoError(t, err)
	assert.Equal(t, "target", got)
}

// TestCopyChildren_VanishedDirectoryCopiesAsEmpty copies a directory removed mid-copy as empty, not failing the tree.
func TestCopyChildren_VanishedDirectoryCopiesAsEmpty(t *testing.T) {
	into := filepath.Join(t.TempDir(), "Origins")
	require.NoError(t, copyChildren(filepath.Join(t.TempDir(), "gone"), into, "", ""))
	entries, err := os.ReadDir(into)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

// TestCopyRegular_VanishedFileIsSkipped covers a live LevelDB, which deletes files while its directory is copied.
func TestCopyRegular_VanishedFileIsSkipped(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, copyRegular(filepath.Join(dir, "000005.ldb"), filepath.Join(dir, "copy")))
	assert.NoFileExists(t, filepath.Join(dir, "copy"))
}

// TestCopyRegular_MissingTargetDirFails keeps the skip to the source side, so a failed copy never reads as captured.
func TestCopyRegular_MissingTargetDirFails(t *testing.T) {
	from := filepath.Join(t.TempDir(), "000005.ldb")
	writeFile(t, from, []byte("ldb"))
	require.Error(t, copyRegular(from, filepath.Join(t.TempDir(), "gone", "000005.ldb")))
}
