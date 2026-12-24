package firefox

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
)

func testBrowser(userDataDirs ...string) browser.Browser {
	platform := browser.Platform{UserDataDirPaths: userDataDirs}
	return browser.Browser{Name: "firefox", DisplayName: "Firefox", Base: browser.Firefox, Darwin: platform, Linux: platform, Windows: platform}
}

func touch(t *testing.T, parts ...string) {
	t.Helper()
	path := filepath.Join(parts...)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte("{}"), 0o600))
}

func TestDiscover_ProfilesAreDirsWithDataFiles(t *testing.T) {
	home := t.TempDir()
	touch(t, home, "Profiles", "abcd1234.default-release", "places.sqlite")
	touch(t, home, "Profiles", "l0calst0.old", "webappsstore.sqlite")
	touch(t, home, "Profiles", "r1g1ns00.copy", "storage", "default", "https+++a.test", "ls", "data.sqlite")
	touch(t, home, "Profiles", "wxyz5678.work", "logins.json")
	touch(t, home, "Profiles", "k3y0nly0.default", "key4.db")
	touch(t, home, "Profiles", "Crash Reports", "InstallTime20240101000000")
	touch(t, home, "Profiles", "profiles.ini")

	dirs, err := Discover(testBrowser("Profiles"), browser.DiscoverOptions{HomeDir: home})
	require.NoError(t, err)
	require.Len(t, dirs, 1)
	assert.Equal(t, browser.UserDataDirID("firefox"), dirs[0].ID)
	assert.Equal(t, filepath.Join(home, "Profiles"), dirs[0].Path)
	assert.Equal(t, []browser.Profile{
		{Name: "abcd1234.default-release", RelativePath: "abcd1234.default-release"},
		{Name: "l0calst0.old", RelativePath: "l0calst0.old"},
		{Name: "r1g1ns00.copy", RelativePath: "r1g1ns00.copy"},
		{Name: "wxyz5678.work", RelativePath: "wxyz5678.work"},
	}, dirs[0].Profiles)
}

// TestDiscover_NumbersOnlyTheDirsThatExist keeps a lone snap or Flatpak install named firefox, as a lone classic one is.
func TestDiscover_NumbersOnlyTheDirsThatExist(t *testing.T) {
	home := t.TempDir()
	touch(t, home, "snap", "Profiles", "abcd1234.default", "places.sqlite")
	touch(t, home, "flatpak", "Profiles", "wxyz5678.default-release", "places.sqlite")

	dirs, err := Discover(testBrowser("classic/Profiles", "snap/Profiles", "flatpak/Profiles"), browser.DiscoverOptions{HomeDir: home})
	require.NoError(t, err)
	require.Len(t, dirs, 2)
	assert.Equal(t, browser.UserDataDirID("firefox"), dirs[0].ID)
	assert.Equal(t, filepath.Join(home, "snap", "Profiles"), dirs[0].Path)
	assert.Equal(t, browser.UserDataDirID("firefox-2"), dirs[1].ID)
	assert.Equal(t, filepath.Join(home, "flatpak", "Profiles"), dirs[1].Path)
}

func TestDiscover_MissingUserDataDirYieldsNothing(t *testing.T) {
	dirs, err := Discover(testBrowser("Profiles"), browser.DiscoverOptions{HomeDir: t.TempDir()})
	require.NoError(t, err)
	assert.Empty(t, dirs)
}

// TestDiscover_UnreadableUserDataDirIsAnError keeps an unreadable dir from looking like a browser not installed.
func TestDiscover_UnreadableUserDataDirIsAnError(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions do not deny reads here")
	}
	home := t.TempDir()
	touch(t, home, "Profiles", "abcd1234.default-release", "places.sqlite")
	profiles := filepath.Join(home, "Profiles")
	require.NoError(t, os.Chmod(profiles, 0o000))
	defer func() { require.NoError(t, os.Chmod(profiles, 0o700)) }()

	dirs, err := Discover(testBrowser("Profiles"), browser.DiscoverOptions{HomeDir: home})
	require.Error(t, err)
	assert.Empty(t, dirs)
}

// TestDiscover_UnreadableProfileIsKept leaves the failure to the extraction, which reports it; dropping it hid it.
func TestDiscover_UnreadableProfileIsKept(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions do not deny reads here")
	}
	home := t.TempDir()
	touch(t, home, "Profiles", "abcd1234.default-release", "places.sqlite")
	unreadable := filepath.Join(home, "Profiles", "abcd1234.default-release")
	require.NoError(t, os.Chmod(unreadable, 0o000))
	defer func() { require.NoError(t, os.Chmod(unreadable, 0o700)) }()

	dirs, err := Discover(testBrowser("Profiles"), browser.DiscoverOptions{HomeDir: home})
	require.NoError(t, err)
	require.Len(t, dirs, 1)
	assert.Equal(t, []browser.Profile{{Name: "abcd1234.default-release", RelativePath: "abcd1234.default-release"}}, dirs[0].Profiles)
}

// TestDiscover_ProfilePathSelectsOnlyThatProfile guards a fixed bug: -p exported every profile beside its own.
func TestDiscover_ProfilePathSelectsOnlyThatProfile(t *testing.T) {
	custom := t.TempDir()
	touch(t, custom, "abcd1234.default-release", "places.sqlite")
	touch(t, custom, "wxyz5678.work", "places.sqlite")

	options := browser.DiscoverOptions{HomeDir: t.TempDir(), ProfilePath: filepath.Join(custom, "abcd1234.default-release")}
	dirs, err := Discover(testBrowser("Profiles"), options)
	require.NoError(t, err)
	require.Len(t, dirs, 1)
	assert.Equal(t, custom, dirs[0].Path)
	assert.Equal(t, []browser.Profile{{Name: "abcd1234.default-release", RelativePath: "abcd1234.default-release"}}, dirs[0].Profiles)
}

func TestDiscover_ProfilePathWithoutDataFindsNothing(t *testing.T) {
	custom := t.TempDir()
	touch(t, custom, "abcd1234.default-release", "key4.db")

	options := browser.DiscoverOptions{HomeDir: t.TempDir(), ProfilePath: filepath.Join(custom, "abcd1234.default-release")}
	dirs, err := Discover(testBrowser("Profiles"), options)
	require.NoError(t, err)
	assert.Empty(t, dirs)
}
