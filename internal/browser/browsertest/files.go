package browsertest

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
)

// FindFiles returns the files an extraction of profile gets, read in place, because a test's fixtures need no copy.
func FindFiles(t *testing.T, dirPath string, profile browser.Profile, specs []browser.FileSpec) []browser.CopiedFile {
	t.Helper()
	found, err := browser.FindFiles(dirPath, profile, specs)
	require.NoError(t, err)
	files := make([]browser.CopiedFile, len(found))
	for i, file := range found {
		files[i] = browser.CopiedFile{FoundFile: file, Path: filepath.Join(dirPath, filepath.FromSlash(file.RelativePath))}
	}
	return files
}
