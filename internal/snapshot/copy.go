package snapshot

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// copyPath copies a file together with its SQLite -wal and -shm sidecars, or a directory minus every entry named *lock.
// A non-empty includeGlob keeps only the directory's files whose slash path under it matches the path.Match glob.
func copyPath(from, into string, isDir bool, includeGlob string) error {
	if isDir {
		return copyDir(from, into, includeGlob)
	}
	if err := copyFile(from, into); err != nil {
		// Chromium on Windows holds Cookies under an exclusive lock that a plain read cannot pass.
		if runtime.GOOS != "windows" {
			return fmt.Errorf("copy: %w", err)
		}
		if lockedErr := copyLocked(from, into); lockedErr != nil {
			return errors.Join(fmt.Errorf("copy: %w", err), fmt.Errorf("locked copy: %w", lockedErr))
		}
	}

	var sidecarErrs []error
	for _, suffix := range []string{"-wal", "-shm"} {
		if !isFile(from + suffix) {
			continue
		}
		if err := copyFile(from+suffix, into+suffix); err != nil {
			sidecarErrs = append(sidecarErrs, fmt.Errorf("copy %s: %w", suffix, err))
		}
	}
	return errors.Join(sidecarErrs...)
}

// copyFile streams, so a large database is never held in memory.
func copyFile(from, into string) error {
	input, err := os.Open(from)
	if err != nil {
		return err
	}
	defer input.Close()
	return writeCopy(into, input)
}

// writeCopy removes what it wrote when the copy fails, so no partial file is left for archive to zip.
func writeCopy(into string, input io.Reader) error {
	out, err := os.OpenFile(into, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, input)
	if err = errors.Join(err, out.Close()); err != nil {
		return errors.Join(err, os.Remove(into))
	}
	return nil
}

func copyDir(from, into, includeGlob string) error {
	info, err := os.Lstat(from)
	if err != nil {
		return err
	}
	return copyEntry(from, into, "", info, includeGlob)
}

func copyEntry(from, into, rel string, info fs.FileInfo, includeGlob string) error {
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(from)
		if err != nil {
			return err
		}
		return os.Symlink(target, into)
	case info.IsDir():
		return copyChildren(from, into, rel, includeGlob)
	case info.Mode().IsRegular():
		return copyRegular(from, into)
	default:
		return nil
	}
}

func copyChildren(from, into, rel, includeGlob string) error {
	if err := os.MkdirAll(into, 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(from)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		child := filepath.Join(from, entry.Name())
		// LevelDB's LOCK is held by the running browser and means nothing in a copy; any name ending in lock is skipped.
		if strings.HasSuffix(strings.ToLower(child), "lock") {
			continue
		}
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		childRel := path.Join(rel, entry.Name())
		if !included(includeGlob, childRel, info.IsDir()) {
			continue
		}
		if err := copyEntry(child, filepath.Join(into, entry.Name()), childRel, info, includeGlob); err != nil {
			return err
		}
	}
	return nil
}

// included reports whether a directory may still hold a match, or a file itself matches, the slash glob; an empty glob
// keeps everything. A directory deeper than the glob cannot hold a match, so its whole subtree is skipped.
func included(includeGlob, rel string, isDir bool) bool {
	if includeGlob == "" {
		return true
	}
	globParts := strings.Split(includeGlob, "/")
	if isDir {
		relParts := strings.Split(rel, "/")
		if len(relParts) >= len(globParts) {
			return false
		}
		ok, _ := path.Match(strings.Join(globParts[:len(relParts)], "/"), rel)
		return ok
	}
	ok, _ := path.Match(includeGlob, rel)
	return ok
}

// copyRegular skips a file that vanished after its directory was listed: a live LevelDB compacts while it is copied.
func copyRegular(from, into string) error {
	input, err := os.Open(from)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer input.Close()
	return writeCopy(into, input)
}

func isFile(filePath string) bool {
	info, err := os.Stat(filePath)
	return err == nil && !info.IsDir()
}
