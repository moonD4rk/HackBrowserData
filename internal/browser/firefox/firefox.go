// Package firefox is the Firefox base: profile discovery, file parsing, and each profile's own key4.db.
package firefox

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
)

// Discover takes -p as one profile: its parent is the Profiles directory, and only that profile is selected.
func Discover(firefoxBrowser browser.Browser, options browser.DiscoverOptions) ([]browser.UserDataDir, error) {
	if options.ProfilePath != "" {
		if dir, ok := dirFromProfilePath(firefoxBrowser, options.ProfilePath); ok {
			return []browser.UserDataDir{dir}, nil
		}
		return nil, nil
	}
	var errs []error
	var dirs []browser.UserDataDir
	existing := 0
	for _, path := range userDataDirPaths(firefoxBrowser, options) {
		dir := browser.UserDataDir{ID: firefoxBrowser.UserDataDirID(existing), Browser: firefoxBrowser, Path: path}
		profiles, err := discoverProfiles(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		existing++
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		dir.Profiles = profiles
		dirs = append(dirs, dir)
	}
	return dirs, errors.Join(errs...)
}

func dirFromProfilePath(firefoxBrowser browser.Browser, path string) (browser.UserDataDir, bool) {
	clean := filepath.Clean(path)
	if !hasDataFile(clean) {
		return browser.UserDataDir{}, false
	}
	name := filepath.Base(clean)
	return browser.UserDataDir{
		ID:       firefoxBrowser.UserDataDirID(0),
		Browser:  firefoxBrowser,
		Path:     filepath.Dir(clean),
		Profiles: []browser.Profile{{Name: name, RelativePath: name}},
	}, true
}

func userDataDirPaths(firefoxBrowser browser.Browser, options browser.DiscoverOptions) []string {
	paths := make([]string, 0, len(firefoxBrowser.Platform().UserDataDirPaths))
	for _, relativePath := range firefoxBrowser.Platform().UserDataDirPaths {
		paths = append(paths, filepath.Join(options.HomeDir, filepath.FromSlash(relativePath)))
	}
	return paths
}

// discoverProfiles counts any subdirectory with a file an extractor reads, as names are random; key4.db does not.
func discoverProfiles(dir browser.UserDataDir) ([]browser.Profile, error) {
	entries, err := os.ReadDir(dir.Path)
	if err != nil {
		return nil, err
	}
	var profiles []browser.Profile
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(dir.Path, entry.Name())
		if hasDataFile(path) || isUnreadable(path) {
			profiles = append(profiles, browser.Profile{Name: entry.Name(), RelativePath: entry.Name()})
		}
	}
	return profiles, nil
}

// isUnreadable keeps a subdir whose files cannot be reached as a profile, so its failure is reported, not left out.
func isUnreadable(path string) bool {
	_, err := os.Stat(filepath.Join(path, placesDB.RelativePath))
	return err != nil && !errors.Is(err, fs.ErrNotExist)
}

func hasDataFile(path string) bool {
	profileFiles := os.DirFS(path)
	for _, extractor := range extractors {
		for _, source := range extractor.sources {
			if source.RelativePath == keyStore.RelativePath {
				continue
			}
			for _, relativePath := range source.RelativePaths() {
				if matches, err := fs.Glob(profileFiles, relativePath); err == nil && len(matches) > 0 {
					return true
				}
			}
		}
	}
	return false
}
