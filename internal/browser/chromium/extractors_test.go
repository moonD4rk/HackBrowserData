package chromium

import (
	"context"
	"io/fs"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/browsertest"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/crypto"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

func TestExtractors_CoverEveryCategory(t *testing.T) {
	extractors := dirExtractors(browser.UserDataDir{Browser: testBrowser("chrome")})
	for _, dataCategory := range category.All() {
		extractor, ok := extractors[dataCategory]
		if assert.Truef(t, ok, "no extractor for %s", dataCategory) {
			assert.NotNil(t, extractor.extract, dataCategory)
			assert.NotEmpty(t, extractor.specs, dataCategory)
		}
	}
}

func TestExtractors_OverridesFollowTheBrowserNotTheDirectory(t *testing.T) {
	yandex, ok := browser.Lookup("yandex")
	require.True(t, ok)
	dir := browser.UserDataDir{ID: "yandex-2", Browser: yandex}
	for dataCategory, want := range map[category.Category]browser.FileSpec{
		category.Password: yaPassmanData, category.CreditCard: yaCreditCards,
	} {
		specs, supported := FileSpecs(dir)[dataCategory]
		require.True(t, supported, dataCategory)
		assert.Equal(t, []browser.FileSpec{want}, specs)
	}
}

func TestFileSpecs_ForksWithoutAnExtensionList(t *testing.T) {
	for _, name := range []string{"qq", "sogou"} {
		chromiumBrowser, ok := browser.Lookup(name)
		require.True(t, ok, name)
		assert.NotContains(t, FileSpecs(browser.UserDataDir{Browser: chromiumBrowser}), category.Extension, name)
	}
}

// TestFileSpecs_EncryptedPathsNeedKeys reads each file alone, with the keys and without: one that needs them and is not
// among EncryptedPaths exports empty secrets, but only from a run that reads no file that is.
func TestFileSpecs_EncryptedPathsNeedKeys(t *testing.T) {
	path := t.TempDir()
	browsertest.WriteChromiumUserDataDir(t, path, "chrome")
	profilePath := filepath.Join(path, "Default")
	encryptedBookmarksPath := filepath.Join(path, "Profile 1", "EncryptedBookmarks2")
	key := browsertest.ChromiumKeys[masterkey.V10]
	added := map[string]string{ // the files the fixture lacks, so that Default holds every one an extractor may read
		"Cookies":                    filepath.Join(profilePath, "Network", "Cookies"),
		"EncryptedBookmarks2":        encryptedBookmarksPath,
		"EncryptedAccountBookmarks2": encryptedBookmarksPath,
		"Preferences":                filepath.Join(profilePath, "Secure Preferences"),
		"Ya Passman Data":            setupYandexPasswordDB(t, key, key, false, yandexPassword{OriginURL: "https://a.test", Password: "x"}),
		"Ya Credit Cards":            setupYandexCreditCardDB(t, key, key, yandexCreditCard{GUID: "a", FullCardNumber: "4111"}),
	}
	for name, fixturePath := range added {
		installFile(t, profilePath, fixturePath, name)
	}

	read := make(map[string]bool)
	for _, browserName := range []string{"chrome", "yandex"} {
		chromiumBrowser, ok := browser.Lookup(browserName)
		require.True(t, ok, browserName)
		dir := browser.UserDataDir{ID: "chrome", Browser: chromiumBrowser, Path: path}
		for dataCategory, extractor := range dirExtractors(dir) {
			for _, spec := range extractor.specs {
				var singles []browser.FileSpec
				for _, specPath := range spec.Paths {
					singles = append(singles, browser.FileSpec{Paths: []string{specPath}})
				}
				for _, specPath := range spec.EncryptedPaths {
					singles = append(singles, browser.FileSpec{EncryptedPaths: []string{specPath}})
				}
				for _, single := range singles {
					files := browsertest.FindFiles(t, path, defaultProfile, []browser.FileSpec{single})
					specPath := files[0].SpecPath
					var withKeys, keyless browsertest.Collector
					require.NoError(t, Extract(context.Background(), dir, dataCategory, files, browsertest.ChromiumKeys, &withKeys), specPath)
					require.NotEmpty(t, withKeys.Records, specPath)
					require.Empty(t, withKeys.Failures, specPath)

					err := Extract(context.Background(), dir, dataCategory, files, nil, &keyless)
					needsKeys := err != nil || len(keyless.Failures) > 0
					assert.Equal(t, needsKeys, files[0].Encrypted, specPath)
					read[specPath] = true
				}
			}
		}
	}
	for name := range added {
		assert.True(t, read[name], "no extractor reads %s", name)
	}
}

// TestExtractors_ExtensionsFallBackToPreferences covers Linux builds and 360, whose Secure Preferences holds no list.
func TestExtractors_ExtensionsFallBackToPreferences(t *testing.T) {
	tests := []struct {
		browserName string
		preferences string
	}{
		{"chrome", `{"extensions": {"settings": {"ext1": {"location": 1, "manifest": {"name": "Ext", "version": "1.0"}}}}}`},
		{"opera", `{"extensions": {"opsettings": {"ext1": {"location": 1, "manifest": {"name": "Ext", "version": "1.0"}}}}}`},
	}
	for _, testCase := range tests {
		out, err := extract(t, userDataDir(t, testCase.browserName, map[string]string{
			"Default/Secure Preferences": createTestJSON(t, "Secure Preferences", `{"protection": {"macs": {}}}`),
			"Default/Preferences":        createTestJSON(t, "Preferences", testCase.preferences),
		}), defaultProfile, category.Extension, nil)
		require.NoError(t, err, testCase.browserName)
		got := browsertest.Collected[record.Extension](t, out)
		require.Len(t, got, 1, testCase.browserName)
		assert.Equal(t, "Ext", got[0].Name, testCase.browserName)
	}
}

func TestDecryptingExtractor_ReadsFilesInOrder(t *testing.T) {
	out, err := extract(t, userDataDir(t, "chrome", map[string]string{
		"Default/Login Data": createTestDB(t, "Login Data", loginsSchema,
			insertLogin("https://local.example", "", "local-user", "", 13340000000000000)),
		"Default/Login Data For Account": createTestDB(t, "Login Data For Account", loginsSchema,
			insertLogin("https://account.example", "", "account-user", "", 13360000000000000)),
	}), defaultProfile, category.Password, nil)
	require.NoError(t, err)
	got := browsertest.Collected[record.Login](t, out)
	require.Len(t, got, 2)
	assert.Equal(t, "local-user", got[0].Username)
	assert.Equal(t, record.StoreLocal, got[0].Store)
	assert.Equal(t, "account-user", got[1].Username)
	assert.Equal(t, record.StoreAccount, got[1].Store)
}

func TestDecryptingExtractor_BrokenFileKeepsTheOthers(t *testing.T) {
	out, err := extract(t, userDataDir(t, "chrome", map[string]string{
		"Default/Login Data": createTestJSON(t, "Login Data", "not a database"),
		"Default/Login Data For Account": createTestDB(t, "Login Data For Account", loginsSchema,
			insertLogin("https://account.example", "", "account-user", "", 13360000000000000)),
	}), defaultProfile, category.Password, nil)
	require.Error(t, err)
	assert.Len(t, browsertest.Collected[record.Login](t, out), 1)
}

// TestExtractors_FailedCopyIsReported hands each extractor a file without a copy, which must not pass for an empty one.
func TestExtractors_FailedCopyIsReported(t *testing.T) {
	for dataCategory := range defaultExtractors {
		err := Extract(context.Background(), browser.UserDataDir{Browser: testBrowser("chrome")}, dataCategory,
			[]browser.CopiedFile{{Err: fs.ErrPermission}}, nil, &browsertest.Collector{})
		assert.ErrorIs(t, err, fs.ErrPermission, dataCategory)
	}
}

// TestExtractors_StopWhenCancelled guards a fixed bug: Ctrl-C had to wait until a large database was read to its end.
func TestExtractors_StopWhenCancelled(t *testing.T) {
	dirPath := t.TempDir()
	browsertest.WriteChromiumUserDataDir(t, dirPath, "chrome")
	dir := browser.UserDataDir{Browser: testBrowser("chrome"), Path: dirPath}
	for _, dataCategory := range []category.Category{
		category.Password, category.Cookie, category.History, category.Download, category.CreditCard,
		category.LocalStorage, category.SessionStorage,
	} {
		files := browsertest.FindFiles(t, dirPath, defaultProfile, FileSpecs(dir)[dataCategory])
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		var out browsertest.Collector
		require.ErrorIs(t, Extract(ctx, dir, dataCategory, files, browsertest.ChromiumKeys, &out), context.Canceled, dataCategory)
		assert.Empty(t, out.Records, dataCategory)
	}
}

// TestExtractors_DamagedJSONIsAnError cuts a file short in its second entry, which must not cost the first. The encrypted
// case holds what a wrong key can leave: CBC has no tag, so decryption alone does not notice.
func TestExtractors_DamagedJSONIsAnError(t *testing.T) {
	garbage, err := crypto.AESCBCEncrypt(testAESKey, cbcIV, []byte("no bookmarks in here"))
	require.NoError(t, err)
	for _, damaged := range []struct {
		name         string
		dataCategory category.Category
		content      string
		wantFirst    record.Record
	}{
		{
			name: "Bookmarks", dataCategory: category.Bookmark, wantFirst: &record.Bookmark{Name: "first", Type: "url"},
			content: `{"roots": {"other": {"children": [{"type": "url", "name": "first"}, {"type": "url", "na`,
		},
		{name: "EncryptedBookmarks2", dataCategory: category.Bookmark, content: "v10" + string(garbage)},
		{
			name: "Secure Preferences", dataCategory: category.Extension, wantFirst: &record.Extension{ID: "a", Name: "first"},
			content: `{"extensions": {"settings": {"a": {"manifest": {"name": "first"}}, "b": {"manif`,
		},
	} {
		out, err := extract(t, userDataDir(t, "chrome", map[string]string{
			"Default/" + damaged.name: createTestJSON(t, damaged.name, damaged.content),
		}), defaultProfile, damaged.dataCategory, masterkey.Set{masterkey.V10: testAESKey})
		require.ErrorContains(t, err, damaged.name+": not valid JSON")
		if damaged.wantFirst == nil {
			assert.Empty(t, out.Records, damaged.name)
			continue
		}
		require.NotEmpty(t, out.Records, damaged.name)
		assert.Equal(t, damaged.wantFirst, out.Records[0], damaged.name)
	}
}
