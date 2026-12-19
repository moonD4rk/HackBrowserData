package app

import (
	"context"
	"fmt"
	"io"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/browser/chromium"
	"github.com/moond4rk/hackbrowserdata/internal/keychain"
	"github.com/moond4rk/hackbrowserdata/internal/log"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
	"github.com/moond4rk/hackbrowserdata/internal/snapshot"
	"github.com/moond4rk/hackbrowserdata/internal/sudo"
)

// DumpKeysFlags are dumpkeys' command-line values as cobra parsed them.
type DumpKeysFlags struct {
	Browser     string
	ProfilePath string
	OutputPath  string
}

type DumpKeysOptions struct {
	Browsers    []browser.Browser
	ProfilePath string // -p, for the one browser in Browsers; "" when not given
	HomeDir     string
	OutputPath  string     // "" writes the key file to stdout
	Owner       *sudo.User // who ran sudo and is given the key file; nil outside sudo
	// KeychainPasswordFunc is set by the caller once ValidateDumpKeys passes. It runs when the macOS login keychain first
	// opens; "" leaves it locked. Other systems ignore it.
	KeychainPasswordFunc keychain.PasswordFunc
}

func ValidateDumpKeys(flags DumpKeysFlags) (DumpKeysOptions, error) {
	browsers, err := parseBrowsers(flags.Browser)
	if err != nil {
		return DumpKeysOptions{}, err
	}
	profilePath, err := parseProfilePath(browsers, flags.ProfilePath)
	if err != nil {
		return DumpKeysOptions{}, err
	}
	if flags.OutputPath != "" {
		if err := checkOutputFile(flags.OutputPath); err != nil {
			return DumpKeysOptions{}, err
		}
	}
	home, err := homeDir()
	if err != nil {
		return DumpKeysOptions{}, err
	}
	return DumpKeysOptions{
		Browsers: browsers, ProfilePath: profilePath, HomeDir: home, OutputPath: flags.OutputPath, Owner: sudo.Invoker(),
	}, nil
}

// KeyFileSummary is what DumpKeys reports about the key file it wrote.
type KeyFileSummary struct {
	Vaults      int   // vaults in the key file; 0 means no key file was written
	KeychainErr error // why the macOS login keychain stayed locked; nil when it opened or was never read
	OwnerErr    error // why a key file written under sudo stayed root's; nil when it reached the user who ran sudo
}

// DumpKeys writes the key file to options.OutputPath, or to stdout when it is "". A run that is stopped, or that has no
// vault to export, writes nothing, so it never leaves an empty keys.json behind.
func DumpKeys(ctx context.Context, options DumpKeysOptions, stdout io.Writer) (Discovery, KeyFileSummary, error) {
	discovery := discover(ctx, options.Browsers, browser.DiscoverOptions{HomeDir: options.HomeDir, ProfilePath: options.ProfilePath})
	if len(discovery.Dirs) == 0 {
		return discovery, KeyFileSummary{}, nil
	}
	loginKeychain := newLoginKeychain(options.HomeDir, options.KeychainPasswordFunc)
	keyFile, err := buildKeyFile(ctx, discovery, machineKeys{loginKeychain: loginKeychain})
	if err != nil {
		return Discovery{}, KeyFileSummary{}, err
	}
	summary := KeyFileSummary{Vaults: len(keyFile.Vaults), KeychainErr: keychainErr(loginKeychain)}
	if summary.Vaults == 0 {
		return discovery, summary, nil
	}
	if options.OutputPath == "" {
		if err := keyFile.Write(stdout); err != nil {
			return Discovery{}, KeyFileSummary{}, err
		}
		return discovery, summary, nil
	}
	if err := writeKeyFile(options.OutputPath, keyFile); err != nil {
		return Discovery{}, KeyFileSummary{}, err
	}
	summary.OwnerErr = options.Owner.Chown(options.OutputPath)
	return discovery, summary, nil
}

// buildKeyFile keeps the keys that worked when a dir's others fail, and leaves out a dir with none.
// It fails only when the run is stopped.
func buildKeyFile(ctx context.Context, discovery Discovery, keySource keySource) (masterkey.KeyFile, error) {
	keyFile := masterkey.NewKeyFile()
	for _, dir := range discovery.Dirs {
		if dir.Browser.Base != browser.Chromium {
			continue
		}
		retrieval := retrieveDirKeys(ctx, dir, keySource)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return masterkey.KeyFile{}, fmt.Errorf("run stopped: %w", ctxErr)
		}
		if retrieval.Err != nil {
			status := "partial"
			if len(retrieval.Keys) == 0 {
				status = "failed"
			}
			log.Warnf("dumpkeys: %s %s: %v", dir.Browser.DisplayName, status, retrieval.Err)
		}
		if len(retrieval.Keys) == 0 {
			continue
		}
		keyFile.Vaults = append(keyFile.Vaults, newVault(dir, retrieval.Keys))
	}
	return keyFile, nil
}

func retrieveDirKeys(ctx context.Context, dir browser.UserDataDir, keySource keySource) masterkey.Retrieval {
	root, err := snapshot.NewRoot()
	if err != nil {
		return masterkey.Retrieval{Err: err}
	}
	defer closeRoot(root)
	var files []snapshot.File
	for _, source := range chromium.KeySources() {
		if file, ok, err := firstOnDisk(dir, source.RelativePaths(), source.IsDir); err == nil && ok {
			files = append(files, file)
		}
	}
	if err := root.Capture(ctx, files); err != nil {
		return masterkey.Retrieval{Err: err}
	}
	return keySource.MasterKeys(ctx, dir, root.Snapshot(string(dir.ID)))
}
