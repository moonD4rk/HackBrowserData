package safari

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/browsertest"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/keychain"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

func filePaths(dir browser.UserDataDir, profile browser.Profile) map[category.Category][]string {
	got := make(map[category.Category][]string)
	for dataCategory, files := range FileSpecs(dir, profile) {
		for _, file := range files {
			for _, path := range file.Paths {
				if !file.FromUserDataDir {
					path = profile.RelativePath + "/" + path
				}
				got[dataCategory] = append(got[dataCategory], path)
			}
		}
	}
	return got
}

func TestFileSpecs_DefaultProfile(t *testing.T) {
	assert.Equal(t, map[category.Category][]string{
		category.History:  {"Safari/History.db"},
		category.Cookie:   {containerDir + "/Cookies/Cookies.binarycookies", "Cookies/Cookies.binarycookies"},
		category.Bookmark: {"Safari/Bookmarks.plist"},
		category.Download: {"Safari/Downloads.plist"},
		category.LocalStorage: {
			containerDir + "/WebKit/WebsiteData/Default/*/*/origin",
			containerDir + "/WebKit/WebsiteData/Default/*/*/LocalStorage/localstorage.sqlite3",
		},
		category.Extension: {
			containerDir + "/Safari/AppExtensions/Extensions.plist",
			containerDir + "/Safari/WebExtensions/Extensions.plist",
		},
	}, filePaths(libraryDir, defaultProfile))
	passwordFiles, supported := FileSpecs(libraryDir, defaultProfile)[category.Password]
	require.True(t, supported)
	assert.Empty(t, passwordFiles, "passwords come from the keychain, not a file")
}

func TestFileSpecs_NamedProfile(t *testing.T) {
	store := containerDir + "/WebKit/WebsiteDataStore/" + strings.ToLower(workUUID)
	assert.Equal(t, map[category.Category][]string{
		category.History:      {workHistoryDir + "/History.db"},
		category.Cookie:       {store + "/Cookies/Cookies.binarycookies"},
		category.Download:     {"Safari/Downloads.plist"},
		category.LocalStorage: {store + "/Origins/*/*/origin", store + "/Origins/*/*/LocalStorage/localstorage.sqlite3"},
	}, filePaths(libraryDir, workProfile))

	copied := browser.UserDataDir{Profiles: []browser.Profile{{Name: "default", RelativePath: "SafariCopy"}, workProfile}}
	assert.Equal(t, []string{"SafariCopy/Downloads.plist"}, filePaths(copied, workProfile)[category.Download],
		"a named profile's downloads sit in the default profile's dir, whatever -p named it")
}

// TestExtractors_DownloadsBelongToTheirProfile splits the shared Downloads.plist; an untagged entry is the default's.
func TestExtractors_DownloadsBelongToTheirProfile(t *testing.T) {
	library := libraryWith(t, map[string]string{"Safari/Downloads.plist": writeTestPlist(t, map[string]any{
		"DownloadHistory": []any{
			map[string]any{"DownloadEntryURL": "https://a.test/home", "DownloadEntryProfileUUIDStringKey": "DefaultProfile"},
			map[string]any{"DownloadEntryURL": "https://a.test/work", "DownloadEntryProfileUUIDStringKey": workUUID},
			map[string]any{"DownloadEntryURL": "https://a.test/legacy"},
		},
	})})
	urls := func(profile browser.Profile) []string {
		out, err := extract(t, library, profile, nil, category.Download)
		require.NoError(t, err)
		var got []string
		for _, download := range browsertest.Collected[record.Download](t, out) {
			got = append(got, download.URL)
		}
		return got
	}
	assert.Equal(t, []string{"https://a.test/home", "https://a.test/legacy"}, urls(defaultProfile))
	assert.Equal(t, []string{"https://a.test/work"}, urls(workProfile))
}

// TestExtractors_ExtensionsOfOneKind: most users have either app extensions or web extensions, not both.
func TestExtractors_ExtensionsOfOneKind(t *testing.T) {
	library := libraryWith(t, map[string]string{
		containerDir + "/Safari/WebExtensions/Extensions.plist": writeTestPlist(t, map[string]any{
			"com.example.Blocker.Extension (ABCDE12345)": map[string]any{"Enabled": false},
		}),
	})
	out, err := extract(t, library, defaultProfile, nil, category.Extension)
	require.NoError(t, err)
	got := browsertest.Collected[record.Extension](t, out)
	require.Len(t, got, 1)
	assert.Equal(t, "com.example.Blocker.Extension", got[0].Name)
	assert.False(t, got[0].Enabled)
}

type fakeKeychain struct {
	passwords []keychain.InternetPassword
	err       error
	lockedErr error
	calls     int
}

func (k *fakeKeychain) Err() error { return k.lockedErr }

func (k *fakeKeychain) InternetPasswords(context.Context) ([]keychain.InternetPassword, error) {
	k.calls++
	return k.passwords, k.err
}

func TestExtractors_PasswordsFromTheKeychain(t *testing.T) {
	created := time.Date(2024, 3, 1, 9, 0, 0, 0, time.FixedZone("CET", 3600))
	loginKeychain := &fakeKeychain{passwords: []keychain.InternetPassword{
		{Protocol: "htps", Server: "github.com", Port: 443, Account: "alice", Password: "s3cret", Created: created},
		{Protocol: "htps", Server: "locked.test", Account: "bob"},
		{Protocol: "htps", Server: "", Account: "nobody"},
		{Protocol: "htps", Server: "anonymous.test", Account: ""},
	}}
	out, err := extract(t, libraryDir, defaultProfile, loginKeychain, category.Password)
	require.NoError(t, err)
	assert.Equal(t, []record.Login{
		{URL: "https://github.com", Username: "alice", Password: "s3cret", CreatedAt: created.UTC(), Store: record.StoreLocal},
		{URL: "https://locked.test", Username: "bob", Store: record.StoreLocal},
	}, browsertest.Collected[record.Login](t, out))
	assert.Equal(t, 1, loginKeychain.calls)
}

// TestExtractors_LockedKeychainPasswordsAreFailures: the logins still export, and the run says their passwords did not.
func TestExtractors_LockedKeychainPasswordsAreFailures(t *testing.T) {
	locked := errors.New("login keychain is locked")
	loginKeychain := &fakeKeychain{lockedErr: locked, passwords: []keychain.InternetPassword{
		{Protocol: "htps", Server: "github.com", Account: "alice"},
		{Protocol: "htps", Server: "example.test", Account: "bob"},
	}}
	out, err := extract(t, libraryDir, defaultProfile, loginKeychain, category.Password)
	require.NoError(t, err)
	assert.Len(t, browsertest.Collected[record.Login](t, out), 2)
	require.Len(t, out.Failures, 2)
	assert.ErrorIs(t, out.Failures[0], locked)
}

func TestExtractors_PasswordsWithoutAKeychain(t *testing.T) {
	_, err := extract(t, libraryDir, defaultProfile, nil, category.Password)
	require.ErrorIs(t, err, errNoKeychain)

	broken := errors.New("keychain unreadable")
	_, err = extract(t, libraryDir, defaultProfile, &fakeKeychain{err: broken}, category.Password)
	require.ErrorIs(t, err, broken)
}

// TestFileSpecs_NamedProfileSkipsUserWideFiles leaves the keychain and the untagged plists to the default profile.
func TestFileSpecs_NamedProfileSkipsUserWideFiles(t *testing.T) {
	for _, dataCategory := range []category.Category{category.Password, category.Bookmark, category.Extension} {
		assert.NotContains(t, FileSpecs(libraryDir, workProfile), dataCategory)
	}
}

// TestExtractors_FailedCopyIsReported hands each extractor a file without a copy, which must not pass for an empty one.
func TestExtractors_FailedCopyIsReported(t *testing.T) {
	for dataCategory, extractor := range defaultProfileExtractors() {
		var files []browser.CopiedFile
		for _, file := range extractor.specs {
			files = append(files, browser.CopiedFile{FoundFile: browser.FoundFile{RelativePath: file.Paths[0]}, Err: fs.ErrPermission})
		}
		if len(files) == 0 {
			continue
		}
		var out browsertest.Collector
		err := Extract(context.Background(), libraryDir, defaultProfile, dataCategory, files, nil, &out)
		if dataCategory == category.LocalStorage {
			require.Len(t, out.Failures, 1, "one site costs only itself")
			err = out.Failures[0]
		}
		assert.ErrorIs(t, err, fs.ErrPermission, dataCategory)
	}
}
