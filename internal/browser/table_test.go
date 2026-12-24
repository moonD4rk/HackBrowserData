package browser

import (
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/moond4rk/hackbrowserdata/internal/abe/native/bootstrap"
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

		installation := browser.Windows.Installation
		if installation == nil {
			continue
		}
		assert.Equal(t, Chromium, browser.Base, browser.Name)
		assert.NotEmpty(t, installation.ExecutableName, browser.Name)
		for _, location := range installation.ExecutablePaths {
			assert.Truef(t, strings.HasSuffix(strings.ToLower(location), `\`+strings.ToLower(installation.ExecutableName)),
				"%s: install path %q does not name %s", browser.Name, location, installation.ExecutableName)
		}
	}
}

// TestABEElevatorIdentities catches a malformed identity here, since on Windows it only shows as a failed decrypt.
func TestABEElevatorIdentities(t *testing.T) {
	guid := regexp.MustCompile(`^\{[0-9A-Fa-f]{8}-([0-9A-Fa-f]{4}-){3}[0-9A-Fa-f]{12}\}$`)
	for _, browser := range browsers {
		installation := browser.Windows.Installation
		if installation == nil {
			continue
		}
		elevator := installation.Elevator
		assert.Truef(t, guid.MatchString(elevator.CLSID), "%s: malformed CLSID %q", browser.Name, elevator.CLSID)
		assert.NotEmptyf(t, elevator.IIDs, "%s: no elevator IIDs", browser.Name)
		assert.LessOrEqualf(t, len(elevator.IIDs), bootstrap.MaxIIDs,
			"%s: more IIDs than the payload's MAX_IIDS (%d)", browser.Name, bootstrap.MaxIIDs)
		for _, iid := range elevator.IIDs {
			assert.Truef(t, guid.MatchString(iid), "%s: malformed IID %q", browser.Name, iid)
		}
		assert.Containsf(t, []uint8{5, 8, 13}, elevator.Slot, "%s: unexpected DecryptData slot %d", browser.Name, elevator.Slot)
	}
}
