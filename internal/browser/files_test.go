package browser

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var defaultProfile = Profile{Name: "Default", RelativePath: "Default"}

func touch(t *testing.T, parts ...string) {
	t.Helper()
	path := filepath.Join(parts...)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, nil, 0o600))
}

// lock makes dir unsearchable until the test ends, so a Stat of anything under it fails with permission denied.
func lock(t *testing.T, dir string) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("mode bits do not restrict Stat here")
	}
	require.NoError(t, os.Chmod(dir, 0))
	t.Cleanup(func() { assert.NoError(t, os.Chmod(dir, 0o700)) })
}

func TestFindFiles_TakesTheFirstPathOnDisk(t *testing.T) {
	dirPath := t.TempDir()
	cookies := []FileSpec{{EncryptedPaths: []string{"Network/Cookies", "Cookies"}}}

	_, err := FindFiles(dirPath, defaultProfile, cookies)
	require.ErrorIs(t, err, fs.ErrNotExist)

	touch(t, dirPath, "Default", "Cookies")
	found, err := FindFiles(dirPath, defaultProfile, cookies)
	require.NoError(t, err)
	assert.Equal(t, []FoundFile{{SpecPath: "Cookies", RelativePath: "Default/Cookies", Encrypted: true}}, found)

	touch(t, dirPath, "Default", "Network", "Cookies")
	found, err = FindFiles(dirPath, defaultProfile, cookies)
	require.NoError(t, err)
	assert.Equal(t, []FoundFile{{SpecPath: "Network/Cookies", RelativePath: "Default/Network/Cookies", Encrypted: true}}, found,
		"a leftover legacy file never wins")
}

// TestFindFiles_EncryptedPathsComeLast: a profile that has both files is read without a key.
func TestFindFiles_EncryptedPathsComeLast(t *testing.T) {
	dirPath := t.TempDir()
	bookmarks := []FileSpec{{Paths: []string{"Bookmarks"}, EncryptedPaths: []string{"EncryptedBookmarks2"}}}

	touch(t, dirPath, "Default", "EncryptedBookmarks2")
	found, err := FindFiles(dirPath, defaultProfile, bookmarks)
	require.NoError(t, err)
	assert.Equal(t, []FoundFile{{SpecPath: "EncryptedBookmarks2", RelativePath: "Default/EncryptedBookmarks2", Encrypted: true}}, found)

	touch(t, dirPath, "Default", "Bookmarks")
	found, err = FindFiles(dirPath, defaultProfile, bookmarks)
	require.NoError(t, err)
	assert.Equal(t, []FoundFile{{SpecPath: "Bookmarks", RelativePath: "Default/Bookmarks"}}, found)
}

func TestFindFiles_OptionalAndRequired(t *testing.T) {
	dirPath := t.TempDir()
	files := []FileSpec{{Paths: []string{"logins.json"}}, {Paths: []string{"key4.db"}, Optional: true}}
	logins := FoundFile{SpecPath: "logins.json", RelativePath: "Default/logins.json"}
	keyStore := FoundFile{SpecPath: "key4.db", RelativePath: "Default/key4.db"}

	touch(t, dirPath, "Default", "key4.db")
	_, err := FindFiles(dirPath, defaultProfile, files)
	require.ErrorIs(t, err, fs.ErrNotExist, "a required file is missing")

	touch(t, dirPath, "Default", "logins.json")
	found, err := FindFiles(dirPath, defaultProfile, files)
	require.NoError(t, err)
	assert.Equal(t, []FoundFile{logins, keyStore}, found, "in the order they are declared")

	require.NoError(t, os.Remove(filepath.Join(dirPath, "Default", "key4.db")))
	found, err = FindFiles(dirPath, defaultProfile, files)
	require.NoError(t, err)
	assert.Equal(t, []FoundFile{logins}, found)

	found, err = FindFiles(dirPath, defaultProfile, nil)
	require.NoError(t, err, "what reads no file is never missing one")
	assert.Empty(t, found)
}

// TestFindFiles_RelativeToTheUserDataDir also covers a user data dir that is itself the profile.
func TestFindFiles_RelativeToTheUserDataDir(t *testing.T) {
	dirPath := t.TempDir()
	touch(t, dirPath, "Local State")
	touch(t, dirPath, "History")
	touch(t, dirPath, "Default", "History")
	files := []FileSpec{{Paths: []string{"Local State"}, FromUserDataDir: true}, {Paths: []string{"History"}}}
	for want, profile := range map[string]Profile{"Default/History": defaultProfile, "History": {Name: "Opera Stable"}} {
		found, err := FindFiles(dirPath, profile, files)
		require.NoError(t, err)
		require.Len(t, found, 2)
		assert.Equal(t, []string{"Local State", want}, []string{found[0].RelativePath, found[1].RelativePath})
	}
}

// TestFindFiles_Unreadable keeps a file that cannot be checked from passing for one that is not there.
func TestFindFiles_Unreadable(t *testing.T) {
	dirPath := t.TempDir()
	touch(t, dirPath, "Default", "History")
	lock(t, filepath.Join(dirPath, "Default"))

	_, err := FindFiles(dirPath, defaultProfile, []FileSpec{{Paths: []string{"History"}}})
	require.ErrorIs(t, err, fs.ErrPermission)

	found, err := FindFiles(dirPath, defaultProfile, []FileSpec{{Paths: []string{"History"}, Optional: true}})
	require.NoError(t, err)
	assert.Equal(t, []FoundFile{{SpecPath: "History", RelativePath: "Default/History"}}, found, "copying it reports why, and the others are still read")
}

// TestFindFiles_EachDirectoryOfAWildcard also leaves out what lies beside the files, which can be gigabytes.
func TestFindFiles_EachDirectoryOfAWildcard(t *testing.T) {
	dirPath := t.TempDir()
	for _, site := range []string{"https+++a.test", "https+++b*.test"} {
		if site == "https+++b*.test" && runtime.GOOS == "windows" {
			site = "https+++b.test"
		}
		touch(t, dirPath, "Default", "storage", site, "frame", "data.sqlite")
		touch(t, dirPath, "Default", "storage", site, "frame", "idb", "1.sqlite")
	}
	touch(t, dirPath, "Default", "storage", "https+++c.test", "frame", "idb", "1.sqlite")
	touch(t, dirPath, "Default", "storage", "salt")
	storage := FileSpec{Paths: []string{"storage/*/*/data.sqlite"}, Optional: true}

	files, err := FindFiles(dirPath, defaultProfile, []FileSpec{storage})
	require.NoError(t, err)
	require.Len(t, files, 2)
	assert.Equal(t, FoundFile{SpecPath: "storage/*/*/data.sqlite", RelativePath: "Default/storage/https+++a.test/frame/data.sqlite"}, files[0])
	for _, file := range files {
		assert.FileExists(t, filepath.Join(dirPath, filepath.FromSlash(file.RelativePath)))
	}

	lock(t, filepath.Join(dirPath, "Default", "storage"))
	_, err = FindFiles(dirPath, defaultProfile, []FileSpec{storage})
	require.ErrorIs(t, err, fs.ErrPermission)
}

// TestListDirs_FollowsLinks guards a fixed bug: a profile moved to another disk, which leaves a link, was not found.
func TestListDirs_FollowsLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra privileges on Windows")
	}
	dirPath, elsewhere := t.TempDir(), t.TempDir()
	touch(t, dirPath, "Default", "History")
	touch(t, dirPath, "Local State")
	require.NoError(t, os.Symlink(elsewhere, filepath.Join(dirPath, "Profile 1")))
	require.NoError(t, os.Symlink("host-1234", filepath.Join(dirPath, "SingletonLock")))
	require.NoError(t, os.Symlink("Local State", filepath.Join(dirPath, "link to a file")))

	names, err := ListDirs(dirPath)
	require.NoError(t, err)
	assert.Equal(t, []string{"Default", "Profile 1"}, names)
}
