package app

import (
	"context"
	"io"

	"github.com/moond4rk/hackbrowserdata/internal/browser"
	"github.com/moond4rk/hackbrowserdata/internal/keychain"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

type DumpKeysOptions struct {
	Search     SearchOptions // its Browsers from CrossHostBrowsers
	OutputPath string        // "" writes the key file to stdout
	// KeychainPasswordFunc runs when the macOS login keychain first opens; "" leaves it locked. Other systems ignore it.
	KeychainPasswordFunc keychain.PasswordFunc
}

// KeyFileSummary is what DumpKeys found and wrote.
type KeyFileSummary struct {
	DirCount    int // user data dirs found
	VaultCount  int // vaults in the key file; 0 means no key file was written
	DirFailures []DirFailure
	KeyFailures []DirFailure // the dirs with a master key that could not be retrieved
	KeychainErr error        // why the macOS login keychain stayed locked; nil when it opened or was never read
}

// DumpKeys writes the key file to options.OutputPath, or to stdout when it is "". A run that is stopped, or that has no
// vault to export, writes nothing, so it never leaves an empty keys.json behind.
func DumpKeys(ctx context.Context, options DumpKeysOptions, stdout io.Writer) (KeyFileSummary, error) {
	if options.OutputPath != "" {
		if err := checkOutputFile(options.OutputPath); err != nil {
			return KeyFileSummary{}, err
		}
	}
	discovery, err := discover(ctx, options.Search)
	if err != nil {
		return KeyFileSummary{}, err
	}
	loginKeychain := keychain.New(options.Search.HomeDir, options.KeychainPasswordFunc)
	keyFile, keyFailures, err := buildKeyFile(ctx, discovery.Dirs, machineKeys{retriever: masterkey.NewRetriever(loginKeychain)})
	if err != nil {
		return KeyFileSummary{}, err
	}
	summary := KeyFileSummary{
		DirCount: len(discovery.Dirs), VaultCount: len(keyFile.Vaults),
		DirFailures: discovery.DirFailures, KeyFailures: keyFailures, KeychainErr: loginKeychain.Err(),
	}
	if summary.VaultCount == 0 {
		return summary, nil
	}
	if options.OutputPath == "" {
		return summary, keyFile.Write(stdout)
	}
	if err := writeKeyFile(options.OutputPath, keyFile); err != nil {
		return KeyFileSummary{}, err
	}
	return summary, nil
}

// buildKeyFile keeps the keys that worked when a dir's others fail, and leaves out a dir with none.
// It fails only when the run is stopped.
func buildKeyFile(ctx context.Context, dirs []browser.UserDataDir, keys keySource) (masterkey.KeyFile, []DirFailure, error) {
	keyFile := masterkey.NewKeyFile()
	var failures []DirFailure
	for _, dir := range dirs {
		retrieval := keys.MasterKeys(ctx, dir)
		if err := ctx.Err(); err != nil {
			return masterkey.KeyFile{}, nil, err
		}
		if retrieval.Err != nil {
			failures = append(failures, DirFailure{DirID: dir.ID, Err: retrieval.Err})
		}
		if len(retrieval.Keys) > 0 {
			keyFile.Vaults = append(keyFile.Vaults, newVault(dir, retrieval.Keys))
		}
	}
	return keyFile, failures, nil
}
