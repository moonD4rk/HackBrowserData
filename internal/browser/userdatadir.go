package browser

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// UserDataDirID is Browser.Name, then "-2", "-3"... in the order the dirs are found; its own type keeps it apart from
// that name.
type UserDataDirID string

// UserDataDir is one browser data directory found on this machine; ID also names its archive directory.
type UserDataDir struct {
	ID       UserDataDirID
	Browser  Browser
	Path     string
	Profiles []Profile
	// ProfilesErr is why Profiles may lack some, or their names; nil when they are all there.
	ProfilesErr error
	// VaultKind is set on a restored dir: the on-disk format its vault names. A discovered dir leaves it empty, and
	// its browser's name picks the format.
	VaultKind string
}

// Profile is one profile within a user data dir. Name is the output's profile value and never a path.
type Profile struct {
	Name         string
	RelativePath string // slash-separated, relative to UserDataDir.Path; "" when the user data dir itself is the profile
	UUID         string // set on a named Safari profile, whose website data and downloads are filed under it
}

// UserDataDirID counts a browser's user data dirs from 0, so the first one is named for the browser alone.
func (b Browser) UserDataDirID(index int) UserDataDirID {
	if index == 0 {
		return UserDataDirID(b.Name)
	}
	return UserDataDirID(fmt.Sprintf("%s-%d", b.Name, index+1))
}

// FindUserDataDirs returns the browser's user data dirs below homeDir in table order, numbered so that IDs stay the
// same from run to run. One that cannot be read is among them, for whoever reads it to report.
func (b Browser) FindUserDataDirs(homeDir string) ([]UserDataDir, error) {
	var dirs []UserDataDir
	for _, tablePath := range b.UserDataDirPaths() {
		relativePaths, err := expandPath(homeDir, tablePath)
		if err != nil {
			return nil, err
		}
		for _, relativePath := range relativePaths {
			dirPath := filepath.Join(homeDir, filepath.FromSlash(relativePath))
			if _, err := os.Stat(dirPath); errors.Is(err, fs.ErrNotExist) {
				continue
			}
			dirs = append(dirs, UserDataDir{ID: b.UserDataDirID(len(dirs)), Browser: b, Path: dirPath})
		}
	}
	return dirs, nil
}
