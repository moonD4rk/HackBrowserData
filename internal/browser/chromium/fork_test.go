package chromium

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/browsertest"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/record"
)

func TestForks_NameChromiumBrowsers(t *testing.T) {
	for _, fork := range forks {
		for _, name := range fork.browserNames {
			chromiumBrowser, ok := browser.Lookup(name)
			if assert.Truef(t, ok, "fork %q names no browser", name) {
				assert.Equalf(t, browser.Chromium, chromiumBrowser.Base, "fork %q is not a Chromium browser", name)
			}
		}
	}
}

// TestForks_KindsAndNamesAreUnique keeps findForkByName and findForkByVaultKind from depending on table order.
func TestForks_KindsAndNamesAreUnique(t *testing.T) {
	kinds := map[string]bool{vaultKindChromium: true}
	names := map[string]bool{}
	for _, fork := range forks {
		if fork.vaultKind != "" {
			assert.Falsef(t, kinds[fork.vaultKind], "kind %q is used twice", fork.vaultKind)
			kinds[fork.vaultKind] = true
		}
		for _, name := range fork.browserNames {
			assert.Falsef(t, names[name], "browser %q is in two forks", name)
			names[name] = true
		}
	}
}

// TestVaultKind_RoundTripsEveryFork checks a kind leads back to its fork, or restore would parse it as plain Chromium.
func TestVaultKind_RoundTripsEveryFork(t *testing.T) {
	for _, fork := range forks {
		for _, name := range fork.browserNames {
			kind := VaultKind(browser.Browser{Name: name})
			if fork.vaultKind == "" {
				assert.Equalf(t, vaultKindChromium, kind, "fork %q keeps Chromium's kind", name)
				continue
			}
			require.Equalf(t, fork.vaultKind, kind, "fork %q", name)
			restored, ok := findForkByVaultKind(kind)
			require.True(t, ok, kind)
			assert.Equalf(t, categoriesOf(fork.extractors), categoriesOf(restored.extractors), "kind %s of %q", kind, name)
		}
	}
	assert.Equal(t, vaultKindChromium, VaultKind(browser.Browser{Name: "chrome"}))
	require.NoError(t, CheckVaultKind(vaultKindChromium))
	require.Error(t, CheckVaultKind("bogus"))
	require.Error(t, CheckVaultKind(""))
}

// TestFileSpecs_UnknownBrowserIsReadInItsVaultKind covers a restored fork this build does not know by name.
func TestFileSpecs_UnknownBrowserIsReadInItsVaultKind(t *testing.T) {
	specs, supported := FileSpecs(browser.UserDataDir{Browser: testBrowser("nightly"), VaultKind: "chromium-yandex"})[category.Password]
	require.True(t, supported)
	assert.Equal(t, []browser.FileSpec{yaPassmanData}, specs)
}

func categoriesOf(extractors map[category.Category]extractor) []category.Category {
	var out []category.Category
	for _, dataCategory := range category.All() {
		if _, ok := extractors[dataCategory]; ok {
			out = append(out, dataCategory)
		}
	}
	return out
}

func TestExtractors_OperaReadsOpsettings(t *testing.T) {
	fixtures := map[string]string{"Default/Secure Preferences": createTestJSON(t, "Secure Preferences", `{
		"extensions": {"opsettings": {"ext1": {"location": 1, "manifest": {"name": "Opera Ext", "version": "1.0"}}}}
	}`)}
	for _, name := range []string{"opera", "opera-gx", "vought"} {
		out, err := extract(t, userDataDir(t, name, fixtures), defaultProfile, category.Extension, nil)
		require.NoError(t, err, name)
		got := browsertest.Collected[record.Extension](t, out)
		require.Len(t, got, 1, name)
		assert.Equal(t, "Opera Ext", got[0].Name, name)
	}

	_, err := extract(t, userDataDir(t, "chrome", fixtures), defaultProfile, category.Extension, nil)
	require.Error(t, err, "Chrome has no opsettings fallback")
}
