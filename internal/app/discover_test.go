package app

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
)

func writeUserDataDir(t *testing.T, home, browserName string) string {
	t.Helper()
	namedBrowser := lookup(t, browserName)
	require.NotEmpty(t, namedBrowser.UserDataDirPaths(), browserName)
	path := filepath.Join(home, filepath.FromSlash(namedBrowser.UserDataDirPaths()[0]))
	touch(t, path, "Default", "Preferences")
	touch(t, path, "Default", "History")
	return path
}

func userDataDirIDs(discovery Discovery) []browser.UserDataDirID {
	var ids []browser.UserDataDirID
	for _, dir := range discovery.Dirs {
		ids = append(ids, dir.ID)
	}
	return ids
}

func TestDiscover(t *testing.T) {
	home := t.TempDir()
	writeUserDataDir(t, home, "edge")
	writeUserDataDir(t, home, "chrome")

	discovery, err := discover(context.Background(), SearchOptions{Browsers: browser.Supported(), HomeDir: home})
	require.NoError(t, err)
	assert.Equal(t, []browser.UserDataDirID{"chrome", "edge"}, userDataDirIDs(discovery), "table order, which is output order")
	assert.Empty(t, discovery.DirFailures)

	discovery, err = discover(context.Background(), SearchOptions{Browsers: []browser.Browser{lookup(t, "edge")}, HomeDir: home})
	require.NoError(t, err)
	assert.Equal(t, []browser.UserDataDirID{"edge"}, userDataDirIDs(discovery))
}

func TestDiscover_ProfilePath(t *testing.T) {
	home := t.TempDir()
	writeUserDataDir(t, home, "chrome")
	custom := t.TempDir()
	touch(t, custom, "Default", "Preferences")
	touch(t, custom, "Default", "History")

	discovery, err := discover(context.Background(), SearchOptions{Browsers: []browser.Browser{lookup(t, "chrome")}, HomeDir: home, ProfilePath: custom})
	require.NoError(t, err)
	require.Len(t, discovery.Dirs, 1)
	assert.Equal(t, custom, discovery.Dirs[0].Path)
}

func TestDiscover_ProfilePathMustBeADirectory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	for _, profilePath := range []string{file, file + "-missing"} {
		_, err := discover(context.Background(), SearchOptions{Browsers: []browser.Browser{lookup(t, "chrome")}, ProfilePath: profilePath})
		assert.Error(t, err, profilePath)
	}
}

// TestCheckDir_SaysWhatIsWrong guards a fixed bug: restore called a file, or a dir without permission, missing.
func TestCheckDir_SaysWhatIsWrong(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	require.NoError(t, checkDir(dir))
	require.EqualError(t, checkDir(file), file+" is not a directory")
	require.EqualError(t, checkDir(file+"-missing"), file+"-missing does not exist")

	lock(t, dir)
	require.ErrorIs(t, checkDir(filepath.Join(dir, "inside")), fs.ErrPermission)
}

func TestDiscovery_ReportsProfilesItCouldNotRead(t *testing.T) {
	unreadable := errors.New("SafariTabs.db: permission denied")
	dir := browser.UserDataDir{ID: "safari", Profiles: []browser.Profile{{Name: "default"}}, ProfilesErr: unreadable}
	var discovery Discovery
	discovery.add(dir)
	assert.Equal(t, Discovery{Dirs: []browser.UserDataDir{dir}, DirFailures: []DirFailure{{DirID: "safari", Err: unreadable}}}, discovery)
}

// TestDiscover_KeepsOnlyProfilesWithData drops a never-used profile, which holds only its Preferences marker.
func TestDiscover_KeepsOnlyProfilesWithData(t *testing.T) {
	home := t.TempDir()
	chrome := writeUserDataDir(t, home, "chrome")
	touch(t, chrome, "Profile 1", "Preferences")
	edge := writeUserDataDir(t, home, "edge")
	require.NoError(t, os.Remove(filepath.Join(edge, "Default", "History")))

	discovery, err := discover(context.Background(), SearchOptions{Browsers: browser.Supported(), HomeDir: home})
	require.NoError(t, err)
	assert.Equal(t, []browser.UserDataDirID{"chrome"}, userDataDirIDs(discovery))
	assert.Equal(t, []browser.Profile{{Name: "Default", RelativePath: "Default"}}, discovery.Dirs[0].Profiles)
}

// TestDiscover_EveryDirIsReportedUnderItsOwnID guards a fixed bug: an unreadable second install went by the first's ID.
func TestDiscover_EveryDirIsReportedUnderItsOwnID(t *testing.T) {
	home := t.TempDir()
	chrome := lookup(t, "chrome")
	paths := []string{"deb", "flatpak"}
	chrome.Darwin.UserDataDirPaths, chrome.Linux.UserDataDirPaths, chrome.Windows.UserDataDirPaths = paths, paths, paths
	touch(t, home, "deb", "Default", "History")
	touch(t, home, "flatpak", "Default", "History")
	lock(t, filepath.Join(home, "flatpak"))

	discovery, err := discover(context.Background(), SearchOptions{Browsers: []browser.Browser{chrome}, HomeDir: home})
	require.NoError(t, err)
	assert.Equal(t, []browser.UserDataDirID{"chrome"}, userDataDirIDs(discovery))
	require.Len(t, discovery.DirFailures, 1)
	assert.Equal(t, browser.UserDataDirID("chrome-2"), discovery.DirFailures[0].DirID)
	require.ErrorIs(t, discovery.DirFailures[0].Err, fs.ErrPermission)
}

// TestDiscover_UnreadableProfileIsKept leaves the failure to the plan, which reports it for each category.
func TestDiscover_UnreadableProfileIsKept(t *testing.T) {
	for _, testCase := range []struct{ browserName, profile string }{
		{browserName: "chrome", profile: "Default"},
		{browserName: "firefox", profile: "abcd1234.default-release"},
	} {
		t.Run(testCase.browserName, func(t *testing.T) {
			home := t.TempDir()
			namedBrowser := lookup(t, testCase.browserName)
			profilePath := filepath.Join(home, filepath.FromSlash(namedBrowser.UserDataDirPaths()[0]), testCase.profile)
			require.NoError(t, os.MkdirAll(profilePath, 0o700))
			lock(t, profilePath)

			discovery, err := discover(context.Background(), SearchOptions{Browsers: []browser.Browser{namedBrowser}, HomeDir: home})
			require.NoError(t, err)
			require.Len(t, discovery.Dirs, 1)
			assert.Equal(t, []browser.Profile{{Name: testCase.profile, RelativePath: testCase.profile}}, discovery.Dirs[0].Profiles)
		})
	}
}

// TestDiscover_FirefoxProfiles: a profile's directory has a random name, so only its files tell it from the others.
func TestDiscover_FirefoxProfiles(t *testing.T) {
	home := t.TempDir()
	firefoxBrowser := lookup(t, "firefox")
	userData := filepath.Join(home, filepath.FromSlash(firefoxBrowser.UserDataDirPaths()[0]))
	touch(t, userData, "abcd1234.default-release", "places.sqlite")
	touch(t, userData, "l0calst0.old", "webappsstore.sqlite")
	touch(t, userData, "r1g1ns00.copy", "storage", "default", "https+++a.test", "ls", "data.sqlite")
	touch(t, userData, "wxyz5678.work", "logins.json")
	touch(t, userData, "k3y0nly0.default", "key4.db")
	touch(t, userData, "Crash Reports", "InstallTime20240101000000")

	discovery, err := discover(context.Background(), SearchOptions{Browsers: []browser.Browser{firefoxBrowser}, HomeDir: home})
	require.NoError(t, err)
	require.Len(t, discovery.Dirs, 1)
	assert.Equal(t, []string{"abcd1234.default-release", "l0calst0.old", "r1g1ns00.copy", "wxyz5678.work"}, profileNames(discovery.Dirs[0]))

	fromPath, err := discover(context.Background(), SearchOptions{Browsers: []browser.Browser{firefoxBrowser}, ProfilePath: userData})
	require.NoError(t, err)
	assert.Equal(t, discovery, fromPath, "-p names the dir that holds all profiles")

	discovery, err = discover(context.Background(), SearchOptions{Browsers: []browser.Browser{firefoxBrowser}, ProfilePath: filepath.Join(userData, "k3y0nly0.default")})
	require.NoError(t, err)
	assert.Empty(t, discovery.Dirs, "-p names a profile without data")
}

// TestDiscover_LinkedProfile guards a fixed bug: a profile moved to another disk, which leaves a link, was not found.
func TestDiscover_LinkedProfile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra privileges on Windows")
	}
	for browserName, dataFile := range map[string]string{"chrome": "History", "firefox": "places.sqlite"} {
		t.Run(browserName, func(t *testing.T) {
			home, moved := t.TempDir(), t.TempDir()
			touch(t, moved, "Preferences")
			touch(t, moved, dataFile)
			namedBrowser := lookup(t, browserName)
			userData := filepath.Join(home, filepath.FromSlash(namedBrowser.UserDataDirPaths()[0]))
			require.NoError(t, os.MkdirAll(userData, 0o700))
			require.NoError(t, os.Symlink(moved, filepath.Join(userData, "Profile 1")))

			discovery, err := discover(context.Background(), SearchOptions{Browsers: []browser.Browser{namedBrowser}, HomeDir: home})
			require.NoError(t, err)
			require.Len(t, discovery.Dirs, 1)
			assert.Equal(t, []string{"Profile 1"}, profileNames(discovery.Dirs[0]))
		})
	}
}
