package atomicfile

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCommit_ReplacesAnExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys.json")
	writeFile(t, path, "stale")

	commit(t, path, "fresh")
	assert.Equal(t, "fresh", readFile(t, path))
	assert.Equal(t, []string{"keys.json"}, filesIn(t, filepath.Dir(path)))
}

func TestClose_WithoutCommitKeepsAnExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys.json")
	writeFile(t, path, "precious")

	file, err := Create(path)
	require.NoError(t, err)
	_, err = io.WriteString(file, "half")
	require.NoError(t, err)
	require.NoError(t, file.Close())
	assert.Equal(t, "precious", readFile(t, path))
	assert.Equal(t, []string{"keys.json"}, filesIn(t, filepath.Dir(path)), "no temp file may survive a failed write")
}

// TestCommit_IsOwnerOnly keeps a written file as private as the browser files and records it holds.
func TestCommit_IsOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no mode bits to check")
	}
	path := filepath.Join(t.TempDir(), "out.zip")
	commit(t, path, "")
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestCreate_LeavesAPlantedTempFileAlone(t *testing.T) {
	out := t.TempDir()
	path := filepath.Join(out, "out.zip")
	writeFile(t, path+".tmp", "planted")
	require.NoError(t, os.Chmod(path+".tmp", 0o644))

	commit(t, path, "")
	assert.Equal(t, "planted", readFile(t, path+".tmp"))
	assert.Equal(t, []string{"out.zip", "out.zip.tmp"}, filesIn(t, out))
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "a planted 0644 file must not set the file's mode")
	}
}

func TestCreate_DoesNotFollowAPlantedSymlink(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.zip")
	victim := filepath.Join(t.TempDir(), "victim")
	writeFile(t, victim, "precious")
	if err := os.Symlink(victim, path+".tmp"); err != nil {
		t.Skipf("cannot create a symlink here: %v", err)
	}

	commit(t, path, "")
	assert.Equal(t, "precious", readFile(t, victim))
	info, err := os.Lstat(path)
	require.NoError(t, err)
	assert.True(t, info.Mode().IsRegular(), "the written file must be a file, not the planted symlink")
}

func TestClose_CleansUpAfterAFailedCommit(t *testing.T) {
	out := t.TempDir()
	path := filepath.Join(out, "out.zip")
	require.NoError(t, os.Mkdir(path, 0o700))

	file, err := Create(path)
	require.NoError(t, err)
	require.Error(t, file.Commit(), "a directory is in the way of the rename")
	require.NoError(t, file.Close())
	assert.Equal(t, []string{"out.zip"}, filesIn(t, out), "no temp file may survive a failed rename")
}

// commit ends with the Close that every caller defers, which must leave a committed file alone.
func commit(t *testing.T, path, content string) {
	t.Helper()
	file, err := Create(path)
	require.NoError(t, err)
	_, err = io.WriteString(file, content)
	require.NoError(t, err)
	require.NoError(t, file.Commit())
	require.NoError(t, file.Close())
}

func filesIn(t *testing.T, dir string) []string {
	t.Helper()
	dirEntries, err := os.ReadDir(dir)
	require.NoError(t, err)
	names := make([]string, 0, len(dirEntries))
	for _, entry := range dirEntries {
		names = append(names, entry.Name())
	}
	return names
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(data), 0o600))
}
