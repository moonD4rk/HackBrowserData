package browser

import (
	"runtime"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var userDataDirPaths = map[string]func(Browser) []string{
	"darwin":  func(browser Browser) []string { return browser.Darwin.UserDataDirPaths },
	"linux":   func(browser Browser) []string { return browser.Linux.UserDataDirPaths },
	"windows": func(browser Browser) []string { return browser.Windows.UserDataDirPaths },
}

func listNames(paths func(Browser) []string) []string {
	var names []string
	for _, browser := range browsers {
		if len(paths(browser)) > 0 {
			names = append(names, browser.Name)
		}
	}
	return names
}

func TestSupported_ListsThisOSRowsInTableOrder(t *testing.T) {
	var names []string
	for _, browser := range Supported() {
		names = append(names, browser.Name)
	}
	assert.Equal(t, listNames(userDataDirPaths[runtime.GOOS]), names)
}

func TestLookup_FindsEveryRowWhateverTheOS(t *testing.T) {
	for _, want := range browsers {
		got, ok := Lookup(want.Name)
		require.True(t, ok, want.Name)
		assert.Equal(t, want, got)
	}
	_, ok := Lookup("netscape")
	assert.False(t, ok)
}

func TestNames_AreSupportedSorted(t *testing.T) {
	names := Names()
	assert.True(t, sort.StringsAreSorted(names), "the -b help has always listed them sorted")
	assert.ElementsMatch(t, listNames(userDataDirPaths[runtime.GOOS]), names)
}
