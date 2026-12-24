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
	"github.com/moond4rk/hackbrowserdata/internal/snapshot"
)

func TestExtractors_CoverEveryCategory(t *testing.T) {
	extractors := dirExtractors(browser.UserDataDir{Browser: testBrowser("chrome")})
	for _, dataCategory := range category.All() {
		extractor, ok := extractors[dataCategory]
		if assert.Truef(t, ok, "no extractor for %s", dataCategory) {
			assert.NotNil(t, extractor.extract, dataCategory)
			assert.NotEmpty(t, extractor.sources, dataCategory)
		}
	}
}

func TestExtractors_OverridesFollowTheBrowserNotTheDirectory(t *testing.T) {
	yandex, ok := browser.Lookup("yandex")
	require.True(t, ok)
	dir := browser.UserDataDir{ID: "yandex-2", Browser: yandex}
	for dataCategory, relativePath := range map[category.Category]string{
		category.Password: "Ya Passman Data", category.CreditCard: "Ya Credit Cards",
	} {
		sources, supported := Sources(dir, dataCategory)
		require.True(t, supported, dataCategory)
		assert.Equal(t, relativePath, sources[0].RelativePath)
	}
}

func TestSources_ForksWithoutAnExtensionList(t *testing.T) {
	for _, name := range []string{"qq", "sogou"} {
		chromiumBrowser, ok := browser.Lookup(name)
		require.True(t, ok, name)
		_, supported := Sources(browser.UserDataDir{Browser: chromiumBrowser}, category.Extension)
		assert.False(t, supported, name)
	}
}

// TestSources_EncryptedMarksTheFilesThatNeedKeys reads each file alone, with the keys and without: one that needs them and
// is not marked exports empty secrets, but only from a run that reads no marked file.
func TestSources_EncryptedMarksTheFilesThatNeedKeys(t *testing.T) {
	path := t.TempDir()
	browsertest.WriteChromiumUserDataDir(t, path, "chrome")
	defaultProfile := filepath.Join(path, "Default")
	encryptedBookmarksPath := filepath.Join(path, "Profile 1", "EncryptedBookmarks2")
	key := browsertest.ChromiumKeys[masterkey.V10]
	added := map[string]string{ // the files the fixture lacks, so that Default holds every one an extractor may read
		"Cookies":                    filepath.Join(defaultProfile, "Network", "Cookies"),
		"EncryptedBookmarks2":        encryptedBookmarksPath,
		"EncryptedAccountBookmarks2": encryptedBookmarksPath,
		"Preferences":                filepath.Join(defaultProfile, "Secure Preferences"),
		"Ya Passman Data":            setupYandexPasswordDB(t, key, key, false, yandexPassword{OriginURL: "https://a.test", Password: "x"}),
		"Ya Credit Cards":            setupYandexCreditCardDB(t, key, key, yandexCreditCard{GUID: "a", FullCardNumber: "4111"}),
	}
	for name, fixturePath := range added {
		installFile(t, defaultProfile, fixturePath, name)
	}

	read := make(map[string]bool)
	for _, browserName := range []string{"chrome", "yandex"} {
		chromiumBrowser, ok := browser.Lookup(browserName)
		require.True(t, ok, browserName)
		dir := browser.UserDataDir{ID: "chrome", Browser: chromiumBrowser, Path: path}
		for dataCategory, extractor := range dirExtractors(dir) {
			for _, source := range extractor.sources {
				for _, file := range source.Candidates() {
					captured := captureAlone(t, dir, file)
					var withKeys, keyless browsertest.Collector
					require.NoError(t, Extract(captured, browsertest.ChromiumKeys, dataCategory, &withKeys), file.RelativePath)
					require.NotEmpty(t, withKeys.Records, file.RelativePath)
					require.Empty(t, withKeys.Failures, file.RelativePath)

					err := Extract(captured, nil, dataCategory, &keyless)
					needsKeys := err != nil || len(keyless.Failures) > 0
					assert.Equal(t, needsKeys, file.Encrypted, file.RelativePath)
					read[file.RelativePath] = true
				}
			}
		}
	}
	for name := range added {
		assert.True(t, read[name], "no extractor reads %s", name)
	}
}

func captureAlone(t *testing.T, dir browser.UserDataDir, file browser.Source) browser.ProfileSnapshot {
	t.Helper()
	profile := browser.Profile{Name: "Default", RelativePath: "Default"}
	root, err := snapshot.NewRoot()
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, root.Close()) })
	require.NoError(t, root.Capture(context.Background(), []snapshot.File{{
		UserDataDirID: string(dir.ID), UserDataDirPath: dir.Path, RelativePath: file.DirRelativePath(profile), IsDir: file.IsDir,
	}}))
	return browser.NewProfileSnapshot(dir, profile, root.Snapshot(string(dir.ID)))
}

// TestExtractors_EachProfileReadsItsOwnFiles reads one snapshot shared by every profile; each must get its own files.
func TestExtractors_EachProfileReadsItsOwnFiles(t *testing.T) {
	dirSnapshot := snapshotOf(t, map[string]string{
		"Default/History":   createTestDB(t, "History", urlsSchema, insertURL("https://home.example", "Home", 1, 13350000000000000)),
		"Profile 1/History": createTestDB(t, "History", urlsSchema, insertURL("https://work.example", "Work", 1, 13350000000000000)),
	})
	dir := browser.UserDataDir{Browser: testBrowser("chrome")}
	want := map[string]string{"Default": "Home", "Profile 1": "Work"}
	for _, profile := range []browser.Profile{{Name: "Default", RelativePath: "Default"}, {Name: "Profile 1", RelativePath: "Profile 1"}} {
		var out browsertest.Collector
		require.NoError(t, Extract(browser.NewProfileSnapshot(dir, profile, dirSnapshot), nil, category.History, &out))
		got := browsertest.Collected[record.History](t, &out)
		require.Len(t, got, 1, profile.Name)
		assert.Equal(t, want[profile.Name], got[0].Title, profile.Name)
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
		chromiumBrowser, ok := browser.Lookup(testCase.browserName)
		require.True(t, ok, testCase.browserName)
		captured := browser.NewProfileSnapshot(browser.UserDataDir{Browser: chromiumBrowser}, browser.Profile{Name: "Default", RelativePath: "Default"},
			snapshotOf(t, map[string]string{
				"Default/Secure Preferences": createTestJSON(t, "Secure Preferences", `{"protection": {"macs": {}}}`),
				"Default/Preferences":        createTestJSON(t, "Preferences", testCase.preferences),
			}))

		var out browsertest.Collector
		require.NoError(t, Extract(captured, nil, category.Extension, &out), testCase.browserName)
		got := browsertest.Collected[record.Extension](t, &out)
		require.Len(t, got, 1, testCase.browserName)
		assert.Equal(t, "Ext", got[0].Name, testCase.browserName)
	}
}

func TestDecryptingExtractor_ReadsSourcesInOrder(t *testing.T) {
	local := createTestDB(t, "Login Data", loginsSchema, insertLogin("https://local.example", "", "local-user", "", 13340000000000000))
	account := createTestDB(t, "Login Data For Account", loginsSchema,
		insertLogin("https://account.example", "", "account-user", "", 13360000000000000))
	captured := defaultProfileSnapshot(snapshotOf(t, map[string]string{
		"Default/Login Data":             local,
		"Default/Login Data For Account": account,
	}))

	var out browsertest.Collector
	require.NoError(t, defaultExtractors[category.Password].extract(captured, nil, &out))
	got := browsertest.Collected[record.Login](t, &out)
	require.Len(t, got, 2)
	assert.Equal(t, "local-user", got[0].Username)
	assert.Equal(t, record.StoreLocal, got[0].Store)
	assert.Equal(t, "account-user", got[1].Username)
	assert.Equal(t, record.StoreAccount, got[1].Store)
}

func TestDecryptingExtractor_SkipsAbsentOptionalSource(t *testing.T) {
	account := createTestDB(t, "Login Data For Account", loginsSchema,
		insertLogin("https://account.example", "", "account-user", "", 13360000000000000))
	captured := defaultProfileSnapshot(snapshotOf(t, map[string]string{"Default/Login Data For Account": account}))

	var out browsertest.Collector
	require.NoError(t, defaultExtractors[category.Password].extract(captured, nil, &out))
	got := browsertest.Collected[record.Login](t, &out)
	require.Len(t, got, 1)
	assert.Equal(t, record.StoreAccount, got[0].Store)
}

func TestDecryptingExtractor_BrokenSourceKeepsTheOthers(t *testing.T) {
	broken := createTestJSON(t, "Login Data", "not a database")
	account := createTestDB(t, "Login Data For Account", loginsSchema,
		insertLogin("https://account.example", "", "account-user", "", 13360000000000000))
	captured := defaultProfileSnapshot(snapshotOf(t, map[string]string{
		"Default/Login Data":             broken,
		"Default/Login Data For Account": account,
	}))

	var out browsertest.Collector
	require.Error(t, defaultExtractors[category.Password].extract(captured, nil, &out))
	assert.Len(t, browsertest.Collected[record.Login](t, &out), 1)
}

// TestDecryptingExtractor_EveryFileGoneIsNotExist makes files that all vanished after planning absent, not empty.
func TestDecryptingExtractor_EveryFileGoneIsNotExist(t *testing.T) {
	captured := defaultProfileSnapshot(snapshotOf(t, nil))
	for _, dataCategory := range []category.Category{category.Password, category.Bookmark} {
		err := defaultExtractors[dataCategory].extract(captured, nil, &browsertest.Collector{})
		require.ErrorIs(t, err, fs.ErrNotExist, dataCategory)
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
		captured := defaultProfileSnapshot(snapshotOf(t, map[string]string{
			"Default/" + damaged.name: createTestJSON(t, damaged.name, damaged.content),
		}))
		var out browsertest.Collector
		err := defaultExtractors[damaged.dataCategory].extract(captured, masterkey.Set{masterkey.V10: testAESKey}, &out)
		require.ErrorContains(t, err, damaged.name+": not valid JSON")
		if damaged.wantFirst == nil {
			assert.Empty(t, out.Records, damaged.name)
			continue
		}
		require.NotEmpty(t, out.Records, damaged.name)
		assert.Equal(t, damaged.wantFirst, out.Records[0], damaged.name)
	}
}

func defaultProfileSnapshot(dirSnapshot snapshot.Snapshot) browser.ProfileSnapshot {
	return browser.NewProfileSnapshot(browser.UserDataDir{Browser: testBrowser("chrome")}, browser.Profile{Name: "Default", RelativePath: "Default"}, dirSnapshot)
}
