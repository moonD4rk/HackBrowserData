package browser

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testBrowser(userDataDirPaths ...string) Browser {
	return Browser{
		Name: "arc", Base: Chromium, Darwin: Darwin{UserDataDirPaths: userDataDirPaths},
		Linux: Linux{UserDataDirPaths: userDataDirPaths}, Windows: Windows{UserDataDirPaths: userDataDirPaths},
	}
}

func findUserDataDirs(t *testing.T, homeDir string, userDataDirPaths ...string) map[UserDataDirID]string {
	t.Helper()
	dirs, err := testBrowser(userDataDirPaths...).FindUserDataDirs(homeDir)
	require.NoError(t, err)
	found := make(map[UserDataDirID]string)
	for _, dir := range dirs {
		relativePath, err := filepath.Rel(homeDir, dir.Path)
		require.NoError(t, err)
		found[dir.ID] = filepath.ToSlash(relativePath)
		assert.Equal(t, "arc", dir.Browser.Name, "only the directory is numbered")
	}
	return found
}

// TestFindUserDataDirs_NumbersThoseThatExist names a lone Flatpak install as a lone deb one is.
func TestFindUserDataDirs_NumbersThoseThatExist(t *testing.T) {
	homeDir := t.TempDir()
	assert.Empty(t, findUserDataDirs(t, homeDir, "deb", "snap", "flatpak"))

	touch(t, homeDir, "flatpak", "Local State")
	assert.Equal(t, map[UserDataDirID]string{"arc": "flatpak"}, findUserDataDirs(t, homeDir, "deb", "snap", "flatpak"))

	touch(t, homeDir, "snap", "Local State")
	assert.Equal(t, map[UserDataDirID]string{"arc": "snap", "arc-2": "flatpak"}, findUserDataDirs(t, homeDir, "deb", "snap", "flatpak"))
}

func TestFindUserDataDirs_EveryPackageOfAWildcard(t *testing.T) {
	homeDir := t.TempDir()
	touch(t, homeDir, "Packages", "Arc_b", "User Data", "Local State")
	touch(t, homeDir, "Packages", "Arc_a", "User Data", "Local State")
	touch(t, homeDir, "Packages", "Arc_c", "Settings", "settings.dat")
	touch(t, homeDir, "Packages", "Other_a", "User Data", "Local State")
	assert.Equal(t, map[UserDataDirID]string{"arc": "Packages/Arc_a/User Data", "arc-2": "Packages/Arc_b/User Data"},
		findUserDataDirs(t, homeDir, "Packages/Arc_*/User Data"))
}

// TestFindUserDataDirs_HomeIsNoPattern guards a fixed bug: a [ in the home directory's name hid every Chromium browser.
func TestFindUserDataDirs_HomeIsNoPattern(t *testing.T) {
	homeDir := filepath.Join(t.TempDir(), "user[1]")
	touch(t, homeDir, "Chrome", "Local State")
	assert.Equal(t, map[UserDataDirID]string{"arc": "Chrome"}, findUserDataDirs(t, homeDir, "Chrome"))
}

// TestFindUserDataDirs_UnreadableIsNotMissing: a dir below one that cannot be searched counts, so it keeps its number.
func TestFindUserDataDirs_UnreadableIsNotMissing(t *testing.T) {
	homeDir := t.TempDir()
	touch(t, homeDir, "deb", "data", "Local State")
	touch(t, homeDir, "flatpak", "data", "Local State")
	lock(t, filepath.Join(homeDir, "deb"))
	assert.Equal(t, map[UserDataDirID]string{"arc": "deb/data", "arc-2": "flatpak/data"}, findUserDataDirs(t, homeDir, "deb/data", "flatpak/data"))
}
