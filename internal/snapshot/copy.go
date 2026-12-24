package snapshot

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// sidecarSuffixes name what SQLite keeps beside a database: changes not merged into it yet, and in the journal the
// pages that a write cut short by a crash has to be undone with.
var sidecarSuffixes = []string{"-wal", "-shm", "-journal"}

// copyPath copies a file and its SQLite sidecars, or a LevelDB directory.
func copyPath(from, into string) error {
	info, err := os.Stat(from)
	if err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	if info.IsDir() {
		return copyLevelDB(from, into)
	}
	if err := copyFile(from, into); err != nil {
		return err
	}
	var errs []error
	for _, suffix := range sidecarSuffixes {
		if isEmpty(from + suffix) {
			continue
		}
		if err := copyFile(from+suffix, into+suffix); !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// isEmpty is true of most journals, which SQLite empties after each write.
func isEmpty(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Size() == 0
}

func copyFile(from, into string) error {
	err := copyUnlocked(from, into)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		err = retryLocked(from, into, err)
	}
	if err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	return nil
}

// copyUnlocked streams, so a large database is never held in memory.
func copyUnlocked(from, into string) error {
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

// copyLevelDB copies the files of a LevelDB, which has no subdirectories of use. It leaves out LOCK, which the running
// browser holds, and a file that vanished after the directory was listed: a live LevelDB compacts while it is copied.
func copyLevelDB(from, into string) error {
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(into, 0o700); err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == "LOCK" {
			continue
		}
		input, err := os.Open(filepath.Join(from, entry.Name()))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if err := errors.Join(writeCopy(filepath.Join(into, entry.Name()), input), input.Close()); err != nil {
			return err
		}
	}
	return nil
}
