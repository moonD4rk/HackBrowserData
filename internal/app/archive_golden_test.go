package app_test

import (
	"archive/zip"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/app"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/golden"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
)

const archiveLayoutBrowser = "chrome"

var archiveLayoutProfileFiles = []string{
	"Preferences",
	"Login Data",
	"Network/Cookies",
	"History",
	"Bookmarks",
	"Web Data",
	"Secure Preferences",
	"Local Storage/leveldb/000003.log",
	"Local Storage/leveldb/CURRENT",
	"Local Storage/leveldb/LOCK",
	"Local Storage/leveldb/MANIFEST-000001",
	"Session Storage/000004.log",
	"Session Storage/CURRENT",
	"Session Storage/LOCK",
	"Session Storage/MANIFEST-000001",
}

var archiveLayoutExtraFiles = []string{
	"Local State",
	"Default/Login Data For Account",
	"Default/AccountBookmarks",
	"Default/Network/Cookies-wal",
	"Default/Network/Cookies-shm",
	"Default/Network/Cookies-journal",
	"Default/Favicons",
	"System Profile/Preferences",
	"System Profile/History",
}

func archiveLayoutUserData(t *testing.T, root string) {
	t.Helper()
	files := append([]string{}, archiveLayoutExtraFiles...)
	for _, profile := range []string{"Default", "Profile 1"} {
		for _, relativePath := range archiveLayoutProfileFiles {
			files = append(files, profile+"/"+relativePath)
		}
	}
	for _, relativePath := range files {
		absolutePath := filepath.Join(root, filepath.FromSlash(relativePath))
		require.NoError(t, os.MkdirAll(filepath.Dir(absolutePath), 0o755))
		require.NoError(t, os.WriteFile(absolutePath, []byte(relativePath), 0o600))
	}
}

func archiveLayoutEntryNames(t *testing.T, zipPath string) []string {
	t.Helper()
	zipReader, err := zip.OpenReader(zipPath)
	require.NoError(t, err)
	defer zipReader.Close()
	names := make([]string, 0, len(zipReader.File))
	for _, zipFile := range zipReader.File {
		names = append(names, zipFile.Name)
	}
	return names
}

func TestArchiveGolden(t *testing.T) {
	home := t.TempDir()
	namedBrowser, ok := browser.Lookup(archiveLayoutBrowser)
	require.True(t, ok)
	archiveLayoutUserData(t, filepath.Join(home, filepath.FromSlash(namedBrowser.UserDataDirPaths()[0])))

	tests := []struct {
		name       string
		golden     string
		categories []category.Category
	}{
		{name: "all", golden: "archive-all.golden", categories: category.All()},
		{name: "cookie", golden: "archive-cookie.golden", categories: []category.Category{category.Cookie}},
	}
	for _, testCase := range tests {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "browser-data.zip")
			summary, err := app.Archive(context.Background(), app.ArchiveOptions{
				Search: app.SearchOptions{Browsers: []browser.Browser{namedBrowser}, HomeDir: home}, Categories: testCase.categories, ArchivePath: out,
			})
			require.NoError(t, err)
			assert.Empty(t, summary.DirFailures)
			assert.Empty(t, summary.Skipped)
			golden.Assert(t, testCase.golden, fmt.Sprintf("entries=%d\n", summary.EntryCount)+golden.ZipListing(t, out))

			prefix := archiveLayoutBrowser + "/"
			names := archiveLayoutEntryNames(t, out)
			for _, name := range names {
				assert.Truef(t, strings.HasPrefix(name, prefix), "entry %q lacks the %q prefix", name, prefix)
				assert.NotContains(t, name, `\`)
				assert.NotEqual(t, "LOCK", path.Base(name))
				assert.Falsef(t, strings.HasPrefix(name, prefix+"System Profile/"), "entry %q comes from a skipped profile", name)
			}
			assert.Contains(t, names, prefix+"Default/Network/Cookies")
			assert.Contains(t, names, prefix+"Default/Network/Cookies-wal")
			assert.NotContains(t, names, prefix+"Default/Favicons")
		})
	}
}

// TestArchive_ReportsWhatItCouldNotCopy: these were only logged, so an archive that lacked them passed for a whole one.
func TestArchive_ReportsWhatItCouldNotCopy(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("file permissions do not deny reads here")
	}
	home := t.TempDir()
	chrome, ok := browser.Lookup(archiveLayoutBrowser)
	require.True(t, ok)
	userDataDir := filepath.Join(home, filepath.FromSlash(chrome.UserDataDirPaths()[0]))
	archiveLayoutUserData(t, userDataDir)
	require.NoError(t, os.Chmod(filepath.Join(userDataDir, "Local State"), 0))
	require.NoError(t, os.Chmod(filepath.Join(userDataDir, "Profile 1", "History"), 0))

	out := filepath.Join(t.TempDir(), "browser-data.zip")
	summary, err := app.Archive(context.Background(), app.ArchiveOptions{
		Search: app.SearchOptions{Browsers: []browser.Browser{chrome}, HomeDir: home}, Categories: []category.Category{category.History}, ArchivePath: out,
	})
	require.NoError(t, err)
	assert.FileExists(t, out, "what could be read is still archived")
	require.Len(t, summary.DirFailures, 1, "Local State belongs to no category")
	assert.Equal(t, browser.UserDataDirID("chrome"), summary.DirFailures[0].DirID)
	require.ErrorIs(t, summary.DirFailures[0].Err, fs.ErrPermission)
	require.Len(t, summary.Skipped, 1)
	assert.Equal(t, "Profile 1", summary.Skipped[0].Profile.Name)
	assert.Equal(t, category.History, summary.Skipped[0].Category)
	require.ErrorIs(t, summary.Skipped[0].Err, fs.ErrPermission)
}

// TestArchive_NothingCopiedKeepsTheOldArchive: an empty archive would replace one that restore can still read.
func TestArchive_NothingCopiedKeepsTheOldArchive(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("file permissions do not deny reads here")
	}
	home := t.TempDir()
	chrome, ok := browser.Lookup(archiveLayoutBrowser)
	require.True(t, ok)
	userDataDir := filepath.Join(home, filepath.FromSlash(chrome.UserDataDirPaths()[0]))
	archiveLayoutUserData(t, userDataDir)
	require.NoError(t, filepath.WalkDir(userDataDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		return os.Chmod(path, 0)
	}))
	out := filepath.Join(t.TempDir(), "browser-data.zip")
	require.NoError(t, os.WriteFile(out, []byte("old archive"), 0o600))

	summary, err := app.Archive(context.Background(), app.ArchiveOptions{
		Search: app.SearchOptions{Browsers: []browser.Browser{chrome}, HomeDir: home}, Categories: category.All(), ArchivePath: out,
	})
	require.NoError(t, err)
	assert.Equal(t, 1, summary.DirCount)
	assert.Zero(t, summary.EntryCount)
	assert.NotEmpty(t, summary.Skipped)
	content, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Equal(t, "old archive", string(content))
	entries, err := os.ReadDir(filepath.Dir(out))
	require.NoError(t, err)
	assert.Len(t, entries, 1, "a temporary file stayed behind")
}
