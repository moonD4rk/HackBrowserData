package browser

import (
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestTableOrderPerOS pins discovery order, which is output order: reordering the table reorders every output file.
func TestTableOrderPerOS(t *testing.T) {
	want := map[string][]string{
		"darwin": {
			"chrome", "edge", "edge-beta", "edge-dev", "edge-canary", "chromium", "chrome-beta", "chrome-dev", "chrome-canary",
			"opera", "opera-gx", "vivaldi", "coccoc", "brave", "brave-beta", "brave-nightly", "yandex", "arc", "avast",
			"firefox", "zen", "safari",
		},
		"linux": {
			"chrome", "edge", "edge-beta", "edge-dev", "edge-canary", "chromium", "chrome-beta", "chrome-dev", "chrome-canary",
			"opera", "opera-gx", "vivaldi", "coccoc", "brave", "brave-beta", "brave-nightly", "yandex", "firefox", "zen",
		},
		"windows": {
			"chrome", "edge", "edge-beta", "edge-dev", "edge-canary", "chromium", "chrome-beta", "chrome-dev", "chrome-canary",
			"opera", "opera-gx", "vought", "vivaldi", "coccoc", "brave", "brave-beta", "brave-nightly", "yandex",
			"360x", "360", "qq", "dc", "sogou", "arc", "duckduckgo", "avast", "firefox", "zen",
		},
	}
	for goos, paths := range userDataDirPaths {
		assert.Equal(t, want[goos], listNames(paths), goos)
	}
}

func TestTableRows(t *testing.T) {
	seen := make(map[string]bool)
	for _, browser := range browsers {
		assert.NotEmpty(t, browser.Name)
		assert.Falsef(t, seen[browser.Name], "duplicate name %q", browser.Name)
		seen[browser.Name] = true
		assert.NotEmpty(t, browser.DisplayName, browser.Name)
		assert.Contains(t, []Base{Chromium, Firefox, Safari}, browser.Base, browser.Name)

		for goos, paths := range userDataDirPaths {
			for _, dir := range paths(browser) {
				assert.Truef(t, dir != "" && !path.IsAbs(dir) && !strings.Contains(dir, `\`),
					"%s %s: user data dir %q must be slash-separated and relative to the home dir", browser.Name, goos, dir)
				assert.NotRegexp(t, `\*[^/]`, dir, "a * ends its path component")
			}
		}

		if browser.Base == Chromium {
			assert.Equal(t, len(browser.Darwin.UserDataDirPaths) > 0, browser.Darwin.KeychainAccount != "", browser.Name)
			assert.Equal(t, len(browser.Linux.UserDataDirPaths) > 0, browser.Linux.KeyringLabel != "", browser.Name)
		}

		windows := browser.Windows
		if windows.ABE == nil {
			assert.Emptyf(t, windows.Executable, "%s: an executable is only used by ABE", browser.Name)
			assert.Emptyf(t, windows.ExecutableFallbacks, "%s: executable fallbacks are only used by ABE", browser.Name)
			continue
		}
		assert.Equal(t, Chromium, browser.Base, browser.Name)
		assert.NotEmpty(t, windows.Executable, browser.Name)
		for _, fallback := range windows.ExecutableFallbacks {
			assert.Truef(t, strings.HasSuffix(strings.ToLower(fallback), `\`+strings.ToLower(windows.Executable)),
				"%s: fallback %q does not name %s", browser.Name, fallback, windows.Executable)
		}
	}
}

// TestABEElevatorIdentities catches a malformed identity here, since on Windows it only shows as a failed decrypt.
func TestABEElevatorIdentities(t *testing.T) {
	guid := regexp.MustCompile(`^\{[0-9A-Fa-f]{8}-([0-9A-Fa-f]{4}-){3}[0-9A-Fa-f]{12}\}$`)
	for _, browser := range browsers {
		elevator := browser.Windows.ABE
		if elevator == nil {
			continue
		}
		assert.Truef(t, guid.MatchString(elevator.CLSID), "%s: malformed CLSID %q", browser.Name, elevator.CLSID)
		assert.NotEmptyf(t, elevator.IIDs, "%s: no elevator IIDs", browser.Name)
		assert.LessOrEqualf(t, len(elevator.IIDs), 4, "%s: more IIDs than the payload's MAX_IIDS (4)", browser.Name)
		for _, iid := range elevator.IIDs {
			assert.Truef(t, guid.MatchString(iid), "%s: malformed IID %q", browser.Name, iid)
		}
		assert.Containsf(t, []uint8{5, 8, 13}, elevator.Slot, "%s: unexpected DecryptData slot %d", browser.Name, elevator.Slot)
	}
}
