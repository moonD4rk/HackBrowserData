package chromium

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
)

func touch(t *testing.T, parts ...string) {
	t.Helper()
	path := filepath.Join(parts...)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte("{}"), 0o600))
}

func TestFindProfiles_Marked(t *testing.T) {
	dir := browser.UserDataDir{Browser: testBrowser("chrome"), Path: t.TempDir()}
	for _, name := range []string{"Default", "Profile 1", "System Profile", "Guest Profile", "Snapshot"} {
		touch(t, dir.Path, name, "Preferences")
		touch(t, dir.Path, name, "History")
	}
	touch(t, dir.Path, "Never Used", "Preferences")
	touch(t, dir.Path, "QQ", "Preferences_02")
	touch(t, dir.Path, "QQ", "History")
	touch(t, dir.Path, "Crashpad", "settings.dat")
	touch(t, dir.Path, "Local State")

	found, err := FindProfiles(dir)
	require.NoError(t, err)
	assert.Equal(t, []browser.Profile{
		{Name: "Default", RelativePath: "Default"},
		{Name: "Profile 1", RelativePath: "Profile 1"},
		{Name: "QQ", RelativePath: "QQ"},
	}, found.Profiles)
}

// TestFindProfiles_FlatLayoutIsOneProfile has a Network directory, whose Cookies would make it a profile of its own.
func TestFindProfiles_FlatLayoutIsOneProfile(t *testing.T) {
	dir := browser.UserDataDir{Browser: testBrowser("opera"), Path: filepath.Join(t.TempDir(), "Opera Stable")}
	touch(t, dir.Path, "Login Data")
	touch(t, dir.Path, "Network", "Cookies")

	found, err := FindProfiles(dir)
	require.NoError(t, err)
	assert.Equal(t, []browser.Profile{{Name: "Opera Stable"}}, found.Profiles)
}

func TestFindProfiles_CopiedTreeWithoutMarkers(t *testing.T) {
	dir := browser.UserDataDir{Browser: testBrowser("chrome"), Path: t.TempDir()}
	touch(t, dir.Path, "Default", "History")
	touch(t, dir.Path, "System Profile", "History")

	found, err := FindProfiles(dir)
	require.NoError(t, err)
	assert.Equal(t, []browser.Profile{{Name: "Default", RelativePath: "Default"}}, found.Profiles)
}

func TestFindProfiles_MissingDirIsNotExist(t *testing.T) {
	_, err := FindProfiles(browser.UserDataDir{Browser: testBrowser("chrome"), Path: filepath.Join(t.TempDir(), "missing")})
	require.ErrorIs(t, err, fs.ErrNotExist)
}

func TestFindUserDataDir_UserDataDirSelectsEveryProfile(t *testing.T) {
	userData := t.TempDir()
	touch(t, userData, "Default", "Preferences")
	touch(t, userData, "Default", "History")
	touch(t, userData, "Profile 1", "Preferences")
	touch(t, userData, "Profile 1", "History")

	dir, err := FindUserDataDir(testBrowser("chrome"), userData)
	require.NoError(t, err)
	assert.Equal(t, browser.UserDataDirID("chrome"), dir.ID)
	assert.Equal(t, userData, dir.Path)
	assert.Len(t, dir.Profiles, 2)
}

// TestFindUserDataDir_ProfileSelectsOnlyItself guards a fixed bug: a profile dir was taken for its user data dir.
func TestFindUserDataDir_ProfileSelectsOnlyItself(t *testing.T) {
	userData := t.TempDir()
	touch(t, userData, "Local State")
	touch(t, userData, "Default", "Preferences")
	touch(t, userData, "Default", "History")
	touch(t, userData, "Profile 1", "Preferences")
	touch(t, userData, "Profile 1", "History")

	dir, err := FindUserDataDir(testBrowser("chrome"), filepath.Join(userData, "Profile 1"))
	require.NoError(t, err)
	assert.Equal(t, browser.UserDataDir{
		ID: "chrome", Browser: testBrowser("chrome"), Path: userData,
		Profiles: []browser.Profile{{Name: "Profile 1", RelativePath: "Profile 1"}},
	}, dir)
}

// TestFindUserDataDir_FlatLayoutIsAUserDataDir tells it from a profile by the Local State beside Preferences.
func TestFindUserDataDir_FlatLayoutIsAUserDataDir(t *testing.T) {
	flat := t.TempDir()
	touch(t, flat, "Local State")
	touch(t, flat, "Preferences")
	touch(t, flat, "History")

	dir, err := FindUserDataDir(testBrowser("opera"), flat)
	require.NoError(t, err)
	assert.Equal(t, flat, dir.Path)
	assert.Equal(t, []browser.Profile{{Name: filepath.Base(flat)}}, dir.Profiles)
}
