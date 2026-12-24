// Package chromium is the Chromium base: its profiles, file parsing, and where a user data dir's keys come from.
package chromium

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
)

// profileMarkers add Preferences_02 for Sogou and QQ; a marker keeps dirs like Crashpad from passing as profiles.
var profileMarkers = []string{"Preferences", "Preferences_02"}

// FindProfiles returns dir with its profiles, those that hold data.
func FindProfiles(dir browser.UserDataDir) (browser.UserDataDir, error) {
	names, err := browser.ListDirs(dir.Path)
	if err != nil {
		return browser.UserDataDir{}, err
	}
	var marked, unmarked []browser.Profile
	for _, name := range names {
		if isSkippedProfileDir(name) {
			continue
		}
		profile := browser.Profile{Name: name, RelativePath: name}
		if isMarked(filepath.Join(dir.Path, name)) {
			marked = append(marked, profile)
		} else {
			unmarked = append(unmarked, profile)
		}
	}
	specs := FileSpecs(dir)
	if len(marked) > 0 {
		dir.Profiles = browser.DropEmptyProfiles(dir.Path, marked, specs)
		return dir, nil
	}
	// Flat layout (older Opera): checked before the subdirs, so that a stray one holding profile files cannot hide it.
	if root := (browser.Profile{Name: filepath.Base(dir.Path)}); browser.HasData(dir.Path, root, specs) {
		dir.Profiles = []browser.Profile{root}
		return dir, nil
	}
	// Copied or restored trees may lack the marker, which no category reads.
	dir.Profiles = browser.DropEmptyProfiles(dir.Path, unmarked, specs)
	return dir, nil
}

// FindUserDataDir takes the path chrome://version shows. That of a profile, which has no Local State, selects it alone;
// that of a user data dir selects all of its profiles.
func FindUserDataDir(chromiumBrowser browser.Browser, path string) (browser.UserDataDir, error) {
	dir := browser.UserDataDir{ID: chromiumBrowser.UserDataDirID(0), Browser: chromiumBrowser, Path: path}
	if isMarked(path) && !exists(filepath.Join(path, localState)) {
		name := filepath.Base(path)
		dir.Path = filepath.Dir(path)
		dir.Profiles = browser.DropEmptyProfiles(dir.Path, []browser.Profile{{Name: name, RelativePath: name}}, FileSpecs(dir))
		return dir, nil
	}
	return FindProfiles(dir)
}

// isMarked counts a dir whose files cannot be reached as a profile, so its failure is reported, not left out.
func isMarked(dirPath string) bool {
	for _, marker := range profileMarkers {
		if exists(filepath.Join(dirPath, marker)) {
			return true
		}
	}
	return false
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

func isSkippedProfileDir(name string) bool {
	switch name {
	case "System Profile", "Guest Profile", "Snapshot":
		return true
	}
	return false
}

// SharedFileSpecs belong to no category and go into every archive: each profile's marker, by which restore finds the
// profiles again, and Local State, as in every archive before.
func SharedFileSpecs() []browser.FileSpec {
	specs := []browser.FileSpec{{Paths: []string{localState}, FromUserDataDir: true, Optional: true}}
	for _, marker := range profileMarkers {
		specs = append(specs, browser.FileSpec{Paths: []string{marker}, Optional: true})
	}
	return specs
}
