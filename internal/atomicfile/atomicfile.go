// Package atomicfile writes a file in full or not at all, so no reader ever sees a partial one.
package atomicfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// File is written under a temporary name beside its path; Commit moves it there.
type File struct {
	path      string
	temporary *os.File
	committed bool
}

// Create leaves a file that is already at path as it is until Commit.
func Create(path string) (*File, error) {
	// CreateTemp makes a new 0600 file under an unpredictable name, so a planted file or symlink is never written through.
	temporary, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return nil, fmt.Errorf("create %s: %w", path, err)
	}
	return &File{path: path, temporary: temporary}, nil
}

func (f *File) Write(data []byte) (int, error) { return f.temporary.Write(data) }

func (f *File) Commit() error {
	// Without Sync, a power cut soon after the rename can leave path empty.
	if err := errors.Join(f.temporary.Sync(), f.temporary.Close()); err != nil {
		return fmt.Errorf("finish %s: %w", f.path, err)
	}
	if err := os.Rename(f.temporary.Name(), f.path); err != nil {
		return fmt.Errorf("move %s into place: %w", f.path, err)
	}
	f.committed = true
	return nil
}

// Close removes a file that was not committed; after Commit it does nothing, so every caller can defer it.
func (f *File) Close() error {
	if f.committed {
		return nil
	}
	err := f.temporary.Close()
	if errors.Is(err, os.ErrClosed) {
		err = nil // a Commit that failed later has closed it
	}
	return errors.Join(err, os.Remove(f.temporary.Name()))
}
