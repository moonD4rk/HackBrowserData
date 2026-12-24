package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/category"
)

func TestCheckOutputFile(t *testing.T) {
	directory := t.TempDir()
	file := filepath.Join(directory, "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	require.NoError(t, checkOutputFile(filepath.Join(directory, "keys.json")))
	require.NoError(t, checkOutputFile(file), "an existing file is replaced")
	for name, path := range map[string]string{
		"missing directory":   filepath.Join(directory, "missing", "keys.json"),
		"directory is a file": filepath.Join(file, "keys.json"),
		"path is a directory": directory,
	} {
		assert.Error(t, checkOutputFile(path), name)
	}
}

func TestCheckOutputDir(t *testing.T) {
	directory := t.TempDir()
	file := filepath.Join(directory, "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	require.NoError(t, checkOutputDir(filepath.Join(directory, "a", "b")))
	assert.NoDirExists(t, filepath.Join(directory, "a"), "checking creates nothing")
	require.Error(t, checkOutputDir(file))
	require.Error(t, checkOutputDir(filepath.Join(file, "results")))
}

func TestCheckOutputDir_RejectsADirThatCannotBeCreated(t *testing.T) {
	directory := t.TempDir()
	lockWrites(t, directory)
	require.Error(t, checkOutputDir(filepath.Join(directory, "results")))
}

// TestDump_BadPathsAskForNoPassword: a run that cannot start costs no prompt.
func TestDump_BadPathsAskForNoPassword(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	home := t.TempDir()
	writeUserDataDir(t, home, "chrome")
	for name, options := range map[string]DumpOptions{
		"output dir":   {Search: SearchOptions{HomeDir: home}, Output: OutputOptions{Dir: file}},
		"profile path": {Search: SearchOptions{ProfilePath: file}, Output: OutputOptions{Dir: t.TempDir()}},
	} {
		options.Search.Browsers = []browser.Browser{lookup(t, "chrome")}
		options.Categories = category.All()
		options.KeychainPasswordFunc = func(context.Context) (string, error) {
			t.Error("a password was read")
			return "", nil
		}
		_, err := Dump(context.Background(), options)
		require.Error(t, err, name)
	}
}
