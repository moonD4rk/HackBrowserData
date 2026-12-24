package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/chromium"
	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/log"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
	"github.com/moond4rk/hackbrowserdata/internal/zipfile"
)

// RestoreFlags are restore's command-line values as cobra parsed them.
type RestoreFlags struct {
	KeyFile    string // a keys.json path, or "-" for stdin
	DataDir    string
	DataZip    string
	Browser    string
	Categories string
	Output     OutputFlags
}

type RestoreOptions struct {
	Vaults     []masterkey.Vault // the key file's vaults that -b selects
	DataDir    string            // the copied data: an archive's layout or one browser's User Data; "" with DataZip
	DataZip    string            // an archive from the archive command; "" with DataDir
	Categories []category.Category
	Output     OutputOptions
}

// ValidateRestore checks restore's flags and reads its keys, from stdin for "-", before any data is opened. A restore's
// browsers are the key file's vaults, not this OS's table, so -b selects among them.
func ValidateRestore(flags RestoreFlags, stdin io.Reader) (RestoreOptions, error) {
	if flags.KeyFile == "" {
		return RestoreOptions{}, &FlagError{Err: errors.New("requires --keys <file> (or - for stdin)")}
	}
	if (flags.DataDir == "") == (flags.DataZip == "") {
		return RestoreOptions{}, &FlagError{Err: errors.New("exactly one of --data-dir or --data-zip is required")}
	}
	categories, err := parseCategories(flags.Categories)
	if err != nil {
		return RestoreOptions{}, err
	}
	output, err := parseOutput(flags.Output)
	if err != nil {
		return RestoreOptions{}, err
	}
	if err := checkRestoreData(flags.DataDir, flags.DataZip); err != nil {
		return RestoreOptions{}, err
	}
	keyFile, err := readKeyFile(flags.KeyFile, stdin)
	if err != nil {
		return RestoreOptions{}, err
	}
	vaults, err := selectVaults(keyFile.Vaults, flags.Browser)
	if err != nil {
		return RestoreOptions{}, err
	}
	return RestoreOptions{Vaults: vaults, DataDir: flags.DataDir, DataZip: flags.DataZip, Categories: categories, Output: output}, nil
}

// Restore exports the copied data with the key file's keys, so it never reads this machine's secret stores. It returns
// what Dump returns: a Discovery without dirs means nothing ran, and a run that ended early says so in Summary.Err.
func Restore(ctx context.Context, options RestoreOptions) (Discovery, Summary, error) {
	archiveDir := options.DataDir
	if options.DataZip != "" {
		unzipped, err := unzipArchive(ctx, options.DataZip)
		if err != nil {
			return Discovery{}, Summary{}, err
		}
		defer removeUnzipped(unzipped)
		archiveDir = unzipped
	}
	discovery, keys, err := discoverArchive(archiveDir, options.Vaults)
	if err != nil {
		return Discovery{}, Summary{}, err
	}
	if len(discovery.Dirs) == 0 {
		return discovery, Summary{}, nil
	}
	fromKeyFile := runner{keySource: keyFileKeys(keys)}
	summary, err := fromKeyFile.export(ctx, discovery, options.Categories, options.Output)
	if err != nil {
		return Discovery{}, Summary{}, err
	}
	return discovery, summary, nil
}

// unzipArchive extracts into a private temporary directory, rejecting entries that would land outside it.
func unzipArchive(ctx context.Context, archivePath string) (string, error) {
	unzipped, err := os.MkdirTemp("", "hbd-restore-*")
	if err != nil {
		return "", fmt.Errorf("extract %s: %w", archivePath, err)
	}
	if err := zipfile.Extract(ctx, archivePath, unzipped); err != nil {
		return "", errors.Join(fmt.Errorf("extract %s: %w", archivePath, err), os.RemoveAll(unzipped))
	}
	return unzipped, nil
}

func removeUnzipped(unzipped string) {
	if err := os.RemoveAll(unzipped); err != nil {
		log.Warnf("restore: remove %s: %v", unzipped, err)
	}
}

// selectVaults keeps the vaults of the browsers -b names, or every vault when it names none.
func selectVaults(vaults []masterkey.Vault, value string) ([]masterkey.Vault, error) {
	if isAllBrowsers(value) {
		return vaults, nil
	}
	names := splitNames(value)
	if len(names) == 0 {
		return nil, &FlagError{Err: errors.New("no browsers specified")}
	}
	named := make(map[string]bool, len(names))
	for _, name := range names {
		named[name] = true
	}
	var selected []masterkey.Vault
	found := make(map[string]bool, len(names))
	for _, vault := range vaults {
		if name := strings.ToLower(vault.Browser); named[name] {
			selected = append(selected, vault)
			found[name] = true
		}
	}
	for _, name := range names {
		if !found[name] {
			return nil, fmt.Errorf("no vault for browser %q in keys (have: %s)", name, vaultBrowserNames(vaults))
		}
	}
	return selected, nil
}

func checkRestoreData(dataDir, dataZip string) error {
	if dataDir != "" {
		if !dirExists(dataDir) {
			return fmt.Errorf("data dir %q does not exist", dataDir)
		}
		return nil
	}
	if _, err := os.Stat(dataZip); err != nil {
		return fmt.Errorf("data zip: %w", err)
	}
	return nil
}

// discoverArchive rebuilds the user data dirs under archiveDir, and their keys, from the vaults: each vault names a
// subdirectory of archiveDir, or archiveDir is one browser's User Data.
func discoverArchive(archiveDir string, vaults []masterkey.Vault) (Discovery, map[browser.UserDataDirID]masterkey.Set, error) {
	archived := false
	for _, vault := range vaults {
		if dirExists(filepath.Join(archiveDir, string(vaultDirID(vault)))) {
			archived = true
			break
		}
	}
	if !archived && len(vaults) > 1 {
		return Discovery{}, nil, fmt.Errorf("--data-dir %q has no per-browser subdir but keys has %d browsers; "+
			"point it at the archive root, or use -b <browser> for one browser's User Data (have: %s)",
			archiveDir, len(vaults), vaultBrowserNames(vaults))
	}
	var discovery Discovery
	keys := make(map[browser.UserDataDirID]masterkey.Set)
	for _, vault := range vaults {
		id := vaultDirID(vault)
		if _, duplicate := keys[id]; duplicate {
			log.Warnf("restore: keys hold %s twice, restoring the first", id)
			continue
		}
		path := archiveDir
		if archived {
			path = filepath.Join(archiveDir, string(id))
		}
		dir, err := restoredDir(vault, id, path)
		if err != nil {
			discovery.DirFailures = append(discovery.DirFailures, DirFailure{DirID: id, Err: err})
			continue
		}
		discovery.Dirs = append(discovery.Dirs, dir)
		keys[id] = vault.Keys
	}
	return discovery, keys, nil
}

func restoredDir(vault masterkey.Vault, id browser.UserDataDirID, path string) (browser.UserDataDir, error) {
	if !dirExists(path) {
		return browser.UserDataDir{}, fmt.Errorf("no %s directory in the copied data", id)
	}
	restoredBrowser, vaultKind := vaultBrowser(vault)
	if err := chromium.CheckVaultKind(vaultKind); err != nil {
		return browser.UserDataDir{}, err
	}
	dir, err := chromium.FindProfiles(browser.UserDataDir{ID: id, Browser: restoredBrowser, Path: path, VaultKind: vaultKind})
	if err != nil {
		return browser.UserDataDir{}, err
	}
	if len(dir.Profiles) == 0 {
		return browser.UserDataDir{}, fmt.Errorf("found no profiles under %s", path)
	}
	return dir, nil
}

func vaultBrowserNames(vaults []masterkey.Vault) string {
	keys := make([]string, 0, len(vaults))
	for _, vault := range vaults {
		keys = append(keys, strings.ToLower(vault.Browser))
	}
	return strings.Join(keys, ", ")
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
