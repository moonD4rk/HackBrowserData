package app

import (
	"context"

	"github.com/moond4rk/hackbrowserdata/internal/category"
	"github.com/moond4rk/hackbrowserdata/internal/keychain"
	"github.com/moond4rk/hackbrowserdata/internal/masterkey"
)

type DumpOptions struct {
	Search                 SearchOptions
	Categories             []category.Category
	Output                 OutputOptions
	FirefoxPrimaryPassword string // "" for none
	// KeychainPasswordFunc runs when the macOS login keychain first opens; "" leaves it locked. Other systems ignore it.
	KeychainPasswordFunc keychain.PasswordFunc
}

// Dump exports what it finds on this machine, retrieving each dir's master keys here. It asks for no keychain password
// until its options are checked. An error means the run never started; one that ended early sets Summary.Err.
func Dump(ctx context.Context, options DumpOptions) (Summary, error) {
	if err := checkOutputDir(options.Output.Dir); err != nil {
		return Summary{}, err
	}
	discovery, err := discover(ctx, options.Search)
	if err != nil {
		return Summary{}, err
	}
	if len(discovery.Dirs) == 0 {
		return Summary{DirFailures: discovery.DirFailures}, nil
	}
	loginKeychain := keychain.New(options.Search.HomeDir, options.KeychainPasswordFunc)
	summary := runExport(ctx, discovery, options.Categories, secrets{
		keySource:              machineKeys{retriever: masterkey.NewRetriever(loginKeychain)},
		firefoxPrimaryPassword: options.FirefoxPrimaryPassword,
		loginKeychain:          loginKeychain,
	}, options.Output)
	summary.KeychainErr = loginKeychain.Err()
	return summary, nil
}
