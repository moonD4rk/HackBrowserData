// Package ownership hands paths created by a sudo run to the user who invoked it.
package ownership

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/moond4rk/hackbrowserdata/internal/log"
)

// Path hands a newly created path to the user who invoked sudo, warning if the transfer fails.
func Path(path string) {
	adopt(path, os.Geteuid, os.Getenv, func(userID, groupID int) error {
		return os.Lchown(path, userID, groupID)
	}, log.Warnf)
}

// File hands a newly created open file to the user who invoked sudo, warning if the transfer fails.
func File(file *os.File, path string) {
	adopt(path, os.Geteuid, os.Getenv, file.Chown, log.Warnf)
}

// MkdirAll creates missing directories like os.MkdirAll and hands each new directory to the sudo user.
func MkdirAll(path string, perm fs.FileMode) error {
	return mkdirAll(path, perm, Path)
}

func adopt(
	path string,
	effectiveUID func() int,
	getenv func(string) string,
	chown func(userID, groupID int) error,
	warnf func(string, ...any),
) {
	userID, groupID, ok := target(effectiveUID(), getenv)
	if !ok {
		return
	}
	if err := chown(userID, groupID); err != nil {
		warnf("hand over ownership of %s to %d:%d: %v", path, userID, groupID, err)
	}
}

func target(effectiveUID int, getenv func(string) string) (int, int, bool) {
	if effectiveUID != 0 {
		return 0, 0, false
	}
	userID, ok := parseID(getenv("SUDO_UID"))
	if !ok {
		return 0, 0, false
	}
	groupID, ok := parseID(getenv("SUDO_GID"))
	if !ok {
		return 0, 0, false
	}
	return userID, groupID, true
}

func parseID(value string) (int, bool) {
	parsed, err := strconv.ParseUint(value, 10, strconv.IntSize)
	if err != nil || parsed > uint64(^uint(0)>>1) {
		return 0, false
	}
	return int(parsed), true
}

func mkdirAll(path string, perm fs.FileMode, adoptPath func(string)) error {
	if path == "" {
		return os.MkdirAll(path, perm)
	}
	info, err := os.Stat(path)
	if err == nil {
		if info.IsDir() {
			return nil
		}
		return os.MkdirAll(path, perm)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	missing, err := missingDirs(path)
	if err != nil {
		return err
	}
	for _, dir := range missing {
		if err := os.Mkdir(dir, perm); err != nil {
			if errors.Is(err, fs.ErrExist) {
				if existing, statErr := os.Lstat(dir); statErr == nil && existing.IsDir() {
					continue
				}
			}
			return err
		}
		adoptPath(dir)
	}
	return nil
}

func missingDirs(path string) ([]string, error) {
	var missing []string
	for current := filepath.Clean(path); ; {
		missing = append(missing, current)
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
		if _, err := os.Stat(current); err == nil {
			break
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	for left, right := 0, len(missing)-1; left < right; left, right = left+1, right-1 {
		missing[left], missing[right] = missing[right], missing[left]
	}
	return missing, nil
}
