package app

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/moond4rk/hackbrowserdata/internal/atomicfile"
	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/chromium"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

// newVault leaves ID out for a browser's first user data dir, whose ID is the browser's name; vaultDirID reads it back.
func newVault(dir browser.UserDataDir, keys masterkey.Set) masterkey.Vault {
	vault := masterkey.Vault{
		Browser:     dir.Browser.Name,
		Kind:        chromium.VaultKind(dir.Browser),
		UserDataDir: dir.Path,
		Profiles:    profileNames(dir),
		Keys:        keys,
	}
	if string(dir.ID) != dir.Browser.Name {
		vault.ID = string(dir.ID)
	}
	return vault
}

func profileNames(dir browser.UserDataDir) []string {
	names := make([]string, 0, len(dir.Profiles))
	for _, profile := range dir.Profiles {
		names = append(names, profile.Name)
	}
	return names
}

// vaultBrowser searches the whole table, so a fork this OS lacks still restores. A browser this build does not know
// keeps its own name, and its vault's kind picks the on-disk format.
func vaultBrowser(vault masterkey.Vault) (restored browser.Browser, vaultKind string) {
	name := strings.ToLower(vault.Browser)
	if namedBrowser, ok := browser.Lookup(name); ok && namedBrowser.Base == browser.Chromium {
		return namedBrowser, chromium.VaultKind(namedBrowser)
	}
	return browser.Browser{Name: name, DisplayName: vault.Browser, Base: browser.Chromium}, vault.Kind
}

// vaultDirID is the vault's directory in an archive: its ID for a second user data dir, else its browser name.
func vaultDirID(vault masterkey.Vault) browser.UserDataDirID {
	if vault.ID != "" {
		return browser.UserDataDirID(vault.ID)
	}
	return browser.UserDataDirID(strings.ToLower(vault.Browser))
}

// writeKeyFile replaces outputPath only once the file is complete, so a failure keeps the old keys.json.
func writeKeyFile(outputPath string, keyFile masterkey.KeyFile) error {
	file, err := atomicfile.Create(outputPath)
	if err != nil {
		return err
	}
	defer closeOrWarn(file)
	if err := keyFile.Write(file); err != nil {
		return fmt.Errorf("write %s: %w", outputPath, err)
	}
	return file.Commit()
}

func readKeyFile(path string, stdin io.Reader) (masterkey.KeyFile, error) {
	reader := stdin
	if path != "-" {
		file, err := os.Open(path)
		if err != nil {
			return masterkey.KeyFile{}, fmt.Errorf("open keys file %q: %w", path, err)
		}
		defer file.Close()
		reader = file
	}
	keyFile, err := masterkey.ReadKeyFile(reader)
	if err != nil {
		return masterkey.KeyFile{}, fmt.Errorf("read keys file %q: %w", path, err)
	}
	return keyFile, nil
}
