// Package browser holds the browser table and the types the base packages hand the pipeline.
package browser

import (
	"runtime"
	"sort"

	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

// Browser is one browser HBD knows. Name is the -b value and the keys.json vault key; DisplayName goes on every record.
type Browser struct {
	Name        string
	DisplayName string
	Base        Base

	Darwin  Darwin
	Linux   Linux
	Windows Windows
}

// Base is what a browser is built on; it selects the base package and the key path.
type Base int

const (
	Chromium Base = iota + 1
	Firefox
	Safari
)

// Darwin is a browser on macOS. As in Linux and Windows, the browser is not supported there without UserDataDirPaths,
// which are slash-separated and relative to the home directory; a * in one works as it does in a FileSpec.
type Darwin struct {
	UserDataDirPaths []string
	KeychainAccount  string // the login keychain item that holds the v10 key's password; "" outside Chromium
}

// Linux is a browser on Linux.
type Linux struct {
	UserDataDirPaths []string
	KeyringLabel     string // the Secret Service label and KWallet entry of the v11 key's password; "" outside Chromium
	PortalAppID      string // the app id whose XDG portal secret decrypts v12 values; "" when it has none
}

// Windows is a browser on Windows.
type Windows struct {
	UserDataDirPaths    []string
	Executable          string   // the program the ABE payload is injected into; "" without ABE
	ExecutableFallbacks []string // program paths tried when the registry has no App Paths entry
	ABE                 *masterkey.ABEElevator
}

// UserDataDirPaths are the browser's paths on the running OS; it has none where it is not supported.
func (b Browser) UserDataDirPaths() []string {
	switch runtime.GOOS {
	case "darwin":
		return b.Darwin.UserDataDirPaths
	case "linux":
		return b.Linux.UserDataDirPaths
	case "windows":
		return b.Windows.UserDataDirPaths
	default:
		return nil
	}
}

// Supported returns the browsers of the running OS, in table order.
func Supported() []Browser {
	var out []Browser
	for _, browser := range browsers {
		if len(browser.UserDataDirPaths()) > 0 {
			out = append(out, browser)
		}
	}
	return out
}

// Names are this OS's browser names, sorted as the -b help has always listed them.
func Names() []string {
	supported := Supported()
	names := make([]string, len(supported))
	for i, browser := range supported {
		names[i] = browser.Name
	}
	sort.Strings(names)
	return names
}

// Lookup finds a browser by name in the whole table, whatever the OS, so restore resolves another host's vaults.
func Lookup(name string) (Browser, bool) {
	for _, browser := range browsers {
		if browser.Name == name {
			return browser, true
		}
	}
	return Browser{}, false
}
