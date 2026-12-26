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

type RestoreOptions struct {
	KeyFilePath  string   // "-" reads the key file from stdin
	BrowserNames []string // the key file's browsers to restore, in lower case; none restores them all
	DataDir      string   // the copied data: an archive's layout or one browser's User Data; "" with DataZip
	DataZip      string   // an archive from the archive command; "" with DataDir
	Categories   []category.Category
	Output       OutputOptions
}

// Restore exports the copied data with the key file's keys, so it never reads this machine's secret stores. It returns
// what Dump returns, and reads the key file, from stdin for "-", before it opens any data.
func Restore(ctx context.Context, options RestoreOptions, stdin io.Reader) (Summary, error) {
	if err := checkOutputDir(options.Output.Dir); err != nil {
		return Summary{}, err
	}
	if err := checkRestoreData(options.DataDir, options.DataZip); err != nil {
		return Summary{}, err
	}
	keyFile, err := readKeyFile(options.KeyFilePath, stdin)
	if err != nil {
		return Summary{}, err
	}
	vaults, err := selectVaults(keyFile.Vaults, options.BrowserNames)
	if err != nil {
		return Summary{}, err
	}
	dataDir := options.DataDir
	if options.DataZip != "" {
		unzipped, err := unzipArchive(ctx, options.DataZip)
		if err != nil {
			return Summary{}, err
		}
		defer removeUnzipped(unzipped)
		dataDir = unzipped
	}
	discovery, keys, err := discoverArchive(dataDir, vaults)
	if err != nil {
		return Summary{}, err
	}
	if len(discovery.Dirs) == 0 {
		return Summary{DirFailures: discovery.DirFailures}, nil
	}
	return runExport(ctx, discovery, options.Categories, secrets{keySource: keyFileKeys(keys)}, options.Output), nil
}

// maxUnzippedBytes is about ten times what 13 well-used Chrome profiles hold.
const maxUnzippedBytes = 4 << 30

// unzipArchive extracts into a private temporary directory, rejecting entries that would land outside it.
func unzipArchive(ctx context.Context, archivePath string) (string, error) {
	unzipped, err := os.MkdirTemp("", "hbd-restore-*")
	if err != nil {
		return "", fmt.Errorf("extract %s: %w", archivePath, err)
	}
	err = zipfile.Extract(ctx, archivePath, unzipped, maxUnzippedBytes)
	if errors.Is(err, zipfile.ErrTooLarge) {
		err = fmt.Errorf("%w (max %d GiB unpacked; for more, unpack it yourself and use --data-dir)", err, maxUnzippedBytes>>30)
	}
	if err != nil {
		return "", errors.Join(fmt.Errorf("extract %s: %w", archivePath, err), os.RemoveAll(unzipped))
	}
	return unzipped, nil
}

func removeUnzipped(unzipped string) {
	if err := os.RemoveAll(unzipped); err != nil {
		log.Warnf("restore: remove %s: %v", unzipped, err)
	}
}

// selectVaults fails on a name the key file lacks: its browsers are the key file's, not this OS's table.
func selectVaults(vaults []masterkey.Vault, names []string) ([]masterkey.Vault, error) {
	if len(names) == 0 {
		return vaults, nil
	}
	found := make(map[string]bool, len(names))
	for _, name := range names {
		found[name] = false
	}
	var selected []masterkey.Vault
	for _, vault := range vaults {
		name := strings.ToLower(vault.Browser)
		if _, named := found[name]; named {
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
		if err := checkDir(dataDir); err != nil {
			return fmt.Errorf("data dir: %w", err)
		}
		return nil
	}
	if _, err := os.Stat(dataZip); err != nil {
		return fmt.Errorf("data zip: %w", err)
	}
	return nil
}

var errRepeatedVault = errors.New("the keys file holds this browser twice; only the first is restored")

// discoverArchive rebuilds the user data dirs under dataDir, and their keys, from the vaults: each vault names a
// subdirectory of dataDir, or dataDir is one browser's User Data.
func discoverArchive(dataDir string, vaults []masterkey.Vault) (Discovery, map[browser.UserDataDirID]masterkey.Set, error) {
	archived := false
	for _, vault := range vaults {
		if dirExists(filepath.Join(dataDir, string(vaultDirID(vault)))) {
			archived = true
			break
		}
	}
	if !archived && len(vaults) > 1 {
		return Discovery{}, nil, fmt.Errorf("data dir %q has no per-browser subdir but keys has %d browsers; "+
			"give the archive root, or select the one browser whose User Data it is (have: %s)",
			dataDir, len(vaults), vaultBrowserNames(vaults))
	}
	var discovery Discovery
	keys := make(map[browser.UserDataDirID]masterkey.Set)
	for _, vault := range vaults {
		id := vaultDirID(vault)
		if _, duplicate := keys[id]; duplicate {
			discovery.DirFailures = append(discovery.DirFailures, DirFailure{DirID: id, Err: errRepeatedVault})
			continue
		}
		path := dataDir
		if archived {
			path = filepath.Join(dataDir, string(id))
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
