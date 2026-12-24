package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
)

// Discovery keeps a failure per user data dir that could not be read, so it is reported, not taken as absence.
type Discovery struct {
	Dirs        []browser.UserDataDir
	DirFailures []DirFailure
}

// CrossHostBrowsers returns this OS's browsers whose data restore can decrypt on another computer.
func CrossHostBrowsers() []browser.Browser {
	var crossHost []browser.Browser
	for _, supported := range browser.Supported() {
		if supported.Base == browser.Chromium {
			crossHost = append(crossHost, supported)
		}
	}
	return crossHost
}

// SearchOptions is where a command looks for browsers.
type SearchOptions struct {
	Browsers    []browser.Browser
	HomeDir     string
	ProfilePath string // -p: a profile, or a user data dir, of the one browser in Browsers; "" searches HomeDir
}

// discover fails only on a ProfilePath that is not a directory, and on a stopped run.
func discover(ctx context.Context, search SearchOptions) (Discovery, error) {
	if search.ProfilePath != "" {
		return discoverPath(ctx, search.Browsers[0], search.ProfilePath)
	}
	var discovery Discovery
	for _, targetBrowser := range search.Browsers {
		dirs, err := targetBrowser.FindUserDataDirs(search.HomeDir)
		if err != nil {
			discovery.fail(targetBrowser.UserDataDirID(0), err)
			continue
		}
		for _, dir := range dirs {
			withProfiles, err := findProfiles(ctx, dir)
			if err != nil {
				discovery.fail(dir.ID, err)
				continue
			}
			discovery.add(withProfiles)
		}
	}
	if err := ctx.Err(); err != nil {
		return Discovery{}, err
	}
	return discovery, nil
}

// discoverPath takes the path of one profile, or of a user data dir for all of its profiles.
func discoverPath(ctx context.Context, targetBrowser browser.Browser, path string) (Discovery, error) {
	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return Discovery{}, fmt.Errorf("profile path: %w", err)
	}
	if err := checkDir(absolutePath); err != nil {
		return Discovery{}, fmt.Errorf("profile path: %w", err)
	}
	var discovery Discovery
	dir, err := findUserDataDir(ctx, targetBrowser, absolutePath)
	if err != nil {
		discovery.fail(targetBrowser.UserDataDirID(0), err)
		return discovery, nil
	}
	discovery.add(dir)
	return discovery, nil
}

// checkDir says why path is no directory to read from or write into.
func checkDir(path string) error {
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%s does not exist", path)
	case err != nil:
		return err
	case !info.IsDir():
		return fmt.Errorf("%s is not a directory", path)
	}
	return nil
}

// add leaves out a dir without a profile, and reports one whose profiles could not all be read.
func (d *Discovery) add(dir browser.UserDataDir) {
	if dir.ProfilesErr != nil {
		d.fail(dir.ID, dir.ProfilesErr)
	}
	if len(dir.Profiles) > 0 {
		d.Dirs = append(d.Dirs, dir)
	}
}

// fail leaves out a dir that is gone.
func (d *Discovery) fail(id browser.UserDataDirID, err error) {
	if !errors.Is(err, fs.ErrNotExist) {
		d.DirFailures = append(d.DirFailures, DirFailure{DirID: id, Err: err})
	}
}
