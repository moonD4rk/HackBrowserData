package firefox

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
)

func TestFindProfiles_EveryDirectoryWithData(t *testing.T) {
	path := t.TempDir()
	for _, name := range []string{"abcd1234.default-release", "Crash Reports"} {
		require.NoError(t, os.Mkdir(filepath.Join(path, name), 0o700))
	}
	require.NoError(t, os.WriteFile(filepath.Join(path, "abcd1234.default-release", "places.sqlite"), nil, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(path, "profiles.ini"), nil, 0o600))

	found, err := FindProfiles(browser.UserDataDir{Path: path})
	require.NoError(t, err)
	assert.Equal(t, []browser.Profile{
		{Name: "abcd1234.default-release", RelativePath: "abcd1234.default-release"},
	}, found.Profiles)
}

// TestFindUserDataDir guards a fixed bug: the path of one profile exported every profile beside it.
func TestFindUserDataDir(t *testing.T) {
	firefoxBrowser := browser.Browser{Name: "firefox", Base: browser.Firefox}
	userData := t.TempDir()
	home := browser.Profile{Name: "abcd1234.home", RelativePath: "abcd1234.home"}
	work := browser.Profile{Name: "wxyz5678.work", RelativePath: "wxyz5678.work"}
	for _, profile := range []browser.Profile{home, work} {
		require.NoError(t, os.Mkdir(filepath.Join(userData, profile.Name), 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(userData, profile.Name, "logins.json"), nil, 0o600))
	}
	for path, want := range map[string][]browser.Profile{
		userData:                                 {home, work},
		filepath.Join(userData, "wxyz5678.work"): {work},
	} {
		dir, err := FindUserDataDir(firefoxBrowser, path)
		require.NoError(t, err)
		assert.Equal(t, browser.UserDataDir{ID: "firefox", Browser: firefoxBrowser, Path: userData, Profiles: want}, dir)
	}
}
