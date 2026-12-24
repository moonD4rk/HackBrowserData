// Package firefox is the Firefox base: its profiles, file parsing, and each profile's own key4.db.
package firefox

import (
	"path/filepath"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
)

// FindProfiles returns dir with its profiles: the directories that hold data, because a profile's name is random.
func FindProfiles(dir browser.UserDataDir) (browser.UserDataDir, error) {
	names, err := browser.ListDirs(dir.Path)
	if err != nil {
		return browser.UserDataDir{}, err
	}
	candidates := make([]browser.Profile, len(names))
	for i, name := range names {
		candidates[i] = browser.Profile{Name: name, RelativePath: name}
	}
	dir.Profiles = browser.DropEmptyProfiles(dir.Path, candidates, FileSpecs())
	return dir, nil
}

// FindUserDataDir takes the path about:profiles shows, which selects that profile alone, or that of a user data dir,
// which selects all of its profiles. Only the profile has data of its own.
func FindUserDataDir(firefoxBrowser browser.Browser, path string) (browser.UserDataDir, error) {
	dir := browser.UserDataDir{ID: firefoxBrowser.UserDataDirID(0), Browser: firefoxBrowser, Path: path}
	if browser.HasData(path, browser.Profile{}, FileSpecs()) {
		name := filepath.Base(path)
		dir.Path = filepath.Dir(path)
		dir.Profiles = []browser.Profile{{Name: name, RelativePath: name}}
		return dir, nil
	}
	return FindProfiles(dir)
}
