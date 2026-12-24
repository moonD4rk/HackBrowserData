package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/moond4rk/hackbrowserdata/internal/export"
)

// OutputOptions is where and how a dump or a restore writes records.
type OutputOptions struct {
	Dir             string
	Format          export.Format
	Zip             bool
	MaxStorageValue int // localStorage/sessionStorage value characters kept before a size marker replaces it; <= 0 keeps all
}

// DefaultMaxStorageValue bounds a stored value's characters unless --max-storage-value overrides it; 0 disables the bound.
const DefaultMaxStorageValue = 2048

// checkOutputDir creates nothing: -d, or its nearest existing ancestor, must be a directory we can create in.
func checkOutputDir(outputDir string) error {
	path := filepath.Clean(outputDir)
	for {
		info, err := os.Stat(path)
		switch {
		case err == nil && info.IsDir():
			if err := checkWritable(path); err != nil {
				return fmt.Errorf("output dir %s: %w", outputDir, err)
			}
			return nil
		case err == nil:
			return fmt.Errorf("output dir %s: %s is not a directory", outputDir, path)
		case !errors.Is(err, fs.ErrNotExist):
			return fmt.Errorf("output dir %s: %w", outputDir, err)
		}
		parent := filepath.Dir(path)
		if parent == path {
			return fmt.Errorf("output dir %s: no existing parent directory", outputDir)
		}
		path = parent
	}
}

// checkOutputFile creates nothing: -o is written whole and renamed into place, so its directory must already exist.
func checkOutputFile(path string) error {
	parent := filepath.Dir(path)
	if err := checkDir(parent); err != nil {
		return fmt.Errorf("output file %s: %w", path, err)
	}
	if err := checkWritable(parent); err != nil {
		return fmt.Errorf("output file %s: %w", path, err)
	}
	if existing, err := os.Stat(path); err == nil && existing.IsDir() {
		return fmt.Errorf("output file %s: is a directory", path)
	}
	return nil
}
