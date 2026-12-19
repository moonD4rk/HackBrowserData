package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/export"
	"github.com/moond4rk/hackbrowserdata/internal/sudo"
)

// OutputFlags are the output flags dump and restore share, as cobra parsed them.
type OutputFlags struct {
	Format          string
	Dir             string
	Zip             bool
	MaxStorageValue int
}

// OutputOptions is where and how a dump or a restore writes records.
type OutputOptions struct {
	Dir             string
	Format          export.Format
	Zip             bool
	MaxStorageValue int // localStorage/sessionStorage value characters kept before a size marker replaces it; <= 0 keeps all
	// Owner ran sudo and is given what the run creates; nil outside sudo.
	Owner *sudo.User
}

// DefaultMaxStorageValue bounds a stored value's characters unless --max-storage-value overrides it; 0 disables the bound.
const DefaultMaxStorageValue = 2048

// FlagError is a flag value that no run could accept, unlike a path the system refuses or a run that fails.
type FlagError struct {
	Err error
}

func (e *FlagError) Error() string { return e.Err.Error() }

func (e *FlagError) Unwrap() error { return e.Err }

func parseOutput(flags OutputFlags) (OutputOptions, error) {
	format, err := export.ParseFormat(strings.ToLower(strings.TrimSpace(flags.Format)))
	if err != nil {
		return OutputOptions{}, &FlagError{Err: fmt.Errorf("%w, available: %s", err, strings.Join(export.FormatNames(), "|"))}
	}
	if err := checkOutputDir(flags.Dir); err != nil {
		return OutputOptions{}, err
	}
	if flags.MaxStorageValue < 0 {
		return OutputOptions{}, &FlagError{
			Err: fmt.Errorf("--max-storage-value must be >= 0 (0 means unlimited), got %d", flags.MaxStorageValue),
		}
	}
	return OutputOptions{
		Dir: flags.Dir, Format: format, Zip: flags.Zip, MaxStorageValue: flags.MaxStorageValue, Owner: sudo.Invoker(),
	}, nil
}

func homeDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("home directory: %w", err)
	}
	return home, nil
}

const allBrowsers = "all"

// parseBrowsers accepts all or a comma-separated list of this OS's browser names; a name from another OS's table has
// nothing to find here. The browsers come back in table order, each once, because that is the output's order.
func parseBrowsers(value string) ([]browser.Browser, error) {
	if isAllBrowsers(value) {
		return browser.Supported(), nil
	}
	names := splitNames(value)
	if len(names) == 0 {
		return nil, &FlagError{Err: errors.New("no browsers specified")}
	}
	named := make(map[string]bool, len(names))
	for _, name := range names {
		named[name] = true
	}
	var browsers []browser.Browser
	for _, supportedBrowser := range browser.Supported() {
		if named[supportedBrowser.Name] {
			browsers = append(browsers, supportedBrowser)
			delete(named, supportedBrowser.Name)
		}
	}
	for _, name := range names {
		if named[name] {
			return nil, &FlagError{
				Err: fmt.Errorf("unknown browser %q, available: %s|%s", name, allBrowsers, strings.Join(browser.Names(), ",")),
			}
		}
	}
	return browsers, nil
}

// isAllBrowsers treats an empty -b as all, which is what leaving the flag out means.
func isAllBrowsers(value string) bool {
	value = strings.TrimSpace(value)
	return value == "" || strings.EqualFold(value, allBrowsers)
}

func splitNames(value string) []string {
	var names []string
	for _, name := range strings.Split(value, ",") {
		if name = strings.ToLower(strings.TrimSpace(name)); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// parseProfilePath takes -p for exactly one browser: one directory cannot be the data of several.
func parseProfilePath(browsers []browser.Browser, path string) (string, error) {
	if path == "" {
		return "", nil
	}
	if len(browsers) != 1 {
		return "", &FlagError{Err: errors.New("-p needs -b to name exactly one browser")}
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("profile path: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("profile path %s: not a directory", path)
	}
	return path, nil
}

// parseCategories keeps a repeated category once, or its records would be exported twice.
func parseCategories(value string) ([]category.Category, error) {
	value = strings.TrimSpace(value)
	if strings.EqualFold(value, "all") {
		return category.All(), nil
	}
	var categories []category.Category
	added := make(map[category.Category]bool)
	for _, name := range strings.Split(value, ",") {
		name = strings.TrimSpace(strings.ToLower(name))
		if name == "" {
			continue
		}
		dataCategory, err := category.Parse(name)
		if err != nil {
			return nil, &FlagError{Err: fmt.Errorf("%w, available: all|%s", err, strings.Join(category.Names(), ","))}
		}
		if !added[dataCategory] {
			added[dataCategory] = true
			categories = append(categories, dataCategory)
		}
	}
	if len(categories) == 0 {
		return nil, &FlagError{Err: errors.New("no categories specified")}
	}
	return categories, nil
}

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
	info, err := os.Stat(parent)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("output file %s: directory %s does not exist", path, parent)
	case err != nil:
		return fmt.Errorf("output file %s: %w", path, err)
	case !info.IsDir():
		return fmt.Errorf("output file %s: %s is not a directory", path, parent)
	}
	if err := checkWritable(parent); err != nil {
		return fmt.Errorf("output file %s: %w", path, err)
	}
	if existing, err := os.Stat(path); err == nil && existing.IsDir() {
		return fmt.Errorf("output file %s: is a directory", path)
	}
	return nil
}
